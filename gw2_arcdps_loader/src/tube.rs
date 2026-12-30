//! La fenêtre est un second processus du même programme. Il ne reçoit qu'une
//! `Vue` et ne rend que des `Action`, une par ligne, sur ses entrée et sortie.

use std::io::{BufRead, BufReader, Write};
use std::process::{Child, Stdio};
use std::sync::Arc;
use std::sync::atomic::Ordering;
use std::time::{Duration, Instant};

use jiff::Timestamp;
use serde::{Deserialize, Serialize};

use crate::association::{self, Avancement};
use crate::logger::log_line;
use crate::state::{App, Command, Health, Log, ServerWait, Step, describe_error};
use crate::systeme;
use crate::watcher::file_name;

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
    let (etat, voyant) = match (l.step, l.status.as_str()) {
        (Step::Waiting, _) => ("En attente d'envoi", Voyant::Neutre),
        (Step::Rejected, _) => ("Refusé", Voyant::Erreur),
        (_, "done") => ("Converti", Voyant::Bon),
        (_, "failed") => ("Envoyé, conversion en échec", Voyant::Erreur),
        (_, "duplicate") => ("Déjà connu", Voyant::Bon),
        (_, "unknown") => ("Envoyé", Voyant::Bon),
        _ => ("Envoyé, conversion en cours", Voyant::Neutre),
    };
    Ligne {
        boss: boss.into(),
        nom: file_name(chemin).into(),
        heure: l.updated_at.to_zoned(jiff::tz::TimeZone::system()).strftime("%d/%m/%Y %H:%M").to_string(),
        etat: etat.into(),
        voyant,
        detail: l.error.clone(),
    }
}

impl App {
    fn vue(&self, possibles: &[String], nom_pc: &str) -> Vue {
        let (auto, auto_ancien) = (systeme::demarrage_auto(), systeme::demarrage_auto_ancien());
        let i = self.lock();
        let e = &i.settings;
        let nombre = |etape| e.logs.values().filter(|l| l.step == etape).count();
        let mut logs: Vec<_> = e.logs.iter().filter(|(_, l)| l.step != Step::Ignored).collect();
        logs.sort_by(|(cx, x), (cy, y)| y.updated_at.cmp(&x.updated_at).then_with(|| cy.cmp(cx)));
        Vue {
            voyant: match i.health() {
                Health::Active => Voyant::Bon,
                Health::Paused => Voyant::Neutre,
                Health::Problem => Voyant::Erreur,
            },
            resume: i.summary().into(),
            alerte: i.alert.clone(),
            lecture: i.read_error.clone(),
            liaison: i.connection_error.clone(),
            server_wait: i.server_wait(Timestamp::now()).map(describe_wait).unwrap_or_default(),
            blocked: e.blocked,
            associe: !i.token.is_empty(),
            serveur: e.server.clone(),
            compte: e.account_name.clone(),
            dossier: e.folder.clone(),
            pause: e.paused,
            envoyes: nombre(Step::Sent),
            attente: nombre(Step::Waiting),
            refuses: nombre(Step::Rejected),
            en_ecriture: i.candidates.len(),
            logs: logs.into_iter().take(20).map(|(c, l)| decrire(c, l)).collect(),
            auto,
            auto_ancien,
            possibles: possibles.to_vec(),
            choix: i.folder_choice.as_ref().map(|c| VueChoix {
                id: c.id,
                chemin: c.path.clone(),
                nombre: c.files.len(),
                mo: c.files.values().map(|f| f.size).sum::<u64>().div_ceil(1 << 20),
                erreur: c.error.clone(),
            }),
            demande: i.pairing_request.as_ref().map(|d| {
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
            icone: self.tray_visible.load(Ordering::Relaxed),
            fermeture_expliquee: e.close_explained,
            nom_pc: nom_pc.into(),
        }
    }

    pub fn regler_pause(&self, pause: bool) {
        let mut i = self.lock();
        i.settings.paused = pause;
        self.save(&mut i);
        drop(i);
        self.wake();
    }

    pub fn agir(&self, action: Action) {
        match action {
            Action::Pause(p) => self.regler_pause(p),
            Action::Reessayer => {
                let mut i = self.lock();
                i.failures = 0;
                i.retry_at = None;
                for l in i.settings.logs.values_mut().filter(|l| l.step == Step::Waiting) {
                    l.retry_at = None;
                    l.attempts = 0;
                }
                drop(i);
                self.wake();
            }
            Action::Dissocier => self.dissocier(),
            Action::Auto(actif) => {
                if let Err(e) = systeme::regler_demarrage_auto(actif) {
                    self.lock().alert = format!("Réglage du démarrage automatique impossible : {}.", describe_error(&e));
                }
            }
            Action::VerifierDossier(chemin) => self.suggest_folder(&chemin),
            Action::ConfirmerDossier { id, anciens } => self.confirm_folder(id, anciens),
            Action::AnnulerDossier => self.lock().folder_choice = None,
            Action::ConfirmerAssociation { id, appareil, compris } => self.confirmer_association(id, &association::nom_appareil(&appareil), compris),
            Action::AnnulerAssociation => self.annuler_association(),
            Action::EffacerAlerte => self.lock().alert.clear(),
            Action::FermetureExpliquee => {
                let mut i = self.lock();
                i.settings.close_explained = true;
                self.save(&mut i);
            }
            Action::Quitter => {
                let _ = self.commands.send(Command::Quit);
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
        let mut processus = std::process::Command::new(std::env::current_exe()?).arg("--fenetre").stdin(Stdio::piped()).stdout(Stdio::piped()).spawn()?;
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
                let _ = app.commands.send(Command::Closed(id));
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
                log_line!("fenêtre : {s:?}");
                systeme::notifier("La fenêtre du programme s'est fermée à cause d'un problème. La surveillance continue.");
            }
        }
    }
}
