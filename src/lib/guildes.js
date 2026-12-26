// Nom et tag des guildes, lus sans clé dans l'API publique du jeu et gardés le temps de la page.
const API = "https://api.guildwars2.com/v2/guild/";

export function creerGuildes({ fetch, delai = 8e3 }) {
  const lues = new Map();
  async function demander(id) {
    const r = await fetch(API + encodeURIComponent(id), { referrerPolicy: "no-referrer", credentials: "omit", signal: AbortSignal.timeout(delai) });
    if (!r.ok) throw new Error();
    const { name, tag } = await r.json();
    if (typeof name !== "string" || !name) throw new Error();
    return typeof tag === "string" && tag ? `${name} [${tag}]` : name;
  }
  return {
    // Lisible même si l'API ne répond pas : le début de l'identifiant distingue deux guildes.
    repli: (id) => `Guilde ${String(id).slice(0, 8)}… (nom indisponible)`,
    // Nul si le nom n'a pas pu être lu ; il sera redemandé la fois suivante.
    nom(id) {
      if (!lues.has(id)) lues.set(id, demander(id).catch(() => (lues.delete(id), null)));
      return lues.get(id);
    },
  };
}
