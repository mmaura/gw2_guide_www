// Sessions et compte sur notre serveur : connexion par mot de passe, profil, coffre, appareils.
// Contrats : memoire/historique.md et memoire/compte-utilisateur.md. Le jeton ne va qu'à notre serveur.
import { deriver, fermerCoffre, normaliserCourriel, ouvrirCoffre } from "./chiffrement.js";
import { Echec, HISTORIQUE, MESSAGES, readSession } from "./compte.js";

const NOT_UNDERSTOOD = "Le serveur n'a pas compris la demande. Recharger la page, puis réessayer.";
const SERVER_DOWN = "Le serveur d'historique ne répond pas. Le reste du site fonctionne ; réessayer plus tard.";
export const MESSAGES_HISTORIQUE = {
  server_unreachable: SERVER_DOWN,
  internal_error: SERVER_DOWN,
  database_unavailable: SERVER_DOWN,
  account_blocked: "Ce compte est bloqué sur ce serveur : il ne permet plus de s'inscrire, de se connecter ni d'envoyer des combats. Pour en connaître la raison, contacter le responsable du site.",
  device_limit_reached: "Ce compte a déjà le nombre maximal de PC associés. Révoquer un PC qui ne sert plus dans la liste « Accès en cours », puis cliquer de nouveau sur « Associer ce PC ».",
  invalid_token: "La session a pris fin. Se reconnecter pour continuer.",
  bad_request: NOT_UNDERSTOOD,
  invalid_parameter: NOT_UNDERSTOOD,
  invalid_challenge: "La demande a expiré. Réessayer.",
  invalid_subtoken: "Le serveur n'a pas pu vérifier le compte. Réessayer, ou enregistrer une autre clé.",
  gw2_unavailable: "L'API de Guild Wars 2 ne répond pas au serveur. Réessayer plus tard.",
  rate_limited: "Trop de demandes. Réessayer dans une minute.",
  device_not_found: "Cet appareil est déjà révoqué.",
  insufficient_scope: "Cette action demande d'être connecté avec son adresse mail et son mot de passe.",
  account_not_verified: "Cette action demande un compte vérifié : adresse mail confirmée et mot de passe créé.",
  membership_expired: "Ce compte Guild Wars 2 est à vérifier de nouveau : enregistrer sa clé API, puis revenir sur cette page.",
  different_account: MESSAGES.different_account,
  invalid_credentials: "Adresse mail ou mot de passe incorrect.",
  password_too_short: "Le mot de passe doit faire au moins 12 caractères.",
  invalid_email: "Cette adresse mail n'est pas valable. Les lettres accentuées n'y sont pas acceptées.",
  email_disabled: "Le serveur ne peut pas encore envoyer de mails. Réessayer plus tard.",
  email_taken: "Cette adresse mail sert déjà à un autre compte.",
  already_verified: "Ce compte Guild Wars 2 a déjà un compte sur ce site : se connecter avec son adresse mail et son mot de passe.",
  invalid_link: "Ce lien ne fonctionne plus : il a expiré, a déjà servi, ou un mail plus récent le remplace. En demander un nouveau.",
  not_assignable: "Un de ces combats n'est plus à classer, ou cette guilde n'est plus possible. La liste est à jour, recommencer.",
  vault_empty: "Aucune clé n'est gardée sur le serveur.",
  fight_not_found: "Ce combat n'existe pas, ou votre compte ne peut pas le lire.",
  details_unavailable: "Le détail de ce combat n'est pas disponible sur le serveur.",
  encryption_unavailable: "Ce navigateur ne peut pas chiffrer ici. Ouvrir le site avec une adresse qui commence par « https », dans un navigateur à jour.",
};
// Refusals after which the session of this browser is worth nothing. Blocking an account revokes all its accesses.
const SESSION_ENDED = new Set(["invalid_token", "account_blocked"]);
// Error of our server whose code this version of the site does not know.
const UNKNOWN_ERROR = "Le serveur d'historique a répondu par une erreur inattendue. Réessayer plus tard.";
// Same refusal as "rate_limited", when the server says how long to wait.
const RETRY_MESSAGES = {
  one: "Trop de demandes. Réessayer dans {count} minute.",
  other: "Trop de demandes. Réessayer dans {count} minutes.",
};
const plural = new Intl.PluralRules("fr");
const withCount = (messages, count) => (messages[plural.select(count)] ?? messages.other).replace("{count}", count);
function explainWait(seconds) {
  const count = Math.ceil(seconds / 60);
  return withCount(RETRY_MESSAGES, count);
}

