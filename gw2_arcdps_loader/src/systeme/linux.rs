use std::path::{Path, PathBuf};
use std::{env, fs, io};

use crate::state::write_file;

pub fn dossier_config() -> Option<PathBuf> {
    env::var_os("XDG_CONFIG_HOME").map(PathBuf::from).filter(|p| p.is_absolute()).or_else(|| Some(env::home_dir()?.join(".config")))
}

/// Problème au lancement, avant toute fenêtre.
pub fn avertir(message: &str) {
    eprintln!("{message}");
    notifier(message);
}

pub fn notifier(message: &str) {
    let _ = notify_rust::Notification::new().appname("gw2_arcdps_loader").summary("gw2_arcdps_loader").body(&message.replace('&', "&amp;").replace('<', "&lt;")).show();
}

pub fn preparer() {}

pub fn laisser_passer_devant(_processus: u32) {}

pub fn nom_du_pc() -> String {
    fs::read_to_string("/proc/sys/kernel/hostname").unwrap_or_default()
}

/// Le fichier du jeton est en 0600, dans un dossier en 0700.
pub fn proteger(clair: &[u8]) -> io::Result<Vec<u8>> {
    Ok(clair.to_vec())
}
pub fn devoiler(secret: &[u8]) -> io::Result<Vec<u8>> {
    Ok(secret.to_vec())
}

const LOGS_ARCDPS: &str = "Guild Wars 2/addons/arcdps/arcdps.cbtlogs";

/// Chemins existants d'un motif où `*` vaut un nom entier ou la fin d'un nom (`*.yml`).
fn motif(racine: &Path, motif: &str) -> Vec<PathBuf> {
    let mut trouves = vec![racine.to_path_buf()];
    for partie in motif.split('/') {
        trouves = trouves
            .into_iter()
            .flat_map(|p| match partie.strip_prefix('*') {
                None => vec![p.join(partie)],
                Some(fin) => {
                    let mut noms: Vec<_> = fs::read_dir(p).into_iter().flatten().flatten().filter(|e| e.file_name().to_string_lossy().ends_with(fin)).map(|e| e.path()).collect();
                    noms.sort();
                    noms
                }
            })
            .filter(|p| p.exists())
            .collect();
    }
    trouves
}

/// Préfixes Wine cités par un jeu de Lutris.
fn prefixes_lutris(yml: &str, maison: &Path) -> Vec<PathBuf> {
    let valeur = |ligne: &str, cle: &str| Some(ligne.trim().strip_prefix(cle)?.trim().trim_matches(['\'', '"']).to_owned());
    yml.lines()
        .filter_map(|l| {
            valeur(l, "prefix:").filter(|p| !p.is_empty()).or_else(|| {
                let exe = valeur(l, "exe:")?;
                Some(exe[..exe.find("/drive_c/")?].to_owned())
            })
        })
        .map(|p| match p.strip_prefix("~/") {
            Some(reste) => maison.join(reste),
            None => p.into(),
        })
        .filter(|p| p.is_absolute())
        .collect()
}

/// Dossiers de jeux déclarés dans libraryfolders.vdf : `"path"  "/dossier"`.
fn bibliotheques_steam(vdf: &str) -> Vec<PathBuf> {
    vdf.lines()
        .filter_map(|l| {
            let mut morceaux = l.split('"').skip_while(|m| *m != "path").skip(2);
            morceaux.next().filter(|p| !p.is_empty()).map(PathBuf::from)
        })
        .collect()
}

/// Cherche les logs dans les préfixes Wine habituels.
pub fn dossiers_possibles() -> Vec<String> {
    env::home_dir().map(|m| chercher(&m, env::var_os("WINEPREFIX"))).unwrap_or_default()
}

fn chercher(maison: &Path, prefixe: Option<std::ffi::OsString>) -> Vec<String> {
    let mut prefixes: Vec<PathBuf> = prefixe.filter(|p| !p.is_empty()).map(PathBuf::from).into_iter().collect();
    prefixes.push(maison.join(".wine"));
    for m in ["Games/*", ".local/share/bottles/bottles/*", ".var/app/com.usebottles.bottles/data/bottles/bottles/*", "Games/Heroic/Prefixes/*", "Games/Heroic/Prefixes/default/*"] {
        prefixes.extend(motif(maison, m));
    }
    for m in [
        ".config/lutris/games/*.yml",
        ".local/share/lutris/games/*.yml",
        ".var/app/net.lutris.Lutris/config/lutris/games/*.yml",
        ".var/app/net.lutris.Lutris/data/lutris/games/*.yml",
    ] {
        for f in motif(maison, m) {
            prefixes.extend(prefixes_lutris(&fs::read_to_string(f).unwrap_or_default(), maison));
        }
    }
    for steam in [".local/share/Steam", ".steam/steam", ".var/app/com.valvesoftware.Steam/.local/share/Steam"] {
        let steam = maison.join(steam);
        let mut biblios = bibliotheques_steam(&fs::read_to_string(steam.join("steamapps/libraryfolders.vdf")).unwrap_or_default());
        biblios.insert(0, steam);
        // 1284210 : Guild Wars 2 ; les autres, pour un jeu ajouté à la main.
        prefixes.extend(biblios.iter().flat_map(|b| motif(b, "steamapps/compatdata/*/pfx")));
    }
    let documents = ["Documents", "My Documents", "Mes documents"];
    super::uniques(prefixes.iter().flat_map(|p| documents.iter().flat_map(move |d| motif(p, &format!("drive_c/users/*/{d}/{LOGS_ARCDPS}")))).collect())
}

