//! Réglages et suivi des logs, gardés dans un seul fichier.

use std::collections::{HashMap, VecDeque};
use std::fs;
use std::io::{self, Write};
use std::path::{Path, PathBuf};
use std::sync::atomic::AtomicBool;
use std::sync::mpsc::Sender;
use std::sync::{Condvar, Mutex, MutexGuard, PoisonError};
use std::time::Duration;

use jiff::{SignedDuration, Timestamp};
use serde::{Deserialize, Deserializer, Serialize};

use crate::association::Demande;
use crate::client::MAX_WAIT;
use crate::journal::journal;
use crate::systeme;
use crate::veille::{Candidat, Choix};

pub type Date = Timestamp;

#[derive(Serialize, Deserialize, Clone, Copy, PartialEq, Eq, Debug)]
#[serde(rename_all = "lowercase")]
pub enum Etape {
    /// Déjà là au choix du dossier, et non voulu.
    Ignore,
    Attente,
    Envoye,
    /// Définitif, sauf si le fichier change.
    Refuse,
}

#[derive(Serialize, Deserialize, Clone, Debug)]
pub struct Log {
    pub taille: u64,
    pub modif: Date,
    #[serde(default, rename = "sha256", skip_serializing_if = "String::is_empty")]
    pub sha: String,
    pub etat: Etape,
    /// Numéro chez le serveur.
    #[serde(default)]
    pub id: i64,
    /// Conversion: pending, processing, done, failed, duplicate or unknown.
    #[serde(default, deserialize_with = "read_tracking", skip_serializing_if = "String::is_empty")]
    pub suivi: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub erreur: String,
    #[serde(default)]
    pub essais: u32,
    /// Pas de nouvel essai avant.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub reprise: Option<Date>,
    pub maj: Date,
}

impl Log {
    pub fn nouveau(taille: u64, modif: Date, etat: Etape) -> Log {
        Log { taille, modif, sha: String::new(), etat, id: 0, suivi: String::new(), erreur: String::new(), essais: 0, reprise: None, maj: Timestamp::now() }
    }
    pub fn en_conversion(&self) -> bool {
        self.suivi == "pending" || self.suivi == "processing"
    }
}

/// Files written before the values were in English are still read, so that no log is lost or sent again.
fn read_tracking<'de, D: Deserializer<'de>>(d: D) -> Result<String, D::Error> {
    let value = String::deserialize(d)?;
    Ok(match value.as_str() {
        "en_attente" => "pending".into(),
        "en_cours" => "processing".into(),
        "termine" => "done".into(),
        "echec" => "failed".into(),
        "doublon" => "duplicate".into(),
        "inconnu" => "unknown".into(),
        _ => value,
    })
}

/// The server asked to wait before the next upload. Kept across restarts.
#[derive(Serialize, Deserialize, Clone, Debug)]
pub struct ServerWait {
    pub until: Date,
    /// Error code of the server.
    pub code: String,
}

/// Même format que gw2-surveillance, dont les réglages sont repris tels quels.
#[derive(Serialize, Deserialize, Default, Clone)]
#[serde(default)]
pub struct Etat {
    pub serveur: String,
    pub compte: String,
    pub expire: String,
    /// Confirmé par l'utilisateur.
    pub dossier: String,
    pub pause: bool,
    /// La fermeture de la fenêtre a déjà été expliquée.
    pub fermeture_expliquee: bool,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub server_wait: Option<ServerWait>,
    /// The server blocked the account: nothing leaves until this PC is associated again.
    pub blocked: bool,
    /// Par chemin complet.
    pub logs: HashMap<String, Log>,
}

