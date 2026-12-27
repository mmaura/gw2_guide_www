//! La fenêtre est un second processus du même programme. Il ne reçoit qu'une
//! `Vue` et ne rend que des `Action`, une par ligne, sur ses entrée et sortie.

use std::io::{BufRead, BufReader, Write};
use std::process::{Child, Command, Stdio};
use std::sync::Arc;
use std::sync::atomic::Ordering;
use std::time::{Duration, Instant};

use jiff::Timestamp;
use serde::{Deserialize, Serialize};

use crate::association::{self, Avancement};
use crate::etat::{App, Etape, Log, Ordre, ServerWait, Statut, dire_erreur};
use crate::journal::journal;
use crate::systeme;
use crate::veille::nom_de;

#[derive(Serialize, Deserialize, Clone, Copy, PartialEq, Default)]
pub enum Voyant {
    Bon,
    #[default]
    Neutre,
    Erreur,
}

#[derive(Serialize, Deserialize, Default)]
pub struct Ligne {
    pub boss: String,
    pub nom: String,
    pub heure: String,
    pub etat: String,
    pub voyant: Voyant,
    pub detail: String,
}

#[derive(Serialize, Deserialize, Clone)]
pub struct VueChoix {
    pub id: u64,
    pub chemin: String,
    pub nombre: usize,
    pub mo: u64,
    pub erreur: String,
}

#[derive(Serialize, Deserialize, Clone)]
pub struct VueDemande {
    pub id: u64,
    pub serveur: String,
    /// Vide tant que le serveur n'a pas répondu.
    pub compte: String,
    pub change: bool,
    pub en_echange: bool,
    pub erreur: String,
}

#[derive(Serialize, Deserialize, Default)]
pub struct Vue {
    pub voyant: Voyant,
    pub resume: String,
    pub alerte: String,
    pub lecture: String,
    pub liaison: String,
    /// Why the server asked to wait, and until when. Empty if it did not.
    pub server_wait: String,
    pub blocked: bool,
    pub associe: bool,
    pub serveur: String,
    pub compte: String,
    pub dossier: String,
    pub pause: bool,
    pub envoyes: usize,
    pub attente: usize,
    pub refuses: usize,
    pub en_ecriture: usize,
    pub logs: Vec<Ligne>,
    pub auto: bool,
    pub auto_ancien: bool,
    pub possibles: Vec<String>,
    pub choix: Option<VueChoix>,
    pub demande: Option<VueDemande>,
    pub icone: bool,
    pub fermeture_expliquee: bool,
    pub nom_pc: String,
}

#[derive(Serialize, Deserialize, Debug)]
pub enum Action {
    Pause(bool),
    Reessayer,
    Dissocier,
    Auto(bool),
    VerifierDossier(String),
    ConfirmerDossier { id: u64, anciens: bool },
    AnnulerDossier,
    ConfirmerAssociation { id: u64, appareil: String, compris: bool },
    AnnulerAssociation,
    EffacerAlerte,
    FermetureExpliquee,
    Quitter,
}

/// Text of each temporary refusal of an upload. {time}: when the uploads resume.
const WAIT_MESSAGES: &[(&str, &str)] = &[
    ("upload_quota_exceeded", "Ce compte a envoyé le maximum de logs permis sur 24 heures. Les logs en attente sont gardés ; reprise automatique le {time}."),
    ("account_queue_full", "Trop de logs de ce compte attendent déjà leur conversion sur le serveur. Reprise automatique le {time}."),
    ("queue_full", "Le serveur a trop de logs à convertir. Reprise automatique le {time}."),
    ("storage_full", "Le serveur n'a plus assez de place pour de nouveaux logs. Reprise automatique le {time}."),
];
const DEFAULT_WAIT_MESSAGE: &str = "Le serveur demande de ralentir. Reprise automatique le {time}.";
const TIME_FORMAT: &str = "%d/%m/%Y à %H:%M";

pub fn describe_wait(w: &ServerWait) -> String {
    let text = WAIT_MESSAGES.iter().find(|(code, _)| *code == w.code).map_or(DEFAULT_WAIT_MESSAGE, |(_, text)| text);
    text.replace("{time}", &w.until.to_zoned(jiff::tz::TimeZone::system()).strftime(TIME_FORMAT).to_string())
}

