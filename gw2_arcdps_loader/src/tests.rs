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

use crate::archive::{Erreur, verifier};
use crate::association::{Avancement, nom_appareil};
use crate::client::lire_serveur;
use crate::etat::{App, Date, Etape, Etat, Interne, Ordre, ServerWait, Statut, reprendre_ancien};
use crate::porte::repondre;
use crate::tube::{Action, describe_wait};

fn archive(fichiers: &[(&str, &[u8])]) -> Vec<u8> {
    let mut z = zip::ZipWriter::new(Cursor::new(Vec::new()));
    for (nom, contenu) in fichiers {
        z.start_file(*nom, SimpleFileOptions::default()).unwrap();
        z.write_all(contenu).unwrap();
    }
    z.finish().unwrap().into_inner()
}

fn zevtc(contenu: &str) -> Vec<u8> {
    archive(&[("log.evtc", format!("EVTC20260101{contenu}").as_bytes())])
}

struct Essai {
    app: Arc<App>,
    ordres: Receiver<Ordre>,
    logs: PathBuf,
    _config: TempDir,
    _logs: TempDir,
}

fn essai() -> Essai {
    let (config, dossier) = (tempfile::tempdir().unwrap(), tempfile::tempdir().unwrap());
    let (envoi, ordres) = channel();
    let app = Arc::new(App::nouvelle(config.path(), envoi).unwrap());
    let logs = dunce::canonicalize(dossier.path()).unwrap();
    app.verrou().etat.dossier = logs.to_str().unwrap().into();
    Essai { app, ordres, logs, _config: config, _logs: dossier }
}

impl Essai {
    fn ecrire(&self, nom: &str, contenu: &[u8]) -> String {
        let p = nom.split('/').fold(self.logs.clone(), |p, n| p.join(n));
        fs::create_dir_all(p.parent().unwrap()).unwrap();
        fs::write(&p, contenu).unwrap();
        p.to_str().unwrap().into()
    }
    /// Simule des passages successifs, sans attendre.
    fn passer(&self, debut: Date, secondes: &[i64]) {
        for s in secondes {
            self.app.parcourir(debut + SignedDuration::from_secs(*s));
        }
    }
    fn etape(&self, chemin: &str) -> Option<Etape> {
        self.app.verrou().etat.logs.get(chemin).map(|l| l.etat)
    }
    fn suivi(&self, chemin: &str) -> String {
        self.app.verrou().etat.logs[chemin].suivi.clone()
    }
    fn choisir(&self, chemin: &Path, anciens: bool) {
        self.app.proposer_dossier(chemin.to_str().unwrap());
        let id = self.app.verrou().choix.as_ref().unwrap().id;
        self.app.confirmer_dossier(id, anciens);
    }
}

#[test]
fn controle_des_archives() {
    let d = tempfile::tempdir().unwrap();
    let p = d.path().join("x");
    let juger = |contenu: &[u8], max: u64| {
        fs::write(&p, contenu).unwrap();
        match verifier(&p, max) {
            Ok(()) => "",
            Err(Erreur::Invalide(r)) => r,
            Err(Erreur::Lecture(e)) => panic!("{e}"),
        }
    };
    let bon = zevtc(&"abc".repeat(1000));
    assert_eq!(juger(&bon, 1 << 20), "");
    assert_eq!(juger(b"EVTC20260101", 1 << 20), "");
    assert_eq!(juger(b"EVTC20260101", 5), "contenu trop gros");
    assert_eq!(juger(b"", 100), "fichier vide ou trop court");
    assert_eq!(juger(b"bonjour", 100), "ni .zevtc ni .evtc");
    assert_eq!(juger(&bon[..bon.len() / 2], 1 << 20), "archive illisible ou incomplète");
    assert_eq!(juger(&archive(&[("a", b"EVTC1"), ("b", b"EVTC2")]), 100), "l'archive doit contenir un seul fichier");
    assert_eq!(juger(&archive(&[("a", b"autre chose")]), 100), "l'archive ne contient pas de log arcdps");
    // Limite exacte : 12 octets d'en-tête et 3000 de contenu.
    assert_eq!(juger(&bon, 3012), "");
    assert_eq!(juger(&bon, 3011), "contenu décompressé trop gros");
    let mut abime = bon.clone();
    abime[60] ^= 0xff;
    assert!(["archive abîmée", "l'archive ne contient pas de log arcdps"].contains(&juger(&abime, 1 << 20)));
    assert!(matches!(verifier(&d.path().join("absent"), 100), Err(Erreur::Lecture(_))));
}

#[test]
fn ecriture_progressive() {
    let e = essai();
    let (entier, t0) = (zevtc("aaaa"), Timestamp::now());
    let c = e.ecrire("Boss (1)/a.zevtc", &entier[..20]);
    e.passer(t0, &[0, 10, 20]);
    assert_eq!(e.etape(&c), None, "incomplet");
    e.ecrire("Boss (1)/a.zevtc", &entier);
    e.passer(t0, &[30, 33]);
    assert_eq!(e.etape(&c), None, "trop récent");
    e.passer(t0, &[36]);
    assert_eq!(e.etape(&c), Some(Etape::Attente));
    assert_eq!(fs::read(&c).unwrap(), entier, "fichier touché");
}

