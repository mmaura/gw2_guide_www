//! Demandes au serveur d'historique.

use std::fmt;
use std::fs::File;
use std::io::Read;
use std::sync::{Arc, LazyLock};
use std::time::Duration;

use serde::de::DeserializeOwned;
use ureq::tls::{RootCerts, TlsConfig};

/// Aucune redirection suivie : le jeton et le code ne vont qu'au serveur confirmé.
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
pub enum Erreur {
    /// Error answer: HTTP status, error code of the server, and its message in English,
    /// for the journal only.
    Refus {
        code: u16,
        nom: String,
        message: String,
        attente: Option<Duration>,
    },
    /// Le fichier à envoyer n'a pas pu être ouvert.
    Fichier(std::io::Error),
    Autre(String),
}

/// Final: the server refuses everything from this account.
pub const ACCOUNT_BLOCKED: &str = "account_blocked";
pub const DEVICE_LIMIT_REACHED: &str = "device_limit_reached";

/// Longest wait accepted from the server: the period of its upload quota.
pub const MAX_WAIT: Duration = Duration::from_secs(24 * 3600);
/// How long to wait for the server to accept an upload before sending the body anyway.
const ACCEPT_TIMEOUT: Duration = Duration::from_secs(3);

/// Text of each error code of the server that this program can receive. The list of
/// codes is in memoire/correspondances.md.
const REFUSAL_MESSAGES: &[(&str, &str)] = &[
    (ACCOUNT_BLOCKED, "ce compte est bloqué sur le serveur"),
    ("account_not_verified", "l'envoi de logs demande un compte vérifié"),
    ("bad_request", "le serveur n'a pas compris la demande"),
    ("database_unavailable", "base indisponible"),
    (DEVICE_LIMIT_REACHED, "ce compte a déjà le nombre maximal de PC associés"),
    ("insufficient_scope", "ce jeton ne permet pas cette action"),
    ("internal_error", "erreur interne"),
    ("invalid_code", "code inconnu, expiré ou déjà utilisé"),
    ("invalid_device_name", "nom d'appareil attendu, 60 caractères au plus"),
    ("invalid_log", "log invalide"),
    ("invalid_token", "jeton absent, inconnu, expiré ou révoqué"),
    ("log_not_found", "log inconnu"),
    ("log_too_large", "log trop gros"),
    ("membership_expired", "compte Guild Wars 2 à prouver de nouveau avec la clé API"),
    ("rate_limited", "trop de demandes, réessayer plus tard"),
    ("upload_interrupted", "envoi interrompu"),
];
/// Without a code, or with a code unknown to this version.
const UNKNOWN_REFUSAL: &str = "réponse inattendue du serveur";

fn refusal_message(name: &str) -> &'static str {
    REFUSAL_MESSAGES.iter().find(|(code, _)| *code == name).map_or(UNKNOWN_REFUSAL, |(_, text)| text)
}

impl Erreur {
    pub fn is_blocked(&self) -> bool {
        matches!(self, Erreur::Refus { code: 403, nom, .. } if nom == ACCOUNT_BLOCKED)
    }
}

impl fmt::Display for Erreur {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self {
            Erreur::Refus { code, nom, .. } => write!(f, "{} ({code})", refusal_message(nom)),
            Erreur::Fichier(e) => write!(f, "fichier illisible : {}", crate::etat::dire_erreur(e)),
            Erreur::Autre(m) => f.write_str(m),
        }
    }
}

fn liaison(e: ureq::Error) -> Erreur {
    use ureq::Error as E;
    Erreur::Autre(match e {
        E::Io(_) | E::ConnectionFailed | E::HostNotFound | E::Timeout(_) => "le serveur ne répond pas".into(),
        e => format!("liaison impossible : {e}"),
    })
}

