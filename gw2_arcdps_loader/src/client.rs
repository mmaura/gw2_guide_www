//! Requests to the history server.

use std::fs::File;
use std::io::Read;
use std::sync::{Arc, LazyLock};
use std::time::Duration;

use serde::de::DeserializeOwned;
use ureq::tls::{RootCerts, TlsConfig};

use crate::i18n::Message;

/// No redirect is followed: the token and the code only go to the confirmed server.
static AGENT: LazyLock<ureq::Agent> = LazyLock::new(|| {
    let tls = TlsConfig::builder().root_certs(RootCerts::PlatformVerifier).unversioned_rustls_crypto_provider(Arc::new(rustls::crypto::aws_lc_rs::default_provider())).build();
    ureq::Agent::config_builder()
        .tls_config(tls)
        .max_redirects(0)
        .max_redirects_will_error(false)
        .http_status_as_error(false)
        .timeout_connect(Some(Duration::from_secs(15)))
        .user_agent(concat!("gw2_arcdps_loader/", env!("CARGO_PKG_VERSION")))
        .build()
        .new_agent()
});

#[derive(Debug)]
pub enum Error {
    /// Error answer: HTTP status, error code of the server, and its message in English,
    /// for the log only.
    Refusal { status: u16, code: String, message: String, wait: Option<Duration> },
    /// The file to send could not be opened.
    File(std::io::Error),
    /// `message` is shown to the user, `cause` is written to the log.
    Other { message: Message, cause: String },
}

/// Final: the server refuses everything from this account.
pub const ACCOUNT_BLOCKED: &str = "account_blocked";
pub const DEVICE_LIMIT_REACHED: &str = "device_limit_reached";

/// Longest wait accepted from the server: the period of its upload quota.
pub const MAX_WAIT: Duration = Duration::from_secs(24 * 3600);
/// How long to wait for the server to accept an upload before sending the body anyway.
const ACCEPT_TIMEOUT: Duration = Duration::from_secs(3);

impl Error {
    pub fn is_blocked(&self) -> bool {
        matches!(self, Error::Refusal { status: 403, code, .. } if code == ACCOUNT_BLOCKED)
    }

    pub fn unreadable_answer() -> Error {
        Error::Other { message: Message::new("connection.unreadableAnswer"), cause: "unreadable answer from the server".into() }
    }

    /// What the user is shown.
    pub fn message(&self) -> Message {
        match self {
            // The list of codes is in memoire/correspondances.md.
            Error::Refusal { status, code, .. } => Message::new(format!("refusal.{code}")).with("status", Message::Text(status.to_string())),
            Error::File(e) => Message::new("file.unreadable").with("cause", crate::state::describe_error(e)),
            Error::Other { message, .. } => message.clone(),
        }
    }

    /// Cause in English, for the log.
    pub fn cause(&self) -> String {
        match self {
            Error::Refusal { status, code, .. } => format!("{code} ({status})"),
            Error::File(e) => format!("unreadable file: {e}"),
            Error::Other { cause, .. } => cause.clone(),
        }
    }
}

fn connection_error(e: ureq::Error) -> Error {
    use ureq::Error as E;
    let cause = e.to_string();
    let message = match e {
        E::Io(_) | E::ConnectionFailed | E::HostNotFound | E::Timeout(_) => Message::new("connection.silent"),
        e => Message::new("connection.failed").with("cause", Message::Text(e.to_string())),
    };
    Error::Other { message, cause }
}

/// Checks a server address received from the browser. The error is a catalogue key.
pub fn parse_server(raw: &str) -> Result<String, &'static str> {
    const INVALID: &str = "server.invalidAddress";
    // No look-alike in foreign letters, nor any character the parser would correct.
    if raw.len() > 300 || !raw.bytes().all(|c| c.is_ascii_graphic()) || raw.contains(['\\', '@', '?', '#']) {
        return Err(INVALID);
    }
    let u = url::Url::parse(raw).map_err(|_| INVALID)?;
    let Some(host) = u.host_str().filter(|h| !h.is_empty()) else { return Err(INVALID) };
    let start = format!("{}://", u.scheme());
    if !raw.get(..start.len()).is_some_and(|d| d.eq_ignore_ascii_case(&start)) {
        return Err(INVALID); // "https:example.org", corrected by the parser
    }
    match u.scheme() {
        "https" => {}
        "http" if host == "127.0.0.1" || host == "localhost" => {}
        _ => return Err("server.httpsRequired"),
    }
    Ok(u.as_str().trim_end_matches('/').to_owned())
}

fn read_response<T: DeserializeOwned>(mut r: ureq::http::Response<ureq::Body>) -> Result<T, Error> {
    let status = r.status().as_u16();
    let wait = r.headers().get("Retry-After").and_then(|v| v.to_str().ok()?.trim().parse::<u64>().ok()).filter(|s| *s > 0);
    let mut raw = Vec::new();
    r.body_mut()
        .as_reader()
        .take(64 << 10)
        .read_to_end(&mut raw)
        .map_err(|e| Error::Other { message: Message::new("connection.answerCut"), cause: format!("answer from the server cut off: {e}") })?;
    if (200..300).contains(&status) {
        return serde_json::from_slice(&raw).map_err(|_| Error::unreadable_answer());
    }
    #[derive(serde::Deserialize, Default)]
    #[serde(default)]
    struct Refusal {
        code: String,
        message: String,
    }
    let v: Refusal = serde_json::from_slice(&raw).unwrap_or_default();
    let clean = |s: String| s.chars().filter(|c| !c.is_control()).take(300).collect();
    Err(Error::Refusal { status, code: clean(v.code), message: clean(v.message), wait: wait.map(|s| Duration::from_secs(s).min(MAX_WAIT)) })
}

pub fn post_json<T: DeserializeOwned>(server: &str, path: &str, body: &serde_json::Value) -> Result<T, Error> {
    let r = AGENT.post(format!("{server}{path}")).config().timeout_global(Some(Duration::from_secs(15))).build().header("Content-Type", "application/json").send(body.to_string());
    read_response(r.map_err(connection_error)?)
}

pub fn get<T: DeserializeOwned>(server: &str, path: &str, token: &str) -> Result<T, Error> {
    let r = AGENT.get(format!("{server}{path}")).config().timeout_global(Some(Duration::from_secs(15))).build().header("Authorization", format!("Bearer {token}")).call();
    read_response(r.map_err(connection_error)?)
}

pub fn send_file<T: DeserializeOwned>(server: &str, path: &str, token: &str, file: &str) -> Result<T, Error> {
    let f = File::open(file).map_err(Error::File)?;
    let r = AGENT
        .post(format!("{server}{path}"))
        .config()
        .timeout_global(Some(Duration::from_secs(600)))
        .timeout_await_100(Some(ACCEPT_TIMEOUT))
        .build()
        .header("Authorization", format!("Bearer {token}"))
        .header("Content-Type", "application/octet-stream")
        // The server refuses before reading the body when the account is blocked or its disk is full. Without
        // this, the connection breaks while the log is being sent, and the refusal is never read.
        .header("Expect", "100-continue")
        .send(f); // the size of the file gives Content-Length
    read_response(r.map_err(connection_error)?)
}
