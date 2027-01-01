//! The window is a second process of the same program. It only receives a
//! `View` and only returns `Action`s, one per line, on its input and output.

use std::io::{BufRead, BufReader, Write};
use std::process::{Child, Stdio};
use std::sync::Arc;
use std::sync::atomic::Ordering;
use std::time::{Duration, Instant};

use jiff::Timestamp;
use serde::{Deserialize, Serialize};

use crate::i18n::{self, Language, Message};
use crate::logger::log_line;
use crate::pairing::{self, Progress};
use crate::state::{App, Command, Health, Log, ServerWait, Step};
use crate::system;
use crate::watcher::file_name;

#[derive(Serialize, Deserialize, Clone, Copy, PartialEq, Default)]
pub enum Indicator {
    Good,
    #[default]
    Neutral,
    Error,
}

#[derive(Serialize, Deserialize, Default)]
pub struct LogRow {
    pub boss: String,
    pub name: String,
    pub time: String,
    pub state: String,
    pub indicator: Indicator,
    pub detail: String,
}

#[derive(Serialize, Deserialize, Clone)]
pub struct FolderChoiceView {
    pub id: u64,
    pub path: String,
    pub count: usize,
    pub mo: u64,
    pub error: String,
}

#[derive(Serialize, Deserialize, Clone)]
pub struct PairingView {
    pub id: u64,
    pub server: String,
    /// Empty while the server has not answered.
    pub account: String,
    pub change: bool,
    pub exchanging: bool,
    pub error: String,
}

#[derive(Serialize, Deserialize, Default)]
pub struct View {
    pub indicator: Indicator,
    pub summary: String,
    pub alert: String,
    pub reading: String,
    pub connection: String,
    /// Why the server asked to wait, and until when. Empty if it did not.
    pub server_wait: String,
    pub blocked: bool,
    pub paired: bool,
    pub server: String,
    pub account: String,
    pub folder: String,
    pub pause: bool,
    pub sent: usize,
    pub waiting: usize,
    pub rejected: usize,
    pub writing: usize,
    pub logs: Vec<LogRow>,
    pub auto: bool,
    pub possible: Vec<String>,
    pub choice: Option<FolderChoiceView>,
    pub request: Option<PairingView>,
    pub icon: bool,
    pub closing_explained: bool,
    pub pc_name: String,
    /// Language of the texts of this view, and of the window.
    pub language: Language,
    /// "fr" or "en"; empty to follow the system.
    pub language_setting: String,
}

#[derive(Serialize, Deserialize, Debug)]
pub enum Action {
    Pause(bool),
    Retry,
    Unpair,
    Auto(bool),
    /// "fr" or "en"; anything else follows the system.
    Language(String),
    CheckFolder(String),
    ConfirmFolder {
        id: u64,
        send_old: bool,
    },
    CancelFolder,
    ConfirmPairing {
        id: u64,
        device: String,
        understood: bool,
    },
    CancelPairing,
    EraseAlert,
    ClosingExplained,
    Quit,
}

pub fn describe_wait(w: &ServerWait, language: Language) -> String {
    let until = w.until.to_zoned(jiff::tz::TimeZone::system()).strftime(i18n::text(language, "format.waitTime")).to_string();
    Message::new(format!("wait.{}", w.code)).with("time", Message::Text(until)).render(language)
}

fn describe(path: &str, l: &Log, language: Language) -> LogRow {
    let folder = std::path::Path::new(path).parent().and_then(|p| p.file_name()).and_then(|n| n.to_str()).unwrap_or("");
    // arcdps names the folder "Boss (identifier)".
    let boss = folder.rsplit_once(" (").filter(|(_, n)| n.trim_end_matches(')').bytes().all(|c| c.is_ascii_digit())).map_or(folder, |(b, _)| b);
    let (state, indicator) = match (l.step, l.status.as_str()) {
        (Step::Waiting, _) => ("row.waiting", Indicator::Neutral),
        (Step::Rejected, _) => ("row.rejected", Indicator::Error),
        (_, "done") => ("row.converted", Indicator::Good),
        (_, "failed") => ("row.conversionFailed", Indicator::Error),
        (_, "duplicate") => ("row.duplicate", Indicator::Good),
        (_, "unknown") => ("row.sent", Indicator::Good),
        _ => ("row.converting", Indicator::Neutral),
    };
    LogRow {
        boss: boss.into(),
        name: file_name(path).into(),
        time: l.updated_at.to_zoned(jiff::tz::TimeZone::system()).strftime(i18n::text(language, "format.logTime")).to_string(),
        state: i18n::text(language, state).into(),
        indicator,
        detail: l.error.render(language),
    }
}