/// Tout ce qui est protégé par le verrou de l'application.
#[derive(Default)]
pub struct Interne {
    pub etat: Etat,
    pub jeton: String,
    /// À montrer en haut de la fenêtre.
    pub alerte: String,
    /// Erreur de lecture du dossier surveillé.
    pub lecture: String,
    /// Dernière erreur du serveur.
    pub liaison: String,
    /// Échecs de suite, pour espacer les essais.
    pub echecs: u32,
    pub reprise: Option<Date>,
    pub candidats: HashMap<String, Candidat>,
    pub demande: Option<Demande>,
    pub derniere_demande: Option<std::time::Instant>,
    pub choix: Option<Choix>,
    pub numero: u64,
    /// Logs refusés pas encore signalés par une notification.
    pub refus_a_dire: u32,
    pub a_notifier: VecDeque<String>,
}

#[derive(Clone, Copy, PartialEq, Eq, Debug)]
pub enum Statut {
    Actif,
    Pause,
    Probleme,
}

impl Interne {
    /// Associé, dossier confirmé, pas en pause.
    pub fn actif(&self) -> bool {
        !self.jeton.is_empty() && !self.etat.dossier.is_empty() && !self.etat.pause
    }
    /// The wait asked by the server, if it is not over.
    pub fn server_wait(&self, now: Date) -> Option<&ServerWait> {
        // Further away than the server can ask: the clock of the PC was changed.
        let limit = now + SignedDuration::try_from(MAX_WAIT).unwrap_or(SignedDuration::MAX);
        self.etat.server_wait.as_ref().filter(|w| now < w.until && w.until <= limit)
    }
    pub fn statut(&self) -> Statut {
        if self.jeton.is_empty() || self.etat.dossier.is_empty() || !self.lecture.is_empty() {
            Statut::Probleme
        } else if self.etat.pause {
            Statut::Pause
        } else {
            Statut::Actif
        }
    }
    pub fn resume(&self) -> &'static str {
        if self.jeton.is_empty() && self.etat.blocked {
            "Compte bloqué : rien n'est envoyé"
        } else if self.jeton.is_empty() {
            "PC non associé : rien n'est envoyé"
        } else if self.etat.dossier.is_empty() {
            "Dossier des logs à choisir"
        } else if !self.lecture.is_empty() {
            "Dossier des logs illisible"
        } else if self.etat.pause {
            "En pause"
        } else {
            "Surveillance active"
        }
    }
    pub fn numero_suivant(&mut self) -> u64 {
        self.numero += 1;
        self.numero
    }
}

pub enum Ordre {
    /// Ouvre la fenêtre, ou la rouvre au premier plan.
    Ouvrir,
    /// La fenêtre de ce numéro s'est fermée.
    Fermee(u64),
    Quitter,
}

pub struct App {
    pub dossier: PathBuf,
    interne: Mutex<Interne>,
    reveil: (Mutex<bool>, Condvar),
    pub ordres: Sender<Ordre>,
    /// Une icône est visible : on peut rouvrir la fenêtre et quitter par elle.
    pub icone_visible: AtomicBool,
}

impl App {
    pub fn nouvelle(dossier: &Path, ordres: Sender<Ordre>) -> io::Result<App> {
        let mut i = Interne::default();
        let chemin = dossier.join("etat.json");
        match fs::read(&chemin) {
            Ok(brut) => match serde_json::from_slice(&brut) {
                Ok(etat) => i.etat = etat,
                Err(e) => {
                    // Rien ne part tant que le dossier n'est pas confirmé de nouveau.
                    journal!("réglages illisibles : {e}");
                    fs::rename(&chemin, dossier.join("etat.abime.json"))?;
                    i.alerte = "Les réglages étaient illisibles et ont été remis à zéro.".into();
                }
            },
            Err(e) if e.kind() == io::ErrorKind::NotFound => {}
            Err(e) => return Err(e),
        }
        if !i.etat.serveur.is_empty() {
            match lire_jeton(&dossier.join("jeton")) {
                Ok(j) => i.jeton = j,
                Err(e) if e.kind() == io::ErrorKind::NotFound => {}
                Err(e) => journal!("jeton illisible : {e}"),
            }
        }
        Ok(App { dossier: dossier.into(), interne: Mutex::new(i), reveil: Default::default(), ordres, icone_visible: AtomicBool::new(false) })
    }