#[test]
fn incomplet_abandonne_puis_repris() {
    let e = essai();
    let (entier, t0) = (zevtc("aaaa"), Timestamp::now());
    let c = e.ecrire("a.zevtc", &entier[..20]);
    e.passer(t0, &[0, 10, 601]);
    assert_eq!(e.etape(&c), Some(Etape::Refuse));
    assert_eq!(e.app.verrou().refus_a_dire, 1);
    e.ecrire("a.zevtc", &entier);
    e.passer(t0, &[700, 710]);
    assert_eq!(e.etape(&c), Some(Etape::Attente), "complété");
}

#[test]
fn evtc_non_compresse() {
    let e = essai();
    let t0 = Timestamp::now();
    let brut = e.ecrire("a.evtc", b"EVTC20260101aaaa");
    let seul = e.ecrire("b.evtc", b"EVTC20260101bbbb");
    e.passer(t0, &[0, 10]);
    let compresse = e.ecrire("a.zevtc", &zevtc("aaaa"));
    e.passer(t0, &[20, 30, 70]);
    assert_eq!(e.etape(&brut), None, ".evtc compressé ensuite");
    assert_eq!(e.etape(&compresse), Some(Etape::Attente));
    assert_eq!(e.etape(&seul), Some(Etape::Attente), ".evtc seul");
}

#[test]
fn doublons() {
    let e = essai();
    let z = zevtc("x");
    let c1 = e.ecrire("1.zevtc", &z);
    e.passer(Timestamp::now(), &[0, 10]);
    let c2 = e.ecrire("2.zevtc", &z);
    e.passer(Timestamp::now(), &[0, 10]);
    assert_eq!((e.etape(&c1), e.suivi(&c2).as_str()), (Some(Etape::Attente), "duplicate"));
    // Une date qui change seule ne relance rien.
    e.app.verrou().etat.logs.get_mut(&c1).unwrap().etat = Etape::Envoye;
    fs::File::options().write(true).open(&c1).unwrap().set_modified(SystemTime::now() + Duration::from_secs(3600)).unwrap();
    e.passer(Timestamp::now(), &[0, 10]);
    assert_eq!(e.etape(&c1), Some(Etape::Envoye), "date changée");
}

#[cfg(unix)]
#[test]
fn lien_vers_le_dossier() {
    let e = essai();
    let lien = e._config.path().join("lien");
    std::os::unix::fs::symlink(&e.logs, &lien).unwrap();
    e.app.verrou().etat.dossier = lien.to_str().unwrap().into();
    let c = e.ecrire("a.zevtc", &zevtc("x"));
    e.passer(Timestamp::now(), &[0, 10]);
    assert_eq!(e.etape(&c), Some(Etape::Attente));
}

#[test]
fn dossier_disparu() {
    let e = essai();
    let c = e.ecrire("logs/a.zevtc", &zevtc("x"));
    let d = e.logs.join("logs");
    e.app.verrou().etat.dossier = d.to_str().unwrap().into();
    e.passer(Timestamp::now(), &[0, 10]);
    fs::rename(&d, e.logs.join("parti")).unwrap();
    e.passer(Timestamp::now(), &[0]);
    assert!(!e.app.verrou().lecture.is_empty(), "un disque absent doit être signalé");
    assert_eq!(e.etape(&c), Some(Etape::Attente), "sans rien perdre");
}

#[test]
fn anciens_logs_et_choix_du_dossier() {
    let e = essai();
    e.app.verrou().etat.dossier.clear();
    let vieux = e.ecrire("vieux.zevtc", &zevtc("v"));
    e.passer(Timestamp::now(), &[0, 10]);
    assert!(e.app.verrou().etat.logs.is_empty(), "rien n'est lu avant confirmation");
    e.choisir(&e.logs, false);
    let neuf = e.ecrire("neuf.zevtc", &zevtc("n"));
    e.passer(Timestamp::now(), &[0, 10]);
    assert_eq!((e.etape(&vieux), e.etape(&neuf)), (Some(Etape::Ignore), Some(Etape::Attente)));
    e.choisir(&e.logs, true);
    e.passer(Timestamp::now(), &[0, 10]);
    assert_eq!(e.etape(&vieux), Some(Etape::Attente), "demandé ensuite");

    let racine = e.logs.ancestors().last().unwrap().to_str().unwrap().to_owned();
    let maison = std::env::home_dir().filter(|m| m.is_dir()).map_or(racine.clone(), |m| m.to_str().unwrap().into());
    for mauvais in [racine, maison, "relatif".into(), e.logs.join("absent").to_str().unwrap().into(), neuf] {
        e.app.proposer_dossier(&mauvais);
        let id = e.app.verrou().choix.as_ref().map(|c| (c.id, c.erreur.clone())).unwrap();
        assert!(!id.1.is_empty(), "{mauvais} accepté");
        e.app.confirmer_dossier(id.0, false);
        assert_eq!(e.app.verrou().etat.dossier, e.logs.to_str().unwrap());
    }
    // Un numéro périmé ne confirme rien.
    e.app.proposer_dossier(e.logs.to_str().unwrap());
    e.app.confirmer_dossier(1, false);
    assert!(e.app.verrou().choix.is_some());
}

