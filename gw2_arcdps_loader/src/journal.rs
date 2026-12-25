//! Journal : à l'écran et dans un fichier. Ne jamais y mettre ni code ni jeton.

use std::fs::{File, OpenOptions};
use std::io::Write;
use std::path::Path;
use std::sync::Mutex;

static FICHIER: Mutex<Option<File>> = Mutex::new(None);

/// Remet le journal à zéro au-delà de 1 Mo.
pub fn ouvrir(chemin: &Path) {
    let trop_gros = std::fs::metadata(chemin).is_ok_and(|m| m.len() > 1 << 20);
    let mut options = OpenOptions::new();
    options.create(true);
    if trop_gros {
        options.write(true).truncate(true)
    } else {
        options.append(true)
    };
    #[cfg(unix)]
    std::os::unix::fs::OpenOptionsExt::mode(&mut options, 0o600);
    if let Ok(mut f) = FICHIER.lock() {
        *f = options.open(chemin).ok();
    }
}

pub fn ecrire(message: std::fmt::Arguments<'_>) {
    let ligne = format!("{} {}\n", jiff::Zoned::now().strftime("%Y-%m-%d %H:%M:%S"), message.to_string().replace(['\n', '\r'], " "));
    // Sous Windows il n'y a pas de console : un échec est sans importance.
    let _ = std::io::stderr().write_all(ligne.as_bytes());
    if let Ok(mut f) = FICHIER.lock()
        && let Some(f) = f.as_mut()
    {
        let _ = f.write_all(ligne.as_bytes());
    }
}

macro_rules! journal {
    ($($a:tt)*) => { $crate::journal::ecrire(format_args!($($a)*)) };
}
pub(crate) use journal;
