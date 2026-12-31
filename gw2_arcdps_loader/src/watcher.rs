//! Scan of the watched folder, read only. No notification from the system:
//! they miss files under Wine and on network drives.

use std::collections::HashMap;
use std::fs;
use std::io::{self, Read};
use std::path::{Path, PathBuf};
use std::time::Duration;

use jiff::{SignedDuration, Timestamp};
use sha2::{Digest, Sha256};

use crate::archive::{self, MAX_SIZE};
use crate::i18n::Message;
use crate::logger::log_line;
use crate::state::{App, Date, Log, Step, describe_error};

const QUIET: SignedDuration = SignedDuration::from_secs(5);
/// arcdps writes a .evtc, compresses it into a .zevtc then deletes it: a .evtc
/// is only taken if it stays alone, with compression disabled.
const QUIET_EVTC: SignedDuration = SignedDuration::from_mins(1);
/// File that stayed incomplete.
const GIVE_UP: SignedDuration = SignedDuration::from_mins(10);

/// New or modified file, not yet recognised as finished.
#[derive(Clone)]
pub struct Candidate {
    pub size: u64,
    pub modified_at: Date,
    /// Still since then.
    pub since: Date,
    pub retry_at: Date,
    pub delay: SignedDuration,
}

#[derive(Clone, Copy)]
pub struct FileInfo {
    pub size: u64,
    pub modified_at: Date,
}

/// Proposed folder, waiting for confirmation.
pub struct FolderChoice {
    pub id: u64,
    pub path: String,
    pub files: HashMap<String, FileInfo>,
    pub error: Message,
}

fn is_log(path: &Path) -> bool {
    path.extension().is_some_and(|e| e.eq_ignore_ascii_case("zevtc") || e.eq_ignore_ascii_case("evtc"))
}

fn is_raw(path: &str) -> bool {
    Path::new(path).extension().is_some_and(|e| e.eq_ignore_ascii_case("evtc"))
}

fn modified_date(m: &fs::Metadata) -> Option<Date> {
    Timestamp::try_from(m.modified().ok()?).ok()
}

pub fn list_logs(root: &Path) -> io::Result<HashMap<String, FileInfo>> {
    // "My Documents" is often a link under Wine. The links met afterwards are
    // not followed.
    let real = match dunce::canonicalize(root) {
        Ok(r) => r,
        Err(_) => {
            fs::metadata(root)?;
            root.to_path_buf()
        }
    };
    let mut found = HashMap::new();
    let mut to_read: Vec<PathBuf> = vec![real.clone()];
    while let Some(folder) = to_read.pop() {
        let entries = match fs::read_dir(&folder) {
            Ok(e) => e,
            Err(e) if folder == real => return Err(e),
            Err(_) => continue, // deleted in the meantime, or forbidden subfolder
        };
        for entry in entries.flatten() {
            let (path, Ok(kind)) = (entry.path(), entry.file_type()) else { continue };
            if kind.is_dir() {
                to_read.push(path);
            } else if kind.is_file()
                && is_log(&path)
                && let (Some(name), Ok(m)) = (path.to_str(), entry.metadata())
                && let Some(modified_at) = modified_date(&m)
            {
                found.insert(name.to_owned(), FileInfo { size: m.len(), modified_at });
            }
        }
    }
    let raw_files: Vec<String> = found.keys().filter(|c| is_raw(c)).cloned().collect();
    for raw in raw_files {
        let stem = &raw[..raw.len() - ".evtc".len()];
        if ["zevtc", "ZEVTC"].iter().any(|e| found.contains_key(&format!("{stem}.{e}"))) {
            found.remove(&raw);
        }
    }
    Ok(found)
}

fn hash_file(path: &Path) -> io::Result<String> {
    let (mut f, mut h, mut block) = (fs::File::open(path)?, Sha256::new(), vec![0; 64 << 10]);
    loop {
        match f.read(&mut block)? {
            0 => break,
            n => h.update(&block[..n]),
        }
    }
    Ok(h.finalize().iter().map(|o| format!("{o:02x}")).collect())
}

pub fn file_name(path: &str) -> &str {
    Path::new(path).file_name().and_then(|n| n.to_str()).unwrap_or(path)
}

impl App {
    pub fn watch(&self) -> ! {
        loop {
            self.scan(Timestamp::now());
            std::thread::sleep(Duration::from_secs(3));
        }
    }

    pub fn scan(&self, now: Date) {
        let root = self.lock().settings.folder.clone();
        if root.is_empty() {
            return;
        }
        let found = list_logs(Path::new(&root));
        let mut ready = Vec::new();
        {
            let mut g = self.lock();
            let i = &mut *g;
            if i.settings.folder != root {
                return;
            }
            let found = match found {
                Ok(t) => t,
                Err(e) => {
                    i.read_error = Message::new("folder.unreadable").with("cause", describe_error(&e));
                    return;
                }
            };
            i.read_error = Message::default();
            i.candidates.retain(|c, _| found.contains_key(c));
            for (path, f) in found {
                // An old ignored log only counts as new if its size changes: a date
                // may move on its own (daylight saving time on some drives).
                if i.settings.logs.get(&path).is_some_and(|l| l.size == f.size && (l.step == Step::Ignored || l.modified_at == f.modified_at)) {
                    i.candidates.remove(&path);
                    continue;
                }
                match i.candidates.get(&path) {
                    Some(c) if c.size == f.size && c.modified_at == f.modified_at => {
                        let quiet = if is_raw(&path) { QUIET_EVTC } else { QUIET };
                        if now.duration_since(c.since) >= quiet && now >= c.retry_at {
                            ready.push((path, c.clone()));
                        }
                    }
                    _ => {
                        i.candidates.insert(path, Candidate { size: f.size, modified_at: f.modified_at, since: now, retry_at: now, delay: SignedDuration::ZERO });
                    }
                }
            }
        }
        for (path, c) in ready {
            self.examine(&root, path, c, now);
        }
    }