    pub fn verrou(&self) -> MutexGuard<'_, Interne> {
        self.interne.lock().unwrap_or_else(PoisonError::into_inner)
    }

    pub fn fichier(&self, nom: &str) -> PathBuf {
        self.dossier.join(nom)
    }

    pub fn enregistrer(&self, i: &mut Interne) {
        let resultat = serde_json::to_vec(&i.etat).map_err(io::Error::from).and_then(|brut| ecrire_fichier(&self.fichier("etat.json"), &brut));
        if let Err(e) = resultat {
            journal!("enregistrement : {e}");
            i.alerte = format!("Impossible d'enregistrer les réglages : {}", dire_erreur(&e));
        }
    }

    pub fn garder_jeton(&self, jeton: &str) -> io::Result<()> {
        ecrire_fichier(&self.fichier("jeton"), &systeme::proteger(jeton.as_bytes())?)
    }

    pub fn oublier_jeton(&self) -> io::Result<()> {
        match fs::remove_file(self.fichier("jeton")) {
            Err(e) if e.kind() != io::ErrorKind::NotFound => Err(e),
            _ => Ok(()),
        }
    }

    pub fn reveiller(&self) {
        *self.reveil.0.lock().unwrap_or_else(PoisonError::into_inner) = true;
        self.reveil.1.notify_all();
    }

    pub fn attendre_reveil(&self, duree: Duration) {
        let g = self.reveil.0.lock().unwrap_or_else(PoisonError::into_inner);
        let (mut g, _) = self.reveil.1.wait_timeout_while(g, duree, |r| !*r).unwrap_or_else(PoisonError::into_inner);
        *g = false;
    }
}

fn lire_jeton(chemin: &Path) -> io::Result<String> {
    String::from_utf8(systeme::devoiler(&fs::read(chemin)?)?).map_err(|_| io::Error::other("contenu inattendu"))
}

/// Remplace d'un coup : une coupure laisse l'ancien ou le nouveau contenu.
pub fn ecrire_fichier(chemin: &Path, contenu: &[u8]) -> io::Result<()> {
    let provisoire = chemin.with_extension(format!("{:08x}.tmp", fastrand::u32(..)));
    let ecrire = || {
        let mut options = fs::OpenOptions::new();
        options.write(true).create_new(true);
        #[cfg(unix)]
        std::os::unix::fs::OpenOptionsExt::mode(&mut options, 0o600);
        let mut f = options.open(&provisoire)?;
        f.write_all(contenu)?;
        f.sync_all()?;
        drop(f);
        fs::rename(&provisoire, chemin)
    };
    let resultat = ecrire();
    if resultat.is_err() {
        let _ = fs::remove_file(&provisoire);
    }
    resultat
}

/// Les cas courants en français, le reste tel que le système le dit.
pub fn dire_erreur(e: &io::Error) -> String {
    match e.kind() {
        io::ErrorKind::NotFound => "introuvable".into(),
        io::ErrorKind::PermissionDenied => "accès refusé".into(),
        io::ErrorKind::StorageFull => "disque plein".into(),
        _ => e.to_string(),
    }
}

/// Reprend par copie les réglages de gw2-surveillance, au premier lancement.
pub fn reprendre_ancien(config: &Path, dossier: &Path) -> io::Result<bool> {
    let ancien = config.join("gw2-surveillance");
    if dossier.join("etat.json").exists() || !ancien.join("etat.json").exists() {
        return Ok(false);
    }
    // Le jeton d'abord : etat.json marque la reprise comme faite.
    match fs::read(ancien.join("jeton")) {
        Ok(brut) => ecrire_fichier(&dossier.join("jeton"), &brut)?,
        Err(e) if e.kind() == io::ErrorKind::NotFound => {}
        Err(e) => return Err(e),
    }
    ecrire_fichier(&dossier.join("etat.json"), &fs::read(ancien.join("etat.json"))?)?;
    Ok(true)
}
