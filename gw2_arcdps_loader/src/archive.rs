//! Contrôle qu'un fichier est un log arcdps complet. Mêmes règles que le
//! serveur (`serveur/evtc/evtc.go`) : les garder identiques.

use std::fmt;
use std::fs::File;
use std::io::{self, Read, Seek};
use std::path::Path;

/// Contenu maximal, décompressé, comme le serveur.
pub const TAILLE_MAX: u64 = 512 << 20;

#[derive(Debug)]
pub enum Erreur {
    /// Le contenu n'est pas un log entier. Peut changer s'il est en cours d'écriture.
    Invalide(&'static str),
    Lecture(io::Error),
}

impl fmt::Display for Erreur {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self {
            Erreur::Invalide(raison) => write!(f, "log invalide : {raison}"),
            Erreur::Lecture(e) => write!(f, "{e}"),
        }
    }
}

/// Lit l'archive en entier, sans rien garder, et s'arrête à `taille_max` : la
/// taille annoncée par une archive peut mentir.
pub fn verifier(chemin: &Path, taille_max: u64) -> Result<(), Erreur> {
    use Erreur::{Invalide, Lecture};
    let mut f = File::open(chemin).map_err(Lecture)?;
    let mut debut = [0; 4];
    f.read_exact(&mut debut).map_err(|_| Invalide("fichier vide ou trop court"))?;
    match &debut {
        b"EVTC" => {
            let taille = f.metadata().map_err(Lecture)?.len();
            return if taille > taille_max { Err(Invalide("contenu trop gros")) } else { Ok(()) };
        }
        b"PK\x03\x04" => {}
        _ => return Err(Invalide("ni .zevtc ni .evtc")),
    }
    f.rewind().map_err(Lecture)?;
    let mut archive = zip::ZipArchive::new(io::BufReader::new(f)).map_err(|_| Invalide("archive illisible ou incomplète"))?;
    if archive.len() != 1 {
        return Err(Invalide("l'archive doit contenir un seul fichier"));
    }
    let mut contenu = archive.by_index(0).map_err(|_| Invalide("archive illisible"))?;
    if contenu.read_exact(&mut debut).is_err() || &debut != b"EVTC" {
        return Err(Invalide("l'archive ne contient pas de log arcdps"));
    }
    // La lecture jusqu'au bout contrôle aussi la somme CRC.
    let lus = io::copy(&mut contenu.take(taille_max - 4 + 1), &mut io::sink()).map_err(|_| Invalide("archive abîmée"))?;
    if lus + 4 > taille_max {
        return Err(Invalide("contenu décompressé trop gros"));
    }
    Ok(())
}
