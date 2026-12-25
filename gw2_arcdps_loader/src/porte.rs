//! Port local où le site envoie la demande d'association. Aucune adresse ne
//! confirme ni ne change quoi que ce soit : tout se passe dans la fenêtre.

use std::io::{self, Read, Write};
use std::net::{Ipv4Addr, Shutdown, TcpListener, TcpStream};
use std::sync::Arc;
use std::sync::atomic::{AtomicUsize, Ordering};
use std::time::{Duration, Instant};

use crate::etat::App;

/// Fixe : le site y envoie le code d'association.
pub const PORT: u16 = 28787;
const HOTE: &str = "127.0.0.1:28787";
const MARQUE: &str = "X-Gw2-Arcdps-Loader";
const MARQUE_ANCIEN: &str = "X-Gw2-Surveillance";
const LIAISONS_MAX: usize = 8;

pub enum Occupant {
    NousMemes,
    Ancien,
    Autre,
}

/// Le port sert aussi de verrou : une seule instance à la fois.
pub fn ouvrir() -> io::Result<TcpListener> {
    TcpListener::bind((Ipv4Addr::LOCALHOST, PORT))
}

pub fn qui_occupe() -> Occupant {
    let demander = || -> io::Result<String> {
        let mut s = TcpStream::connect_timeout(&(Ipv4Addr::LOCALHOST, PORT).into(), Duration::from_secs(2))?;
        s.set_read_timeout(Some(Duration::from_secs(2)))?;
        write!(s, "GET / HTTP/1.1\r\nHost: {HOTE}\r\nConnection: close\r\n\r\n")?;
        let mut brut = Vec::new();
        let _ = s.take(8 << 10).read_to_end(&mut brut);
        Ok(String::from_utf8_lossy(&brut).to_ascii_lowercase())
    };
    match demander() {
        Ok(r) if r.contains(&format!("\r\n{}:", MARQUE.to_ascii_lowercase())) => Occupant::NousMemes,
        Ok(r) if r.contains(&format!("\r\n{}:", MARQUE_ANCIEN.to_ascii_lowercase())) => Occupant::Ancien,
        _ => Occupant::Autre,
    }
}

pub fn servir(ecoute: TcpListener, app: Arc<App>) {
    let liaisons = Arc::new(AtomicUsize::new(0));
    for liaison in ecoute.incoming() {
        let Ok(mut s) = liaison else {
            std::thread::sleep(Duration::from_millis(200));
            continue;
        };
        if liaisons.fetch_add(1, Ordering::SeqCst) >= LIAISONS_MAX {
            liaisons.fetch_sub(1, Ordering::SeqCst);
            continue;
        }
        let (app, liaisons) = (app.clone(), liaisons.clone());
        std::thread::spawn(move || {
            if let Some(tete) = lire_tete(&mut s) {
                let _ = s.write_all(&repondre(&app, &tete));
                let _ = s.shutdown(Shutdown::Write);
            }
            liaisons.fetch_sub(1, Ordering::SeqCst);
        });
    }
}

/// Lit la demande jusqu'à la ligne vide : 16 Ko et 3 s au plus.
fn lire_tete(s: &mut TcpStream) -> Option<String> {
    let fin = Instant::now() + Duration::from_secs(3);
    s.set_write_timeout(Some(Duration::from_secs(3))).ok()?;
    let mut brut = Vec::new();
    let mut bloc = [0; 2048];
    while !brut.windows(4).any(|f| f == b"\r\n\r\n") {
        let reste = fin.checked_duration_since(Instant::now()).filter(|d| !d.is_zero())?;
        s.set_read_timeout(Some(reste)).ok()?;
        let n = s.read(&mut bloc).ok().filter(|n| *n > 0)?;
        brut.extend_from_slice(&bloc[..n]);
        if brut.len() > 16 << 10 {
            return None;
        }
    }
    String::from_utf8(brut).ok()
}