fn decrire(chemin: &str, l: &Log) -> Ligne {
    let dossier = std::path::Path::new(chemin).parent().and_then(|p| p.file_name()).and_then(|n| n.to_str()).unwrap_or("");
    // arcdps nomme le dossier « Boss (identifiant) ».
    let boss = dossier.rsplit_once(" (").filter(|(_, n)| n.trim_end_matches(')').bytes().all(|c| c.is_ascii_digit())).map_or(dossier, |(b, _)| b);
    let (etat, voyant) = match (l.etat, l.suivi.as_str()) {
        (Etape::Attente, _) => ("En attente d'envoi", Voyant::Neutre),
        (Etape::Refuse, _) => ("Refusé", Voyant::Erreur),
        (_, "done") => ("Converti", Voyant::Bon),
        (_, "failed") => ("Envoyé, conversion en échec", Voyant::Erreur),
        (_, "duplicate") => ("Déjà connu", Voyant::Bon),
        (_, "unknown") => ("Envoyé", Voyant::Bon),
        _ => ("Envoyé, conversion en cours", Voyant::Neutre),
    };
    Ligne {
        boss: boss.into(),
        nom: nom_de(chemin).into(),
        heure: l.maj.to_zoned(jiff::tz::TimeZone::system()).strftime("%d/%m/%Y %H:%M").to_string(),
        etat: etat.into(),
        voyant,
        detail: l.erreur.clone(),
    }
}

impl App {
    fn vue(&self, possibles: &[String], nom_pc: &str) -> Vue {
        let (auto, auto_ancien) = (systeme::demarrage_auto(), systeme::demarrage_auto_ancien());
        let i = self.verrou();
        let e = &i.etat;
        let nombre = |etape| e.logs.values().filter(|l| l.etat == etape).count();
        let mut logs: Vec<_> = e.logs.iter().filter(|(_, l)| l.etat != Etape::Ignore).collect();
        logs.sort_by(|(cx, x), (cy, y)| y.maj.cmp(&x.maj).then_with(|| cy.cmp(cx)));
        Vue {
            voyant: match i.statut() {
                Statut::Actif => Voyant::Bon,
                Statut::Pause => Voyant::Neutre,
                Statut::Probleme => Voyant::Erreur,
            },
            resume: i.resume().into(),
            alerte: i.alerte.clone(),
            lecture: i.lecture.clone(),
            liaison: i.liaison.clone(),
            server_wait: i.server_wait(Timestamp::now()).map(describe_wait).unwrap_or_default(),
            blocked: e.blocked,
            associe: !i.jeton.is_empty(),
            serveur: e.serveur.clone(),
            compte: e.compte.clone(),
            dossier: e.dossier.clone(),
            pause: e.pause,
            envoyes: nombre(Etape::Envoye),
            attente: nombre(Etape::Attente),
            refuses: nombre(Etape::Refuse),
            en_ecriture: i.candidats.len(),
            logs: logs.into_iter().take(20).map(|(c, l)| decrire(c, l)).collect(),
            auto,
            auto_ancien,
            possibles: possibles.to_vec(),
            choix: i.choix.as_ref().map(|c| VueChoix {
                id: c.id,
                chemin: c.chemin.clone(),
                nombre: c.fichiers.len(),
                mo: c.fichiers.values().map(|f| f.taille).sum::<u64>().div_ceil(1 << 20),
                erreur: c.erreur.clone(),
            }),
            demande: i.demande.as_ref().map(|d| {
                let mut v = VueDemande { id: d.id, serveur: d.serveur.clone(), compte: String::new(), change: false, en_echange: false, erreur: String::new() };
                match &d.avancement {
                    Avancement::Apercu => {}
                    Avancement::Prete { compte } => {
                        v.compte = compte.clone();
                        v.change = i.change_association(&d.serveur, compte);
                    }
                    Avancement::Echange => v.en_echange = true,
                    Avancement::Erreur(e) => v.erreur = e.clone(),
                }
                if v.erreur.is_empty() && !v.en_echange && Instant::now() >= d.fin {
                    v.erreur = "La demande a expiré : le code ne vaut que 2 minutes. Recommencer depuis la page « Mon compte » du site.".into();
                }
                v
            }),
            icone: self.icone_visible.load(Ordering::Relaxed),
            fermeture_expliquee: e.fermeture_expliquee,
            nom_pc: nom_pc.into(),
        }
    }