/// Contrôle une adresse de serveur reçue du navigateur.
pub fn lire_serveur(brut: &str) -> Result<String, &'static str> {
    const INVALIDE: &str = "adresse de serveur invalide";
    // Pas de sosie en lettres étrangères, ni de caractère que l'analyse corrigerait.
    if brut.len() > 300 || !brut.bytes().all(|c| c.is_ascii_graphic()) || brut.contains(['\\', '@', '?', '#']) {
        return Err(INVALIDE);
    }
    let u = url::Url::parse(brut).map_err(|_| INVALIDE)?;
    let Some(hote) = u.host_str().filter(|h| !h.is_empty()) else { return Err(INVALIDE) };
    let debut = format!("{}://", u.scheme());
    if !brut.get(..debut.len()).is_some_and(|d| d.eq_ignore_ascii_case(&debut)) {
        return Err(INVALIDE); // « https:exemple.fr », corrigé par l'analyse
    }
    match u.scheme() {
        "https" => {}
        "http" if hote == "127.0.0.1" || hote == "localhost" => {}
        _ => return Err("le serveur doit être en https"),
    }
    Ok(u.as_str().trim_end_matches('/').to_owned())
}

fn lire_reponse<T: DeserializeOwned>(mut r: ureq::http::Response<ureq::Body>) -> Result<T, Erreur> {
    let code = r.status().as_u16();
    let attente = r.headers().get("Retry-After").and_then(|v| v.to_str().ok()?.trim().parse::<u64>().ok()).filter(|s| *s > 0);
    let mut brut = Vec::new();
    r.body_mut().as_reader().take(64 << 10).read_to_end(&mut brut).map_err(|_| Erreur::Autre("la réponse du serveur s'est interrompue".into()))?;
    if (200..300).contains(&code) {
        return serde_json::from_slice(&brut).map_err(|_| Erreur::Autre("réponse illisible du serveur".into()));
    }
    #[derive(serde::Deserialize, Default)]
    #[serde(default)]
    struct Refus {
        code: String,
        message: String,
    }
    let v: Refus = serde_json::from_slice(&brut).unwrap_or_default();
    let clean = |s: String| s.chars().filter(|c| !c.is_control()).take(300).collect();
    Err(Erreur::Refus { code, nom: clean(v.code), message: clean(v.message), attente: attente.map(|s| Duration::from_secs(s).min(MAX_WAIT)) })
}

pub fn poster_json<T: DeserializeOwned>(serveur: &str, chemin: &str, corps: &serde_json::Value) -> Result<T, Erreur> {
    let r =
        AGENT.post(format!("{serveur}{chemin}")).config().timeout_global(Some(Duration::from_secs(15))).build().header("Content-Type", "application/json").send(corps.to_string());
    lire_reponse(r.map_err(liaison)?)
}

pub fn lire<T: DeserializeOwned>(serveur: &str, chemin: &str, jeton: &str) -> Result<T, Erreur> {
    let r = AGENT.get(format!("{serveur}{chemin}")).config().timeout_global(Some(Duration::from_secs(15))).build().header("Authorization", format!("Bearer {jeton}")).call();
    lire_reponse(r.map_err(liaison)?)
}

pub fn envoyer_fichier<T: DeserializeOwned>(serveur: &str, chemin: &str, jeton: &str, fichier: &str) -> Result<T, Erreur> {
    let f = File::open(fichier).map_err(Erreur::Fichier)?;
    let r = AGENT
        .post(format!("{serveur}{chemin}"))
        .config()
        .timeout_global(Some(Duration::from_secs(600)))
        .timeout_await_100(Some(ACCEPT_TIMEOUT))
        .build()
        .header("Authorization", format!("Bearer {jeton}"))
        .header("Content-Type", "application/octet-stream")
        // The server refuses before reading the body when the account is blocked or its disk is full. Without
        // this, the connection breaks while the log is being sent, and the refusal is never read.
        .header("Expect", "100-continue")
        .send(f); // la taille du fichier donne Content-Length
    lire_reponse(r.map_err(liaison)?)
}
