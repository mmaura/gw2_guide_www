use std::fs;
use std::io::{Cursor, Read, Write};
use std::net::TcpListener;
use std::path::{Path, PathBuf};
use std::sync::mpsc::{Receiver, channel};
use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant, SystemTime};

use jiff::{SignedDuration, Timestamp};
use serde_json::json;
use tempfile::TempDir;
use zip::write::SimpleFileOptions;

use crate::archive::{Error, check};
use crate::client::parse_server;
use crate::i18n::{self, Entry, Language, Message};
use crate::local_port::respond;
use crate::pairing::{Progress, device_name};
use crate::pipe::{Action, describe_wait};
use crate::state::{App, Command, Date, Health, ServerWait, Settings, Shared, Step};

fn archive(files: &[(&str, &[u8])]) -> Vec<u8> {
    let mut z = zip::ZipWriter::new(Cursor::new(Vec::new()));
    for (name, content) in files {
        z.start_file(*name, SimpleFileOptions::default()).unwrap();
        z.write_all(content).unwrap();
    }
    z.finish().unwrap().into_inner()
}

fn zevtc(content: &str) -> Vec<u8> {
    archive(&[("log.evtc", format!("EVTC20260101{content}").as_bytes())])
}

struct Fixture {
    app: Arc<App>,
    commands: Receiver<Command>,
    logs: PathBuf,
    _config: TempDir,
    _logs: TempDir,
}

fn fixture() -> Fixture {
    let (config, folder) = (tempfile::tempdir().unwrap(), tempfile::tempdir().unwrap());
    let (sender, commands) = channel();
    let app = Arc::new(App::new(config.path(), sender).unwrap());
    let logs = dunce::canonicalize(folder.path()).unwrap();
    app.lock().settings.folder = logs.to_str().unwrap().into();
    Fixture { app, commands, logs, _config: config, _logs: folder }
}

impl Fixture {
    fn write(&self, name: &str, content: &[u8]) -> String {
        let p = name.split('/').fold(self.logs.clone(), |p, n| p.join(n));
        fs::create_dir_all(p.parent().unwrap()).unwrap();
        fs::write(&p, content).unwrap();
        p.to_str().unwrap().into()
    }
    /// Simulates successive passes, without waiting.
    fn scan_at(&self, start: Date, seconds: &[i64]) {
        for s in seconds {
            self.app.scan(start + SignedDuration::from_secs(*s));
        }
    }
    fn step(&self, path: &str) -> Option<Step> {
        self.app.lock().settings.logs.get(path).map(|l| l.step)
    }
    fn status(&self, path: &str) -> String {
        self.app.lock().settings.logs[path].status.clone()
    }
    fn choose(&self, path: &Path, send_old: bool) {
        self.app.suggest_folder(path.to_str().unwrap());
        let id = self.app.lock().folder_choice.as_ref().unwrap().id;
        self.app.confirm_folder(id, send_old);
    }
}

#[test]
fn archive_checks() {
    let d = tempfile::tempdir().unwrap();
    let p = d.path().join("x");
    let judge = |content: &[u8], max: u64| {
        fs::write(&p, content).unwrap();
        match check(&p, max) {
            Ok(()) => "",
            Err(Error::Invalid(defect)) => i18n::text(Language::French, defect.key()),
            Err(Error::Reading(e)) => panic!("{e}"),
        }
    };
    let good = zevtc(&"abc".repeat(1000));
    assert_eq!(judge(&good, 1 << 20), "");
    assert_eq!(judge(b"EVTC20260101", 1 << 20), "");
    assert_eq!(judge(b"EVTC20260101", 5), "contenu trop gros");
    assert_eq!(judge(b"", 100), "fichier vide ou trop court");
    assert_eq!(judge(b"hello!!", 100), "ni .zevtc ni .evtc");
    assert_eq!(judge(&good[..good.len() / 2], 1 << 20), "archive illisible ou incomplète");
    assert_eq!(judge(&archive(&[("a", b"EVTC1"), ("b", b"EVTC2")]), 100), "l'archive doit contenir un seul fichier");
    assert_eq!(judge(&archive(&[("a", b"something else")]), 100), "l'archive ne contient pas de log arcdps");
    // Exact limit: 12 bytes of header and 3000 of content.
    assert_eq!(judge(&good, 3012), "");
    assert_eq!(judge(&good, 3011), "contenu décompressé trop gros");
    let mut corrupted = good.clone();
    corrupted[60] ^= 0xff;
    assert!(["archive abîmée", "l'archive ne contient pas de log arcdps"].contains(&judge(&corrupted, 1 << 20)));
    assert!(matches!(check(&d.path().join("absent"), 100), Err(Error::Reading(_))));
}

#[test]
fn progressive_writing() {
    let e = fixture();
    let (whole, t0) = (zevtc("aaaa"), Timestamp::now());
    let c = e.write("Boss (1)/a.zevtc", &whole[..20]);
    e.scan_at(t0, &[0, 10, 20]);
    assert_eq!(e.step(&c), None, "incomplete");
    e.write("Boss (1)/a.zevtc", &whole);
    e.scan_at(t0, &[30, 33]);
    assert_eq!(e.step(&c), None, "too recent");
    e.scan_at(t0, &[36]);
    assert_eq!(e.step(&c), Some(Step::Waiting));
    assert_eq!(fs::read(&c).unwrap(), whole, "file touched");
}

#[test]
fn incomplete_given_up_then_taken_again() {
    let e = fixture();
    let (whole, t0) = (zevtc("aaaa"), Timestamp::now());
    let c = e.write("a.zevtc", &whole[..20]);
    e.scan_at(t0, &[0, 10, 601]);
    assert_eq!(e.step(&c), Some(Step::Rejected));
    assert_eq!(e.app.lock().unreported_rejections, 1);
    e.write("a.zevtc", &whole);
    e.scan_at(t0, &[700, 710]);
    assert_eq!(e.step(&c), Some(Step::Waiting), "completed");
}

