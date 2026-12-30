//! Settings and tracking of the logs, kept in a single file.

use std::collections::{HashMap, VecDeque};
use std::fs;
use std::io::{self, Write};
use std::path::{Path, PathBuf};
use std::sync::atomic::AtomicBool;
use std::sync::mpsc::Sender;
use std::sync::{Condvar, Mutex, MutexGuard, PoisonError};
use std::time::Duration;

use jiff::{SignedDuration, Timestamp};
use serde::{Deserialize, Deserializer, Serialize};

use crate::client::MAX_WAIT;
use crate::logger::log_line;
use crate::pairing::PairingRequest;
use crate::systeme;
use crate::watcher::{Candidate, FolderChoice};

pub type Date = Timestamp;

const SETTINGS_FILE: &str = "state.json";
const CORRUPT_SETTINGS_FILE: &str = "state.corrupt.json";
const TOKEN_FILE: &str = "token";

// Every `alias` is the name written by an earlier version, when the file was in French.
#[derive(Serialize, Deserialize, Clone, Copy, PartialEq, Eq, Debug)]
#[serde(rename_all = "lowercase")]
pub enum Step {
    /// Already there when the folder was chosen, and not wanted.
    #[serde(alias = "ignore")]
    Ignored,
    #[serde(alias = "attente")]
    Waiting,
    #[serde(alias = "envoye")]
    Sent,
    /// Final, unless the file changes.
    #[serde(alias = "refuse")]
    Rejected,
}

#[derive(Serialize, Deserialize, Clone, Debug)]
pub struct Log {
    #[serde(alias = "taille")]
    pub size: u64,
    #[serde(alias = "modif")]
    pub modified_at: Date,
    #[serde(default, rename = "sha256", skip_serializing_if = "String::is_empty")]
    pub sha: String,
    #[serde(alias = "etat")]
    pub step: Step,
    /// Number on the server.
    #[serde(default)]
    pub id: i64,
    /// Conversion: pending, processing, done, failed, duplicate or unknown.
    #[serde(default, alias = "suivi", deserialize_with = "read_status", skip_serializing_if = "String::is_empty")]
    pub status: String,
    #[serde(default, alias = "erreur", skip_serializing_if = "String::is_empty")]
    pub error: String,
    #[serde(default, alias = "essais")]
    pub attempts: u32,
    /// No new attempt before.
    #[serde(default, alias = "reprise", skip_serializing_if = "Option::is_none")]
    pub retry_at: Option<Date>,
    #[serde(alias = "maj")]
    pub updated_at: Date,
}

impl Log {
    pub fn new(size: u64, modified_at: Date, step: Step) -> Log {
        Log { size, modified_at, sha: String::new(), step, id: 0, status: String::new(), error: String::new(), attempts: 0, retry_at: None, updated_at: Timestamp::now() }
    }
    pub fn is_converting(&self) -> bool {
        self.status == "pending" || self.status == "processing"
    }
}

/// Files written before the values were in English are still read, so that no log is lost or sent again.
fn read_status<'de, D: Deserializer<'de>>(d: D) -> Result<String, D::Error> {
    let value = String::deserialize(d)?;
    Ok(match value.as_str() {
        "en_attente" => "pending".into(),
        "en_cours" => "processing".into(),
        "termine" => "done".into(),
        "echec" => "failed".into(),
        "doublon" => "duplicate".into(),
        "inconnu" => "unknown".into(),
        _ => value,
    })
}

/// The server asked to wait before the next upload. Kept across restarts.
#[derive(Serialize, Deserialize, Clone, Debug)]
pub struct ServerWait {
    pub until: Date,
    /// Error code of the server.
    pub code: String,
}

#[derive(Serialize, Deserialize, Default, Clone)]
#[serde(default)]
pub struct Settings {
    #[serde(alias = "serveur")]
    pub server: String,
    #[serde(alias = "compte")]
    pub account_name: String,
    #[serde(alias = "expire")]
    pub expires_at: String,
    /// Confirmed by the user.
    #[serde(alias = "dossier")]
    pub folder: String,
    #[serde(alias = "pause")]
    pub paused: bool,
    /// Closing the window has already been explained.
    #[serde(alias = "fermeture_expliquee")]
    pub close_explained: bool,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub server_wait: Option<ServerWait>,
    /// The server blocked the account: nothing leaves until this PC is associated again.
    pub blocked: bool,
    /// By full path.
    pub logs: HashMap<String, Log>,
}

