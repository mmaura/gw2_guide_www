use std::path::{Path, PathBuf};
use std::{env, fs, io};

use crate::i18n::{self, Language, Message};
use crate::state::{describe_error, write_file};

pub fn config_folder() -> Option<PathBuf> {
    env::var_os("XDG_CONFIG_HOME").map(PathBuf::from).filter(|p| p.is_absolute()).or_else(|| Some(env::home_dir()?.join(".config")))
}

/// Problem at launch, before any window.
pub fn show_error(message: &str) {
    eprintln!("{message}");
    notify(message);
}

pub fn notify(message: &str) {
    let _ = notify_rust::Notification::new().appname("gw2_arcdps_loader").summary("gw2_arcdps_loader").body(&message.replace('&', "&amp;").replace('<', "&lt;")).show();
}

pub fn prepare() {}

pub fn allow_foreground(_process: u32) {}

pub fn pc_name() -> String {
    fs::read_to_string("/proc/sys/kernel/hostname").unwrap_or_default()
}

/// The token file is in 0600, in a folder in 0700.
pub fn protect(clear: &[u8]) -> io::Result<Vec<u8>> {
    Ok(clear.to_vec())
}
pub fn unprotect(secret: &[u8]) -> io::Result<Vec<u8>> {
    Ok(secret.to_vec())
}

const ARCDPS_LOGS: &str = "Guild Wars 2/addons/arcdps/arcdps.cbtlogs";

/// Existing paths of a pattern where `*` stands for a whole name or the end of a name (`*.yml`).
fn pattern(root: &Path, pattern: &str) -> Vec<PathBuf> {
    let mut found = vec![root.to_path_buf()];
    for part in pattern.split('/') {
        found = found
            .into_iter()
            .flat_map(|p| match part.strip_prefix('*') {
                None => vec![p.join(part)],
                Some(suffix) => {
                    let mut names: Vec<_> =
                        fs::read_dir(p).into_iter().flatten().flatten().filter(|e| e.file_name().to_string_lossy().ends_with(suffix)).map(|e| e.path()).collect();
                    names.sort();
                    names
                }
            })
            .filter(|p| p.exists())
            .collect();
    }
    found
}

/// Wine prefixes named by a Lutris game.
fn lutris_prefixes(yml: &str, home: &Path) -> Vec<PathBuf> {
    let value = |line: &str, key: &str| Some(line.trim().strip_prefix(key)?.trim().trim_matches(['\'', '"']).to_owned());
    yml.lines()
        .filter_map(|l| {
            value(l, "prefix:").filter(|p| !p.is_empty()).or_else(|| {
                let exe = value(l, "exe:")?;
                Some(exe[..exe.find("/drive_c/")?].to_owned())
            })
        })
        .map(|p| match p.strip_prefix("~/") {
            Some(rest) => home.join(rest),
            None => p.into(),
        })
        .filter(|p| p.is_absolute())
        .collect()
}

/// Game folders declared in libraryfolders.vdf: `"path"  "/folder"`.
fn steam_libraries(vdf: &str) -> Vec<PathBuf> {
    vdf.lines()
        .filter_map(|l| {
            let mut pieces = l.split('"').skip_while(|m| *m != "path").skip(2);
            pieces.next().filter(|p| !p.is_empty()).map(PathBuf::from)
        })
        .collect()
}

/// Searches the logs in the usual Wine prefixes.
pub fn possible_folders() -> Vec<String> {
    env::home_dir().map(|m| search_folders(&m, env::var_os("WINEPREFIX"))).unwrap_or_default()
}

fn search_folders(home: &Path, prefix: Option<std::ffi::OsString>) -> Vec<String> {
    let mut prefixes: Vec<PathBuf> = prefix.filter(|p| !p.is_empty()).map(PathBuf::from).into_iter().collect();
    prefixes.push(home.join(".wine"));
    for m in ["Games/*", ".local/share/bottles/bottles/*", ".var/app/com.usebottles.bottles/data/bottles/bottles/*", "Games/Heroic/Prefixes/*", "Games/Heroic/Prefixes/default/*"] {
        prefixes.extend(pattern(home, m));
    }
    for m in [
        ".config/lutris/games/*.yml",
        ".local/share/lutris/games/*.yml",
        ".var/app/net.lutris.Lutris/config/lutris/games/*.yml",
        ".var/app/net.lutris.Lutris/data/lutris/games/*.yml",
    ] {
        for f in pattern(home, m) {
            prefixes.extend(lutris_prefixes(&fs::read_to_string(f).unwrap_or_default(), home));
        }
    }
    for steam in [".local/share/Steam", ".steam/steam", ".var/app/com.valvesoftware.Steam/.local/share/Steam"] {
        let steam = home.join(steam);
        let mut libraries = steam_libraries(&fs::read_to_string(steam.join("steamapps/libraryfolders.vdf")).unwrap_or_default());
        libraries.insert(0, steam);
        // 1284210: Guild Wars 2; the others, for a game added by hand.
        prefixes.extend(libraries.iter().flat_map(|b| pattern(b, "steamapps/compatdata/*/pfx")));
    }
    let documents = ["Documents", "My Documents", "Mes documents"];
    super::distinct(prefixes.iter().flat_map(|p| documents.iter().flat_map(move |d| pattern(p, &format!("drive_c/users/*/{d}/{ARCDPS_LOGS}")))).collect())
}

