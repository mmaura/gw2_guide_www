// Clé API du joueur, partagée par toutes les fonctions du portail (memoire/compte-api.md).
// La clé n'est envoyée qu'à api.guildwars2.com. Aucun message d'erreur ne la contient.
// L'historique ne reçoit qu'une sous-clé temporaire (sousCle, plus bas).
const API = "https://api.guildwars2.com/v2/";
const CLE = "gw2-compte";
const SUCCES = "gw2-succes";
export const HISTORIQUE = "gw2-historique"; // session de l'historique, liée à ce compte (historique.js)
const FORMAT = /^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{20}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/i;
export const PERMISSIONS = ["account", "progression"];
export const FRAICHEUR = 30 * 60e3; // au-delà, les succès sont relus à l'ouverture d'une page
const REPOS = 2 * 60e3; // après un échec, délai avant une nouvelle tentative automatique

export const MESSAGES = {
  invalid_key_format: "Ce n'est pas une clé API Guild Wars 2 : elle doit être copiée en entier, tirets compris.",
  key_rejected: "Clé refusée par l'API : elle est peut-être supprimée ou mal copiée.",
  missing_permission: "Il manque la permission « progression » à cette clé. Créer une clé avec « account » et « progression ».",
  rate_limited: "Trop de demandes à l'API. Réessayer dans une minute.",
  gw2_api_unreachable: "L'API de Guild Wars 2 ne répond pas. Réessayer plus tard.",
  offline: "Pas de connexion à Internet.",
  different_account: "Cette clé et la session ouverte ici sont celles de deux comptes Guild Wars 2 différents. Se déconnecter, puis recommencer.",
};
export class Echec extends Error {
  // "retryAfter": seconds to wait before a new attempt, when the server gives them.
  constructor(code, retryAfter) { super(code); this.code = code; this.retryAfter = retryAfter; }
}

// Le stockage peut être bloqué, surtout dans une iframe : les données restent alors en mémoire.
// « deSession » : second stockage, seulement vidé.
export function ouvrir(stockage, deSession = () => null) {
  const memoire = new Map();
  let bloque = false;
  let epoque = 0;
  const essayer = (f) => { try { return f(stockage()); } catch { bloque = true; return undefined; } };
  return {
    get bloque() { return bloque; },
    // Change à chaque vidage : une réponse arrivée après une déconnexion ne doit plus rien écrire.
    get epoque() { return epoque; },
    lire(nom) {
      const v = memoire.get(nom) ?? essayer((s) => s.getItem(nom));
      try { return v ? JSON.parse(v) : null; } catch { return null; }
    },
    ecrire(nom, valeur) {
      const v = JSON.stringify(valeur);
      memoire.set(nom, v);
      essayer((s) => { s.setItem(nom, v); memoire.delete(nom); });
    },
    effacer(nom) { memoire.delete(nom); essayer((s) => s.removeItem(nom)); },
    // « ailleurs » : un autre onglet vient de vider le stockage commun, il ne reste que ce qui est propre à celui-ci.
    vider(ailleurs = false) {
      epoque++;
      memoire.clear();
      if (!ailleurs) essayer((s) => s.clear());
      try { deSession()?.clear(); } catch {}
    },
  };
}

// Session left by an earlier version of the site, under its French names: read once, then written again
// under the new ones, so that nobody is signed out.
const OLD_SESSION_FIELDS = { connexion: "login_method", jeton: "token", compte: "account_name", compte_id: "account_id", expire_le: "expires_at" };
export function readSession(store) {
  const s = store.lire(HISTORIQUE);
  if (!s || typeof s !== "object" || !("jeton" in s)) return s;
  const session = Object.fromEntries(Object.entries(s).map(([name, value]) => [OLD_SESSION_FIELDS[name] ?? name, value]));
  if (session.login_method === "mot_de_passe") session.login_method = "password";
  store.ecrire(HISTORIQUE, session);
  return session;
}

