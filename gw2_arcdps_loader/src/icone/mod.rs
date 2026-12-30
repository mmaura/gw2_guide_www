//! Icône de la zone de notification.

use std::sync::Arc;

use crate::dessin::Dessin;
use crate::state::{App, Health};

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
    let i = app.lock();
    let dessin = match i.health() {
        Health::Active => Dessin::Envoi,
        Health::Paused => Dessin::Pause,
        Health::Problem => Dessin::Attention,
    };
    Apparence { dessin, resume: i.summary(), pause: i.settings.paused }
}