/// Everything protected by the lock of the application.
#[derive(Default)]
pub struct Shared {
    pub settings: Settings,
    pub token: String,
    /// To show at the top of the window.
    pub alert: String,
    /// Error while reading the watched folder.
    pub read_error: String,
    /// Last error of the server.
    pub connection_error: String,
    /// Failures in a row, to space the attempts.
    pub failures: u32,
    pub retry_at: Option<Date>,
    pub candidates: HashMap<String, Candidate>,
    pub pairing_request: Option<PairingRequest>,
    pub last_request: Option<std::time::Instant>,
    pub folder_choice: Option<FolderChoice>,
    pub counter: u64,
    /// Rejected logs not yet reported by a notification.
    pub unreported_rejections: u32,
    pub pending_notices: VecDeque<String>,
}

#[derive(Clone, Copy, PartialEq, Eq, Debug)]
pub enum Health {
    Active,
    Paused,
    Problem,
}

impl Shared {
    /// Associated, folder confirmed, not paused.
    pub fn is_active(&self) -> bool {
        !self.token.is_empty() && !self.settings.folder.is_empty() && !self.settings.paused
    }
    /// The wait asked by the server, if it is not over.
    pub fn server_wait(&self, now: Date) -> Option<&ServerWait> {
        // Further away than the server can ask: the clock of the PC was changed.
        let limit = now + SignedDuration::try_from(MAX_WAIT).unwrap_or(SignedDuration::MAX);
        self.settings.server_wait.as_ref().filter(|w| now < w.until && w.until <= limit)
    }
    pub fn health(&self) -> Health {
        if self.token.is_empty() || self.settings.folder.is_empty() || !self.read_error.is_empty() {
            Health::Problem
        } else if self.settings.paused {
            Health::Paused
        } else {
            Health::Active
        }
    }
    pub fn summary(&self) -> &'static str {
        if self.token.is_empty() && self.settings.blocked {
            "Compte bloqué : rien n'est envoyé"
        } else if self.token.is_empty() {
            "PC non associé : rien n'est envoyé"
        } else if self.settings.folder.is_empty() {
            "Dossier des logs à choisir"
        } else if !self.read_error.is_empty() {
            "Dossier des logs illisible"
        } else if self.settings.paused {
            "En pause"
        } else {
            "Surveillance active"
        }
    }
    pub fn next_number(&mut self) -> u64 {
        self.counter += 1;
        self.counter
    }
}

pub enum Command {
    /// Opens the window, or opens it again in the foreground.
    Open,
    /// The window with this number has closed.
    Closed(u64),
    Quit,
}

pub struct App {
    pub dir: PathBuf,
    shared: Mutex<Shared>,
    wake_up: (Mutex<bool>, Condvar),
    pub commands: Sender<Command>,
    /// An icon is visible: the window can be opened again, and the program quit, from it.
    pub tray_visible: AtomicBool,
}

impl App {
    pub fn new(dir: &Path, commands: Sender<Command>) -> io::Result<App> {
        let mut i = Shared::default();
        let migrated = migrate_files(dir)?;
        let path = dir.join(SETTINGS_FILE);
        match fs::read(&path) {
            Ok(raw) => match serde_json::from_slice(&raw) {
                Ok(settings) => i.settings = settings,
                Err(e) => {
                    // Nothing leaves until the folder is confirmed again.
                    log_line!("unreadable settings: {e}");
                    fs::rename(&path, dir.join(CORRUPT_SETTINGS_FILE))?;
                    i.alert = "Les réglages étaient illisibles et ont été remis à zéro.".into();
                }
            },
            Err(e) if e.kind() == io::ErrorKind::NotFound => {}
            Err(e) => return Err(e),
        }
        if !i.settings.server.is_empty() {
            match read_token(&dir.join(TOKEN_FILE)) {
                Ok(j) => i.token = j,
                Err(e) if e.kind() == io::ErrorKind::NotFound => {}
                Err(e) => log_line!("unreadable token: {e}"),
            }
        }
        let app = App { dir: dir.into(), shared: Mutex::new(i), wake_up: Default::default(), commands, tray_visible: AtomicBool::new(false) };
        // Rewritten at once under the English field names.
        if migrated && path.exists() {
            app.save(&mut app.lock());
        }
        Ok(app)
    }

