//! Local port where the site sends the pairing request. No address
//! confirms or changes anything: everything happens in the window.

use std::io::{self, Read, Write};
use std::net::{Ipv4Addr, Shutdown, TcpListener, TcpStream};
use std::sync::Arc;
use std::sync::atomic::{AtomicUsize, Ordering};
use std::time::{Duration, Instant};

use crate::state::App;

/// Fixed: the site sends the pairing code to it.
pub const PORT: u16 = 28787;
const HOST: &str = "127.0.0.1:28787";
const HEADER: &str = "X-Gw2-Arcdps-Loader";
const MAX_CONNECTIONS: usize = 8;

pub enum PortOwner {
    Ourselves,
    Other,
}

/// The port is also a lock: a single instance at a time.
pub fn open() -> io::Result<TcpListener> {
    TcpListener::bind((Ipv4Addr::LOCALHOST, PORT))
}

pub fn port_owner() -> PortOwner {
    let ask = || -> io::Result<String> {
        let mut s = TcpStream::connect_timeout(&(Ipv4Addr::LOCALHOST, PORT).into(), Duration::from_secs(2))?;
        s.set_read_timeout(Some(Duration::from_secs(2)))?;
        write!(s, "GET / HTTP/1.1\r\nHost: {HOST}\r\nConnection: close\r\n\r\n")?;
        let mut raw = Vec::new();
        let _ = s.take(8 << 10).read_to_end(&mut raw);
        Ok(String::from_utf8_lossy(&raw).to_ascii_lowercase())
    };
    match ask() {
        Ok(r) if r.contains(&format!("\r\n{}:", HEADER.to_ascii_lowercase())) => PortOwner::Ourselves,
        _ => PortOwner::Other,
    }
}

pub fn serve(listener: TcpListener, app: Arc<App>) {
    let connections = Arc::new(AtomicUsize::new(0));
    for connection in listener.incoming() {
        let Ok(mut s) = connection else {
            std::thread::sleep(Duration::from_millis(200));
            continue;
        };
        if connections.fetch_add(1, Ordering::SeqCst) >= MAX_CONNECTIONS {
            connections.fetch_sub(1, Ordering::SeqCst);
            continue;
        }
        let (app, connections) = (app.clone(), connections.clone());
        std::thread::spawn(move || {
            if let Some(head) = read_head(&mut s) {
                let _ = s.write_all(&respond(&app, &head));
                let _ = s.shutdown(Shutdown::Write);
            }
            connections.fetch_sub(1, Ordering::SeqCst);
        });
    }
}

/// Reads the request up to the empty line: 16 KB and 3 s at most.
fn read_head(s: &mut TcpStream) -> Option<String> {
    let deadline = Instant::now() + Duration::from_secs(3);
    s.set_write_timeout(Some(Duration::from_secs(3))).ok()?;
    let mut raw = Vec::new();
    let mut chunk = [0; 2048];
    while !raw.windows(4).any(|f| f == b"\r\n\r\n") {
        let remaining = deadline.checked_duration_since(Instant::now()).filter(|d| !d.is_zero())?;
        s.set_read_timeout(Some(remaining)).ok()?;
        let n = s.read(&mut chunk).ok().filter(|n| *n > 0)?;
        raw.extend_from_slice(&chunk[..n]);
        if raw.len() > 16 << 10 {
            return None;
        }
    }
    String::from_utf8(raw).ok()
}

