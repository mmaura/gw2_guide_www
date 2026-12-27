//! Association à un serveur. Contrat : memoire/programme-pc.md. La demande vient
//! du site, par le port local ; seule la fenêtre du programme peut la confirmer.

use std::sync::Arc;
use std::time::{Duration, Instant};

use serde::Deserialize;
use serde_json::json;

use crate::client::{self, DEVICE_LIMIT_REACHED, Erreur};
use crate::etat::{App, Interne, Ordre, dire_erreur};
use crate::journal::journal;

const DUREE_CODE: Duration = Duration::from_secs(120);
/// Entre deux demandes, pour qu'une page ne puisse pas ouvrir des fenêtres en série.
const REPIT: Duration = Duration::from_secs(5);

#[derive(Clone, PartialEq, Debug)]
pub enum Avancement {
    /// Le serveur cherche à quel compte correspond le code.
    Apercu,
    Prete {
        compte: String,
    },
    Echange,
    Erreur(String),
}

pub struct Demande {
    pub id: u64,
    pub serveur: String,
    code: String,
    pub fin: Instant,
    pub avancement: Avancement,
}

impl Demande {
    /// Occupe la place : une nouvelle demande est refusée.
    fn en_cours(&self) -> bool {
        self.avancement == Avancement::Echange || (Instant::now() < self.fin && !matches!(self.avancement, Avancement::Erreur(_)))
    }
}

impl Interne {
    /// Vers un autre serveur ou un autre compte qu'avant.
    pub fn change_association(&self, serveur: &str, compte: &str) -> bool {
        !self.etat.serveur.is_empty() && (self.etat.serveur != serveur || self.etat.compte != compte)
    }
    fn oublier_suivis(&mut self) {
        // Ces numéros n'ont de sens que chez l'ancien serveur.
        for l in self.etat.logs.values_mut().filter(|l| l.en_conversion()) {
            l.suivi = "unknown".into();
        }
    }
}

/// Texte venu du serveur : visible et court, sans caractère qui inverse le sens de lecture.
fn propre(s: &str, max: usize) -> String {
    let caches = |c: char| c.is_control() || matches!(c, '\u{200b}'..='\u{200f}' | '\u{2028}'..='\u{202e}' | '\u{2060}'..='\u{206f}' | '\u{feff}' | '\u{fffd}');
    s.chars().filter(|c| !caches(*c)).collect::<String>().trim().chars().take(max).collect::<String>().trim_end().to_owned()
}

/// What to do when the account has too many PCs. The code itself stays valid until its end.
const DEVICE_LIMIT_HELP: &str = "ce compte a déjà le nombre maximal de PC associés. Sur la page « Mon compte » du site, dans « Mes appareils », révoquer un PC qui ne sert plus, puis cliquer de nouveau sur « Associer ce PC »";

fn explain_refusal(e: &Erreur) -> String {
    match e {
        Erreur::Refus { nom, .. } if nom == DEVICE_LIMIT_REACHED => DEVICE_LIMIT_HELP.into(),
        e => e.to_string(),
    }
}

/// Ce que le serveur accepte : 1 à 60 caractères visibles.
pub fn nom_appareil(s: &str) -> String {
    let s = propre(s, 60);
    if s.is_empty() { "PC".into() } else { s }
}

impl App {
    /// Garde la demande et rend son numéro. En cas de refus : code HTTP et texte.
    pub fn recevoir_demande(&self, serveur: &str, code: &str) -> Result<u64, (u16, String)> {
        let refus = |raison: &str| (400, format!("Lien d'association refusé : {raison}."));
        let serveur = client::lire_serveur(serveur).map_err(refus)?;
        if code.is_empty() || code.len() > 200 || !code.bytes().all(|c| c.is_ascii_graphic()) {
            return Err(refus("code absent ou invalide"));
        }
        let mut i = self.verrou();
        if let Some(d) = i.demande.as_ref().filter(|d| d.en_cours()) {
            if d.serveur == serveur && d.code == code {
                return Ok(d.id); // page rechargée
            }
            return Err((409, "Une autre demande d'association attend déjà dans la fenêtre de gw2_arcdps_loader. La confirmer ou l'annuler, puis recommencer.".into()));
        }
        if i.derniere_demande.is_some_and(|t| t.elapsed() < REPIT) {
            return Err((429, "Trop de demandes à la suite. Attendre quelques secondes, puis recommencer.".into()));
        }
        let id = i.numero_suivant();
        i.derniere_demande = Some(Instant::now());
        i.demande = Some(Demande { id, serveur, code: code.into(), fin: Instant::now() + DUREE_CODE, avancement: Avancement::Apercu });
        Ok(id)
    }