    pub fn lock(&self) -> MutexGuard<'_, Shared> {
        self.shared.lock().unwrap_or_else(PoisonError::into_inner)
    }

    pub fn file_path(&self, name: &str) -> PathBuf {
        self.dir.join(name)
    }

    pub fn save(&self, i: &mut Shared) {
        let result = serde_json::to_vec(&i.settings).map_err(io::Error::from).and_then(|raw| write_file(&self.file_path(SETTINGS_FILE), &raw));
        if let Err(e) = result {
            log_line!("saving the settings: {e}");
            i.alert = format!("Impossible d'enregistrer les réglages : {}", describe_error(&e));
        }
    }

    pub fn save_token(&self, token: &str) -> io::Result<()> {
        write_file(&self.file_path(TOKEN_FILE), &systeme::proteger(token.as_bytes())?)
    }

    pub fn forget_token(&self) -> io::Result<()> {
        match fs::remove_file(self.file_path(TOKEN_FILE)) {
            Err(e) if e.kind() != io::ErrorKind::NotFound => Err(e),
            _ => Ok(()),
        }
    }

    pub fn wake(&self) {
        *self.wake_up.0.lock().unwrap_or_else(PoisonError::into_inner) = true;
        self.wake_up.1.notify_all();
    }

    pub fn wait_for_wake(&self, duration: Duration) {
        let g = self.wake_up.0.lock().unwrap_or_else(PoisonError::into_inner);
        let (mut g, _) = self.wake_up.1.wait_timeout_while(g, duration, |r| !*r).unwrap_or_else(PoisonError::into_inner);
        *g = false;
    }
}

/// Takes over the files of a version which named them in French. A rename keeps the
/// content whole whatever happens: losing it would send the logs again or lose the
/// association. Returns true if the settings were taken over.
fn migrate_files(dir: &Path) -> io::Result<bool> {
    // The old log of the program is not kept.
    let _ = fs::remove_file(dir.join("journal.txt"));
    let mut settings = false;
    for (old, new) in [("jeton", TOKEN_FILE), ("etat.abime.json", CORRUPT_SETTINGS_FILE), ("etat.json", SETTINGS_FILE)] {
        let (old, new) = (dir.join(old), dir.join(new));
        if !old.exists() {
            continue;
        }
        if new.exists() {
            fs::remove_file(&old)?;
        } else {
            fs::rename(&old, &new)?;
            settings |= new.ends_with(SETTINGS_FILE);
        }
    }
    Ok(settings)
}

fn read_token(path: &Path) -> io::Result<String> {
    String::from_utf8(systeme::devoiler(&fs::read(path)?)?).map_err(|_| io::Error::other("unexpected content"))
}

/// Replaces at once: a cut leaves either the old or the new content.
pub fn write_file(path: &Path, content: &[u8]) -> io::Result<()> {
    let temporary = path.with_extension(format!("{:08x}.tmp", fastrand::u32(..)));
    let write = || {
        let mut options = fs::OpenOptions::new();
        options.write(true).create_new(true);
        #[cfg(unix)]
        std::os::unix::fs::OpenOptionsExt::mode(&mut options, 0o600);
        let mut f = options.open(&temporary)?;
        f.write_all(content)?;
        f.sync_all()?;
        drop(f);
        fs::rename(&temporary, path)
    };
    let result = write();
    if result.is_err() {
        let _ = fs::remove_file(&temporary);
    }
    result
}

/// The common cases in French, the rest as the system says it.
pub fn describe_error(e: &io::Error) -> String {
    match e.kind() {
        io::ErrorKind::NotFound => "introuvable".into(),
        io::ErrorKind::PermissionDenied => "accès refusé".into(),
        io::ErrorKind::StorageFull => "disque plein".into(),
        _ => e.to_string(),
    }
}