impl App {
    fn view(&self, possible: &[String], pc_name: &str) -> View {
        let auto = system::auto_startup();
        let i = self.lock();
        let e = &i.settings;
        let language = i.language();
        let count = |step| e.logs.values().filter(|l| l.step == step).count();
        let mut logs: Vec<_> = e.logs.iter().filter(|(_, l)| l.step != Step::Ignored).collect();
        logs.sort_by(|(cx, x), (cy, y)| y.updated_at.cmp(&x.updated_at).then_with(|| cy.cmp(cx)));
        View {
            indicator: match i.health() {
                Health::Active => Indicator::Good,
                Health::Paused => Indicator::Neutral,
                Health::Problem => Indicator::Error,
            },
            summary: i18n::text(language, i.summary()).into(),
            alert: i.alert.render(language),
            reading: i.read_error.render(language),
            connection: i.connection_error.render(language),
            server_wait: i.server_wait(Timestamp::now()).map(|w| describe_wait(w, language)).unwrap_or_default(),
            blocked: e.blocked,
            paired: !i.token.is_empty(),
            server: e.server.clone(),
            account: e.account_name.clone(),
            folder: e.folder.clone(),
            pause: e.paused,
            sent: count(Step::Sent),
            waiting: count(Step::Waiting),
            rejected: count(Step::Rejected),
            writing: i.candidates.len(),
            logs: logs.into_iter().take(20).map(|(c, l)| describe(c, l, language)).collect(),
            auto,
            possible: possible.to_vec(),
            choice: i.folder_choice.as_ref().map(|c| FolderChoiceView {
                id: c.id,
                path: c.path.clone(),
                count: c.files.len(),
                mo: c.files.values().map(|f| f.size).sum::<u64>().div_ceil(1 << 20),
                error: c.error.render(language),
            }),
            request: i.pairing_request.as_ref().map(|d| {
                let mut v = PairingView { id: d.id, server: d.server.clone(), account: String::new(), change: false, exchanging: false, error: String::new() };
                match &d.progress {
                    Progress::Preview => {}
                    Progress::Ready { account } => {
                        v.account = account.clone();
                        v.change = i.changes_pairing(&d.server, account);
                    }
                    Progress::Exchange => v.exchanging = true,
                    Progress::Error(e) => v.error = e.render(language),
                }
                if v.error.is_empty() && !v.exchanging && Instant::now() >= d.end {
                    v.error = i18n::text(language, "pairing.expired").into();
                }
                v
            }),
            icon: self.tray_visible.load(Ordering::Relaxed),
            closing_explained: e.close_explained,
            pc_name: pc_name.into(),
            language,
            language_setting: e.language.clone(),
        }
    }

    pub fn set_pause(&self, pause: bool) {
        let mut i = self.lock();
        i.settings.paused = pause;
        self.save(&mut i);
        drop(i);
        self.wake();
    }

    pub fn apply(&self, action: Action) {
        match action {
            Action::Pause(p) => self.set_pause(p),
            Action::Retry => {
                let mut i = self.lock();
                i.failures = 0;
                i.retry_at = None;
                for l in i.settings.logs.values_mut().filter(|l| l.step == Step::Waiting) {
                    l.retry_at = None;
                    l.attempts = 0;
                }
                drop(i);
                self.wake();
            }
            Action::Unpair => self.unpair(),
            Action::Auto(active) => {
                if let Err(e) = system::set_auto_startup(active) {
                    self.lock().alert = Message::new("state.autoStartFailed").with("cause", e);
                }
            }
            Action::Language(setting) => {
                let mut i = self.lock();
                i.settings.language = if setting == "fr" || setting == "en" { setting } else { String::new() };
                self.save(&mut i);
            }
            Action::CheckFolder(path) => self.suggest_folder(&path),
            Action::ConfirmFolder { id, send_old } => self.confirm_folder(id, send_old),
            Action::CancelFolder => self.lock().folder_choice = None,
            Action::ConfirmPairing { id, device, understood } => self.confirm_pairing(id, &pairing::device_name(&device), understood),
            Action::CancelPairing => self.cancel_pairing(),
            Action::EraseAlert => self.lock().alert = Message::default(),
            Action::ClosingExplained => {
                let mut i = self.lock();
                i.settings.close_explained = true;
                self.save(&mut i);
            }
            Action::Quit => {
                let _ = self.commands.send(Command::Quit);
            }
        }
    }
}

pub struct Window {
    pub id: u64,
    process: Child,
}

impl Window {
    pub fn open(app: &Arc<App>, id: u64) -> std::io::Result<Window> {
        let mut process = std::process::Command::new(std::env::current_exe()?).arg("--window").stdin(Stdio::piped()).stdout(Stdio::piped()).spawn()?;
        system::allow_foreground(process.id());
        let (input, output) = (process.stdin.take(), process.stdout.take());
        if let Some(mut input) = input {
            let app = app.clone();
            std::thread::spawn(move || {
                let pc_name = pairing::device_name(&system::pc_name());
                let possible = system::possible_folders();
                let mut last = String::new();
                loop {
                    let line = serde_json::to_string(&app.view(&possible, &pc_name)).unwrap_or_default();
                    // An unchanged view is not sent again: the window does not redraw.
                    // An empty line only shows that the pipe is still open.
                    let message = if line == last { "" } else { &line };
                    if writeln!(input, "{message}").and_then(|()| input.flush()).is_err() {
                        return;
                    }
                    last = line;
                    std::thread::sleep(Duration::from_millis(250));
                }
            });
        }
        if let Some(output) = output {
            let app = app.clone();
            std::thread::spawn(move || {
                for line in BufReader::new(output).lines().map_while(Result::ok) {
                    if let Ok(action) = serde_json::from_str::<Action>(&line) {
                        app.apply(action);
                    }
                }
                let _ = app.commands.send(Command::Closed(id));
            });
        }
        Ok(Window { id, process })
    }

    /// Forces it to close. The window keeps nothing: everything is in the application.
    pub fn close(mut self) {
        let _ = self.process.kill();
        let _ = self.process.wait();
    }

    /// To call when it has closed by itself.
    pub fn conclude(mut self, language: Language) {
        match self.process.wait() {
            Ok(s) if s.success() => {}
            s => {
                log_line!("window: {s:?}");
                system::notify(i18n::text(language, "window.closedByError"));
            }
        }
    }
}
