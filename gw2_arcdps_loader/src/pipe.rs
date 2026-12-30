//! The window is a second process of the same program. It only receives a
//! `View` and only returns `Action`s, one per line, on its input and output.

use std::io::{BufRead, BufReader, Write};
use std::process::{Child, Stdio};
use std::sync::Arc;
use std::sync::atomic::Ordering;
use std::time::{Duration, Instant};

use jiff::Timestamp;
use serde::{Deserialize, Serialize};

use crate::logger::log_line;
use crate::pairing::{self, Progress};
use crate::state::{App, Command, Health, Log, ServerWait, Step, describe_error};
use crate::systeme;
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
    pub auto_legacy: bool,
    pub possible: Vec<String>,
    pub choice: Option<FolderChoiceView>,
    pub request: Option<PairingView>,
    pub icon: bool,
    pub closing_explained: bool,
    pub pc_name: String,
}

#[derive(Serialize, Deserialize, Debug)]
pub enum Action {
    Pause(bool),
    Retry,
    Unpair,
    Auto(bool),
    CheckFolder(String),
    ConfirmFolder { id: u64, send_old: bool },
    CancelFolder,
    ConfirmPairing { id: u64, device: String, understood: bool },
    CancelPairing,
    EraseAlert,
    ClosingExplained,
    Quit,
}

/// Text of each temporary refusal of an upload. {time}: when the uploads resume.
const WAIT_MESSAGES: &[(&str, &str)] = &[
    ("upload_quota_exceeded", "Ce compte a envoyé le maximum de logs permis sur 24 heures. Les logs en attente sont gardés ; reprise automatique le {time}."),
    ("account_queue_full", "Trop de logs de ce compte attendent déjà leur conversion sur le serveur. Reprise automatique le {time}."),
    ("queue_full", "Le serveur a trop de logs à convertir. Reprise automatique le {time}."),
    ("storage_full", "Le serveur n'a plus assez de place pour de nouveaux logs. Reprise automatique le {time}."),
];
const DEFAULT_WAIT_MESSAGE: &str = "Le serveur demande de ralentir. Reprise automatique le {time}.";
const TIME_FORMAT: &str = "%d/%m/%Y à %H:%M";

pub fn describe_wait(w: &ServerWait) -> String {
    let text = WAIT_MESSAGES.iter().find(|(code, _)| *code == w.code).map_or(DEFAULT_WAIT_MESSAGE, |(_, text)| text);
    text.replace("{time}", &w.until.to_zoned(jiff::tz::TimeZone::system()).strftime(TIME_FORMAT).to_string())
}

fn describe(path: &str, l: &Log) -> LogRow {
    let folder = std::path::Path::new(path).parent().and_then(|p| p.file_name()).and_then(|n| n.to_str()).unwrap_or("");
    // arcdps names the folder "Boss (identifier)".
    let boss = folder.rsplit_once(" (").filter(|(_, n)| n.trim_end_matches(')').bytes().all(|c| c.is_ascii_digit())).map_or(folder, |(b, _)| b);
    let (state, indicator) = match (l.step, l.status.as_str()) {
        (Step::Waiting, _) => ("En attente d'envoi", Indicator::Neutral),
        (Step::Rejected, _) => ("Refusé", Indicator::Error),
        (_, "done") => ("Converti", Indicator::Good),
        (_, "failed") => ("Envoyé, conversion en échec", Indicator::Error),
        (_, "duplicate") => ("Déjà connu", Indicator::Good),
        (_, "unknown") => ("Envoyé", Indicator::Good),
        _ => ("Envoyé, conversion en cours", Indicator::Neutral),
    };
    LogRow {
        boss: boss.into(),
        name: file_name(path).into(),
        time: l.updated_at.to_zoned(jiff::tz::TimeZone::system()).strftime("%d/%m/%Y %H:%M").to_string(),
        state: state.into(),
        indicator,
        detail: l.error.clone(),
    }
}

impl App {
    fn view(&self, possible: &[String], pc_name: &str) -> View {
        let (auto, auto_legacy) = (systeme::demarrage_auto(), systeme::demarrage_auto_ancien());
        let i = self.lock();
        let e = &i.settings;
        let count = |step| e.logs.values().filter(|l| l.step == step).count();
        let mut logs: Vec<_> = e.logs.iter().filter(|(_, l)| l.step != Step::Ignored).collect();
        logs.sort_by(|(cx, x), (cy, y)| y.updated_at.cmp(&x.updated_at).then_with(|| cy.cmp(cx)));
        View {
            indicator: match i.health() {
                Health::Active => Indicator::Good,
                Health::Paused => Indicator::Neutral,
                Health::Problem => Indicator::Error,
            },
            summary: i.summary().into(),
            alert: i.alert.clone(),
            reading: i.read_error.clone(),
            connection: i.connection_error.clone(),
            server_wait: i.server_wait(Timestamp::now()).map(describe_wait).unwrap_or_default(),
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
            logs: logs.into_iter().take(20).map(|(c, l)| describe(c, l)).collect(),
            auto,
            auto_legacy,
            possible: possible.to_vec(),
            choice: i.folder_choice.as_ref().map(|c| FolderChoiceView {
                id: c.id,
                path: c.path.clone(),
                count: c.files.len(),
                mo: c.files.values().map(|f| f.size).sum::<u64>().div_ceil(1 << 20),
                error: c.error.clone(),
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
                    Progress::Error(e) => v.error = e.clone(),
                }
                if v.error.is_empty() && !v.exchanging && Instant::now() >= d.end {
                    v.error = "La demande a expiré : le code ne vaut que 2 minutes. Recommencer depuis la page « Mon compte » du site.".into();
                }
                v
            }),
            icon: self.tray_visible.load(Ordering::Relaxed),
            closing_explained: e.close_explained,
            pc_name: pc_name.into(),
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
                if let Err(e) = systeme::regler_demarrage_auto(active) {
                    self.lock().alert = format!("Réglage du démarrage automatique impossible : {}.", describe_error(&e));
                }
            }
            Action::CheckFolder(path) => self.suggest_folder(&path),
            Action::ConfirmFolder { id, send_old } => self.confirm_folder(id, send_old),
            Action::CancelFolder => self.lock().folder_choice = None,
            Action::ConfirmPairing { id, device, understood } => self.confirm_pairing(id, &pairing::device_name(&device), understood),
            Action::CancelPairing => self.cancel_pairing(),
            Action::EraseAlert => self.lock().alert.clear(),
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
        systeme::laisser_passer_devant(process.id());
        let (input, output) = (process.stdin.take(), process.stdout.take());
        if let Some(mut input) = input {
            let app = app.clone();
            std::thread::spawn(move || {
                let pc_name = pairing::device_name(&systeme::nom_du_pc());
                let possible = systeme::dossiers_possibles();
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
    pub fn conclude(mut self) {
        match self.process.wait() {
            Ok(s) if s.success() => {}
            s => {
                log_line!("window: {s:?}");
                systeme::notifier("La fenêtre du programme s'est fermée à cause d'un problème. La surveillance continue.");
            }
        }
    }
}