#[derive(Default)]
struct Faux {
    code: u16,
    error: String, // error code of the answer to an upload
    entetes: String,
    early: bool, // uploads are answered before their body is read, as the server does
    tracking: Option<(u16, &'static str)>,
    pairing_error: String, // error code of the answer to a pairing exchange
    compte: String,
    recus: Vec<(String, Vec<u8>)>, // « POST /chemin », corps
    entetes_recus: Vec<String>,
}

/// Répond ce qu'on lui dit et garde les demandes.
fn faux_serveur() -> (String, Arc<Mutex<Faux>>) {
    let ecoute = TcpListener::bind("127.0.0.1:0").unwrap();
    let adresse = format!("http://{}", ecoute.local_addr().unwrap());
    let faux = Arc::new(Mutex::new(Faux { code: 202, compte: "Essai.1234".into(), ..Default::default() }));
    let f = faux.clone();
    std::thread::spawn(move || {
        for s in ecoute.incoming() {
            let mut s = s.unwrap();
            let mut brut = Vec::new();
            let mut o = [0];
            while !brut.ends_with(b"\r\n\r\n") {
                if s.read(&mut o).unwrap_or(0) == 0 {
                    break;
                }
                brut.push(o[0]);
            }
            let tete = String::from_utf8(brut).unwrap();
            let taille = tete.lines().find_map(|l| l.to_ascii_lowercase().strip_prefix("content-length:").map(|v| v.trim().parse().unwrap())).unwrap_or(0);
            let demande = tete.split(" HTTP/").next().unwrap_or("").to_owned();
            let early = f.lock().unwrap().early && demande == "POST /api/logs";
            let mut corps = vec![0; if early { 0 } else { taille }];
            if !early {
                if tete.to_ascii_lowercase().contains("expect: 100-continue") {
                    s.write_all(b"HTTP/1.1 100 Continue\r\n\r\n").unwrap();
                }
                s.read_exact(&mut corps).unwrap();
            }
            let mut f = f.lock().unwrap();
            f.recus.push((demande.clone(), corps));
            f.entetes_recus.push(tete.clone());
            let (code, rep) = match demande.as_str() {
                "POST /api/logs" if !tete.contains("Bearer secret-jeton") => (401, json!({ "code": "invalid_token" })),
                "POST /api/logs" if !f.error.is_empty() => (f.code, json!({ "code": f.error, "message": "in English" })),
                "POST /api/logs" => (f.code, json!({ "id": 7, "status": "pending", "duplicate": f.code == 200 })),
                "GET /api/logs/7" if f.tracking.is_some() => f.tracking.map(|(code, error)| (code, json!({ "code": error }))).unwrap(),
                "GET /api/logs/7" => (200, json!({ "status": "done" })),
                "POST /api/pairings/preview" => (200, json!({ "account_name": f.compte })),
                "POST /api/pairings/exchange" if !f.pairing_error.is_empty() => (409, json!({ "code": f.pairing_error })),
                "POST /api/pairings/exchange" => (201, json!({ "token": "secret-jeton", "account_name": f.compte, "expires_at": "2027-01-01T00:00:00Z" })),
                _ => (404, json!({})),
            };
            let rep = rep.to_string();
            let _ = write!(s, "HTTP/1.1 {code} X\r\n{}Content-Length: {}\r\nConnection: close\r\n\r\n{rep}", f.entetes, rep.len());
            if early {
                let _ = s.shutdown(std::net::Shutdown::Write);
                let mut rest = Vec::new();
                let _ = s.read_to_end(&mut rest);
                f.recus.last_mut().unwrap().1 = rest; // what the client sent in spite of the refusal
            }
        }
    });
    (adresse, faux)
}

fn pret(serveur: &str) -> (Essai, String) {
    let e = essai();
    let c = e.ecrire("a.zevtc", &zevtc("x"));
    e.passer(Timestamp::now(), &[0, 10]);
    let mut i = e.app.verrou();
    i.etat.serveur = serveur.into();
    i.jeton = "secret-jeton".into();
    drop(i);
    (e, c)
}

#[test]
fn envoi_et_suivi() {
    let (serveur, faux) = faux_serveur();
    let (e, c) = pret(&serveur);
    assert!(e.app.envoyer_un() && !e.app.envoyer_un());
    {
        let f = faux.lock().unwrap();
        assert_eq!(f.recus.len(), 1);
        assert_eq!(f.recus[0].1, fs::read(&c).unwrap(), "log envoyé tel quel");
        assert!(!f.entetes_recus[0].contains("a.zevtc"));
    }
    assert!(e.app.suivre_un());
    assert_eq!(e.suivi(&c), "done");
    // Redémarrage : rien ne repart.
    let b = App::nouvelle(&e.app.dossier, channel().0).unwrap();
    b.verrou().jeton = "secret-jeton".into();
    b.parcourir(Timestamp::now());
    b.parcourir(Timestamp::now() + SignedDuration::from_secs(10));
    assert!(!b.envoyer_un(), "log renvoyé après redémarrage");
}

#[test]
fn refus_du_serveur() {
    for (code, etape, garde) in [
        (422, Etape::Refuse, true),
        (413, Etape::Refuse, true),
        (401, Etape::Attente, false),
        (429, Etape::Attente, true),
        (500, Etape::Attente, true),
        (302, Etape::Attente, true),
    ] {
        let (serveur, faux) = faux_serveur();
        {
            let mut f = faux.lock().unwrap();
            f.code = code;
            f.entetes = format!("Retry-After: 120\r\nLocation: {serveur}/ailleurs\r\n");
        }
        let (e, c) = pret(&serveur);
        e.app.garder_jeton("secret-jeton").unwrap();
        e.app.envoyer_un();
        assert_eq!(e.etape(&c), Some(etape), "{code}");
        assert!(!e.app.envoyer_un(), "{code} : nouvel essai immédiat");
        assert_eq!(faux.lock().unwrap().recus.len(), 1, "{code}");
        let mut i = e.app.verrou();
        assert_eq!((!i.jeton.is_empty(), e.app.fichier("jeton").exists()), (garde, garde), "{code}");
        assert_eq!(i.a_notifier.drain(..).count(), usize::from(code == 401), "{code} : notification");
        assert_eq!(i.refus_a_dire, u32::from(etape == Etape::Refuse), "{code}");
        if code == 429 {
            assert!(i.etat.server_wait.as_ref().unwrap().until.duration_since(Timestamp::now()) > SignedDuration::from_secs(110), "Retry-After ignoré");
        }
    }
}

/// Restarts the program on the same settings.
fn restart(e: &Essai) -> App {
    App::nouvelle(&e.app.dossier, channel().0).unwrap()
}

#[test]
fn temporary_refusals_wait_and_keep_the_log() {
    for (code, error, seconds, text) in [
        (429, "upload_quota_exceeded", 86_400, "sur 24 heures"),
        (429, "account_queue_full", 300, "de ce compte"),
        (503, "queue_full", 300, "trop de logs à convertir"),
        (503, "storage_full", 1800, "assez de place"),
        (429, "rate_limited", 60, "ralentir"),
    ] {
        let (server, fake) = faux_serveur();
        {
            let mut f = fake.lock().unwrap();
            (f.code, f.error, f.entetes) = (code, error.into(), format!("Retry-After: {seconds}\r\n"));
        }
        let (e, path) = pret(&server);
        e.app.garder_jeton("secret-jeton").unwrap();
        assert!(e.app.envoyer_un() && !e.app.envoyer_un(), "{error}");
        e.app.agir(Action::Reessayer);
        assert!(!e.app.envoyer_un(), "{error}: the button must not shorten the wait of the server");
        {
            let i = e.app.verrou();
            let l = &i.etat.logs[&path];
            assert_eq!((l.etat, l.essais, l.erreur.as_str(), l.reprise, i.echecs), (Etape::Attente, 0, "", None, 0), "{error}");
            assert_eq!((i.statut(), i.refus_a_dire, i.a_notifier.len()), (Statut::Actif, 0, 0), "{error}");
            let wait = i.server_wait(Timestamp::now()).unwrap();
            let left = wait.until.duration_since(Timestamp::now()).as_secs();
            assert!((seconds - 5..=seconds).contains(&left), "{error}: {left}");
            let shown = describe_wait(wait);
            assert!(shown.contains(text) && !shown.contains("{time}"), "{shown}");
        }

        // The wait survives a restart, then the log leaves.
        let b = restart(&e);
        assert!(!b.envoyer_un(), "{error}: wait forgotten by the restart");
        assert_eq!(fake.lock().unwrap().recus.len(), 1, "{error}");
        fake.lock().unwrap().error.clear();
        fake.lock().unwrap().code = 202;
        b.verrou().etat.server_wait.as_mut().unwrap().until = Timestamp::now();
        assert!(b.envoyer_un(), "{error}");
        let i = b.verrou();
        assert_eq!(i.etat.logs[&path].etat, Etape::Envoye, "{error}");
        assert!(i.etat.server_wait.is_none());
    }
}

/// Real time: nothing before the end of the wait, then the log leaves by itself.
#[test]
fn retry_after_of_a_503_is_really_waited() {
    let (server, fake) = faux_serveur();
    {
        let mut f = fake.lock().unwrap();
        (f.code, f.error, f.entetes, f.early) = (503, "storage_full".into(), "Retry-After: 2\r\n".into(), true);
    }
    let (e, path) = pret(&server);
    let start = Instant::now();
    assert!(e.app.envoyer_un());
    {
        let mut f = fake.lock().unwrap();
        assert!(f.recus[0].1.is_empty(), "the log was sent in spite of the refusal");
        (f.code, f.early) = (202, false);
        f.error.clear();
    }
    while !e.app.envoyer_un() {
        assert!(start.elapsed() < Duration::from_secs(10), "never sent again");
        std::thread::sleep(Duration::from_millis(20));
    }
    assert!(start.elapsed() >= Duration::from_secs(2), "sent after {:?}", start.elapsed());
    assert_eq!(e.etape(&path), Some(Etape::Envoye));
    assert_eq!(fake.lock().unwrap().recus[1].1, fs::read(&path).unwrap());
}

/// The clock of the PC was set back: the wait must not last for years.
#[test]
fn wait_too_far_away_is_ignored() {
    let (server, _fake) = faux_serveur();
    let (e, _) = pret(&server);
    e.app.verrou().etat.server_wait = Some(ServerWait { until: Timestamp::now() + SignedDuration::from_hours(48), code: "queue_full".into() });
    assert!(e.app.envoyer_un());
}

fn pair(e: &Essai, server: &str, code: &str) {
    oublier_repit(e);
    assert_eq!(demander(&e.app, &lien(server, code), HOTE).0, 303);
    let id = attendre_apercu(e);
    e.app.confirmer_association(id, "PC", true);
}

#[test]
fn blocked_account_stops_everything_until_paired_again() {
    let (server, fake) = faux_serveur();
    let (e, first) = pret(&server);
    e.app.verrou().etat.compte = "Essai.1234".into();
    e.app.garder_jeton("secret-jeton").unwrap();
    let second = e.ecrire("b.zevtc", &zevtc("y"));
    e.passer(Timestamp::now(), &[0, 10]);
    {
        let mut f = fake.lock().unwrap();
        (f.code, f.error, f.early) = (403, "account_blocked".into(), true);
    }
    assert!(e.app.envoyer_un());
    e.app.agir(Action::Reessayer);
    assert!(!e.app.envoyer_un() && !e.app.suivre_un());
    assert!(!e.app.fichier("jeton").exists());
    {
        let mut i = e.app.verrou();
        assert_eq!(i.a_notifier.drain(..).count(), 1, "said once");
        assert_eq!((i.statut(), i.refus_a_dire), (Statut::Probleme, 0));
        assert!(i.resume().starts_with("Compte bloqué"));
    }
    let b = restart(&e);
    assert!(!b.envoyer_un(), "sent after a restart");
    assert!(b.verrou().resume().starts_with("Compte bloqué"));
    assert_eq!(fake.lock().unwrap().recus.len(), 1, "one refusal is enough");
    assert_eq!((e.etape(&first), e.etape(&second)), (Some(Etape::Attente), Some(Etape::Attente)), "logs lost");

    // Unblocked: associating again is enough.
    {
        let mut f = fake.lock().unwrap();
        (f.code, f.early) = (202, false);
        f.error.clear();
    }
    pair(&e, &server, "new-code");
    assert!(!e.app.verrou().etat.blocked);
    assert!(e.app.envoyer_un() && e.app.envoyer_un() && !e.app.envoyer_un());
    assert_eq!((e.etape(&first), e.etape(&second)), (Some(Etape::Envoye), Some(Etape::Envoye)));
}

#[test]
fn blocked_account_seen_while_following_a_conversion() {
    let (server, fake) = faux_serveur();
    let (e, path) = pret(&server);
    assert!(e.app.envoyer_un());
    fake.lock().unwrap().tracking = Some((503, "database_unavailable"));
    fake.lock().unwrap().entetes = "Retry-After: 900\r\n".into();
    assert!(e.app.suivre_un() && !e.app.suivre_un());
    let left = e.app.verrou().etat.logs[&path].reprise.unwrap().duration_since(Timestamp::now());
    assert!(left > SignedDuration::from_secs(890), "Retry-After ignored: {left}");
    e.app.verrou().etat.logs.get_mut(&path).unwrap().reprise = None;
    fake.lock().unwrap().tracking = Some((403, "account_blocked"));
    assert!(e.app.suivre_un() && !e.app.suivre_un());
    assert_eq!(e.suivi(&path), "pending", "still to be followed once unblocked");
    let i = e.app.verrou();
    assert!(i.etat.blocked && i.jeton.is_empty());
}

#[test]
fn too_many_devices() {
    let (server, fake) = faux_serveur();
    let e = essai();
    fake.lock().unwrap().pairing_error = "device_limit_reached".into();
    pair(&e, &server, "code");
    let Some(Avancement::Erreur(text)) = avancement(&e) else { panic!("{:?}", avancement(&e)) };
    assert!(text.contains("nombre maximal de PC") && text.contains("révoquer"), "{text}");
    assert!(e.app.verrou().jeton.is_empty());
    // A device was revoked: the same code still works.
    fake.lock().unwrap().pairing_error.clear();
    pair(&e, &server, "code");
    assert_eq!(e.app.verrou().jeton, "secret-jeton");
}

#[test]
fn refusal_messages() {
    for (code, error, text, kept) in [
        (422, "invalid_log", "log invalide (422)", true),
        (413, "log_too_large", "log trop gros (413)", true),
        (403, "account_not_verified", "l'envoi de logs demande un compte vérifié (403)", true),
        (500, "internal_error", "erreur interne (500)", true),
        (418, "from_the_future", "réponse inattendue du serveur (418)", true),
        // Loses the association, like a blocked account.
        (403, "insufficient_scope", "", false),
    ] {
        let (serveur, faux) = faux_serveur();
        {
            let mut f = faux.lock().unwrap();
            f.code = code;
            f.error = error.into();
        }
        let (e, c) = pret(&serveur);
        e.app.envoyer_un();
        let i = e.app.verrou();
        assert_eq!(i.etat.logs[&c].erreur, text, "{error}");
        assert_eq!(!i.jeton.is_empty(), kept, "{error}");
    }
}

#[test]
fn serveur_absent_et_pause() {
    let libre = TcpListener::bind("127.0.0.1:0").unwrap().local_addr().unwrap();
    let (e, c) = pret(&format!("http://{libre}"));
    e.app.agir(Action::Pause(true));
    assert!(!e.app.envoyer_un(), "envoi pendant la pause");
    assert_eq!(e.app.verrou().statut(), Statut::Pause);
    e.app.agir(Action::Pause(false));
    assert!(e.app.envoyer_un());
    assert_eq!(e.etape(&c), Some(Etape::Attente));
    assert!(!e.app.envoyer_un(), "sans attendre");
    assert!(e.app.verrou().liaison.contains("le serveur ne répond pas"));
    e.app.agir(Action::Reessayer);
    assert!(e.app.envoyer_un(), "« Réessayer » doit lever l'attente");
}

#[test]
fn delais_croissants() {
    use crate::envoi::delai;
    assert!((5000..=6000).contains(&delai(1).as_millis()));
    assert!((10_000..=12_000).contains(&delai(2).as_millis()));
    assert!((600_000..=720_000).contains(&delai(500).as_millis()));
}

#[test]
fn adresses_de_serveur() {
    for (bon, voulu) in [
        ("https://logs.exemple.fr", "https://logs.exemple.fr"),
        ("http://127.0.0.1:8787", "http://127.0.0.1:8787"),
        ("http://localhost:8787", "http://localhost:8787"),
        ("https://exemple.fr/historique/", "https://exemple.fr/historique"),
    ] {
        assert_eq!(lire_serveur(bon), Ok(voulu.into()));
    }
    for mauvais in [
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
        assert!(lire_serveur(mauvais).is_err(), "{mauvais} accepté");
    }
}

fn demander(app: &Arc<App>, ligne: &str, entetes: &str) -> (u16, String) {
    let r = String::from_utf8(repondre(app, &format!("{ligne} HTTP/1.1\r\n{entetes}\r\n"))).unwrap();
    (r.split(' ').nth(1).unwrap().parse().unwrap(), r)
}

const HOTE: &str = "Host: 127.0.0.1:28787\r\n";

fn lien(serveur: &str, code: &str) -> String {
    format!("GET /pair?{}", url::form_urlencoded::Serializer::new(String::new()).append_pair("server", serveur).append_pair("code", code).finish())
}

fn avancement(e: &Essai) -> Option<Avancement> {
    e.app.verrou().demande.as_ref().map(|d| d.avancement.clone())
}

fn attendre_apercu(e: &Essai) -> u64 {
    for _ in 0..300 {
        if avancement(e) != Some(Avancement::Apercu) {
            break;
        }
        std::thread::sleep(Duration::from_millis(10));
    }
    e.app.verrou().demande.as_ref().unwrap().id
}

fn oublier_repit(e: &Essai) {
    e.app.verrou().derniere_demande = None;
}

#[test]
fn association() {
    let (serveur, faux) = faux_serveur();
    let e = essai();
    let (code, rep) = demander(&e.app, &lien(&serveur, "code-secret"), HOTE);
    assert_eq!(code, 303);
    assert!(rep.contains("Location: /next\r\n") && !rep.contains("code-secret"));
    assert!(matches!(e.ordres.try_recv(), Ok(Ordre::Ouvrir)));
    let id = attendre_apercu(&e);
    assert_eq!(avancement(&e), Some(Avancement::Prete { compte: "Essai.1234".into() }));
    assert!(e.app.verrou().jeton.is_empty(), "rien avant la confirmation");

    // Une autre demande ne prend pas la place, et n'ouvre pas de fenêtre.
    assert_eq!(demander(&e.app, &lien("https://pirate.exemple", "x"), HOTE).0, 409);
    assert_eq!(demander(&e.app, &lien(&serveur, "code-secret"), HOTE).0, 303, "page rechargée");
    assert!(e.ordres.try_recv().is_err());
    e.app.confirmer_association(id + 1, "PC", false);
    assert!(e.app.verrou().jeton.is_empty(), "numéro d'une autre demande");

    e.app.confirmer_association(id, "  Mon\u{202e}\nPC ", false);
    assert_eq!(e.app.verrou().jeton, "secret-jeton");
    assert!(avancement(&e).is_none());
    let corps = String::from_utf8(faux.lock().unwrap().recus.last().unwrap().1.clone()).unwrap();
    assert!(corps.contains("\"MonPC\""), "{corps}");
    #[cfg(unix)]
    assert_eq!(std::os::unix::fs::PermissionsExt::mode(&fs::metadata(e.app.fichier("jeton")).unwrap().permissions()) & 0o777, 0o600);
    assert_eq!(App::nouvelle(&e.app.dossier, channel().0).unwrap().verrou().jeton, "secret-jeton", "jeton relu");
    assert!(!fs::read_to_string(e.app.fichier("etat.json")).unwrap().contains("secret-jeton"));

    // Demandes en série : refusées. Puis un autre compte : confirmation renforcée.
    assert_eq!(demander(&e.app, &lien(&serveur, "code2"), HOTE).0, 429);
    faux.lock().unwrap().compte = "Autre.5678".into();
    oublier_repit(&e);
    assert_eq!(demander(&e.app, &lien(&serveur, "code2"), HOTE).0, 303);
    let id = attendre_apercu(&e);
    e.app.confirmer_association(id, "PC", false);
    assert_eq!(e.app.verrou().etat.compte, "Essai.1234", "changement sans case cochée");
    e.app.confirmer_association(id, "PC", true);
    assert_eq!(e.app.verrou().etat.compte, "Autre.5678");

    // Demande expirée, puis annulée.
    oublier_repit(&e);
    demander(&e.app, &lien(&serveur, "code3"), HOTE);
    let id = attendre_apercu(&e);
    e.app.verrou().demande.as_mut().unwrap().fin = Instant::now();
    let avant = faux.lock().unwrap().recus.len();
    e.app.confirmer_association(id, "PC", true);
    assert_eq!(faux.lock().unwrap().recus.len(), avant, "code expiré envoyé");
    e.app.annuler_association();
    assert!(avancement(&e).is_none());

    e.app.dissocier();
    assert!(!e.app.fichier("jeton").exists() && e.app.verrou().etat.serveur.is_empty());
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
    let e = essai();
    // As sent by the browser from an https page.
    let headers = format!("{HOTE}Referer: {origin}/\r\nSec-Fetch-Site: cross-site\r\nSec-Fetch-Mode: navigate\r\nSec-Fetch-Dest: document\r\n");
    assert_eq!(demander(&e.app, &lien(&origin, "code-secret"), &headers).0, 303);
    assert!(matches!(e.ordres.try_recv(), Ok(Ordre::Ouvrir)));
    assert_eq!(e.app.verrou().demande.as_ref().unwrap().serveur, origin);
    let hello = received.recv_timeout(Duration::from_secs(10)).unwrap();
    assert_eq!(hello[0], 0x16, "TLS handshake expected");
    assert!(!hello.windows(11).any(|w| w == b"code-secret"));
    attendre_apercu(&e);
    assert!(matches!(avancement(&e), Some(Avancement::Erreur(_))), "no answer over TLS: nothing to confirm");
    assert!(e.app.verrou().jeton.is_empty());
}

#[test]
fn port_local() {
    let e = essai();
    let bon = lien("https://b.exemple", "x");
    for (nom, ligne, entetes, voulu) in [
        ("hôte détourné", bon.as_str(), "Host: pirate.exemple:28787\r\n", 421),
        ("localhost", "GET /", "Host: localhost:28787\r\n", 421),
        ("sans hôte", "GET /", "", 421),
        ("deux hôtes", "GET /", "Host: 127.0.0.1:28787\r\nHost: pirate.exemple\r\n", 421),
        ("envoi", "POST /pair", HOTE, 405),
        ("contrôle préalable", "OPTIONS /pair", HOTE, 405),
        ("iframe", bon.as_str(), "Host: 127.0.0.1:28787\r\nSec-Fetch-Dest: iframe\r\n", 403),
        ("image", bon.as_str(), "Host: 127.0.0.1:28787\r\nSec-Fetch-Dest: image\r\n", 403),
        ("serveur en http", &lien("http://b.exemple", "x"), HOTE, 400),
        ("sans code", &lien("https://b.exemple", ""), HOTE, 400),
        ("code avec saut de ligne", &lien("https://b.exemple", "a\r\nb"), HOTE, 400),
        ("ancienne action", "GET /action?faire=pause", HOTE, 404),
        ("ancienne confirmation", "GET /pair/confirm", HOTE, 404),
        ("suite", "GET /next", HOTE, 200),
        ("illisible", "", HOTE, 405),
    ] {
        let (code, rep) = demander(&e.app, ligne, entetes);
        assert_eq!(code, voulu, "{nom}");
        assert!(!rep.to_ascii_lowercase().contains("access-control") && rep.contains("frame-ancestors 'none'"), "{nom} : en-têtes");
        assert!(avancement(&e).is_none() && !e.app.verrou().etat.pause && e.ordres.try_recv().is_err(), "{nom} : a eu un effet");
    }
    let (_, rep) = demander(&e.app, &lien("<script>", "x"), HOTE);
    assert!(!rep.contains("<script>"));
}

#[test]
fn noms_d_appareil() {
    assert_eq!(nom_appareil(" \n\u{200b} "), "PC");
    assert_eq!(nom_appareil(&"é".repeat(80)), "é".repeat(60));
}

#[test]
fn reglages_abimes() {
    let d = tempfile::tempdir().unwrap();
    fs::write(d.path().join("etat.json"), "{").unwrap();
    let a = App::nouvelle(d.path(), channel().0).unwrap();
    let i = a.verrou();
    assert!(!i.alerte.is_empty() && !i.actif() && d.path().join("etat.abime.json").exists());
}

/// Settings written by a version whose tracking values were in French: nothing is sent again, nothing is lost.
#[test]
fn french_tracking_values() {
    let (server, fake) = faux_serveur();
    let e = essai();
    let t0 = Timestamp::now();
    let names = [("en_attente", "pending"), ("en_cours", "processing"), ("termine", "done"), ("echec", "failed"), ("doublon", "duplicate"), ("inconnu", "unknown"), ("", "")];
    let paths: Vec<String> = names.iter().enumerate().map(|(k, _)| e.ecrire(&format!("{k}.zevtc"), &zevtc(&format!("log {k}")))).collect();
    e.passer(t0, &[0, 10]);
    {
        let mut i = e.app.verrou();
        i.etat.serveur = server;
        for (k, path) in paths.iter().enumerate().take(6) {
            let l = i.etat.logs.get_mut(path).unwrap();
            (l.etat, l.id, l.suivi) = (Etape::Envoye, if k < 2 { 7 } else { 100 + k as i64 }, names[k].0.into());
        }
        e.app.enregistrer(&mut i); // as is: the old values are written
    }
    let file = e.app.dossier.join("etat.json");
    assert!(fs::read_to_string(&file).unwrap().contains(r#""suivi":"en_attente""#));

    let b = App::nouvelle(&e.app.dossier, channel().0).unwrap();
    let tracking = |a: &App| paths.iter().map(|p| a.verrou().etat.logs[p].suivi.clone()).collect::<Vec<_>>();
    assert_eq!(tracking(&b), names.map(|(_, new)| new));
    b.verrou().jeton = "secret-jeton".into();
    b.parcourir(t0 + SignedDuration::from_secs(20));
    b.parcourir(t0 + SignedDuration::from_secs(30));
    // Only the log that was still waiting leaves; only the unfinished conversions are followed.
    assert!(b.envoyer_un() && !b.envoyer_un());
    assert_eq!(fake.lock().unwrap().recus.len(), 1);
    assert!(b.suivre_un() && b.suivre_un() && b.suivre_un() && !b.suivre_un());
    assert_eq!(tracking(&b), ["done", "done", "done", "failed", "duplicate", "unknown", "done"]);
    let saved = fs::read_to_string(&file).unwrap();
    assert!(names.iter().take(6).all(|(old, _)| !saved.contains(&format!("\"{old}\""))), "{saved}");
}

#[test]
fn reprise_de_gw2_surveillance() {
    let d = tempfile::tempdir().unwrap();
    let (ancien, neuf) = (d.path().join("gw2-surveillance"), d.path().join("gw2_arcdps_loader"));
    fs::create_dir_all(&ancien).unwrap();
    fs::create_dir_all(&neuf).unwrap();
    assert!(!reprendre_ancien(d.path(), &neuf).unwrap(), "rien à reprendre");
    // Tel que l'écrit le programme Go, dates locales et nanosecondes comprises.
    let json = r#"{"serveur":"http://127.0.0.1:8787","compte":"Essai.1234","expire":"2027-06-23T20:11:23.4Z","dossier":"/logs","logs":{
        "/logs/a.zevtc":{"taille":518430,"modif":"2026-12-25T14:44:19.339924721+01:00","sha256":"3be4","etat":"envoye","id":1,"suivi":"termine","maj":"2026-12-25T21:11:26.1+01:00"},
        "/logs/b.zevtc":{"taille":12,"modif":"2026-12-25T14:44:19+01:00","etat":"ignore","maj":"2026-12-25T21:11:26+01:00"}}}"#;
    fs::write(ancien.join("etat.json"), json).unwrap();
    fs::write(ancien.join("jeton"), crate::systeme::proteger(b"secret-jeton").unwrap()).unwrap();
    assert!(reprendre_ancien(d.path(), &neuf).unwrap());
    let a = App::nouvelle(&neuf, channel().0).unwrap();
    {
        let i = a.verrou();
        assert!(i.actif());
        let l = &i.etat.logs["/logs/a.zevtc"];
        assert_eq!((l.etat, l.id, l.suivi.as_str(), l.modif.subsec_nanosecond()), (Etape::Envoye, 1, "done", 339_924_721));
        assert_eq!(i.etat.logs["/logs/b.zevtc"].etat, Etape::Ignore);
    }
    assert_eq!(fs::read_to_string(ancien.join("etat.json")).unwrap(), json, "original modifié");
    assert!(ancien.join("jeton").exists());
    assert!(!reprendre_ancien(d.path(), &neuf).unwrap(), "une seule fois");
}

#[test]
fn statuts() {
    let mut i = Interne { etat: Etat { dossier: "/x".into(), ..Default::default() }, ..Default::default() };
    assert_eq!(i.statut(), Statut::Probleme);
    i.jeton = "j".into();
    assert_eq!(i.statut(), Statut::Actif);
    i.lecture = "Dossier illisible".into();
    assert_eq!(i.statut(), Statut::Probleme);
}