#[test]
fn uncompressed_evtc() {
    let e = fixture();
    let t0 = Timestamp::now();
    let raw = e.write("a.evtc", b"EVTC20260101aaaa");
    let alone = e.write("b.evtc", b"EVTC20260101bbbb");
    e.scan_at(t0, &[0, 10]);
    let compressed = e.write("a.zevtc", &zevtc("aaaa"));
    e.scan_at(t0, &[20, 30, 70]);
    assert_eq!(e.step(&raw), None, ".evtc compressed afterwards");
    assert_eq!(e.step(&compressed), Some(Step::Waiting));
    assert_eq!(e.step(&alone), Some(Step::Waiting), ".evtc alone");
}

#[test]
fn duplicates() {
    let e = fixture();
    let z = zevtc("x");
    let c1 = e.write("1.zevtc", &z);
    e.scan_at(Timestamp::now(), &[0, 10]);
    let c2 = e.write("2.zevtc", &z);
    e.scan_at(Timestamp::now(), &[0, 10]);
    assert_eq!((e.step(&c1), e.status(&c2).as_str()), (Some(Step::Waiting), "duplicate"));
    // A date that changes on its own restarts nothing.
    e.app.lock().settings.logs.get_mut(&c1).unwrap().step = Step::Sent;
    fs::File::options().write(true).open(&c1).unwrap().set_modified(SystemTime::now() + Duration::from_secs(3600)).unwrap();
    e.scan_at(Timestamp::now(), &[0, 10]);
    assert_eq!(e.step(&c1), Some(Step::Sent), "date changed");
}

#[cfg(unix)]
#[test]
fn link_to_the_folder() {
    let e = fixture();
    let link = e._config.path().join("link");
    std::os::unix::fs::symlink(&e.logs, &link).unwrap();
    e.app.lock().settings.folder = link.to_str().unwrap().into();
    let c = e.write("a.zevtc", &zevtc("x"));
    e.scan_at(Timestamp::now(), &[0, 10]);
    assert_eq!(e.step(&c), Some(Step::Waiting));
}

#[test]
fn folder_gone() {
    let e = fixture();
    let c = e.write("logs/a.zevtc", &zevtc("x"));
    let d = e.logs.join("logs");
    e.app.lock().settings.folder = d.to_str().unwrap().into();
    e.scan_at(Timestamp::now(), &[0, 10]);
    fs::rename(&d, e.logs.join("gone")).unwrap();
    e.scan_at(Timestamp::now(), &[0]);
    assert!(!e.app.lock().read_error.is_empty(), "a missing drive must be reported");
    assert_eq!(e.step(&c), Some(Step::Waiting), "losing nothing");
}

#[test]
fn old_logs_and_folder_choice() {
    let e = fixture();
    e.app.lock().settings.folder.clear();
    let older = e.write("older.zevtc", &zevtc("v"));
    e.scan_at(Timestamp::now(), &[0, 10]);
    assert!(e.app.lock().settings.logs.is_empty(), "nothing is read before confirmation");
    e.choose(&e.logs, false);
    let newer = e.write("newer.zevtc", &zevtc("n"));
    e.scan_at(Timestamp::now(), &[0, 10]);
    assert_eq!((e.step(&older), e.step(&newer)), (Some(Step::Ignored), Some(Step::Waiting)));
    e.choose(&e.logs, true);
    e.scan_at(Timestamp::now(), &[0, 10]);
    assert_eq!(e.step(&older), Some(Step::Waiting), "asked afterwards");

    let root = e.logs.ancestors().last().unwrap().to_str().unwrap().to_owned();
    let home = std::env::home_dir().filter(|m| m.is_dir()).map_or(root.clone(), |m| m.to_str().unwrap().into());
    for bad in [root, home, "relative".into(), e.logs.join("absent").to_str().unwrap().into(), newer] {
        e.app.suggest_folder(&bad);
        let id = e.app.lock().folder_choice.as_ref().map(|c| (c.id, c.error.clone())).unwrap();
        assert!(!id.1.is_empty(), "{bad} accepted");
        e.app.confirm_folder(id.0, false);
        assert_eq!(e.app.lock().settings.folder, e.logs.to_str().unwrap());
    }
    // An outdated number confirms nothing.
    e.app.suggest_folder(e.logs.to_str().unwrap());
    e.app.confirm_folder(1, false);
    assert!(e.app.lock().folder_choice.is_some());
}

