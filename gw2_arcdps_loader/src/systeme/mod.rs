//! Ce qui dépend du système : dossiers, secret, démarrage automatique, messages.

use std::path::PathBuf;

#[cfg(target_os = "linux")]
mod linux;
#[cfg(target_os = "linux")]
pub use linux::*;
#[cfg(windows)]
mod windows;
#[cfg(windows)]
pub use windows::*;

/// Ôte les chemins qui mènent au même dossier, par des liens.
fn uniques(dossiers: Vec<PathBuf>) -> Vec<String> {
    let mut vus = Vec::new();
    let mut liste = Vec::new();
    for d in dossiers {
        let reel = dunce::canonicalize(&d).unwrap_or_else(|_| d.clone());
        if !vus.contains(&reel) {
            vus.push(reel);
            liste.extend(d.to_str().map(str::to_owned));
        }
    }
    liste
}
