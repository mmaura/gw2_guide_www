//! Upload queue: one log at a time, from the oldest to the newest.

use std::path::Path;
use std::time::Duration;

use jiff::{SignedDuration, Timestamp};
use serde::Deserialize;

use crate::client::{self, Error};
use crate::logger::log_line;
use crate::state::{App, ServerWait, Shared, Step};
use crate::watcher::file_name;

const TRACKING_DURATION: SignedDuration = SignedDuration::from_hours(24);

#[derive(Deserialize, Default)]
#[serde(default)]
struct Response {
    id: i64,
    status: String,
    duplicate: bool,
    error: String,
}

const BLOCKED_NOTICE: &str = "Le serveur a bloqué ce compte : les envois sont arrêtés. Vos logs restent sur ce PC. Le détail est dans la fenêtre du programme.";

/// When the server asks to slow down without saying how long.
const MIN_WAIT: Duration = Duration::from_secs(10);

impl Shared {
    fn wait_for_server(&mut self, code: String, wait: Duration) {
        self.settings.server_wait = Some(ServerWait { until: Timestamp::now() + wait, code });
        self.connection_error.clear();
    }
}

impl App {
    pub fn upload_loop(&self) -> ! {
        loop {
            while self.upload_one() || self.track_one() {}
            self.wait_for_wake(Duration::from_secs(1));
        }
    }

    /// Sends the oldest waiting log. Returns true if it did some work.
    pub fn upload_one(&self) -> bool {
        let (path, sha, server, token, root) = {
            let i = self.lock();
            let now = Timestamp::now();
            if !i.is_active() || i.retry_at.is_some_and(|r| now < r) || i.server_wait(now).is_some() {
                return false;
            }
            let ready = i.settings.logs.iter().filter(|(_, l)| l.step == Step::Waiting && l.retry_at.is_none_or(|r| now >= r)).min_by_key(|(_, l)| l.modified_at);
            let Some((path, l)) = ready else { return false };
            (path.clone(), l.sha.clone(), i.settings.server.clone(), i.token.clone(), i.settings.folder.clone())
        };
        let result = client::send_file::<Response>(&server, "/api/logs", &token, &path).and_then(|v| if v.id > 0 { Ok(v) } else { Err(Error::unreadable_answer()) });

        let mut g = self.lock();
        let i = &mut *g;
        // Settings changed or file modified during the upload: the result is irrelevant.
        if i.settings.server != server || (result.is_err() && i.token != token) {
            return true;
        }
        let Some(l) = i.settings.logs.get_mut(&path).filter(|l| l.step == Step::Waiting && l.sha == sha) else { return true };
        l.updated_at = Timestamp::now();
        // Cause of a failure, in English, for the log.
        let mut cause = String::new();
        match result {
            Ok(v) => {
                l.step = Step::Sent;
                l.id = v.id;
                l.status = if v.duplicate { "duplicate".into() } else { v.status };
                l.error.clear();
                l.attempts = 0;
                l.retry_at = None;
                i.failures = 0;
                i.settings.server_wait = None;
                i.connection_error.clear();
            }
            Err(e) if e.is_blocked() => self.stop_blocked(i),
            Err(Error::Refusal { status, code, .. }) if status == 401 || (status == 403 && code == "insufficient_scope") => self.lose_pairing(i),
            Err(e @ Error::Refusal { status: 413 | 422, .. }) => {
                l.step = Step::Rejected;
                l.error = e.to_string();
                cause = e.cause();
                if let Error::Refusal { code, message, .. } = &e {
                    log_line!("log refused by the server: {code}, {message}");
                }
                i.unreported_rejections += 1;
            }
            // Not a failure of this log: its attempts are not counted, and it stays first in the queue.
            Err(Error::Refusal { status: 429, code, wait, .. }) => i.wait_for_server(code, wait.unwrap_or_default().max(MIN_WAIT)),
            Err(Error::Refusal { status: 503, code, wait: Some(wait), .. }) => i.wait_for_server(code, wait),
            Err(Error::File(e)) if e.kind() == std::io::ErrorKind::NotFound && Path::new(&root).exists() => {
                l.step = Step::Rejected;
                l.error = "fichier supprimé avant l'envoi".into();
                cause = "file deleted before the upload".into();
                i.unreported_rejections += 1;
            }
            Err(e) => {
                // The log goes behind the others, and everyone waits a little.
                i.failures += 1;
                l.attempts += 1;
                l.error = e.to_string();
                cause = e.cause();
                l.retry_at = Some(Timestamp::now() + delay(l.attempts));
                i.retry_at = Some(Timestamp::now() + delay(i.failures));
                i.connection_error = format!("Dernier envoi impossible : {e}.");
            }
        }
        if let Some(l) = i.settings.logs.get(&path) {
            log_line!("upload: {} {:?} id={} {} {cause}", file_name(&path), l.step, l.id, l.status);
        }
        if let Some(w) = i.server_wait(Timestamp::now()) {
            log_line!("uploads suspended by the server until {}: {}", w.until, w.code);
        }
        self.save(i);
        true
    }

