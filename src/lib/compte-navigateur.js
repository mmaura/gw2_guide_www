// Le compte et la session partagés par tous les scripts d'une page.
import { HISTORIQUE_API, PORT_PROGRAMME } from "../config.js";
import { creerCompte, ouvrir } from "./compte.js";
import { creerGuildes } from "./guildes.js";
import { creerHistorique } from "./historique.js";

export const magasin = ouvrir(() => localStorage, () => sessionStorage);
const appel = fetch.bind(window);
export const compte = creerCompte({ fetch: appel, magasin, enLigne: () => navigator.onLine });
export const guildes = creerGuildes({ fetch: appel });
// Nul si le site est généré sans serveur d'historique.
export const historique = HISTORIQUE_API
  ? creerHistorique({ api: new URL(HISTORIQUE_API, location.origin).href.replace(/\/$/, ""), fetch: appel, magasin, compte, portProgramme: PORT_PROGRAMME })
  : null;