    pub fn regler_pause(&self, pause: bool) {
        let mut i = self.verrou();
        i.etat.pause = pause;
        self.enregistrer(&mut i);
        drop(i);
        self.reveiller();
    }

    pub fn agir(&self, action: Action) {
        match action {
            Action::Pause(p) => self.regler_pause(p),
            Action::Reessayer => {
                let mut i = self.verrou();
                i.echecs = 0;
                i.reprise = None;
                for l in i.etat.logs.values_mut().filter(|l| l.etat == Etape::Attente) {
                    l.reprise = None;
                    l.essais = 0;
                }
                drop(i);
                self.reveiller();
            }
            Action::Dissocier => self.dissocier(),
            Action::Auto(actif) => {
                if let Err(e) = systeme::regler_demarrage_auto(actif) {
                    self.verrou().alerte = format!("Réglage du démarrage automatique impossible : {}.", dire_erreur(&e));
                }
            }
            Action::VerifierDossier(chemin) => self.proposer_dossier(&chemin),
            Action::ConfirmerDossier { id, anciens } => self.confirmer_dossier(id, anciens),
            Action::AnnulerDossier => self.verrou().choix = None,
            Action::ConfirmerAssociation { id, appareil, compris } => self.confirmer_association(id, &association::nom_appareil(&appareil), compris),
            Action::AnnulerAssociation => self.annuler_association(),
            Action::EffacerAlerte => self.verrou().alerte.clear(),
            Action::FermetureExpliquee => {
                let mut i = self.verrou();
                i.etat.fermeture_expliquee = true;
                self.enregistrer(&mut i);
            }
            Action::Quitter => {
                let _ = self.ordres.send(Ordre::Quitter);
            }
        }
    }
}

pub struct Fenetre {
    pub id: u64,
    processus: Child,
}

impl Fenetre {
    pub fn ouvrir(app: &Arc<App>, id: u64) -> std::io::Result<Fenetre> {
        let mut processus = Command::new(std::env::current_exe()?).arg("--fenetre").stdin(Stdio::piped()).stdout(Stdio::piped()).spawn()?;
        systeme::laisser_passer_devant(processus.id());
        let (entree, sortie) = (processus.stdin.take(), processus.stdout.take());
        if let Some(mut entree) = entree {
            let app = app.clone();
            std::thread::spawn(move || {
                let nom_pc = association::nom_appareil(&systeme::nom_du_pc());
                let possibles = systeme::dossiers_possibles();
                let mut derniere = String::new();
                loop {
                    let ligne = serde_json::to_string(&app.vue(&possibles, &nom_pc)).unwrap_or_default();
                    // Une vue inchangée n'est pas renvoyée : la fenêtre ne se redessine pas.
                    // Une ligne vide montre seulement que le tube est encore ouvert.
                    let envoi = if ligne == derniere { "" } else { &ligne };
                    if writeln!(entree, "{envoi}").and_then(|()| entree.flush()).is_err() {
                        return;
                    }
                    derniere = ligne;
                    std::thread::sleep(Duration::from_millis(250));
                }
            });
        }
        if let Some(sortie) = sortie {
            let app = app.clone();
            std::thread::spawn(move || {
                for ligne in BufReader::new(sortie).lines().map_while(Result::ok) {
                    if let Ok(action) = serde_json::from_str::<Action>(&ligne) {
                        app.agir(action);
                    }
                }
                let _ = app.ordres.send(Ordre::Fermee(id));
            });
        }
        Ok(Fenetre { id, processus })
    }

    /// Ferme de force. La fenêtre ne garde rien : tout est dans l'application.
    pub fn fermer(mut self) {
        let _ = self.processus.kill();
        let _ = self.processus.wait();
    }

    /// À appeler quand elle s'est fermée d'elle-même.
    pub fn conclure(mut self) {
        match self.processus.wait() {
            Ok(s) if s.success() => {}
            s => {
                journal!("fenêtre : {s:?}");
                systeme::notifier("La fenêtre du programme s'est fermée à cause d'un problème. La surveillance continue.");
            }
        }
    }
}
