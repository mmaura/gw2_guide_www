//! Programme du PC : surveille le dossier de logs d'arcdps et envoie chaque
//! combat fini au serveur d'historique. Contrat : memoire/programme-pc.md.
#![windows_subsystem = "windows"]

mod archive;
mod association;
mod client;
mod dessin;
mod envoi;
mod etat;
mod fenetre;
mod icone;
mod journal;
mod porte;
mod systeme;
#[cfg(test)]
mod tests;
mod tube;
mod veille;

use std::process::ExitCode;
use std::sync::Arc;
use std::sync::mpsc;
use std::time::{Duration, Instant};
use std::{fs, thread};

use etat::{App, Ordre};
use journal::journal;
use porte::Occupant;

const NOM: &str = "gw2_arcdps_loader";

fn main() -> ExitCode {
    let mut discret = false;
    for a in std::env::args().skip(1) {
        match a.as_str() {
            "--discret" => discret = true, // démarrage automatique : pas de fenêtre
            "--fenetre" => return fenetre::lancer(),
            "--version" => {
                println!("{}", env!("CARGO_PKG_VERSION"));
                return ExitCode::SUCCESS;
            }
            _ => {
                eprintln!("Usage : {NOM} [--discret | --version]");
                return ExitCode::from(2);
            }
        }
    }
    match lancer(discret) {
        Ok(()) => ExitCode::SUCCESS,
        Err(message) => {
            systeme::avertir(&message);
            ExitCode::FAILURE
        }
    }
}

fn lancer(discret: bool) -> Result<(), String> {
    let config = systeme::dossier_config().ok_or("Dossier de configuration introuvable.")?;
    let dossier = config.join(NOM);
    let probleme = |e: std::io::Error| format!("Dossier de réglages inutilisable ({}) : {}.", dossier.display(), etat::dire_erreur(&e));
    let mut creation = fs::DirBuilder::new();
    creation.recursive(true);
    #[cfg(unix)]
    std::os::unix::fs::DirBuilderExt::mode(&mut creation, 0o700);
    creation.create(&dossier).map_err(probleme)?;

    let ecoute = match porte::ouvrir() {
        Ok(e) => e,
        Err(e) => match porte::qui_occupe() {
            // L'instance déjà lancée voit ce fichier et ouvre sa fenêtre.
            Occupant::NousMemes if !discret => return fs::write(dossier.join("ouvrir"), "").map_err(probleme),
            Occupant::NousMemes => return Ok(()),
            Occupant::Ancien => return Err("L'ancien programme, gw2-surveillance, est encore lancé. Ouvrir http://127.0.0.1:28787, cliquer sur « Arrêter le programme », puis relancer gw2_arcdps_loader : il reprendra ses réglages.".into()),
            Occupant::Autre => return Err(format!("Le port {} est déjà pris par un autre programme ({e}). Fermer celui-ci, puis relancer {NOM}.", porte::PORT)),
        },
    };

    systeme::preparer();
    journal::ouvrir(&dossier.join("journal.txt"));
    let _ = fs::remove_file(dossier.join("ouvrir"));
    let repris = etat::reprendre_ancien(&config, &dossier).map_err(probleme)?;
    let (ordres, recus) = mpsc::channel();
    let app = Arc::new(App::nouvelle(&dossier, ordres).map_err(probleme)?);
    journal!("démarrage {}", env!("CARGO_PKG_VERSION"));
    if repris {
        journal!("réglages repris de gw2-surveillance");
        app.verrou().alerte = "Les réglages de gw2-surveillance ont été repris : dossier, association et suivi des logs. L'ancien programme ne sert plus.".into();
    }

    let a = app.clone();
    thread::spawn(move || porte::servir(ecoute, a));
    let a = app.clone();
    thread::spawn(move || a.surveiller());
    let a = app.clone();
    thread::spawn(move || a.envoyer_en_boucle());
    let a = app.clone();
    thread::spawn(move || rythmer(&a));
    if !discret {
        let _ = app.ordres.send(Ordre::Ouvrir);
    }
    mener(&app, &recus);
    // Le verrou garantit qu'aucun réglage n'est en cours d'écriture. Un envoi
    // interrompu reste en attente et repartira.
    let _verrou = app.verrou();
    journal!("arrêt");
    std::process::exit(0);
}

/// Tient la fenêtre, une au plus, jusqu'à l'ordre de quitter.
fn mener(app: &Arc<App>, recus: &mpsc::Receiver<Ordre>) {
    let mut fenetre: Option<tube::Fenetre> = None;
    let mut numero = 0;
    for ordre in recus {
        match ordre {
            Ordre::Ouvrir => {
                // Une fenêtre neuve passe devant les autres, ce qu'un programme
                // ne peut pas demander pour une fenêtre déjà ouverte.
                if let Some(f) = fenetre.take() {
                    f.fermer();
                }
                numero += 1;
                match tube::Fenetre::ouvrir(app, numero) {
                    Ok(f) => fenetre = Some(f),
                    Err(e) => journal!("fenêtre : {e}"),
                }
            }
            Ordre::Fermee(id) => {
                if let Some(f) = fenetre.take_if(|f| f.id == id) {
                    f.conclure();
                    app.annuler_association();
                    app.verrou().choix = None;
                }
            }
            Ordre::Quitter => {
                if let Some(f) = fenetre.take() {
                    f.fermer();
                }
                return;
            }
        }
    }
}

/// Chaque seconde : icône, notifications, demande d'ouverture d'une autre instance.
fn rythmer(app: &Arc<App>) {
    const ENTRE_REFUS: Duration = Duration::from_secs(60);
    let mut icone = icone::Icone::poser(app.clone());
    let mut dernier_refus: Option<Instant> = None;
    loop {
        icone.actualiser();
        if fs::remove_file(app.fichier("ouvrir")).is_ok() {
            let _ = app.ordres.send(Ordre::Ouvrir);
        }
        let mut messages: Vec<String> = Vec::new();
        {
            let mut i = app.verrou();
            messages.extend(i.a_notifier.drain(..));
            // Regroupés : un dossier plein de vieux logs abîmés ne fait qu'un message.
            if i.refus_a_dire > 0 && dernier_refus.is_none_or(|t| t.elapsed() >= ENTRE_REFUS) {
                dernier_refus = Some(Instant::now());
                messages.push(match std::mem::take(&mut i.refus_a_dire) {
                    1 => "Un log n'a pas pu être pris en compte. Le détail est dans la fenêtre du programme.".into(),
                    n => format!("{n} logs n'ont pas pu être pris en compte. Le détail est dans la fenêtre du programme."),
                });
            }
        }
        for m in messages {
            systeme::notifier(&m);
        }
        thread::sleep(Duration::from_secs(1));
    }
}