fn auto_file(name: &str) -> Option<PathBuf> {
    Some(config_folder()?.join("autostart").join(format!("{name}.desktop")))
}

pub fn auto_startup() -> bool {
    auto_file("gw2_arcdps_loader").is_some_and(|f| f.exists())
}

/// Quoted path, following the two escapings of .desktop files.
fn exec(path: &str) -> String {
    let mut s = String::from("\"");
    for c in path.chars() {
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

pub fn set_auto_startup(active: bool) -> Result<(), Message> {
    set_auto(&auto_file("gw2_arcdps_loader").ok_or_else(|| Message::new("system.noConfigFolder"))?, active)
}

fn set_auto(f: &Path, active: bool) -> Result<(), Message> {
    if !active {
        return match fs::remove_file(f) {
            Err(e) if e.kind() != io::ErrorKind::NotFound => Err(describe_error(&e)),
            _ => Ok(()),
        };
    }
    let program = env::current_exe().map_err(|e| describe_error(&e))?;
    let program = program.to_str().filter(|p| !p.contains(['\n', '\r'])).ok_or_else(|| Message::new("system.programPath"))?;
    fs::create_dir_all(f.parent().unwrap_or(Path::new("/"))).map_err(|e| describe_error(&e))?;
    // The desktop picks the comment from its own language.
    let text = format!(
        "[Desktop Entry]\nType=Application\nName=gw2_arcdps_loader\nComment={}\nComment[en]={}\nExec={}\nTerminal=false\n",
        i18n::text(Language::French, "system.desktopComment"),
        i18n::text(Language::English, "system.desktopComment"),
        exec(program)
    );
    write_file(f, text.as_bytes()).map_err(|e| describe_error(&e))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn detection_and_auto_startup() {
        let (home, games, library) = (tempfile::tempdir().unwrap(), tempfile::tempdir().unwrap(), tempfile::tempdir().unwrap());
        let create = |p: PathBuf| {
            fs::create_dir_all(&p).unwrap();
            p.to_str().unwrap().to_owned()
        };
        let write = |p: PathBuf, t: String| {
            fs::create_dir_all(p.parent().unwrap()).unwrap();
            fs::write(p, t).unwrap();
        };
        let lutris = create(games.path().join("gw2/drive_c/users/me/Documents").join(ARCDPS_LOGS));
        std::os::unix::fs::symlink("Documents", games.path().join("gw2/drive_c/users/me/My Documents")).unwrap();
        let steam = create(library.path().join("steamapps/compatdata/1284210/pfx/drive_c/users/steamuser/Documents").join(ARCDPS_LOGS));
        write(home.path().join(".config/lutris/games/gw2.yml"), format!("game:\n  exe: drive_c/Gw2.exe\n  prefix: {}/gw2\n", games.path().display()));
        write(home.path().join(".local/share/Steam/steamapps/libraryfolders.vdf"), format!("\"0\"\n{{\n\t\"path\"\t\t\"{}\"\n}}", library.path().display()));
        assert_eq!(search_folders(home.path(), None), [lutris, steam]);
        let f = home.path().join(".config/autostart/gw2_arcdps_loader.desktop");
        set_auto(&f, true).unwrap();
        let text = fs::read_to_string(&f).unwrap();
        assert!(text.contains("\" --background\n"), "{text}");
        assert!(text.contains("\nComment=Envoie ") && text.contains("\nComment[en]=Uploads "), "{text}");
        set_auto(&f, false).unwrap();
        set_auto(&f, false).unwrap();
        assert!(!f.exists());
    }

    #[test]
    fn lutris_and_exec() {
        let m = Path::new("/home/x");
        assert_eq!(lutris_prefixes("game:\n  exe: /jeux/gw2/drive_c/G/Gw2.exe\n  prefix: '~/gw'\n", m), [PathBuf::from("/jeux/gw2"), m.join("gw")]);
        assert_eq!(exec("/a b/$x%\"\\"), r#""/a b/\\$x%%\\"\\\\" --background"#);
    }
}