fn fichier_auto(nom: &str) -> Option<PathBuf> {
    Some(dossier_config()?.join("autostart").join(format!("{nom}.desktop")))
}

pub fn demarrage_auto() -> bool {
    fichier_auto("gw2_arcdps_loader").is_some_and(|f| f.exists())
}

/// L'ancien programme se lance encore avec la session.
pub fn demarrage_auto_ancien() -> bool {
    fichier_auto("gw2-surveillance").is_some_and(|f| f.exists())
}

/// Chemin entre guillemets, selon les deux échappements des fichiers .desktop.
fn exec(chemin: &str) -> String {
    let mut s = String::from("\"");
    for c in chemin.chars() {
        match c {
            '\\' => s.push_str("\\\\\\\\"),
            '"' | '`' | '$' => {
                s.push_str("\\\\");
                s.push(c);
            }
            '%' => s.push_str("%%"),
            c => s.push(c),
        }
    }
    s + "\" --background"
}

pub fn regler_demarrage_auto(actif: bool) -> io::Result<()> {
    regler_auto(&fichier_auto("gw2_arcdps_loader").ok_or_else(|| io::Error::other("dossier de configuration introuvable"))?, actif)
}

fn regler_auto(f: &Path, actif: bool) -> io::Result<()> {
    if !actif {
        return match fs::remove_file(f) {
            Err(e) if e.kind() != io::ErrorKind::NotFound => Err(e),
            _ => Ok(()),
        };
    }
    let programme = env::current_exe()?;
    let programme = programme.to_str().filter(|p| !p.contains(['\n', '\r'])).ok_or_else(|| io::Error::other("chemin du programme illisible"))?;
    fs::create_dir_all(f.parent().unwrap_or(Path::new("/")))?;
    let texte = format!(
        "[Desktop Entry]\nType=Application\nName=gw2_arcdps_loader\nComment=Envoie les logs arcdps au site d'historique des combats\nExec={}\nTerminal=false\n",
        exec(programme)
    );
    write_file(f, texte.as_bytes())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn detection_et_demarrage_auto() {
        let (maison, jeux, biblio) = (tempfile::tempdir().unwrap(), tempfile::tempdir().unwrap(), tempfile::tempdir().unwrap());
        let creer = |p: PathBuf| {
            fs::create_dir_all(&p).unwrap();
            p.to_str().unwrap().to_owned()
        };
        let ecrire = |p: PathBuf, t: String| {
            fs::create_dir_all(p.parent().unwrap()).unwrap();
            fs::write(p, t).unwrap();
        };
        let lutris = creer(jeux.path().join("gw2/drive_c/users/moi/Documents").join(LOGS_ARCDPS));
        std::os::unix::fs::symlink("Documents", jeux.path().join("gw2/drive_c/users/moi/My Documents")).unwrap();
        let steam = creer(biblio.path().join("steamapps/compatdata/1284210/pfx/drive_c/users/steamuser/Documents").join(LOGS_ARCDPS));
        ecrire(maison.path().join(".config/lutris/games/gw2.yml"), format!("game:\n  exe: drive_c/Gw2.exe\n  prefix: {}/gw2\n", jeux.path().display()));
        ecrire(maison.path().join(".local/share/Steam/steamapps/libraryfolders.vdf"), format!("\"0\"\n{{\n\t\"path\"\t\t\"{}\"\n}}", biblio.path().display()));
        assert_eq!(chercher(maison.path(), None), [lutris, steam]);
        let f = maison.path().join(".config/autostart/gw2_arcdps_loader.desktop");
        regler_auto(&f, true).unwrap();
        let texte = fs::read_to_string(&f).unwrap();
        assert!(texte.contains("\" --background\n"), "{texte}");
        regler_auto(&f, false).unwrap();
        regler_auto(&f, false).unwrap();
        assert!(!f.exists());
    }

    #[test]
    fn lutris_et_exec() {
        let m = Path::new("/home/x");
        assert_eq!(prefixes_lutris("game:\n  exe: /jeux/gw2/drive_c/G/Gw2.exe\n  prefix: '~/gw'\n", m), [PathBuf::from("/jeux/gw2"), m.join("gw")]);
        assert_eq!(exec("/a b/$x%\"\\"), r#""/a b/\\$x%%\\"\\\\" --background"#);
    }
}
