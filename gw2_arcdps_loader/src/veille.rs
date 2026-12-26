//! Parcours du dossier surveillé, en lecture seule. Pas de notification du
//! système : elles manquent des fichiers sous Wine et sur les disques réseau.

use std::collections::HashMap;
use std::fs;
use std::io::{self, Read};
use std::path::{Path, PathBuf};
use std::time::Duration;

use jiff::{SignedDuration, Timestamp};
use sha2::{Digest, Sha256};

use crate::archive::{self, TAILLE_MAX};
use crate::etat::{App, Date, Etape, Log, dire_erreur};
use crate::journal::journal;

const CALME: SignedDuration = SignedDuration::from_secs(5);
/// arcdps écrit un .evtc, le compresse en .zevtc puis l'efface : on ne prend un
/// .evtc que s'il reste seul, compression désactivée.
const CALME_EVTC: SignedDuration = SignedDuration::from_mins(1);
/// Fichier resté incomplet.
const ABANDON: SignedDuration = SignedDuration::from_mins(10);

/// Fichier nouveau ou modifié, pas encore reconnu comme fini.
#[derive(Clone)]
pub struct Candidat {
    pub taille: u64,
    pub modif: Date,
    /// Immobile depuis.
    pub depuis: Date,
    pub reprise: Date,
    pub delai: SignedDuration,
}

#[derive(Clone, Copy)]
pub struct Fichier {
    pub taille: u64,
    pub modif: Date,
}

/// Dossier proposé, en attente de confirmation.
pub struct Choix {
    pub id: u64,
    pub chemin: String,
    pub fichiers: HashMap<String, Fichier>,
    pub erreur: String,
}

fn est_log(chemin: &Path) -> bool {
    chemin.extension().is_some_and(|e| e.eq_ignore_ascii_case("zevtc") || e.eq_ignore_ascii_case("evtc"))
}

fn est_brut(chemin: &str) -> bool {
    Path::new(chemin).extension().is_some_and(|e| e.eq_ignore_ascii_case("evtc"))
}

fn date_de(m: &fs::Metadata) -> Option<Date> {
    Timestamp::try_from(m.modified().ok()?).ok()
}

pub fn lister(racine: &Path) -> io::Result<HashMap<String, Fichier>> {
    // « My Documents » est souvent un lien sous Wine. Les liens rencontrés
    // ensuite ne sont pas suivis.
    let reel = match dunce::canonicalize(racine) {
        Ok(r) => r,
        Err(_) => {
            fs::metadata(racine)?;
            racine.to_path_buf()
        }
    };
    let mut trouves = HashMap::new();
    let mut a_lire: Vec<PathBuf> = vec![reel.clone()];
    while let Some(dossier) = a_lire.pop() {
        let entrees = match fs::read_dir(&dossier) {
            Ok(e) => e,
            Err(e) if dossier == reel => return Err(e),
            Err(_) => continue, // effacé entre-temps, ou sous-dossier interdit
        };
        for entree in entrees.flatten() {
            let (chemin, Ok(genre)) = (entree.path(), entree.file_type()) else { continue };
            if genre.is_dir() {
                a_lire.push(chemin);
            } else if genre.is_file()
                && est_log(&chemin)
                && let (Some(nom), Ok(m)) = (chemin.to_str(), entree.metadata())
                && let Some(modif) = date_de(&m)
            {
                trouves.insert(nom.to_owned(), Fichier { taille: m.len(), modif });
            }
        }
    }
    let bruts: Vec<String> = trouves.keys().filter(|c| est_brut(c)).cloned().collect();
    for brut in bruts {
        let sans = &brut[..brut.len() - ".evtc".len()];
        if ["zevtc", "ZEVTC"].iter().any(|e| trouves.contains_key(&format!("{sans}.{e}"))) {
            trouves.remove(&brut);
        }
    }
    Ok(trouves)
}

fn empreinte(chemin: &Path) -> io::Result<String> {
    let (mut f, mut h, mut bloc) = (fs::File::open(chemin)?, Sha256::new(), vec![0; 64 << 10]);
    loop {
        match f.read(&mut bloc)? {
            0 => break,
            n => h.update(&bloc[..n]),
        }
    }
    Ok(h.finalize().iter().map(|o| format!("{o:02x}")).collect())
}

pub fn nom_de(chemin: &str) -> &str {
    Path::new(chemin).file_name().and_then(|n| n.to_str()).unwrap_or(chemin)
}

impl App {
    pub fn surveiller(&self) -> ! {
        loop {
            self.parcourir(Timestamp::now());
            std::thread::sleep(Duration::from_secs(3));
        }
    }

    pub fn parcourir(&self, maintenant: Date) {
        let racine = self.verrou().etat.dossier.clone();
        if racine.is_empty() {
            return;
        }
        let trouves = lister(Path::new(&racine));
        let mut prets = Vec::new();
        {
            let mut g = self.verrou();
            let i = &mut *g;
            if i.etat.dossier != racine {
                return;
            }
            let trouves = match trouves {
                Ok(t) => t,
                Err(e) => {
                    i.lecture = format!("Dossier illisible : {}.", dire_erreur(&e));
                    return;
                }
            };
            i.lecture.clear();
            i.candidats.retain(|c, _| trouves.contains_key(c));
            for (chemin, f) in trouves {
                // Un ancien log ignoré ne compte comme nouveau que si sa taille
                // change : une date peut bouger seule (heure d'été sur certains disques).
                if i.etat.logs.get(&chemin).is_some_and(|l| l.taille == f.taille && (l.etat == Etape::Ignore || l.modif == f.modif)) {
                    i.candidats.remove(&chemin);
                    continue;
                }
                match i.candidats.get(&chemin) {
                    Some(c) if c.taille == f.taille && c.modif == f.modif => {
                        let calme = if est_brut(&chemin) { CALME_EVTC } else { CALME };
                        if maintenant.duration_since(c.depuis) >= calme && maintenant >= c.reprise {
                            prets.push((chemin, c.clone()));
                        }
                    }
                    _ => {
                        i.candidats.insert(chemin, Candidat { taille: f.taille, modif: f.modif, depuis: maintenant, reprise: maintenant, delai: SignedDuration::ZERO });
                    }
                }
            }
        }
        for (chemin, c) in prets {
            self.examiner(&racine, chemin, c, maintenant);
        }
    }

