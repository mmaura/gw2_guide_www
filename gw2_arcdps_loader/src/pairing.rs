//! Pairing with a server. Contract: memoire/programme-pc.md. The request comes
//! from the site, through the local port; only the program window can confirm it.

use std::sync::Arc;
use std::time::{Duration, Instant};

use serde::Deserialize;
use serde_json::json;

use crate::client::{self, DEVICE_LIMIT_REACHED, Error};
use crate::i18n::Message;
use crate::logger::log_line;
use crate::state::{App, Command, Shared, describe_error};

const CODE_DURATION: Duration = Duration::from_secs(120);
/// Between two requests, so that a page cannot open windows in series.
const GRACE: Duration = Duration::from_secs(5);

#[derive(Clone, PartialEq, Debug)]
pub enum Progress {
    /// The server is looking up which account the code belongs to.
    Preview,
    Ready {
        account: String,
    },
    Exchange,
    Error(Message),
}

pub struct PairingRequest {
    pub id: u64,
    pub server: String,
    code: String,
    pub end: Instant,
    pub progress: Progress,
}

impl PairingRequest {
    /// Holds the place: a new request is refused.
    fn in_progress(&self) -> bool {
        self.progress == Progress::Exchange || (Instant::now() < self.end && !matches!(self.progress, Progress::Error(_)))
    }
}

impl Shared {
    /// To another server or another account than before.
    pub fn changes_pairing(&self, server: &str, account: &str) -> bool {
        !self.settings.server.is_empty() && (self.settings.server != server || self.settings.account_name != account)
    }
    fn forget_tracked(&mut self) {
        // These numbers only make sense on the old server.
        for l in self.settings.logs.values_mut().filter(|l| l.is_converting()) {
            l.status = "unknown".into();
        }
    }
}

/// Text coming from the server: visible and short, without any character that reverses the reading direction.
fn clean(s: &str, max: usize) -> String {
    let hidden = |c: char| c.is_control() || matches!(c, '\u{200b}'..='\u{200f}' | '\u{2028}'..='\u{202e}' | '\u{2060}'..='\u{206f}' | '\u{feff}' | '\u{fffd}');
    s.chars().filter(|c| !hidden(*c)).collect::<String>().trim().chars().take(max).collect::<String>().trim_end().to_owned()
}

/// With too many PCs, says what to do: the code itself stays valid until its end.
fn explain_refusal(e: &Error) -> Message {
    match e {
        Error::Refusal { code, .. } if code == DEVICE_LIMIT_REACHED => Message::new("pairing.deviceLimit"),
        e => e.message(),
    }
}

/// What the server accepts: 1 to 60 visible characters.
pub fn device_name(s: &str) -> String {
    let s = clean(s, 60);
    if s.is_empty() { "PC".into() } else { s }
}

impl App {
    /// Keeps the request and returns its number. When refused: HTTP code and message.
    pub fn receive_request(&self, server: &str, code: &str) -> Result<u64, (u16, Message)> {
        let refusal = |reason: &str| (400, Message::new("pairing.linkRefused").with("cause", Message::new(reason)));
        let server = client::parse_server(server).map_err(refusal)?;
        if code.is_empty() || code.len() > 200 || !code.bytes().all(|c| c.is_ascii_graphic()) {
            return Err(refusal("pairing.badCode"));
        }
        let mut i = self.lock();
        if let Some(d) = i.pairing_request.as_ref().filter(|d| d.in_progress()) {
            if d.server == server && d.code == code {
                return Ok(d.id); // page reloaded
            }
            return Err((409, Message::new("pairing.alreadyWaiting")));
        }
        if i.last_request.is_some_and(|t| t.elapsed() < GRACE) {
            return Err((429, Message::new("pairing.tooManyRequests")));
        }
        let id = i.next_number();
        i.last_request = Some(Instant::now());
        i.pairing_request = Some(PairingRequest { id, server, code: code.into(), end: Instant::now() + CODE_DURATION, progress: Progress::Preview });
        Ok(id)
    }

    /// Receives a request from the site and opens the confirmation window.
    pub fn request_pairing(self: &Arc<Self>, server: &str, code: &str) -> Result<(), (u16, Message)> {
        let last_number = self.lock().counter;
        let id = self.receive_request(server, code)?;
        if id > last_number {
            let app = self.clone();
            std::thread::spawn(move || app.preview_account(id));
            let _ = self.commands.send(Command::Open);
        }
        Ok(())
    }