export function creerCompte({ fetch, stockage, magasin = ouvrir(stockage), maintenant = Date.now, enLigne = () => true, delai = 15e3 }) {
  const s = magasin;
  const abonnes = new Set();
  let tour = 0; // change à chaque effacement ou nouvelle clé : une réponse tardive est alors ignorée
  let occupe = false;
  let erreur = null;
  let proposition = null;
  let lien = false; // l'erreur concerne une clé reçue par l'adresse, pas la clé enregistrée
  const prevenir = () => abonnes.forEach((f) => f());
  // Une session par mot de passe désigne un compte à elle seule : aucune clé d'un autre compte à côté.
  const etranger = (nom) => {
    const h = readSession(s);
    return h?.login_method === "password" && Date.parse(h.expires_at) > maintenant() && h.account_name !== nom;
  };

  async function appeler(chemin, cle, parametres = {}) {
    let r, corps;
    try {
      r = await fetch(`${API}${chemin}?${new URLSearchParams({ access_token: cle, ...parametres })}`, {
        cache: "no-store", credentials: "omit", referrerPolicy: "no-referrer", signal: AbortSignal.timeout(delai),
      });
      corps = await r.json().catch(() => null);
    } catch {
      throw new Echec(enLigne() ? "gw2_api_unreachable" : "offline");
    }
    if (r.status === 200 && corps) return corps;
    const texte = String(corps?.text || "");
    if (r.status === 429) throw new Echec("rate_limited");
    if (/scope|permission/i.test(texte)) throw new Echec("missing_permission");
    if (r.status === 401 || /invalid (key|access token)/i.test(texte)) throw new Echec("key_rejected");
    throw new Echec("gw2_api_unreachable");
  }

  async function identifier(cle) {
    const droits = await appeler("tokeninfo", cle);
    if (!Array.isArray(droits.permissions)) throw new Echec("gw2_api_unreachable");
    if (PERMISSIONS.some((p) => !droits.permissions.includes(p))) throw new Echec("missing_permission");
    const compte = await appeler("account", cle);
    if (typeof compte.name !== "string") throw new Echec("gw2_api_unreachable");
    return compte.name;
  }

  async function lireSucces(cle, nom, monTour) {
    const liste = await appeler("account/achievements", cle);
    if (!Array.isArray(liste)) throw new Echec("gw2_api_unreachable");
    if (monTour !== tour || s.lire(CLE)?.cle !== cle) return;
    const faits = [];
    const encours = {};
    for (const a of liste) {
      if (a.done || a.repeated > 0) faits.push(a.id);
      else if (a.current > 0) encours[a.id] = [a.current, a.max];
    }
    s.ecrire(SUCCES, { date: maintenant(), nom, faits, encours });
  }

  // One request at a time; an error becomes a code of MESSAGES.
  async function executer(travail) {
    const monTour = ++tour;
    occupe = true;
    lien = false;
    erreur = null;
    prevenir();
    try {
      await travail(monTour);
    } catch (e) {
      if (monTour === tour) erreur = e.code || "gw2_api_unreachable";
    }
    if (monTour !== tour) return;
    occupe = false;
    prevenir();
  }

  // « coffre » : le serveur garde aussi cette clé, chiffrée.
  async function adopter(cle, nom, monTour, coffre = false) {
    if (monTour !== tour) return;
    if (etranger(nom)) throw new Echec("different_account");
    s.effacer(SUCCES);
    // Sans clé enregistrée, la session par mot de passe du même compte reste.
    if (readSession(s)?.account_name !== nom) s.effacer(HISTORIQUE);
    s.ecrire(CLE, { cle, nom, ...(coffre && { coffre }) });
    prevenir();
    await lireSucces(cle, nom, monTour);
  }

  const compte = {
    abonner(f) { abonnes.add(f); f(); },
    // Relit le stockage à chaque appel : un autre onglet a pu le modifier. La clé n'en sort pas.
    etat() {
      const c = s.lire(CLE);
      const a = c && s.lire(SUCCES);
      return {
        nom: c?.nom ?? null,
        coffre: !!c?.coffre,
        succes: a && a.nom === c.nom ? { ...a, faits: new Set(a.faits) } : null,
        occupe, erreur, lien, proposition: proposition?.nom ?? null, bloque: s.bloque,
      };
    },
    async enregistrer(saisie) {
      const cle = saisie.trim();
      proposition = null;
      lien = false;
      if (!FORMAT.test(cle)) { erreur = "invalid_key_format"; return prevenir(); }
      await executer(async (t) => adopter(cle, await identifier(cle), t));
    },
    // Clé reçue par l'adresse : elle ne remplace jamais sans accord celle d'un autre compte.
    async recevoir(cle) {
      const actuelle = s.lire(CLE);
      if (!actuelle) return compte.enregistrer(cle);
      if (cle === actuelle.cle) return compte.actualiser();
      proposition = null;
      if (!FORMAT.test(cle)) { erreur = "invalid_key_format"; lien = true; return prevenir(); }
      await executer(async (t) => {
        const nom = await identifier(cle);
        if (t !== tour) return;
        if (nom === actuelle.nom || etranger(nom)) return adopter(cle, nom, t);
        proposition = { cle, nom };
      });
      if (erreur && s.lire(CLE)?.cle === actuelle.cle) { lien = true; prevenir(); }
    },
    async repondre(accepter) {
      const p = proposition;
      proposition = null;
      if (!p || !accepter) return prevenir();
      await executer((t) => adopter(p.cle, p.nom, t));
    },
    // Sans « forcer », ne demande rien si les données sont récentes ou si un échec vient d'avoir lieu.
    async actualiser(forcer = false) {
      const c = s.lire(CLE);
      if (!c || (occupe && !forcer)) return;
      const a = s.lire(SUCCES);
      if (!forcer && maintenant() - Math.max(a?.date || 0, 0) < FRAICHEUR) return;
      // The stored code may come from an older version of the site, whose codes had other names.
      if (!forcer && maintenant() - (c.echec || 0) < REPOS) { erreur ??= Object.hasOwn(MESSAGES, c.code ?? "") ? c.code : "gw2_api_unreachable"; return prevenir(); }
      await executer((t) => lireSucces(c.cle, c.nom, t));
      const apres = s.lire(CLE);
      if (apres?.cle !== c.cle) return;
      if (erreur) s.ecrire(CLE, { ...apres, echec: maintenant(), code: erreur });
      else if (c.echec) s.ecrire(CLE, { ...apres, echec: undefined, code: undefined });
    },
    // Déconnexion : plus rien du site ne reste dans le navigateur.
    effacer(ailleurs = false) {
      tour++;
      occupe = false;
      erreur = proposition = null;
      lien = false;
      s.vider(ailleurs);
      prevenir();
    },
    // Clé sortie du coffre : déjà vérifiée quand elle y est entrée, elle sert même si l'API est en panne.
    // Elle est rangée avant le retour ; la promesse attend en plus la lecture des succès.
    reprendre(cle, nom) {
      if (!FORMAT.test(cle)) throw new Echec("vault_unreadable");
      return executer((t) => adopter(cle, nom, t, true));
    },
    // Prête la clé à « ranger », qui la chiffre et l'envoie au coffre.
    async confier(ranger) {
      const c = s.lire(CLE);
      if (!c) throw new Echec("key_rejected");
      await ranger(c.cle);
      compte.marquerCoffre(true, c.cle);
    },
    marquerCoffre(coffre, cle) {
      const c = s.lire(CLE);
      if (c && (!cle || c.cle === cle)) s.ecrire(CLE, { ...c, coffre: coffre || undefined });
      prevenir();
    },
    // Sous-clé limitée et de courte durée : seule forme sous laquelle un autre serveur
    // qu'ArenaNet peut vérifier le compte. La clé enregistrée ne sort pas d'ici.
    async sousCle({ permissions, urls, expire }) {
      const c = s.lire(CLE);
      if (!c) throw new Echec("key_rejected");
      // Jamais plus que le nom et les guildes, quoi que demande le serveur.
      if (String(permissions) !== "account" || !urls?.length || !(Date.parse(expire) - maintenant() < 24 * 3600e3)) throw new Echec("gw2_api_unreachable");
      const { subtoken } = await appeler("createsubtoken", c.cle, { permissions: "account", urls: urls.join(), expire });
      if (typeof subtoken !== "string" || !subtoken || subtoken.includes(c.cle)) throw new Echec("gw2_api_unreachable");
      return subtoken;
    },
    signaler: prevenir,
  };
  return compte;
}

// État d'un succès : « fait », « encours », « non », ou « inconnu » sans identifiant.
export function etatSucces(succes, id) {
  if (!id) return { etat: "inconnu", texte: "État inconnu" };
  if (succes.faits.has(id)) return { etat: "fait", texte: "Obtenu" };
  const p = succes.encours[id];
  return p ? { etat: "encours", texte: `En cours : ${p[0]} sur ${p[1]}` } : { etat: "non", texte: "Non obtenu" };
}