#[derive(Default)]
struct Fake {
    status: u16,
    error: String, // error code of the answer to an upload
    headers: String,
    early: bool, // uploads are answered before their body is read, as the server does
    tracking: Option<(u16, &'static str)>,
    pairing_error: String, // error code of the answer to a pairing exchange
    account_name: String,
    received: Vec<(String, Vec<u8>)>, // "POST /path", body
    received_headers: Vec<String>,
}

/// Answers what it is told to, and keeps the requests.
fn fake_server() -> (String, Arc<Mutex<Fake>>) {
    let listener = TcpListener::bind("127.0.0.1:0").unwrap();
    let address = format!("http://{}", listener.local_addr().unwrap());
    let fake = Arc::new(Mutex::new(Fake { status: 202, account_name: "Essai.1234".into(), ..Default::default() }));
    let f = fake.clone();
    std::thread::spawn(move || {
        for s in listener.incoming() {
            let mut s = s.unwrap();
            let mut raw = Vec::new();
            let mut o = [0];
            while !raw.ends_with(b"\r\n\r\n") {
                if s.read(&mut o).unwrap_or(0) == 0 {
                    break;
                }
                raw.push(o[0]);
            }
            let head = String::from_utf8(raw).unwrap();
            let size = head.lines().find_map(|l| l.to_ascii_lowercase().strip_prefix("content-length:").map(|v| v.trim().parse().unwrap())).unwrap_or(0);
            let request = head.split(" HTTP/").next().unwrap_or("").to_owned();
            let early = f.lock().unwrap().early && request == "POST /api/logs";
            let mut body = vec![0; if early { 0 } else { size }];
            if !early {
                if head.to_ascii_lowercase().contains("expect: 100-continue") {
                    s.write_all(b"HTTP/1.1 100 Continue\r\n\r\n").unwrap();
                }
                s.read_exact(&mut body).unwrap();
            }
            let mut f = f.lock().unwrap();
            f.received.push((request.clone(), body));
            f.received_headers.push(head.clone());
            let (status, answer) = match request.as_str() {
                "POST /api/logs" if !head.contains("Bearer secret-token") => (401, json!({ "code": "invalid_token" })),
                "POST /api/logs" if !f.error.is_empty() => (f.status, json!({ "code": f.error, "message": "in English" })),
                "POST /api/logs" => (f.status, json!({ "id": 7, "status": "pending", "duplicate": f.status == 200 })),
                "GET /api/logs/7" if f.tracking.is_some() => f.tracking.map(|(status, error)| (status, json!({ "code": error }))).unwrap(),
                "GET /api/logs/7" => (200, json!({ "status": "done" })),
                "POST /api/pairings/preview" => (200, json!({ "account_name": f.account_name })),
                "POST /api/pairings/exchange" if !f.pairing_error.is_empty() => (409, json!({ "code": f.pairing_error })),
                "POST /api/pairings/exchange" => (201, json!({ "token": "secret-token", "account_name": f.account_name, "expires_at": "2027-01-01T00:00:00Z" })),
                _ => (404, json!({})),
            };
            let answer = answer.to_string();
            let _ = write!(s, "HTTP/1.1 {status} X\r\n{}Content-Length: {}\r\nConnection: close\r\n\r\n{answer}", f.headers, answer.len());
            if early {
                let _ = s.shutdown(std::net::Shutdown::Write);
                let mut rest = Vec::new();
                let _ = s.read_to_end(&mut rest);
                f.received.last_mut().unwrap().1 = rest; // what the client sent in spite of the refusal
            }
        }
    });
    (address, fake)
}

/// An associated PC with one waiting log.
fn ready(server: &str) -> (Fixture, String) {
    let e = fixture();
    let c = e.write("a.zevtc", &zevtc("x"));
    e.scan_at(Timestamp::now(), &[0, 10]);
    let mut i = e.app.lock();
    i.settings.server = server.into();
    i.token = "secret-token".into();
    drop(i);
    (e, c)
}

#[test]
fn upload_and_tracking() {
    let (server, fake) = fake_server();
    let (e, c) = ready(&server);
    assert!(e.app.upload_one() && !e.app.upload_one());
    {
        let f = fake.lock().unwrap();
        assert_eq!(f.received.len(), 1);
        assert_eq!(f.received[0].1, fs::read(&c).unwrap(), "log sent as is");
        assert!(!f.received_headers[0].contains("a.zevtc"));
    }
    assert!(e.app.track_one());
    assert_eq!(e.status(&c), "done");
    // Restart: nothing leaves again.
    let b = restart(&e);
    b.lock().token = "secret-token".into();
    b.scan(Timestamp::now());
    b.scan(Timestamp::now() + SignedDuration::from_secs(10));
    assert!(!b.upload_one(), "log sent again after a restart");
}

#[test]
fn server_refusals() {
    for (status, step, kept) in
        [(422, Step::Rejected, true), (413, Step::Rejected, true), (401, Step::Waiting, false), (429, Step::Waiting, true), (500, Step::Waiting, true), (302, Step::Waiting, true)]
    {
        let (server, fake) = fake_server();
        {
            let mut f = fake.lock().unwrap();
            f.status = status;
            f.headers = format!("Retry-After: 120\r\nLocation: {server}/elsewhere\r\n");
        }
        let (e, c) = ready(&server);
        e.app.save_token("secret-token").unwrap();
        e.app.upload_one();
        assert_eq!(e.step(&c), Some(step), "{status}");
        assert!(!e.app.upload_one(), "{status}: immediate new attempt");
        assert_eq!(fake.lock().unwrap().received.len(), 1, "{status}");
        let mut i = e.app.lock();
        assert_eq!((!i.token.is_empty(), e.app.file_path("token").exists()), (kept, kept), "{status}");
        assert_eq!(i.pending_notices.drain(..).count(), usize::from(status == 401), "{status}: notification");
        assert_eq!(i.unreported_rejections, u32::from(step == Step::Rejected), "{status}");
        if status == 429 {
            assert!(i.settings.server_wait.as_ref().unwrap().until.duration_since(Timestamp::now()) > SignedDuration::from_secs(110), "Retry-After ignored");
        }
    }
}

/// Restarts the program on the same settings.
fn restart(e: &Fixture) -> App {
    App::new(&e.app.dir, channel().0).unwrap()
}

#[test]
fn temporary_refusals_wait_and_keep_the_log() {
    for (status, error, seconds, text) in [
        (429, "upload_quota_exceeded", 86_400, "sur 24 heures"),
        (429, "account_queue_full", 300, "de ce compte"),
        (503, "queue_full", 300, "trop de logs à convertir"),
        (503, "storage_full", 1800, "assez de place"),
        (429, "rate_limited", 60, "ralentir"),
    ] {
        let (server, fake) = fake_server();
        {
            let mut f = fake.lock().unwrap();
            (f.status, f.error, f.headers) = (status, error.into(), format!("Retry-After: {seconds}\r\n"));
        }
        let (e, path) = ready(&server);
        e.app.save_token("secret-token").unwrap();
        assert!(e.app.upload_one() && !e.app.upload_one(), "{error}");
        e.app.apply(Action::Retry);
        assert!(!e.app.upload_one(), "{error}: the button must not shorten the wait of the server");
        {
            let i = e.app.lock();
            let l = &i.settings.logs[&path];
            assert_eq!((l.step, l.attempts, l.error.is_empty(), l.retry_at, i.failures), (Step::Waiting, 0, true, None, 0), "{error}");
            assert_eq!((i.health(), i.unreported_rejections, i.pending_notices.len()), (Health::Active, 0, 0), "{error}");
            let wait = i.server_wait(Timestamp::now()).unwrap();
            let left = wait.until.duration_since(Timestamp::now()).as_secs();
            assert!((seconds - 5..=seconds).contains(&left), "{error}: {left}");
            let shown = describe_wait(wait, Language::French);
            assert!(shown.contains(text) && !shown.contains("{time}"), "{shown}");
        }

        // The wait survives a restart, then the log leaves.
        let b = restart(&e);
        assert!(!b.upload_one(), "{error}: wait forgotten by the restart");
        assert_eq!(fake.lock().unwrap().received.len(), 1, "{error}");
        fake.lock().unwrap().error.clear();
        fake.lock().unwrap().status = 202;
        b.lock().settings.server_wait.as_mut().unwrap().until = Timestamp::now();
        assert!(b.upload_one(), "{error}");
        let i = b.lock();
        assert_eq!(i.settings.logs[&path].step, Step::Sent, "{error}");
        assert!(i.settings.server_wait.is_none());
    }
}

/// Real time: nothing before the end of the wait, then the log leaves by itself.
#[test]
fn retry_after_of_a_503_is_really_waited() {
    let (server, fake) = fake_server();
    {
        let mut f = fake.lock().unwrap();
        (f.status, f.error, f.headers, f.early) = (503, "storage_full".into(), "Retry-After: 2\r\n".into(), true);
    }
    let (e, path) = ready(&server);
    let start = Instant::now();
    assert!(e.app.upload_one());
    {
        let mut f = fake.lock().unwrap();
        assert!(f.received[0].1.is_empty(), "the log was sent in spite of the refusal");
        (f.status, f.early) = (202, false);
        f.error.clear();
    }
    while !e.app.upload_one() {
        assert!(start.elapsed() < Duration::from_secs(10), "never sent again");
        std::thread::sleep(Duration::from_millis(20));
    }
    assert!(start.elapsed() >= Duration::from_secs(2), "sent after {:?}", start.elapsed());
    assert_eq!(e.step(&path), Some(Step::Sent));
    assert_eq!(fake.lock().unwrap().received[1].1, fs::read(&path).unwrap());
}

/// The clock of the PC was set back: the wait must not last for years.
#[test]
fn wait_too_far_away_is_ignored() {
    let (server, _fake) = fake_server();
    let (e, _) = ready(&server);
    e.app.lock().settings.server_wait = Some(ServerWait { until: Timestamp::now() + SignedDuration::from_hours(48), code: "queue_full".into() });
    assert!(e.app.upload_one());
}

fn pair(e: &Fixture, server: &str, code: &str) {
    forget_last_request(e);
    assert_eq!(request(&e.app, &pairing_link(server, code), HOST).0, 303);
    let id = wait_for_preview(e);
    e.app.confirm_pairing(id, "PC", true);
}

#[test]
fn blocked_account_stops_everything_until_paired_again() {
    let (server, fake) = fake_server();
    let (e, first) = ready(&server);
    e.app.lock().settings.account_name = "Essai.1234".into();
    e.app.save_token("secret-token").unwrap();
    let second = e.write("b.zevtc", &zevtc("y"));
    e.scan_at(Timestamp::now(), &[0, 10]);
    {
        let mut f = fake.lock().unwrap();
        (f.status, f.error, f.early) = (403, "account_blocked".into(), true);
    }
    assert!(e.app.upload_one());
    e.app.apply(Action::Retry);
    assert!(!e.app.upload_one() && !e.app.track_one());
    assert!(!e.app.file_path("token").exists());
    {
        let mut i = e.app.lock();
        assert_eq!(i.pending_notices.drain(..).count(), 1, "said once");
        assert_eq!((i.health(), i.unreported_rejections), (Health::Problem, 0));
        assert_eq!(i.summary(), "summary.blocked");
    }
    let b = restart(&e);
    assert!(!b.upload_one(), "sent after a restart");
    assert_eq!(b.lock().summary(), "summary.blocked");
    assert_eq!(fake.lock().unwrap().received.len(), 1, "one refusal is enough");
    assert_eq!((e.step(&first), e.step(&second)), (Some(Step::Waiting), Some(Step::Waiting)), "logs lost");

    // Unblocked: associating again is enough.
    {
        let mut f = fake.lock().unwrap();
        (f.status, f.early) = (202, false);
        f.error.clear();
    }
    pair(&e, &server, "new-code");
    assert!(!e.app.lock().settings.blocked);
    assert!(e.app.upload_one() && e.app.upload_one() && !e.app.upload_one());
    assert_eq!((e.step(&first), e.step(&second)), (Some(Step::Sent), Some(Step::Sent)));
}

#[test]
fn blocked_account_seen_while_following_a_conversion() {
    let (server, fake) = fake_server();
    let (e, path) = ready(&server);
    assert!(e.app.upload_one());
    fake.lock().unwrap().tracking = Some((503, "database_unavailable"));
    fake.lock().unwrap().headers = "Retry-After: 900\r\n".into();
    assert!(e.app.track_one() && !e.app.track_one());
    let left = e.app.lock().settings.logs[&path].retry_at.unwrap().duration_since(Timestamp::now());
    assert!(left > SignedDuration::from_secs(890), "Retry-After ignored: {left}");
    e.app.lock().settings.logs.get_mut(&path).unwrap().retry_at = None;
    fake.lock().unwrap().tracking = Some((403, "account_blocked"));
    assert!(e.app.track_one() && !e.app.track_one());
    assert_eq!(e.status(&path), "pending", "still to be followed once unblocked");
    let i = e.app.lock();
    assert!(i.settings.blocked && i.token.is_empty());
}

#[test]
fn too_many_devices() {
    let (server, fake) = fake_server();
    let e = fixture();
    fake.lock().unwrap().pairing_error = "device_limit_reached".into();
    pair(&e, &server, "code");
    let Some(Progress::Error(text)) = progress(&e) else { panic!("{:?}", progress(&e)) };
    let text = text.render(Language::French);
    assert!(text.contains("nombre maximal de PC") && text.contains("révoquer"), "{text}");
    assert!(e.app.lock().token.is_empty());
    // A device was revoked: the same code still works.
    fake.lock().unwrap().pairing_error.clear();
    pair(&e, &server, "code");
    assert_eq!(e.app.lock().token, "secret-token");
}

#[test]
fn refusal_messages() {
    for (status, error, text, kept) in [
        (422, "invalid_log", "log invalide (422)", true),
        (413, "log_too_large", "log trop gros (413)", true),
        (403, "account_not_verified", "l'envoi de logs demande un compte vérifié (403)", true),
        (500, "internal_error", "erreur interne (500)", true),
        (418, "from_the_future", "réponse inattendue du serveur (418)", true),
        // Loses the association, like a blocked account.
        (403, "insufficient_scope", "", false),
    ] {
        let (server, fake) = fake_server();
        {
            let mut f = fake.lock().unwrap();
            f.status = status;
            f.error = error.into();
        }
        let (e, c) = ready(&server);
        e.app.upload_one();
        let i = e.app.lock();
        assert_eq!(i.settings.logs[&c].error.render(Language::French), text, "{error}");
        assert_eq!(!i.token.is_empty(), kept, "{error}");
    }
}

#[test]
fn missing_server_and_pause() {
    let free = TcpListener::bind("127.0.0.1:0").unwrap().local_addr().unwrap();
    let (e, c) = ready(&format!("http://{free}"));
    e.app.apply(Action::Pause(true));
    assert!(!e.app.upload_one(), "upload during the pause");
    assert_eq!(e.app.lock().health(), Health::Paused);
    e.app.apply(Action::Pause(false));
    assert!(e.app.upload_one());
    assert_eq!(e.step(&c), Some(Step::Waiting));
    assert!(!e.app.upload_one(), "without waiting");
    assert!(e.app.lock().connection_error.render(Language::French).contains("le serveur ne répond pas"));
    e.app.apply(Action::Retry);
    assert!(e.app.upload_one(), "the retry button must lift the wait");
}

#[test]
fn growing_delays() {
    use crate::upload::delay;
    assert!((5000..=6000).contains(&delay(1).as_millis()));
    assert!((10_000..=12_000).contains(&delay(2).as_millis()));
    assert!((600_000..=720_000).contains(&delay(500).as_millis()));
}

#[test]
fn server_addresses() {
    for (good, expected) in [
        ("https://logs.exemple.fr", "https://logs.exemple.fr"),
        ("http://127.0.0.1:8787", "http://127.0.0.1:8787"),
        ("http://localhost:8787", "http://localhost:8787"),
        ("https://exemple.fr/historique/", "https://exemple.fr/historique"),
    ] {
        assert_eq!(parse_server(good), Ok(expected.into()));
    }
    for bad in [
        "",
        "http://logs.exemple.fr",
        "http://127.0.0.1.exemple.fr",
        "https://a@b.fr",
        "https://b.fr?x=1",
        "https://b.fr#x",
        "ftp://b.fr",
        "javascript:alert(1)",
        "https://ехample.fr",
        "//b.fr",
        "http://127.0.0.1@b.fr",
        "https:b.fr",
        "https:\\\\b.fr",
        "https://b.fr/ x",
        "http://[::1]:80",
        "file:///etc",
    ] {
        assert!(parse_server(bad).is_err(), "{bad} accepted");
    }
}

fn request(app: &Arc<App>, line: &str, headers: &str) -> (u16, String) {
    let r = String::from_utf8(respond(app, &format!("{line} HTTP/1.1\r\n{headers}\r\n"))).unwrap();
    (r.split(' ').nth(1).unwrap().parse().unwrap(), r)
}

const HOST: &str = "Host: 127.0.0.1:28787\r\n";

fn pairing_link(server: &str, code: &str) -> String {
    format!("GET /pair?{}", url::form_urlencoded::Serializer::new(String::new()).append_pair("server", server).append_pair("code", code).finish())
}

fn progress(e: &Fixture) -> Option<Progress> {
    e.app.lock().pairing_request.as_ref().map(|d| d.progress.clone())
}

fn wait_for_preview(e: &Fixture) -> u64 {
    for _ in 0..300 {
        if progress(e) != Some(Progress::Preview) {
            break;
        }
        std::thread::sleep(Duration::from_millis(10));
    }
    e.app.lock().pairing_request.as_ref().unwrap().id
}

fn forget_last_request(e: &Fixture) {
    e.app.lock().last_request = None;
}

#[test]
fn pairing() {
    let (server, fake) = fake_server();
    let e = fixture();
    let (status, answer) = request(&e.app, &pairing_link(&server, "secret-code"), HOST);
    assert_eq!(status, 303);
    assert!(answer.contains("Location: /next\r\n") && !answer.contains("secret-code"));
    assert!(matches!(e.commands.try_recv(), Ok(Command::Open)));
    let id = wait_for_preview(&e);
    assert_eq!(progress(&e), Some(Progress::Ready { account: "Essai.1234".into() }));
    assert!(e.app.lock().token.is_empty(), "nothing before the confirmation");

    // Another request does not take its place, and opens no window.
    assert_eq!(request(&e.app, &pairing_link("https://pirate.exemple", "x"), HOST).0, 409);
    assert_eq!(request(&e.app, &pairing_link(&server, "secret-code"), HOST).0, 303, "page reloaded");
    assert!(e.commands.try_recv().is_err());
    e.app.confirm_pairing(id + 1, "PC", false);
    assert!(e.app.lock().token.is_empty(), "number of another request");

    e.app.confirm_pairing(id, "  Mon\u{202e}\nPC ", false);
    assert_eq!(e.app.lock().token, "secret-token");
    assert!(progress(&e).is_none());
    let body = String::from_utf8(fake.lock().unwrap().received.last().unwrap().1.clone()).unwrap();
    assert!(body.contains("\"MonPC\""), "{body}");
    #[cfg(unix)]
    assert_eq!(std::os::unix::fs::PermissionsExt::mode(&fs::metadata(e.app.file_path("token")).unwrap().permissions()) & 0o777, 0o600);
    assert_eq!(restart(&e).lock().token, "secret-token", "token read again");
    assert!(!fs::read_to_string(e.app.file_path("state.json")).unwrap().contains("secret-token"));

    // Requests in a row: refused. Then another account: stronger confirmation.
    assert_eq!(request(&e.app, &pairing_link(&server, "code2"), HOST).0, 429);
    fake.lock().unwrap().account_name = "Autre.5678".into();
    forget_last_request(&e);
    assert_eq!(request(&e.app, &pairing_link(&server, "code2"), HOST).0, 303);
    let id = wait_for_preview(&e);
    e.app.confirm_pairing(id, "PC", false);
    assert_eq!(e.app.lock().settings.account_name, "Essai.1234", "changed without the box checked");
    e.app.confirm_pairing(id, "PC", true);
    assert_eq!(e.app.lock().settings.account_name, "Autre.5678");

    // Expired request, then cancelled.
    forget_last_request(&e);
    request(&e.app, &pairing_link(&server, "code3"), HOST);
    let id = wait_for_preview(&e);
    e.app.lock().pairing_request.as_mut().unwrap().end = Instant::now();
    let before = fake.lock().unwrap().received.len();
    e.app.confirm_pairing(id, "PC", true);
    assert_eq!(fake.lock().unwrap().received.len(), before, "expired code sent");
    e.app.cancel_pairing();
    assert!(progress(&e).is_none());

    e.app.unpair();
    assert!(!e.app.file_path("token").exists() && e.app.lock().settings.server.is_empty());
}

/// Site and API on the same https origin: the address is kept as is, and the code only leaves over TLS.
#[test]
fn pairing_with_https_origin() {
    let listener = std::net::TcpListener::bind("127.0.0.1:0").unwrap();
    let origin = format!("https://{}", listener.local_addr().unwrap());
    let (first_bytes, received) = channel();
    std::thread::spawn(move || {
        let (mut stream, _) = listener.accept().unwrap();
        stream.set_read_timeout(Some(Duration::from_secs(5))).unwrap();
        let mut buffer = [0; 4096];
        let n = std::io::Read::read(&mut stream, &mut buffer).unwrap();
        first_bytes.send(buffer[..n].to_vec()).unwrap();
    });
    let e = fixture();
    // As sent by the browser from an https page.
    let headers = format!("{HOST}Referer: {origin}/\r\nSec-Fetch-Site: cross-site\r\nSec-Fetch-Mode: navigate\r\nSec-Fetch-Dest: document\r\n");
    assert_eq!(request(&e.app, &pairing_link(&origin, "secret-code"), &headers).0, 303);
    assert!(matches!(e.commands.try_recv(), Ok(Command::Open)));
    assert_eq!(e.app.lock().pairing_request.as_ref().unwrap().server, origin);
    let hello = received.recv_timeout(Duration::from_secs(10)).unwrap();
    assert_eq!(hello[0], 0x16, "TLS handshake expected");
    assert!(!hello.windows(11).any(|w| w == b"secret-code"));
    wait_for_preview(&e);
    assert!(matches!(progress(&e), Some(Progress::Error(_))), "no answer over TLS: nothing to confirm");
    assert!(e.app.lock().token.is_empty());
}

#[test]
fn local_port() {
    let e = fixture();
    let good = pairing_link("https://b.exemple", "x");
    for (name, line, headers, expected) in [
        ("hijacked host", good.as_str(), "Host: pirate.exemple:28787\r\n", 421),
        ("localhost", "GET /", "Host: localhost:28787\r\n", 421),
        ("no host", "GET /", "", 421),
        ("two hosts", "GET /", "Host: 127.0.0.1:28787\r\nHost: pirate.exemple\r\n", 421),
        ("sending", "POST /pair", HOST, 405),
        ("preflight", "OPTIONS /pair", HOST, 405),
        ("iframe", good.as_str(), "Host: 127.0.0.1:28787\r\nSec-Fetch-Dest: iframe\r\n", 403),
        ("image", good.as_str(), "Host: 127.0.0.1:28787\r\nSec-Fetch-Dest: image\r\n", 403),
        ("server in http", &pairing_link("http://b.exemple", "x"), HOST, 400),
        ("no code", &pairing_link("https://b.exemple", ""), HOST, 400),
        ("code with a line break", &pairing_link("https://b.exemple", "a\r\nb"), HOST, 400),
        ("former action", "GET /action?faire=pause", HOST, 404),
        ("former confirmation", "GET /pair/confirm", HOST, 404),
        ("next page", "GET /next", HOST, 200),
        ("unreadable", "", HOST, 405),
    ] {
        let (status, answer) = request(&e.app, line, headers);
        assert_eq!(status, expected, "{name}");
        assert!(!answer.to_ascii_lowercase().contains("access-control") && answer.contains("frame-ancestors 'none'"), "{name}: headers");
        assert!(progress(&e).is_none() && !e.app.lock().settings.paused && e.commands.try_recv().is_err(), "{name}: had an effect");
    }
    let (_, answer) = request(&e.app, &pairing_link("<script>", "x"), HOST);
    assert!(!answer.contains("<script>"));
}

#[test]
fn device_names() {
    assert_eq!(device_name(" \n\u{200b} "), "PC");
    assert_eq!(device_name(&"é".repeat(80)), "é".repeat(60));
}

#[test]
fn corrupted_settings() {
    let d = tempfile::tempdir().unwrap();
    fs::write(d.path().join("state.json"), "{").unwrap();
    let a = App::new(d.path(), channel().0).unwrap();
    let i = a.lock();
    assert!(!i.alert.is_empty() && !i.is_active() && d.path().join("state.corrupt.json").exists());
}

/// Settings written by a version whose tracking values were in French: nothing is sent again, nothing is lost.
#[test]
fn french_tracking_values() {
    let (server, fake) = fake_server();
    let e = fixture();
    let t0 = Timestamp::now();
    let names = [("en_attente", "pending"), ("en_cours", "processing"), ("termine", "done"), ("echec", "failed"), ("doublon", "duplicate"), ("inconnu", "unknown"), ("", "")];
    let paths: Vec<String> = names.iter().enumerate().map(|(k, _)| e.write(&format!("{k}.zevtc"), &zevtc(&format!("log {k}")))).collect();
    e.scan_at(t0, &[0, 10]);
    {
        let mut i = e.app.lock();
        i.settings.server = server;
        for (k, path) in paths.iter().enumerate().take(6) {
            let l = i.settings.logs.get_mut(path).unwrap();
            (l.step, l.id, l.status) = (Step::Sent, if k < 2 { 7 } else { 100 + k as i64 }, names[k].0.into());
        }
        e.app.save(&mut i); // as is: the old values are written
    }
    let file = e.app.file_path("state.json");
    assert!(fs::read_to_string(&file).unwrap().contains(r#""status":"en_attente""#));

    let b = restart(&e);
    let tracking = |a: &App| paths.iter().map(|p| a.lock().settings.logs[p].status.clone()).collect::<Vec<_>>();
    assert_eq!(tracking(&b), names.map(|(_, new)| new));
    b.lock().token = "secret-token".into();
    b.scan(t0 + SignedDuration::from_secs(20));
    b.scan(t0 + SignedDuration::from_secs(30));
    // Only the log that was still waiting leaves; only the unfinished conversions are followed.
    assert!(b.upload_one() && !b.upload_one());
    assert_eq!(fake.lock().unwrap().received.len(), 1);
    assert!(b.track_one() && b.track_one() && b.track_one() && !b.track_one());
    assert_eq!(tracking(&b), ["done", "done", "done", "failed", "duplicate", "unknown", "done"]);
    let saved = fs::read_to_string(&file).unwrap();
    assert!(names.iter().take(6).all(|(old, _)| !saved.contains(&format!("\"{old}\""))), "{saved}");
}

/// A complete settings folder of the previous version, every name in French: the association
/// and the tracking of every log are kept, and the files are rewritten under the new names.
#[test]
fn old_settings_folder() {
    let (server, fake) = fake_server();
    let (config, folder) = (tempfile::tempdir().unwrap(), tempfile::tempdir().unwrap());
    let d = config.path();
    let logs = dunce::canonicalize(folder.path()).unwrap();
    // One log per step, plus the one still waiting; their files are really there.
    let entries = [
        ("a", r#""etat":"envoye","id":101,"suivi":"termine""#),
        ("b", r#""etat":"ignore""#),
        ("c", r#""etat":"refuse","erreur":"log trop gros (413)""#),
        ("d", r#""etat":"attente","essais":3,"reprise":"2026-12-25T14:44:19+01:00""#),
    ];
    let mut list = Vec::new();
    let mut paths = Vec::new();
    for (name, fields) in entries {
        let path = logs.join(format!("{name}.zevtc"));
        fs::write(&path, zevtc(name)).unwrap();
        let m = fs::metadata(&path).unwrap();
        let modified = Timestamp::try_from(m.modified().unwrap()).unwrap();
        let path = path.to_str().unwrap().to_owned();
        list.push(format!(r#"{}:{{"taille":{},"modif":"{modified}","sha256":"{name}",{fields},"maj":"2026-12-25T21:11:26.1+01:00"}}"#, json!(path), m.len()));
        paths.push(path);
    }
    let old = format!(
        r#"{{"serveur":{},"compte":"Essai.1234","expire":"2027-06-23T20:11:23.4Z","dossier":{},"pause":false,"fermeture_expliquee":true,"server_wait":null,"blocked":false,"logs":{{{}}}}}"#,
        json!(server),
        json!(logs.to_str().unwrap()),
        list.join(",")
    );
    fs::write(d.join("etat.json"), old).unwrap();
    fs::write(d.join("jeton"), crate::system::protect(b"secret-token").unwrap()).unwrap();
    fs::write(d.join("etat.abime.json"), "{").unwrap();
    fs::write(d.join("journal.txt"), "old lines").unwrap();

    let a = App::new(d, channel().0).unwrap();
    for name in ["etat.json", "jeton", "etat.abime.json", "journal.txt"] {
        assert!(!d.join(name).exists(), "{name} left");
    }
    for name in ["state.json", "token", "state.corrupt.json"] {
        assert!(d.join(name).exists(), "{name} missing");
    }
    let saved: serde_json::Value = serde_json::from_slice(&fs::read(d.join("state.json")).unwrap()).unwrap();
    assert_eq!(saved["server"], server);
    assert_eq!(saved["account_name"], "Essai.1234");
    assert_eq!(saved["expires_at"], "2027-06-23T20:11:23.4Z");
    assert_eq!(saved["folder"], logs.to_str().unwrap());
    assert_eq!((&saved["paused"], &saved["close_explained"]), (&json!(false), &json!(true)));
    let sent = &saved["logs"][&paths[0]];
    assert_eq!((&sent["step"], &sent["status"], &sent["id"]), (&json!("sent"), &json!("done"), &json!(101)));
    assert_eq!((&saved["logs"][&paths[1]]["step"], &saved["logs"][&paths[2]]["step"]), (&json!("ignored"), &json!("rejected")));
    assert_eq!(saved["logs"][&paths[2]]["error"], "log trop gros (413)");
    let waiting = &saved["logs"][&paths[3]];
    assert_eq!((&waiting["step"], &waiting["attempts"]), (&json!("waiting"), &json!(3)));
    assert!(waiting["retry_at"].is_string() && waiting["updated_at"].is_string() && waiting["modified_at"].is_string() && waiting["size"].is_u64());

    {
        let i = a.lock();
        assert!(i.is_active() && i.alert.is_empty());
        assert_eq!(i.token, "secret-token");
    }
    a.scan(Timestamp::now());
    a.scan(Timestamp::now() + SignedDuration::from_secs(10));
    assert!(a.upload_one() && !a.upload_one(), "only the waiting log leaves");
    assert_eq!(fake.lock().unwrap().received.len(), 1);
    assert_eq!(fake.lock().unwrap().received[0].1, fs::read(&paths[3]).unwrap());

    // A second start changes nothing.
    let b = App::new(d, channel().0).unwrap();
    let i = b.lock();
    assert_eq!((i.token.as_str(), i.settings.logs.len()), ("secret-token", 4));
}

#[test]
fn health_states() {
    let mut i = Shared { settings: Settings { folder: "/x".into(), ..Default::default() }, ..Default::default() };
    assert_eq!(i.health(), Health::Problem);
    i.token = "j".into();
    assert_eq!(i.health(), Health::Active);
    i.read_error = Message::new("folder.notFound");
    assert_eq!(i.health(), Health::Problem);
}

/// {name} parameters of a sentence, sorted.
fn parameters(sentence: &str) -> Vec<&str> {
    let mut names: Vec<&str> = sentence.split('{').skip(1).filter_map(|s| Some(s.split_once('}')?.0)).collect();
    names.sort_unstable();
    names.dedup();
    names
}

#[test]
fn catalogues_have_the_same_keys_and_parameters() {
    let (french, english) = (i18n::catalogue(Language::French), i18n::catalogue(Language::English));
    assert_eq!(french.len(), english.len());
    for (key, entry) in french {
        match (entry, english.get(key)) {
            (Entry::Text(f), Some(Entry::Text(g))) => assert_eq!(parameters(f), parameters(g), "{key}"),
            (Entry::Plural { one, other }, Some(Entry::Plural { one: a, other: b })) => {
                assert_eq!((parameters(one), parameters(other)), (parameters(a), parameters(b)), "{key}");
            }
            _ => panic!("{key}: missing, or not of the same kind"),
        }
    }
}

/// Every key written in the code exists, and every key of the catalogues is used.
#[test]
fn catalogue_keys_are_those_of_the_code() {
    let sources = [
        include_str!("archive.rs"),
        include_str!("client.rs"),
        include_str!("local_port.rs"),
        include_str!("main.rs"),
        include_str!("pairing.rs"),
        include_str!("pipe.rs"),
        include_str!("state.rs"),
        include_str!("system/linux.rs"),
        include_str!("system/windows.rs"),
        include_str!("tray/linux.rs"),
        include_str!("tray/mod.rs"),
        include_str!("tray/windows.rs"),
        include_str!("upload.rs"),
        include_str!("watcher.rs"),
        include_str!("window.rs"),
    ];
    let catalogue = i18n::catalogue(Language::French);
    let quoted: Vec<&str> = sources.iter().flat_map(|s| s.split('"').filter(|q| q.contains('.') && !q.contains([' ', '{', '/', '\n']))).collect();
    // "refusal." and "wait." are completed with a code of the server.
    let unused: Vec<_> = catalogue.keys().filter(|k| !k.starts_with("refusal.") && !k.starts_with("wait.") && !quoted.contains(&k.as_str())).collect();
    assert!(unused.is_empty(), "unused: {unused:?}");
    let groups: Vec<&str> = catalogue.keys().filter_map(|k| k.split_once('.')).map(|(g, _)| g).collect();
    let unknown: Vec<_> = quoted
        .iter()
        .filter(|q| {
            q.split_once('.').is_some_and(|(g, n)| !n.is_empty() && groups.contains(&g))
                && !catalogue.contains_key(**q)
                && !["log.txt", "state.json", "state.corrupt.json"].contains(q)
        })
        .collect();
    assert!(unknown.is_empty(), "unknown: {unknown:?}");
}

#[test]
fn language_choice() {
    use i18n::choose;
    // System.
    assert_eq!(choose("", "en-US"), Language::English);
    assert_eq!(choose("system", "en_GB.UTF-8"), Language::English);
    assert_eq!(choose("", "fr-FR"), Language::French);
    // Setting, whatever the system says.
    assert_eq!(choose("en", "fr-FR"), Language::English);
    assert_eq!(choose("fr", "en-US"), Language::French);
    // Unknown language: French.
    for (setting, system) in [("", "de-DE"), ("", "C"), ("", ""), ("es", "en-US"), ("", "eng")] {
        assert_eq!(choose(setting, system), Language::French, "{setting} {system}");
    }
    let e = fixture();
    e.app.lock().settings.language = "en".into();
    let mut i = e.app.lock();
    assert_eq!(i.language(), Language::English);
    e.app.save(&mut i);
    drop(i);
    assert_eq!(restart(&e).lock().language(), Language::English, "setting kept");
}

#[test]
fn messages_follow_the_language() {
    let m = Message::new("log.invalid").with("defect", Message::new("defect.tooShort"));
    assert_eq!(m.render(Language::French), "log invalide : fichier vide ou trop court");
    assert_eq!(m.render(Language::English), "invalid log: empty or too short file");
    // A code of the server unknown to this version.
    let status = || Message::Text("418".into());
    assert_eq!(Message::new("refusal.from_the_future").with("status", status()).render(Language::English), "unexpected answer from the server (418)");
    // A value that looks like a parameter stays as it is.
    assert_eq!(i18n::translate(Language::English, "main.usage", &[("name", "{name}")]), "Usage: {name} [--background | --version]");
    assert!(i18n::plural(Language::English, "main.rejectedLogs", 1).starts_with("A log"));
    assert!(i18n::plural(Language::French, "main.rejectedLogs", 3).starts_with("3 logs"));
}

/// An old `etat.json` holds sentences: they stay readable. A new one holds codes,
/// which follow the language.
#[test]
fn sentences_of_an_old_settings_file_stay_readable() {
    let d = tempfile::tempdir().unwrap();
    let old = r#"{"logs":{"/x/a.zevtc":{"taille":1,"modif":"2026-12-25T21:00:00Z","etat":"refuse","erreur":"log trop gros (413)","maj":"2026-12-25T21:00:00Z"}}}"#;
    fs::write(d.path().join("etat.json"), old).unwrap();
    let a = App::new(d.path(), channel().0).unwrap();
    {
        let mut i = a.lock();
        assert!(i.alert.is_empty(), "old file rejected");
        let l = i.settings.logs.get_mut("/x/a.zevtc").unwrap();
        assert_eq!(l.error.render(Language::English), "log trop gros (413)");
        let coded = Message::new("refusal.log_too_large").with("status", Message::Text("413".into()));
        let mut other = l.clone();
        other.error = coded;
        i.settings.logs.insert("/x/b.zevtc".into(), other);
        a.save(&mut i);
    }
    let saved = fs::read_to_string(a.file_path("state.json")).unwrap();
    assert!(saved.contains("refusal.log_too_large") && !saved.contains("log too large"), "{saved}");
    let b = App::new(d.path(), channel().0).unwrap();
    let i = b.lock();
    assert_eq!(i.settings.logs["/x/a.zevtc"].error.render(Language::French), "log trop gros (413)");
    assert_eq!(i.settings.logs["/x/b.zevtc"].error.render(Language::English), "log too large (413)");
    assert_eq!(i.settings.logs["/x/b.zevtc"].error.render(Language::French), "log trop gros (413)");
}

#[test]
fn language_setting_reaches_the_port_pages() {
    let e = fixture();
    for (setting, saved, title) in [("en", "en", "Page not found"), ("fr", "fr", "Page introuvable"), ("xx", "", "")] {
        e.app.apply(Action::Language(setting.into()));
        assert_eq!(e.app.lock().settings.language, saved);
        if !saved.is_empty() {
            let (status, page) = request(&e.app, "GET /nothing", HOST);
            assert_eq!(status, 404);
            assert!(page.contains(&format!("<html lang=\"{saved}\">")) && page.contains(title), "{page}");
        }
    }
}