    /// Reçoit une demande du site et ouvre la fenêtre de confirmation.
    pub fn demander_association(self: &Arc<Self>, serveur: &str, code: &str) -> Result<(), (u16, String)> {
        let nouvelle = self.verrou().numero;
        let id = self.recevoir_demande(serveur, code)?;
        if id > nouvelle {
            let app = self.clone();
            std::thread::spawn(move || app.apercevoir(id));
            let _ = self.ordres.send(Ordre::Ouvrir);
        }
        Ok(())
    }

    /// Demande au serveur le compte lié au code, sans consommer celui-ci.
    pub fn apercevoir(&self, id: u64) {
        let Some((serveur, code)) = self.verrou().demande.as_ref().filter(|d| d.id == id).map(|d| (d.serveur.clone(), d.code.clone())) else { return };
        #[derive(Deserialize)]
        struct Apercu {
            account_name: String,
        }
        let resultat = client::poster_json::<Apercu>(&serveur, "/api/pairings/preview", &json!({ "code": code }));
        let avancement = match resultat.map(|v| propre(&v.account_name, 80)) {
            Ok(compte) if !compte.is_empty() => Avancement::Prete { compte },
            Ok(_) => Avancement::Erreur("Association impossible : réponse inattendue du serveur.".into()),
            Err(e) => Avancement::Erreur(format!("Association impossible : {}.", explain_refusal(&e))),
        };
        if let Some(d) = self.verrou().demande.as_mut().filter(|d| d.id == id) {
            d.avancement = avancement;
        }
    }

    pub fn annuler_association(&self) {
        let mut i = self.verrou();
        if i.demande.as_ref().is_some_and(|d| d.avancement != Avancement::Echange) {
            i.demande = None;
        }
    }

    /// Échange le code contre un jeton. `id` est la demande affichée : une autre,
    /// arrivée entre-temps, ne peut pas prendre sa place.
    pub fn confirmer_association(&self, id: u64, appareil: &str, compris: bool) {
        let (serveur, code, compte) = {
            let mut i = self.verrou();
            let Some(d) = i.demande.as_ref().filter(|d| d.id == id && Instant::now() < d.fin) else { return };
            let Avancement::Prete { compte } = &d.avancement else { return };
            if i.change_association(&d.serveur, compte) && !compris {
                return;
            }
            let v = (d.serveur.clone(), d.code.clone(), compte.clone());
            if let Some(d) = i.demande.as_mut() {
                d.avancement = Avancement::Echange;
            }
            v
        };
        let resultat = self.echanger(&serveur, &code, &compte, appareil);
        let mut i = self.verrou();
        match resultat {
            Ok(()) => i.demande = None,
            Err(e) => {
                if let Some(d) = i.demande.as_mut() {
                    d.avancement = Avancement::Erreur(format!("Association impossible : {e}."));
                }
            }
        }
        drop(i);
        self.reveiller();
    }

    fn echanger(&self, serveur: &str, code: &str, compte: &str, appareil: &str) -> Result<(), String> {
        #[derive(Deserialize)]
        struct Echange {
            token: String,
            account_name: String,
            #[serde(default)]
            expires_at: String,
        }
        let v: Echange =
            client::poster_json(serveur, "/api/pairings/exchange", &json!({ "code": code, "device_name": nom_appareil(appareil) })).map_err(|e| explain_refusal(&e))?;
        if v.token.is_empty() || !v.token.bytes().all(|c| c.is_ascii_graphic()) || propre(&v.account_name, 80) != compte {
            return Err("réponse inattendue du serveur".into());
        }
        let mut g = self.verrou();
        let i = &mut *g;
        self.garder_jeton(&v.token).map_err(|e| format!("le jeton n'a pas pu être enregistré ({})", dire_erreur(&e)))?;
        if i.change_association(serveur, compte) {
            i.oublier_suivis();
        }
        i.jeton = v.token;
        i.etat.serveur = serveur.into();
        i.etat.compte = compte.into();
        i.etat.expire = v.expires_at;
        i.liaison.clear();
        i.echecs = 0;
        i.reprise = None;
        i.etat.server_wait = None;
        i.etat.blocked = false;
        self.enregistrer(i);
        journal!("associé à {serveur}");
        Ok(())
    }

    pub fn dissocier(&self) {
        let mut g = self.verrou();
        let i = &mut *g;
        if let Err(e) = self.oublier_jeton() {
            i.alerte = format!("Le jeton n'a pas pu être effacé : {}.", dire_erreur(&e));
            return;
        }
        i.jeton.clear();
        i.etat.serveur.clear();
        i.etat.compte.clear();
        i.etat.expire.clear();
        i.etat.server_wait = None;
        i.etat.blocked = false;
        i.liaison.clear();
        i.oublier_suivis();
        i.alerte = "PC dissocié. Pour fermer aussi son accès sur le serveur, le révoquer dans « Mes appareils », sur la page « Mon compte » du site.".into();
        self.enregistrer(i);
        journal!("dissocié");
    }
}