const GUILD_COUNT_MESSAGES = {
  none: "Aucune guilde n'est connue pour ce compte. Ce n'est pas un problème : tout fonctionne sans guilde.",
  one: "{count} guilde de ce compte est enregistrée. Elle sert seulement à classer vos combats.",
  other: "{count} guildes de ce compte sont enregistrées. Elles servent seulement à classer vos combats.",
};
const ASSIGNMENT_MESSAGES = {
  one: "{count} combat peut être classé dans une de vos guildes, si vous le souhaitez.",
  other: "{count} combats peuvent être classés dans une de vos guildes, si vous le souhaitez.",
};
export const describeGuildCount = (count) => (count ? withCount(GUILD_COUNT_MESSAGES, count) : GUILD_COUNT_MESSAGES.none);
export const describeAssignments = (count) => withCount(ASSIGNMENT_MESSAGES, count);

export function expliquer({ code, retryAfter }) {
  if (code === "rate_limited" && retryAfter > 0) return explainWait(retryAfter);
  for (const messages of [MESSAGES_HISTORIQUE, MESSAGES]) if (Object.hasOwn(messages, code)) return messages[code];
  // Anything else than a code is a failure of the browser or of the network.
  return code && typeof code === "string" ? UNKNOWN_ERROR : MESSAGES_HISTORIQUE.server_unreachable;
}

// Address of the server without a final "/". PUBLIC_API can be "/", the origin of the page;
// the PC program, which receives this address, only takes an absolute one.
export const absoluteApi = (api, origin) => new URL(api, origin).href.replace(/\/$/, "");

