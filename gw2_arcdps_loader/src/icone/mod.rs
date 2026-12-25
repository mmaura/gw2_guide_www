//! Icône de la zone de notification.

use std::sync::Arc;

use crate::dessin::Dessin;
use crate::etat::{App, Statut};

#[cfg(target_os = "linux")]
mod linux;
#[cfg(target_os = "linux")]
use linux as systeme;
#[cfg(windows)]
mod windows;
#[cfg(windows)]
use windows as systeme;

pub use systeme::Icone;

#[derive(Clone, Copy, PartialEq)]
struct Apparence {
    dessin: Dessin,
    resume: &'static str,
    pause: bool,
}

fn apparence(app: &Arc<App>) -> Apparence {
    let i = app.verrou();
    let dessin = match i.statut() {
        Statut::Actif => Dessin::Envoi,
        Statut::Pause => Dessin::Pause,
        Statut::Probleme => Dessin::Attention,
    };
    Apparence { dessin, resume: i.resume(), pause: i.etat.pause }
}
