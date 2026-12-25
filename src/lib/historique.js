// Session de l'historique : connexion par sous-clé, appareils, association d'un PC.
// Contrat avec le serveur : memoire/historique.md. Le jeton ne va qu'à notre serveur.
import { Echec, HISTORIQUE } from "./compte.js";

export const MESSAGES_HISTORIQUE = {
  absent: "Le serveur d'historique ne répond pas. Le reste du site fonctionne ; réessayer plus tard.",
  jeton: "La session a pris fin. Se reconnecter pour continuer.",
  guilde: "Ce compte Guild Wars 2 n'est pas membre de la guilde : l'historique lui est fermé.",
  fermee: "La connexion à l'historique n'est pas encore ouverte.",
  defi: "La demande a expiré. Réessayer.",
  sous_cle: "Le serveur n'a pas pu vérifier le compte. Réessayer, ou enregistrer une autre clé.",
  gw2: "L'API de Guild Wars 2 ne répond pas au serveur. Réessayer plus tard.",
  debit: "Trop de demandes. Réessayer dans une minute.",
  inconnu: "Cet appareil est déjà révoqué.",
};

export function creerHistorique({ api, fetch, magasin, compte, portProgramme, maintenant = Date.now, delai = 20e3 }) {
  async function appeler(methode, chemin, { corps, jeton } = {}) {
    let r, v;
    try {
      r = await fetch(`${api}/api/${chemin}`, {
        method: methode, cache: "no-store", credentials: "omit", referrerPolicy: "no-referrer", signal: AbortSignal.timeout(delai),
        headers: { ...(corps && { "Content-Type": "application/json" }), ...(jeton && { Authorization: `Bearer ${jeton}` }) },
        body: corps && JSON.stringify(corps),
      });
      v = await r.json();
    } catch {
      throw new Echec("absent");
    }
    if (r.ok) return v;
    // Un proxy peut répondre à la place du serveur : sans code connu, il est absent.
    throw new Echec(v?.code in MESSAGES_HISTORIQUE ? v.code : "absent");
  }

  // Une session vaut pour le compte de la clé enregistrée, et pour lui seul.
  function session() {
    const s = magasin.lire(HISTORIQUE);
    return s && s.api === api && s.compte === compte.etat().nom && Date.parse(s.expire_le) > maintenant() ? s : null;
  }
  async function avecSession(methode, chemin) {
    const s = session();
    if (!s) throw new Echec("jeton");
    try {
      return await appeler(methode, chemin, { jeton: s.jeton });
    } catch (e) {
      if (e.code === "jeton" && magasin.lire(HISTORIQUE)?.jeton === s.jeton) magasin.effacer(HISTORIQUE);
      throw e;
    }
  }

  return {
    // Le jeton n'en sort pas.
    session() {
      const s = session();
      return s && { id: s.id, compte: s.compte, expire: new Date(s.expire_le) };
    },
    async connecter() {
      const ancienne = session();
      const nom = compte.etat().nom;
      const { defi, permissions, urls, expire_le } = await appeler("POST", "defis");
      const sous_cle = await compte.sousCle({ permissions, urls, expire: expire_le });
      const v = await appeler("POST", "connexions", { corps: { defi, sous_cle } });
      const oublier = (id) => appeler("DELETE", `jetons/${id}`, { jeton: v.jeton }).catch(() => {});
      // Clé effacée ou changée pendant l'attente : la session n'a plus lieu d'être.
      if (compte.etat().nom !== nom || v.compte !== nom) {
        await oublier(v.id);
        throw new Echec("sous_cle");
      }
      magasin.ecrire(HISTORIQUE, { api, jeton: v.jeton, id: v.id, compte: v.compte, expire_le: v.expire_le });
      if (ancienne) await oublier(ancienne.id);
    },
    async deconnecter() {
      const s = session();
      magasin.effacer(HISTORIQUE);
      if (s) await appeler("DELETE", `jetons/${s.id}`, { jeton: s.jeton }).catch(() => {});
    },
    appareils: async () => (await avecSession("GET", "jetons")).jetons,
    revoquer: (id) => avecSession("DELETE", `jetons/${Number(id)}`),
    // Adresse à ouvrir dans un onglet : le programme du PC y attend le code.
    async associer() {
      const { code, expire_le } = await avecSession("POST", "associations");
      return { adresse: `http://127.0.0.1:${portProgramme}/associer?${new URLSearchParams({ serveur: api, code })}`, expire: Date.parse(expire_le) };
    },
  };
}