    /// Stops the uploads; the logs keep waiting.
    fn lose_pairing(&self, i: &mut Shared) {
        i.token.clear();
        if let Err(e) = self.forget_token() {
            log_line!("token removal: {e}");
        }
        i.pending_notices.push_back("Le serveur n'accepte plus ce PC : les envois sont arrêtés. L'associer de nouveau depuis la page « Mon compte » du site.".into());
        log_line!("pairing refused by the server");
    }

    /// The account is blocked: every access is revoked for good, and associating again
    /// is only possible once unblocked. The logs keep waiting.
    fn stop_blocked(&self, i: &mut Shared) {
        i.settings.blocked = true;
        i.token.clear();
        if let Err(e) = self.forget_token() {
            log_line!("token removal: {e}");
        }
        i.pending_notices.push_back(BLOCKED_NOTICE.into());
        log_line!("uploads stopped: account blocked by the server");
    }

    /// Asks how far the conversion of a sent log is. The token, limited to
    /// uploading, does not give the result of the fight.
    pub fn track_one(&self) -> bool {
        let (path, id, server, token) = {
            let i = self.lock();
            let now = Timestamp::now();
            if !i.is_active() || i.retry_at.is_some_and(|r| now < r) {
                return false;
            }
            let tracked = i.settings.logs.iter().find(|(_, l)| l.step == Step::Sent && l.is_converting() && l.retry_at.is_none_or(|r| now >= r));
            let Some((path, l)) = tracked else { return false };
            (path.clone(), l.id, i.settings.server.clone(), i.token.clone())
        };
        let result = client::get::<Response>(&server, &format!("/api/logs/{id}"), &token);

        let mut g = self.lock();
        let i = &mut *g;
        if i.token != token {
            return true;
        }
        if matches!(result, Err(Error::Refusal { status: 401, .. })) {
            self.lose_pairing(i);
            return true;
        }
        if result.as_ref().is_err_and(Error::is_blocked) {
            self.stop_blocked(i);
            self.save(i);
            return true;
        }
        let asked = match &result {
            Err(Error::Refusal { status: 429 | 503, wait, .. }) => wait.and_then(|w| SignedDuration::try_from(w).ok()).unwrap_or_default(),
            _ => SignedDuration::ZERO,
        };
        let Some(l) = i.settings.logs.get_mut(&path).filter(|l| l.id == id) else { return true };
        match result {
            Ok(v) => {
                l.status = v.status;
                l.error = v.error;
            }
            Err(Error::Refusal { status: 403 | 404, .. }) => l.status = "unknown".into(),
            Err(_) => {}
        }
        if l.is_converting() {
            let age = Timestamp::now().duration_since(l.updated_at);
            if age <= TRACKING_DURATION {
                // Less and less often.
                l.retry_at = Some(Timestamp::now() + (age / 2).clamp(SignedDuration::from_secs(3), SignedDuration::from_mins(10)).max(asked));
                return true;
            }
            l.status = "unknown".into();
        }
        if l.status == "failed" {
            i.unreported_rejections += 1;
        }
        l.retry_at = None;
        self.save(i);
        true
    }
}

/// Doubles from 5 s to 10 min, with a little randomness to spread the returns.
pub fn delay(attempts: u32) -> SignedDuration {
    let s = (5_i64 << attempts.saturating_sub(1).min(10)).min(600);
    SignedDuration::from_millis(s * 1000 + fastrand::i64(0..s * 200))
}