    /// Asks the server for the account linked to the code, without consuming the latter.
    pub fn preview_account(&self, id: u64) {
        let Some((server, code)) = self.lock().pairing_request.as_ref().filter(|d| d.id == id).map(|d| (d.server.clone(), d.code.clone())) else { return };
        #[derive(Deserialize)]
        struct Preview {
            account_name: String,
        }
        let result = client::post_json::<Preview>(&server, "/api/pairings/preview", &json!({ "code": code }));
        let progress = match result.map(|v| clean(&v.account_name, 80)) {
            Ok(account) if !account.is_empty() => Progress::Ready { account },
            Ok(_) => Progress::Error(Message::new("pairing.failed").with("cause", Message::new("server.unexpectedAnswer"))),
            Err(e) => Progress::Error(Message::new("pairing.failed").with("cause", explain_refusal(&e))),
        };
        if let Some(d) = self.lock().pairing_request.as_mut().filter(|d| d.id == id) {
            d.progress = progress;
        }
    }

    pub fn cancel_pairing(&self) {
        let mut i = self.lock();
        if i.pairing_request.as_ref().is_some_and(|d| d.progress != Progress::Exchange) {
            i.pairing_request = None;
        }
    }

    /// Exchanges the code for a token. `id` is the request on screen: another one,
    /// arrived in the meantime, cannot take its place.
    pub fn confirm_pairing(&self, id: u64, device: &str, understood: bool) {
        let (server, code, account) = {
            let mut i = self.lock();
            let Some(d) = i.pairing_request.as_ref().filter(|d| d.id == id && Instant::now() < d.end) else { return };
            let Progress::Ready { account } = &d.progress else { return };
            if i.changes_pairing(&d.server, account) && !understood {
                return;
            }
            let v = (d.server.clone(), d.code.clone(), account.clone());
            if let Some(d) = i.pairing_request.as_mut() {
                d.progress = Progress::Exchange;
            }
            v
        };
        let result = self.exchange(&server, &code, &account, device);
        let mut i = self.lock();
        match result {
            Ok(()) => i.pairing_request = None,
            Err(e) => {
                if let Some(d) = i.pairing_request.as_mut() {
                    d.progress = Progress::Error(Message::new("pairing.failed").with("cause", e));
                }
            }
        }
        drop(i);
        self.wake();
    }

    fn exchange(&self, server: &str, code: &str, account: &str, device: &str) -> Result<(), Message> {
        #[derive(Deserialize)]
        struct Exchange {
            token: String,
            account_name: String,
            #[serde(default)]
            expires_at: String,
        }
        let v: Exchange = client::post_json(server, "/api/pairings/exchange", &json!({ "code": code, "device_name": device_name(device) })).map_err(|e| explain_refusal(&e))?;
        if v.token.is_empty() || !v.token.bytes().all(|c| c.is_ascii_graphic()) || clean(&v.account_name, 80) != account {
            return Err(Message::new("server.unexpectedAnswer"));
        }
        let mut g = self.lock();
        let i = &mut *g;
        self.save_token(&v.token).map_err(|e| Message::new("pairing.tokenNotSaved").with("cause", describe_error(&e)))?;
        if i.changes_pairing(server, account) {
            i.forget_tracked();
        }
        i.token = v.token;
        i.settings.server = server.into();
        i.settings.account_name = account.into();
        i.settings.expires_at = v.expires_at;
        i.connection_error = Message::default();
        i.failures = 0;
        i.retry_at = None;
        i.settings.server_wait = None;
        i.settings.blocked = false;
        self.save(i);
        log_line!("paired with {server}");
        Ok(())
    }

    pub fn unpair(&self) {
        let mut g = self.lock();
        let i = &mut *g;
        if let Err(e) = self.forget_token() {
            i.alert = Message::new("pairing.tokenNotErased").with("cause", describe_error(&e));
            return;
        }
        i.token.clear();
        i.settings.server.clear();
        i.settings.account_name.clear();
        i.settings.expires_at.clear();
        i.settings.server_wait = None;
        i.settings.blocked = false;
        i.connection_error = Message::default();
        i.forget_tracked();
        i.alert = Message::new("pairing.unpaired");
        self.save(i);
        log_line!("unpaired");
    }
}
