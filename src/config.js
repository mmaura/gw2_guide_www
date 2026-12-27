export const NOM_SITE = "Portail Guild Wars 2";

// Sites autorisés à afficher le portail en iframe : le serveur doit envoyer le même en-tête frame-ancestors (memoire/architecture.md).
export const HOTES_IFRAME = ["https://vote-guilde.uberjoe01.workers.dev"];

// Serveur d'historique (serveur/), sans « / » final. Se règle à la génération avec
// PUBLIC_API ; vide, la fonction Historique reste « à venir ».
// "/" means the origin of the page itself: the same build then serves any address (DEPLOIEMENT.md).
export const HISTORIQUE_API = import.meta.env.PUBLIC_API ?? (import.meta.env.DEV ? "http://127.0.0.1:8787" : "");

// Port de gw2_arcdps_loader, le programme du PC du joueur (memoire/programme-pc.md). Ne plus le changer une fois publié.
export const PORT_PROGRAMME = 28787;