export function creerHistorique({ api, fetch, magasin, compte, portProgramme, maintenant = Date.now, delai = 20e3 }) {
  async function appeler(methode, chemin, { corps, jeton } = {}) {
    let r, v;
    try {
      r = await fetch(`${api}/api/${chemin}`, {
        method: methode, keepalive: methode === "DELETE", cache: "no-store", credentials: "omit", referrerPolicy: "no-referrer", signal: AbortSignal.timeout(delai),
        headers: { ...(corps && { "Content-Type": "application/json" }), ...(jeton && { Authorization: `Bearer ${jeton}` }) },
        body: corps && JSON.stringify(corps),
      });
      v = await r.json();
    } catch {
      throw new Echec("server_unreachable");
    }
    if (r.ok) return v;
    // A proxy may answer instead of the server: without a code, the server is unreachable.
    // An unknown code is kept, and "expliquer" gives it a general text.
    throw new Echec(v?.code && typeof v.code === "string" ? v.code : "server_unreachable", Number(r.headers.get("Retry-After")) || undefined);
  }

  // Une session ne vaut que si la clé enregistrée, s'il y en a une, est celle du même compte.
  function session() {
    const s = readSession(magasin);
    // Left by an older version of the site, which could sign in with the API key: the server no longer knows it.
    if (s && s.login_method !== "password") {
      magasin.effacer(HISTORIQUE);
      return null;
    }
    if (!s || s.api !== api || !(Date.parse(s.expires_at) > maintenant())) return null;
    const { nom } = compte.etat();
    return !nom || s.account_name === nom ? s : null;
  }
  function oublier() {
    magasin.effacer(HISTORIQUE);
    compte.signaler();
  }
  async function avecSession(methode, chemin, corps, s = session()) {
    if (!s) throw new Echec("invalid_token");
    try {
      return await appeler(methode, chemin, { corps, jeton: s.token });
    } catch (e) {
      if (SESSION_ENDED.has(e.code) && readSession(magasin)?.token === s.token) oublier();
      throw e;
    }
  }
  // Chaque session se ferme avec son propre jeton.
  // Faux si le serveur n'a pas répondu ; un jeton refusé est déjà fermé.
  async function fermer(s) {
    try {
      await appeler("DELETE", `tokens/${Number(s.id)}`, { jeton: s.token });
    } catch (e) {
      return SESSION_ENDED.has(e.code) || e.code === "device_not_found";
    }
    return true;
  }

  // Remplace la session de ce navigateur, sauf si on s'est déconnecté pendant l'attente ou si la
  // clé enregistrée est celle d'un autre compte.
  async function installer(v, epoque) {
    const { nom } = compte.etat();
    const refus = epoque !== magasin.epoque ? "invalid_token" : (nom ?? v.account_name) !== v.account_name ? "different_account" : null;
    if (refus) {
      await fermer(v);
      throw new Echec(refus);
    }
    const ancienne = readSession(magasin);
    const { token, id, account_name, account_id, expires_at } = v;
    magasin.ecrire(HISTORIQUE, { api, login_method: "password", token, id, account_name, account_id: String(account_id), expires_at });
    compte.signaler();
    if (ancienne?.api === api) await fermer(ancienne);
  }

  // Preuve du compte GW2, par une sous-clé que ce seul défi rend utilisable. Un défi ne sert qu'une fois :
  // chaque essai en demande un nouveau.
  async function prouver() {
    const { challenge, permissions, urls, expires_at } = await appeler("POST", "challenges");
    return { challenge, subtoken: await compte.sousCle({ permissions, urls, expire: expires_at }) };
  }

  const gestion = () => {
    const s = session();
    if (!s) throw new Echec("invalid_token");
    return s;
  };
  const lireProfil = () => avecSession("GET", "account");
  const lireCoffre = async (s) => {
    try {
      return (await avecSession("GET", "vault", undefined, s)).vault;
    } catch (e) {
      if (e.code === "vault_empty") return null;
      throw e;
    }
  };

  const historique = {
    // Le jeton n'en sort pas.
    session() {
      const s = session();
      return s && { id: s.id, compte: s.account_name, expire: new Date(s.expires_at) };
    },
    // Vrai si ce navigateur contient déjà un autre compte GW2 que celui-ci.
    autreCompte(nom) {
      const actuel = compte.etat().nom ?? session()?.compte;
      return !!actuel && actuel !== nom;
    },
    // Rend ce qu'il est advenu de la clé du coffre : « reprise », « gardee » (celle du navigateur
    // sert déjà), « vide », « illisible » ou « absente » (serveur muet).
    async connecterMotDePasse(saisie, motDePasse) {
      const { epoque } = magasin;
      const courriel = normaliserCourriel(saisie);
      const { preuve, cleCoffre } = await deriver(courriel, motDePasse);
      const v = await appeler("POST", "sessions", { corps: { email: courriel, password_proof: preuve } });
      await installer(v, epoque);
      const presente = !!compte.etat().nom;
      try {
        const coffre = await lireCoffre(v);
        if (!coffre) return presente ? "gardee" : "vide";
        const cle = await ouvrirCoffre(cleCoffre, String(v.account_id), coffre);
        if (session()?.token !== v.token) return "gardee";
        if (compte.etat().nom) {
          compte.marquerCoffre(true, cle); // seulement si c'est la même clé
          return "gardee";
        }
        compte.reprendre(cle, v.account_name); // la lecture des succès continue sans nous
        return "reprise";
      } catch (e) {
        if (presente) return "gardee";
        return e.code === "vault_unreadable" ? "illisible" : "absente";
      }
    },
    // Ferme la session et vide le navigateur, même si le serveur ne répond pas (rend alors faux).
    async deconnecter() {
      const s = readSession(magasin);
      compte.effacer();
      return s?.api === api ? fermer(s) : true;
    },
    // Vrai seulement si le serveur confirme garder la clé de ce navigateur : elle peut alors être effacée.
    async cleGardee() {
      if (!compte.etat().coffre || !session()) return false;
      return lireProfil().then((p) => p.vault === true, () => false);
    },

    // Profil, après avoir prouvé de nouveau l'appartenance aux guildes si la clé est là. Le serveur la
    // garde 30 jours : une fois par jour suffit, et une guilde rejointe est vue dès le lendemain.
    async profil() {
      const p = await lireProfil();
      if (!session() || !compte.etat().nom) return p;
      if (Date.parse(p.membership_expires_at) - maintenant() > 29 * 864e5) return p;
      try {
        return await avecSession("POST", "membership", await prouver());
      } catch (e) {
        return { ...p, echec: e.code };
      }
    },
    // Demande le mail qui crée le compte : la clé prouve le compte GW2, sans ouvrir de session.
    async associerCourriel(saisie) {
      const courriel = normaliserCourriel(saisie);
      const { nom } = compte.etat();
      const proof = await prouver();
      // The key was removed or replaced meanwhile: the player did not ask this for another account.
      if (compte.etat().nom !== nom) throw new Echec("invalid_subtoken");
      await appeler("POST", "email-links", { corps: { email: courriel, ...proof } });
      return courriel;
    },
    oublier: (saisie) => appeler("POST", "password-resets", { corps: { email: normaliserCourriel(saisie) } }),
    apercuLien: (jeton) => appeler("POST", "email-links/preview", { corps: { token: jeton } }),
    async confirmerLien(jeton, { email: courriel, account_name: nom }, motDePasse) {
      // Avant d'user le lien, qui ne sert qu'une fois.
      if (historique.autreCompte(nom)) throw new Echec("different_account");
      const { epoque } = magasin;
      const { preuve } = await deriver(courriel, motDePasse);
      if (epoque !== magasin.epoque) throw new Echec("invalid_token");
      const v = await appeler("POST", "email-links/confirm", { corps: { token: jeton, password_proof: preuve } });
      // Le coffre est vide après une création comme après un oubli.
      compte.marquerCoffre(false);
      await installer(v, epoque);
    },
    // Rend faux si la clé du coffre n'a pas pu suivre : le coffre est alors vidé.
    async changerMotDePasse(ancien, nouveau) {
      const s = gestion();
      const { email: courriel, vault: rempli } = await lireProfil();
      const avant = await deriver(courriel, ancien);
      const apres = await deriver(courriel, nouveau);
      const actuel = rempli ? await lireCoffre(s) : null;
      let coffre = null;
      if (actuel) {
        try {
          coffre = await fermerCoffre(apres.cleCoffre, s.account_id, await ouvrirCoffre(avant.cleCoffre, s.account_id, actuel));
        } catch (e) {
          // Ancien mot de passe faux, le plus souvent : le serveur refuse alors la demande sans rien changer.
          if (e.code !== "vault_unreadable") throw e;
        }
      }
      await avecSession("PUT", "password", { password_proof: avant.preuve, new_password_proof: apres.preuve, vault: coffre }, s);
      if (!coffre) compte.marquerCoffre(false);
      return !actuel || !!coffre;
    },
    // Le mot de passe n'étant gardé nulle part, il est redemandé et vérifié : une faute de frappe
    // donnerait un coffre impossible à rouvrir. La session de vérification est celle qui range la
    // clé, puis elle est fermée.
    async enregistrerCoffre(motDePasse) {
      const s = gestion();
      const { email: courriel } = await lireProfil();
      const { preuve, cleCoffre } = await deriver(courriel, motDePasse);
      const v = await appeler("POST", "sessions", { corps: { email: courriel, password_proof: preuve } });
      try {
        if (String(v.account_id) !== s.account_id || session()?.token !== s.token) throw new Echec("invalid_token");
        await compte.confier(async (cle) => {
          const coffre = await fermerCoffre(cleCoffre, s.account_id, cle);
          await appeler("PUT", "vault", { corps: { vault: coffre }, jeton: v.token });
        });
      } finally {
        await fermer(v);
      }
    },
    async effacerCoffre() {
      await avecSession("DELETE", "vault", undefined, gestion());
      compte.marquerCoffre(false);
    },
    // La clé du navigateur reste : le site s'utilise sans compte.
    async supprimer(motDePasse) {
      const s = gestion();
      const { email: courriel } = await lireProfil();
      const { preuve } = await deriver(courriel, motDePasse);
      await avecSession("POST", "account/deletion", { password_proof: preuve }, s);
      compte.marquerCoffre(false);
      oublier();
    },
    // Fights whose guild the player has to choose: { total, fights }, at most one hundred at a time.
    aClasser: async () => avecSession("GET", "assignments", undefined, gestion()),
    classer: async (logs, guilde) => avecSession("POST", "assignments", { logs: logs.map(Number), guild_id: guilde }, gestion()),
    combats: ({ page = 1, result = "" } = {}) => avecSession("GET", `fights?${new URLSearchParams({ page, ...(result && { result }) })}`),
    combat: (id) => avecSession("GET", `fights/${Number(id)}`),
    detailsCombat: (id) => avecSession("GET", `fights/${Number(id)}/details`),
    appareils: async () => (await avecSession("GET", "tokens")).tokens,
    revoquer: (id) => avecSession("DELETE", `tokens/${Number(id)}`),
    // Adresse à ouvrir dans un onglet : le programme du PC y attend le code.
    async associer() {
      const { code, expires_at } = await avecSession("POST", "pairings", undefined, gestion());
      return { adresse: `http://127.0.0.1:${portProgramme}/pair?${new URLSearchParams({ server: api, code })}`, expire: Date.parse(expires_at) };
    },
  };
  return historique;
}