pub fn repondre(app: &Arc<App>, tete: &str) -> Vec<u8> {
    let mut lignes = tete.split("\r\n");
    let mut premiere = lignes.next().unwrap_or("").split(' ');
    let (methode, cible) = (premiere.next().unwrap_or(""), premiere.next().unwrap_or(""));
    let mut hotes = Vec::new();
    let mut usage = "document";
    for (nom, valeur) in lignes.take_while(|l| !l.is_empty()).filter_map(|l| l.split_once(':')) {
        if nom.eq_ignore_ascii_case("host") {
            hotes.push(valeur.trim());
        } else if nom.eq_ignore_ascii_case("sec-fetch-dest") {
            usage = valeur.trim();
        }
    }
    if hotes != [HOTE] {
        return page(421, "Adresse refusée", "Cette adresse n'est pas celle du programme."); // détournement DNS
    }
    if methode != "GET" {
        return page(405, "Méthode refusée", "Cette page ne reçoit aucune commande.");
    }
    let (chemin, parametres) = cible.split_once('?').unwrap_or((cible, ""));
    match chemin {
        "/associer" if usage != "document" => page(403, "Demande refusée", "L'association s'ouvre seulement dans un onglet."),
        "/associer" => {
            let (mut serveur, mut code) = (String::new(), String::new());
            for (nom, valeur) in url::form_urlencoded::parse(parametres.as_bytes()) {
                match nom.as_ref() {
                    "serveur" => serveur = valeur.into_owned(),
                    "code" => code = valeur.into_owned(),
                    _ => {}
                }
            }
            match app.demander_association(&serveur, &code) {
                // Redirection : le code quitte la barre d'adresse et l'historique.
                Ok(()) => reponse(303, "Location: /suite\r\n", ""),
                Err((statut, message)) => page(statut, "Association non commencée", &message),
            }
        }
        "/suite" => page(
            200,
            "Continuez dans la fenêtre de gw2_arcdps_loader",
            "Elle vient de s'ouvrir et demande une confirmation. Si elle n'est pas visible, l'ouvrir depuis son icône, dans la zone de notification. Cet onglet peut être fermé.",
        ),
        "/" => page(200, "gw2_arcdps_loader est lancé", "Les réglages sont dans la fenêtre du programme, à ouvrir depuis son icône ou en le lançant de nouveau."),
        _ => page(404, "Page introuvable", "Il n'y a rien ici."),
    }
}

fn page(statut: u16, titre: &str, texte: &str) -> Vec<u8> {
    let corps = format!(
        "<!doctype html><html lang=\"fr\"><head><meta charset=\"utf-8\"><meta name=\"viewport\" content=\"width=device-width\"><title>gw2_arcdps_loader</title><link rel=\"icon\" href=\"data:,\"><style>body{{margin:0;padding:12vh 16px;background:#0b0e14;color:#e7e9ef;font:16px/1.6 system-ui,sans-serif}}main{{max-width:520px;margin:auto;padding:24px;background:#121722;border:1px solid #242d40;border-radius:12px}}h1{{margin:0 0 12px;font:700 22px/1.3 Georgia,serif;color:#e6c97f}}p{{margin:0}}</style></head><body><main><h1>{titre}</h1><p>{texte}</p></main></body></html>"
    );
    reponse(statut, "Content-Type: text/html; charset=utf-8\r\n", &corps)
}

fn reponse(statut: u16, entetes: &str, corps: &str) -> Vec<u8> {
    let motif = match statut {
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
        "HTTP/1.1 {statut} {motif}\r\n{entetes}Content-Length: {}\r\nConnection: close\r\n{MARQUE}: {}\r\nContent-Security-Policy: default-src 'none'; img-src data:; style-src 'unsafe-inline'; form-action 'none'; base-uri 'none'; frame-ancestors 'none'\r\nX-Frame-Options: DENY\r\nX-Content-Type-Options: nosniff\r\nCross-Origin-Resource-Policy: same-origin\r\nCross-Origin-Opener-Policy: same-origin\r\nReferrer-Policy: no-referrer\r\nCache-Control: no-store\r\n\r\n{corps}",
        corps.len(),
        env!("CARGO_PKG_VERSION"),
    )
    .into_bytes()
}
