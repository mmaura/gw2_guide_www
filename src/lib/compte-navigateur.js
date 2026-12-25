// Le compte partagé par tous les scripts d'une page.
import { creerCompte, ouvrir } from "./compte.js";

export const magasin = ouvrir(() => localStorage);
export const compte = creerCompte({ fetch: fetch.bind(window), magasin, enLigne: () => navigator.onLine });
