//! File d'envoi : un log à la fois, du plus ancien au plus récent.

use std::path::Path;
use std::time::Duration;

use jiff::{SignedDuration, Timestamp};
use serde::Deserialize;

use crate::client::{self, Erreur};
use crate::etat::{App, Etape, Interne};
use crate::journal::journal;
use crate::veille::nom_de;

const DUREE_SUIVI: SignedDuration = SignedDuration::from_hours(24);

#[derive(Deserialize, Default)]
#[serde(default)]
struct Reponse {
    id: i64,
    status: String,
    duplicate: bool,
    error: String,
}

impl App {
    pub fn envoyer_en_boucle(&self) -> ! {
        loop {
            while self.envoyer_un() || self.suivre_un() {}
            self.attendre_reveil(Duration::from_secs(1));
        }
    }

    /// Envoie le plus ancien log en attente. Rend vrai s'il a travaillé.
    pub fn envoyer_un(&self) -> bool {
        let (chemin, sha, serveur, jeton, racine) = {
            let i = self.verrou();
            let maintenant = Timestamp::now();
            if !i.actif() || i.reprise.is_some_and(|r| maintenant < r) {
                return false;
            }
            let pret = i.etat.logs.iter().filter(|(_, l)| l.etat == Etape::Attente && l.reprise.is_none_or(|r| maintenant >= r)).min_by_key(|(_, l)| l.modif);
            let Some((chemin, l)) = pret else { return false };
            (chemin.clone(), l.sha.clone(), i.etat.serveur.clone(), i.jeton.clone(), i.etat.dossier.clone())
        };
        let resultat = client::envoyer_fichier::<Reponse>(&serveur, "/api/logs", &jeton, &chemin)
            .and_then(|v| if v.id > 0 { Ok(v) } else { Err(Erreur::Autre("réponse illisible du serveur".into())) });

        let mut g = self.verrou();
        let i = &mut *g;
        // Réglages changés ou fichier modifié pendant l'envoi : résultat sans objet.
        if i.etat.serveur != serveur || (resultat.is_err() && i.jeton != jeton) {
            return true;
        }
        let Some(l) = i.etat.logs.get_mut(&chemin).filter(|l| l.etat == Etape::Attente && l.sha == sha) else { return true };
        l.maj = Timestamp::now();
        match resultat {
            Ok(v) => {
                l.etat = Etape::Envoye;
                l.id = v.id;
                l.suivi = if v.duplicate { "duplicate".into() } else { v.status };
                l.erreur.clear();
                l.essais = 0;
                l.reprise = None;
                i.echecs = 0;
                i.liaison.clear();
            }
            Err(Erreur::Refus { code, nom, .. }) if code == 401 || (code == 403 && nom == "insufficient_scope") => self.perdre_association(i),
            Err(e @ Erreur::Refus { code: 413 | 422, .. }) => {
                l.etat = Etape::Refuse;
                l.erreur = e.to_string();
                if let Erreur::Refus { nom, message, .. } = &e {
                    journal!("log refused by the server: {nom}, {message}");
                }
                i.refus_a_dire += 1;
            }
            Err(Erreur::Refus { code: 429, attente, .. }) => {
                i.reprise = Some(Timestamp::now() + attente.unwrap_or_default().max(Duration::from_secs(10)));
                i.liaison = "Le serveur demande de ralentir.".into();
            }
            Err(Erreur::Fichier(e)) if e.kind() == std::io::ErrorKind::NotFound && Path::new(&racine).exists() => {
                l.etat = Etape::Refuse;
                l.erreur = "fichier supprimé avant l'envoi".into();
                i.refus_a_dire += 1;
            }
            Err(e) => {
                // Le log passe derrière les autres, et tout le monde attend un peu.
                i.echecs += 1;
                l.essais += 1;
                l.erreur = e.to_string();
                l.reprise = Some(Timestamp::now() + delai(l.essais));
                i.reprise = Some(Timestamp::now() + delai(i.echecs));
                i.liaison = format!("Dernier envoi impossible : {e}.");
            }
        }
        if let Some(l) = i.etat.logs.get(&chemin) {
            journal!("envoi : {} {:?} id={} {} {}", nom_de(&chemin), l.etat, l.id, l.suivi, l.erreur);
        }
        self.enregistrer(i);
        true
    }

    /// Arrête les envois ; les logs restent en attente.
    fn perdre_association(&self, i: &mut Interne) {
        i.jeton.clear();
        if let Err(e) = self.oublier_jeton() {
            journal!("effacement du jeton : {e}");
        }
        i.a_notifier.push_back("Le serveur n'accepte plus ce PC : les envois sont arrêtés. L'associer de nouveau depuis la page « Mon compte » du site.".into());
        journal!("association refusée par le serveur");
    }

    /// Demande où en est la conversion d'un log envoyé. Le jeton, limité à
    /// l'envoi, ne donne pas le résultat du combat.
    pub fn suivre_un(&self) -> bool {
        let (chemin, id, serveur, jeton) = {
            let i = self.verrou();
            let maintenant = Timestamp::now();
            if !i.actif() || i.reprise.is_some_and(|r| maintenant < r) {
                return false;
            }
            let suivi = i.etat.logs.iter().find(|(_, l)| l.etat == Etape::Envoye && l.en_conversion() && l.reprise.is_none_or(|r| maintenant >= r));
            let Some((chemin, l)) = suivi else { return false };
            (chemin.clone(), l.id, i.etat.serveur.clone(), i.jeton.clone())
        };
        let resultat = client::lire::<Reponse>(&serveur, &format!("/api/logs/{id}"), &jeton);

        let mut g = self.verrou();
        let i = &mut *g;
        if i.jeton != jeton {
            return true;
        }
        if matches!(resultat, Err(Erreur::Refus { code: 401, .. })) {
            self.perdre_association(i);
            return true;
        }
        let Some(l) = i.etat.logs.get_mut(&chemin).filter(|l| l.id == id) else { return true };
        match resultat {
            Ok(v) => {
                l.suivi = v.status;
                l.erreur = v.error;
            }
            Err(Erreur::Refus { code: 403 | 404, .. }) => l.suivi = "unknown".into(),
            Err(_) => {}
        }
        if l.en_conversion() {
            let age = Timestamp::now().duration_since(l.maj);
            if age <= DUREE_SUIVI {
                // De plus en plus rarement.
                l.reprise = Some(Timestamp::now() + (age / 2).clamp(SignedDuration::from_secs(3), SignedDuration::from_mins(10)));
                return true;
            }
            l.suivi = "unknown".into();
        }
        if l.suivi == "failed" {
            i.refus_a_dire += 1;
        }
        l.reprise = None;
        self.enregistrer(i);
        true
    }
}

/// Double de 5 s à 10 min, avec un peu de hasard pour étaler les retours.
pub fn delai(essais: u32) -> SignedDuration {
    let s = (5_i64 << essais.saturating_sub(1).min(10)).min(600);
    SignedDuration::from_millis(s * 1000 + fastrand::i64(0..s * 200))
}
