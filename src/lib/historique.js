// Sessions et compte sur notre serveur : connexion par mot de passe, profil, coffre, appareils.
// Contrats : memoire/historique.md et memoire/compte-utilisateur.md. Le jeton ne va qu'à notre serveur.
import { deriver, fermerCoffre, normaliserCourriel, ouvrirCoffre } from "./chiffrement.js";
import { Echec, HISTORIQUE, MESSAGES } from "./compte.js";

export const MESSAGES_HISTORIQUE = {
  absent: "Le serveur d'historique ne répond pas. Le reste du site fonctionne ; réessayer plus tard.",
  jeton: "La session a pris fin. Se reconnecter pour continuer.",
  guilde: "Ce compte Guild Wars 2 n'est membre d'aucune guilde admise sur ce site.",
  fermee: "Aucune guilde n'est encore admise sur ce site : la vérification des comptes est fermée.",
  requete: "Le serveur n'a pas compris la demande. Recharger la page, puis réessayer.",
  defi: "La demande a expiré. Réessayer.",
  sous_cle: "Le serveur n'a pas pu vérifier le compte. Réessayer, ou enregistrer une autre clé.",
  gw2: "L'API de Guild Wars 2 ne répond pas au serveur. Réessayer plus tard.",
  debit: "Trop de demandes. Réessayer dans une minute.",
  inconnu: "Cet appareil est déjà révoqué.",
  portee: "Cette action demande d'être connecté avec son adresse mail et son mot de passe.",
  non_verifie: "Cette action demande un compte vérifié : adresse mail confirmée et mot de passe créé.",
  appartenance: "L'appartenance à la guilde est à vérifier de nouveau : enregistrer sa clé API, puis revenir sur cette page.",
  autre_compte: MESSAGES.autre_compte,
  identifiants: "Adresse mail ou mot de passe incorrect.",
  mot_de_passe: "Le mot de passe doit faire au moins 12 caractères.",
  courriel: "Cette adresse mail n'est pas valable. Les lettres accentuées n'y sont pas acceptées.",
  courriel_ferme: "Le serveur ne peut pas encore envoyer de mails. Réessayer plus tard.",
  courriel_pris: "Cette adresse mail sert déjà à un autre compte.",
  deja_verifie: "Ce compte Guild Wars 2 a déjà un compte sur ce site : se connecter avec son adresse mail et son mot de passe.",
  lien: "Ce lien ne fonctionne plus : il a expiré, a déjà servi, ou un mail plus récent le remplace. En demander un nouveau.",
  classement: "Un de ces combats n'est plus à classer, ou cette guilde n'est plus possible. La liste est à jour, recommencer.",
  coffre_vide: "Aucune clé n'est gardée sur le serveur.",
  combat: "Ce combat n'existe pas, ou votre compte ne peut pas le lire.",
  details: "Le détail de ce combat n'est pas disponible sur le serveur.",
  chiffrement: "Ce navigateur ne peut pas chiffrer ici. Ouvrir le site avec une adresse qui commence par « https », dans un navigateur à jour.",
};
// Same refusal as "debit", when the server says how long to wait.
const RETRY_MESSAGES = {
  one: "Trop de demandes. Réessayer dans {count} minute.",
  other: "Trop de demandes. Réessayer dans {count} minutes.",
};
const minutePlural = new Intl.PluralRules("fr");
function explainWait(seconds) {
  const count = Math.ceil(seconds / 60);
  return (RETRY_MESSAGES[minutePlural.select(count)] ?? RETRY_MESSAGES.other).replace("{count}", count);
}
export const expliquer = (e) => (e.code === "debit" && e.retryAfter > 0 ? explainWait(e.retryAfter) : null) || MESSAGES_HISTORIQUE[e.code] || MESSAGES[e.code] || MESSAGES_HISTORIQUE.absent;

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
      throw new Echec("absent");
    }
    if (r.ok) return v;
    // Un proxy peut répondre à la place du serveur : sans code connu, il est absent.
    throw new Echec(v?.code in MESSAGES_HISTORIQUE ? v.code : "absent", Number(r.headers.get("Retry-After")) || undefined);
  }

  // Une session ne vaut que si la clé enregistrée, s'il y en a une, est celle du même compte.
  function session() {
    const s = magasin.lire(HISTORIQUE);
    // Left by an older version of the site, which could sign in with the API key: the server no longer knows it.
    if (s && s.connexion !== "mot_de_passe") {
      magasin.effacer(HISTORIQUE);
      return null;
    }
    if (!s || s.api !== api || !(Date.parse(s.expire_le) > maintenant())) return null;
    const { nom } = compte.etat();
    return !nom || s.compte === nom ? s : null;
  }
  function oublier() {
    magasin.effacer(HISTORIQUE);
    compte.signaler();
  }
  async function avecSession(methode, chemin, corps, s = session()) {
    if (!s) throw new Echec("jeton");
    try {
      return await appeler(methode, chemin, { corps, jeton: s.jeton });
    } catch (e) {
      if (e.code === "jeton" && magasin.lire(HISTORIQUE)?.jeton === s.jeton) oublier();
      throw e;
    }
  }
  // Chaque session se ferme avec son propre jeton.
  // Faux si le serveur n'a pas répondu ; un jeton refusé est déjà fermé.
  async function fermer(s) {
    try {
      await appeler("DELETE", `jetons/${Number(s.id)}`, { jeton: s.jeton });
    } catch (e) {
      return e.code === "jeton" || e.code === "inconnu";
    }
    return true;
  }

  // Remplace la session de ce navigateur, sauf si on s'est déconnecté pendant l'attente ou si la
  // clé enregistrée est celle d'un autre compte.
  async function installer(v, epoque) {
    const { nom } = compte.etat();
    const refus = epoque !== magasin.epoque ? "jeton" : (nom ?? v.compte) !== v.compte ? "autre_compte" : null;
    if (refus) {
      await fermer(v);
      throw new Echec(refus);
    }
    const ancienne = magasin.lire(HISTORIQUE);
    const { jeton, id, compte: titulaire, compte_id, expire_le } = v;
    magasin.ecrire(HISTORIQUE, { api, connexion: "mot_de_passe", jeton, id, compte: titulaire, compte_id: String(compte_id), expire_le });
    compte.signaler();
    if (ancienne?.api === api) await fermer(ancienne);
  }

  // Preuve du compte GW2, par une sous-clé que ce seul défi rend utilisable. Un défi ne sert qu'une fois :
  // chaque essai en demande un nouveau.
  async function prouver() {
    const { defi, permissions, urls, expire_le } = await appeler("POST", "defis");
    return { defi, sous_cle: await compte.sousCle({ permissions, urls, expire: expire_le }) };
  }

  const gestion = () => {
    const s = session();
    if (!s) throw new Echec("jeton");
    return s;
  };
  const lireProfil = () => avecSession("GET", "compte");
  const lireCoffre = async (s) => {
    try {
      return (await avecSession("GET", "coffre", undefined, s)).coffre;
    } catch (e) {
      if (e.code === "coffre_vide") return null;
      throw e;
    }
  };

  const historique = {
    // Le jeton n'en sort pas.
    session() {
      const s = session();
      return s && { id: s.id, compte: s.compte, expire: new Date(s.expire_le) };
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
      const v = await appeler("POST", "sessions", { corps: { courriel, preuve } });
      await installer(v, epoque);
      const presente = !!compte.etat().nom;
      try {
        const coffre = await lireCoffre(v);
        if (!coffre) return presente ? "gardee" : "vide";
        const cle = await ouvrirCoffre(cleCoffre, String(v.compte_id), coffre);
        if (session()?.jeton !== v.jeton) return "gardee";
        if (compte.etat().nom) {
          compte.marquerCoffre(true, cle); // seulement si c'est la même clé
          return "gardee";
        }
        compte.reprendre(cle, v.compte); // la lecture des succès continue sans nous
        return "reprise";
      } catch (e) {
        if (presente) return "gardee";
        return e.code === "coffre_illisible" ? "illisible" : "absente";
      }
    },
    // Ferme la session et vide le navigateur, même si le serveur ne répond pas (rend alors faux).
    async deconnecter() {
      const s = magasin.lire(HISTORIQUE);
      compte.effacer();
      return s?.api === api ? fermer(s) : true;
    },
    // Vrai seulement si le serveur confirme garder la clé de ce navigateur : elle peut alors être effacée.
    async cleGardee() {
      if (!compte.etat().coffre || !session()) return false;
      return lireProfil().then((p) => p.coffre === true, () => false);
    },

    // Profil, après avoir prouvé de nouveau l'appartenance aux guildes si la clé est là. Le serveur la
    // garde 30 jours : une fois par jour suffit, et une guilde rejointe est vue dès le lendemain.
    async profil() {
      const p = await lireProfil();
      if (!session() || !compte.etat().nom) return p;
      if (Date.parse(p.appartenance_expire_le) - maintenant() > 29 * 864e5) return p;
      try {
        return await avecSession("POST", "appartenance", await prouver());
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
      if (compte.etat().nom !== nom) throw new Echec("sous_cle");
      await appeler("POST", "courriels", { corps: { courriel, ...proof } });
      return courriel;
    },
    oublier: (saisie) => appeler("POST", "oublis", { corps: { courriel: normaliserCourriel(saisie) } }),
    apercuLien: (jeton) => appeler("POST", "courriels/apercu", { corps: { jeton } }),
    async confirmerLien(jeton, { courriel, compte: nom }, motDePasse) {
      // Avant d'user le lien, qui ne sert qu'une fois.
      if (historique.autreCompte(nom)) throw new Echec("autre_compte");
      const { epoque } = magasin;
      const { preuve } = await deriver(courriel, motDePasse);
      if (epoque !== magasin.epoque) throw new Echec("jeton");
      const v = await appeler("POST", "courriels/confirmer", { corps: { jeton, preuve } });
      // Le coffre est vide après une création comme après un oubli.
      compte.marquerCoffre(false);
      await installer(v, epoque);
    },
    // Rend faux si la clé du coffre n'a pas pu suivre : le coffre est alors vidé.
    async changerMotDePasse(ancien, nouveau) {
      const s = gestion();
      const { courriel, coffre: rempli } = await lireProfil();
      const avant = await deriver(courriel, ancien);
      const apres = await deriver(courriel, nouveau);
      const actuel = rempli ? await lireCoffre(s) : null;
      let coffre = null;
      if (actuel) {
        try {
          coffre = await fermerCoffre(apres.cleCoffre, s.compte_id, await ouvrirCoffre(avant.cleCoffre, s.compte_id, actuel));
        } catch (e) {
          // Ancien mot de passe faux, le plus souvent : le serveur refuse alors la demande sans rien changer.
          if (e.code !== "coffre_illisible") throw e;
        }
      }
      await avecSession("PUT", "mot-de-passe", { preuve: avant.preuve, nouvelle_preuve: apres.preuve, coffre }, s);
      if (!coffre) compte.marquerCoffre(false);
      return !actuel || !!coffre;
    },
    // Le mot de passe n'étant gardé nulle part, il est redemandé et vérifié : une faute de frappe
    // donnerait un coffre impossible à rouvrir. La session de vérification est celle qui range la
    // clé, puis elle est fermée.
    async enregistrerCoffre(motDePasse) {
      const s = gestion();
      const { courriel } = await lireProfil();
      const { preuve, cleCoffre } = await deriver(courriel, motDePasse);
      const v = await appeler("POST", "sessions", { corps: { courriel, preuve } });
      try {
        if (String(v.compte_id) !== s.compte_id || session()?.jeton !== s.jeton) throw new Echec("jeton");
        await compte.confier(async (cle) => {
          const coffre = await fermerCoffre(cleCoffre, s.compte_id, cle);
          await appeler("PUT", "coffre", { corps: { coffre }, jeton: v.jeton });
        });
      } finally {
        await fermer(v);
      }
    },
    async effacerCoffre() {
      await avecSession("DELETE", "coffre", undefined, gestion());
      compte.marquerCoffre(false);
    },
    // La clé du navigateur reste : le site s'utilise sans compte.
    async supprimer(motDePasse) {
      const s = gestion();
      const { courriel } = await lireProfil();
      const { preuve } = await deriver(courriel, motDePasse);
      await avecSession("POST", "compte/suppression", { preuve }, s);
      compte.marquerCoffre(false);
      oublier();
    },
    // Combats dont le joueur doit choisir la guilde : { total, combats }, cent au plus à la fois.
    aClasser: async () => avecSession("GET", "classements", undefined, gestion()),
    classer: async (logs, guilde) => avecSession("POST", "classements", { logs: logs.map(Number), guilde }, gestion()),
    combats: ({ page = 1, resultat = "" } = {}) => avecSession("GET", `combats?${new URLSearchParams({ page, ...(resultat && { resultat }) })}`),
    combat: (id) => avecSession("GET", `combats/${Number(id)}`),
    detailsCombat: (id) => avecSession("GET", `combats/${Number(id)}/details`),
    appareils: async () => (await avecSession("GET", "jetons")).jetons,
    revoquer: (id) => avecSession("DELETE", `jetons/${Number(id)}`),
    // Adresse à ouvrir dans un onglet : le programme du PC y attend le code.
    async associer() {
      const { code, expire_le } = await avecSession("POST", "associations", undefined, gestion());
      return { adresse: `http://127.0.0.1:${portProgramme}/associer?${new URLSearchParams({ serveur: api, code })}`, expire: Date.parse(expire_le) };
    },
  };
  return historique;
}
