export const SITE_NAME = "Portail Guild Wars 2";

// Sites allowed to show the portal in an iframe: the server must send the same frame-ancestors header (memoire/architecture.md).
export const IFRAME_HOSTS = ["https://vote-guilde.uberjoe01.workers.dev"];

// History server (serveur/), without a final "/". Set at generation time with
// PUBLIC_API; empty, the history feature stays "coming soon".
// "/" means the origin of the page itself: the same build then serves any address (DEPLOIEMENT.md).
export const HISTORY_API = import.meta.env.PUBLIC_API ?? (import.meta.env.DEV ? "http://127.0.0.1:8787" : "");

// Port of gw2_arcdps_loader, the program on the player's PC (memoire/programme-pc.md). Do not change it once published.
export const PROGRAM_PORT = 28787;