    /// Queues a finished and whole file.
    fn examine(&self, root: &str, path: String, c: Candidate, now: Date) {
        let p = Path::new(&path);
        let result = archive::check(p, MAX_SIZE).and_then(|()| hash_file(p).map_err(archive::Error::Reading)).and_then(|sha| {
            let m = fs::metadata(p).map_err(archive::Error::Reading)?;
            Ok((sha, m.len() == c.size && modified_date(&m) == Some(c.modified_at)))
        });
        let mut g = self.lock();
        let i = &mut *g;
        if i.settings.folder != root {
            return;
        }
        let mut l = Log::new(c.size, c.modified_at, Step::Waiting);
        // Defect of a rejected file, in English, for the log.
        let mut cause = String::new();
        match result {
            Ok((_, false)) => return, // it changed again: the next pass will see it
            Ok((sha, true)) => {
                let known = i.settings.logs.values().find(|a| a.sha == sha && a.step != Step::Ignored).cloned();
                l.sha = sha;
                if let Some(previous) = i.settings.logs.get(&path).filter(|a| a.step == Step::Waiting && a.sha == l.sha) {
                    // The same path still waiting stays waiting.
                    l = Log { modified_at: c.modified_at, ..previous.clone() };
                } else if let Some(other) = known {
                    // Copy, or file of which only the date changed.
                    if other.step == Step::Waiting {
                        l.step = Step::Sent;
                        l.status = "duplicate".into();
                    } else {
                        l = Log { modified_at: l.modified_at, updated_at: l.updated_at, ..other };
                    }
                }
            }
            Err(archive::Error::Invalid(defect)) if now.duration_since(c.since) >= GIVE_UP => {
                l.step = Step::Rejected;
                l.error = Message::new("log.invalid").with("defect", Message::new(defect.key()));
                cause = format!("{defect:?}");
                i.unreported_rejections += 1;
            }
            Err(_) => {
                // Still being written, or held by another program.
                if let Some(c) = i.candidates.get_mut(&path) {
                    c.delay = (c.delay * 2).clamp(SignedDuration::from_secs(5), SignedDuration::from_mins(1));
                    c.retry_at = now + c.delay;
                }
                return;
            }
        }
        log_line!("log seen: {} {:?} {cause}", file_name(&path), l.step);
        i.candidates.remove(&path);
        i.settings.logs.insert(path, l);
        self.save(i);
        drop(g);
        self.wake();
    }

    /// Checks a folder given by the user and prepares its confirmation.
    pub fn suggest_folder(&self, raw: &str) {
        let path = PathBuf::from(raw.trim().trim_matches('"'));
        let result = check_folder(&path);
        let mut i = self.lock();
        let id = i.next_number();
        let (files, error) = match result {
            Ok(f) => (f, Message::default()),
            Err(e) => (HashMap::new(), e),
        };
        i.folder_choice = Some(FolderChoice { id, path: path.to_string_lossy().into_owned(), files, error });
    }

    pub fn confirm_folder(&self, id: u64, send_old: bool) {
        let mut g = self.lock();
        let i = &mut *g;
        let Some(c) = i.folder_choice.take_if(|c| c.id == id && c.error.is_empty()) else { return };
        // A waiting log of a previous folder no longer leaves.
        i.settings.logs.retain(|path, l| l.step != Step::Waiting || c.files.contains_key(path));
        for (path, f) in &c.files {
            let step = i.settings.logs.get(path).map(|l| l.step);
            if send_old && step == Some(Step::Ignored) {
                i.settings.logs.remove(path); // the watcher will see it as new
            } else if !send_old && matches!(step, None | Some(Step::Waiting)) {
                i.settings.logs.insert(path.clone(), Log::new(f.size, f.modified_at, Step::Ignored));
            }
        }
        log_line!("folder confirmed: {} logs, old ones: {send_old}", c.files.len());
        i.settings.folder = c.path;
        i.read_error = Message::default();
        i.candidates.clear();
        self.save(i);
        drop(g);
        self.wake();
    }
}

fn check_folder(path: &Path) -> Result<HashMap<String, FileInfo>, Message> {
    if !path.is_absolute() {
        return Err(Message::new("folder.fullPath"));
    }
    if path.to_str().is_none() {
        return Err(Message::new("folder.unreadableName"));
    }
    if !path.is_dir() {
        return Err(Message::new("folder.notFound"));
    }
    let real = dunce::canonicalize(path).unwrap_or_else(|_| path.into());
    let home = std::env::home_dir().and_then(|m| dunce::canonicalize(m).ok());
    if real.parent().is_none() || Some(&real) == home.as_ref() {
        return Err(Message::new("folder.tooBroad"));
    }
    list_logs(path).map_err(|e| Message::new("folder.unreadable").with("cause", describe_error(&e)))
}