pub fn respond(app: &Arc<App>, head: &str) -> Vec<u8> {
    let mut lines = head.split("\r\n");
    let mut first = lines.next().unwrap_or("").split(' ');
    let (method, target) = (first.next().unwrap_or(""), first.next().unwrap_or(""));
    let mut hosts = Vec::new();
    let mut destination = "document";
    for (name, value) in lines.take_while(|l| !l.is_empty()).filter_map(|l| l.split_once(':')) {
        if name.eq_ignore_ascii_case("host") {
            hosts.push(value.trim());
        } else if name.eq_ignore_ascii_case("sec-fetch-dest") {
            destination = value.trim();
        }
    }
    if hosts != [HOST] {
        return page(421, "Adresse refusée", "Cette adresse n'est pas celle du programme."); // DNS rebinding
    }
    if method != "GET" {
        return page(405, "Méthode refusée", "Cette page ne reçoit aucune commande.");
    }
    let (path, params) = target.split_once('?').unwrap_or((target, ""));
    match path {
        "/pair" if destination != "document" => page(403, "Demande refusée", "L'association s'ouvre seulement dans un onglet."),
        "/pair" => {
            let (mut server, mut code) = (String::new(), String::new());
            for (name, value) in url::form_urlencoded::parse(params.as_bytes()) {
                match name.as_ref() {
                    "server" => server = value.into_owned(),
                    "code" => code = value.into_owned(),
                    _ => {}
                }
            }
            match app.request_pairing(&server, &code) {
                // Redirect: the code leaves the address bar and the history.
                Ok(()) => response(303, "Location: /next\r\n", ""),
                Err((status, message)) => {
                    let language = app.lock().language();
                    page(status, "Association non commencée", &message.render(language))
                }
            }
        }
        "/next" => page(
            200,
            "Continuez dans la fenêtre de gw2_arcdps_loader",
            "Elle vient de s'ouvrir et demande une confirmation. Si elle n'est pas visible, l'ouvrir depuis son icône, dans la zone de notification. Cet onglet peut être fermé.",
        ),
        "/" => page(200, "gw2_arcdps_loader est lancé", "Les réglages sont dans la fenêtre du programme, à ouvrir depuis son icône ou en le lançant de nouveau."),
        _ => page(404, "Page introuvable", "Il n'y a rien ici."),
    }
}

fn page(status: u16, title: &str, text: &str) -> Vec<u8> {
    let body = format!(
        "<!doctype html><html lang=\"fr\"><head><meta charset=\"utf-8\"><meta name=\"viewport\" content=\"width=device-width\"><title>gw2_arcdps_loader</title><link rel=\"icon\" href=\"data:,\"><style>body{{margin:0;padding:12vh 16px;background:#0b0e14;color:#e7e9ef;font:16px/1.6 system-ui,sans-serif}}main{{max-width:520px;margin:auto;padding:24px;background:#121722;border:1px solid #242d40;border-radius:12px}}h1{{margin:0 0 12px;font:700 22px/1.3 Georgia,serif;color:#e6c97f}}p{{margin:0}}</style></head><body><main><h1>{title}</h1><p>{text}</p></main></body></html>"
    );
    response(status, "Content-Type: text/html; charset=utf-8\r\n", &body)
}

fn response(status: u16, headers: &str, body: &str) -> Vec<u8> {
    let reason = match status {
        200 => "OK",
        303 => "See Other",
        400 => "Bad Request",
        403 => "Forbidden",
        404 => "Not Found",
        405 => "Method Not Allowed",
        409 => "Conflict",
        421 => "Misdirected Request",
        _ => "Too Many Requests",
    };
    format!(
        "HTTP/1.1 {status} {reason}\r\n{headers}Content-Length: {}\r\nConnection: close\r\n{HEADER}: {}\r\nContent-Security-Policy: default-src 'none'; img-src data:; style-src 'unsafe-inline'; form-action 'none'; base-uri 'none'; frame-ancestors 'none'\r\nX-Frame-Options: DENY\r\nX-Content-Type-Options: nosniff\r\nCross-Origin-Resource-Policy: same-origin\r\nCross-Origin-Opener-Policy: same-origin\r\nReferrer-Policy: no-referrer\r\nCache-Control: no-store\r\n\r\n{body}",
        body.len(),
        env!("CARGO_PKG_VERSION"),
    )
    .into_bytes()
}