    /// Met en file un fichier fini et entier.
    fn examiner(&self, racine: &str, chemin: String, c: Candidat, maintenant: Date) {
        let p = Path::new(&chemin);
        let resultat = archive::verifier(p, TAILLE_MAX).and_then(|()| empreinte(p).map_err(archive::Erreur::Lecture)).and_then(|sha| {
            let m = fs::metadata(p).map_err(archive::Erreur::Lecture)?;
            Ok((sha, m.len() == c.taille && date_de(&m) == Some(c.modif)))
        });
        let mut g = self.verrou();
        let i = &mut *g;
        if i.etat.dossier != racine {
            return;
        }
        let mut l = Log::nouveau(c.taille, c.modif, Etape::Attente);
        match resultat {
            Ok((_, false)) => return, // il a encore changé : le prochain passage le verra
            Ok((sha, true)) => {
                let connu = i.etat.logs.values().find(|a| a.sha == sha && a.etat != Etape::Ignore).cloned();
                l.sha = sha;
                if let Some(ancien) = i.etat.logs.get(&chemin).filter(|a| a.etat == Etape::Attente && a.sha == l.sha) {
                    // Le même chemin encore en attente reste en attente.
                    l = Log { modif: c.modif, ..ancien.clone() };
                } else if let Some(autre) = connu {
                    // Copie, ou fichier dont seule la date a changé.
                    if autre.etat == Etape::Attente {
                        l.etat = Etape::Envoye;
                        l.suivi = "duplicate".into();
                    } else {
                        l = Log { modif: l.modif, maj: l.maj, ..autre };
                    }
                }
            }
            Err(e @ archive::Erreur::Invalide(_)) if maintenant.duration_since(c.depuis) >= ABANDON => {
                l.etat = Etape::Refuse;
                l.erreur = e.to_string();
                i.refus_a_dire += 1;
            }
            Err(_) => {
                // Encore en écriture, ou retenu par un autre programme.
                if let Some(c) = i.candidats.get_mut(&chemin) {
                    c.delai = (c.delai * 2).clamp(SignedDuration::from_secs(5), SignedDuration::from_mins(1));
                    c.reprise = maintenant + c.delai;
                }
                return;
            }
        }
        journal!("log vu : {} {:?} {}", nom_de(&chemin), l.etat, l.erreur);
        i.candidats.remove(&chemin);
        i.etat.logs.insert(chemin, l);
        self.enregistrer(i);
        drop(g);
        self.reveiller();
    }

    /// Contrôle un dossier donné par l'utilisateur et prépare sa confirmation.
    pub fn proposer_dossier(&self, brut: &str) {
        let chemin = PathBuf::from(brut.trim().trim_matches('"'));
        let resultat = controler_dossier(&chemin);
        let mut i = self.verrou();
        let id = i.numero_suivant();
        let (fichiers, erreur) = match resultat {
            Ok(f) => (f, String::new()),
            Err(e) => (HashMap::new(), e),
        };
        i.choix = Some(Choix { id, chemin: chemin.to_string_lossy().into_owned(), fichiers, erreur });
    }

    pub fn confirmer_dossier(&self, id: u64, anciens: bool) {
        let mut g = self.verrou();
        let i = &mut *g;
        let Some(c) = i.choix.take_if(|c| c.id == id && c.erreur.is_empty()) else { return };
        // Un log en attente d'un ancien dossier ne part plus.
        i.etat.logs.retain(|chemin, l| l.etat != Etape::Attente || c.fichiers.contains_key(chemin));
        for (chemin, f) in &c.fichiers {
            let etat = i.etat.logs.get(chemin).map(|l| l.etat);
            if anciens && etat == Some(Etape::Ignore) {
                i.etat.logs.remove(chemin); // la surveillance le verra comme nouveau
            } else if !anciens && matches!(etat, None | Some(Etape::Attente)) {
                i.etat.logs.insert(chemin.clone(), Log::nouveau(f.taille, f.modif, Etape::Ignore));
            }
        }
        journal!("dossier confirmé : {} logs, anciens : {anciens}", c.fichiers.len());
        i.etat.dossier = c.chemin;
        i.lecture.clear();
        i.candidats.clear();
        self.enregistrer(i);
        drop(g);
        self.reveiller();
    }
}

fn controler_dossier(chemin: &Path) -> Result<HashMap<String, Fichier>, String> {
    if !chemin.is_absolute() {
        return Err("Donner le chemin complet du dossier.".into());
    }
    if chemin.to_str().is_none() {
        return Err("Le nom de ce dossier contient des caractères illisibles.".into());
    }
    if !chemin.is_dir() {
        return Err("Dossier introuvable.".into());
    }
    let reel = dunce::canonicalize(chemin).unwrap_or_else(|_| chemin.into());
    let maison = std::env::home_dir().and_then(|m| dunce::canonicalize(m).ok());
    if reel.parent().is_none() || Some(&reel) == maison.as_ref() {
        return Err("Ce dossier est trop large. Choisir celui des logs, nommé « arcdps.cbtlogs ».".into());
    }
    lister(chemin).map_err(|e| format!("Dossier illisible : {}.", dire_erreur(&e)))
}
