// Name and tag of the guilds, read without a key from the public API of the game and kept while the page lasts.
const API = "https://api.guildwars2.com/v2/guild/";

export function createGuilds({ fetch, timeout = 8e3 }) {
  const cache = new Map();
  async function fetchGuild(id) {
    const r = await fetch(API + encodeURIComponent(id), { referrerPolicy: "no-referrer", credentials: "omit", signal: AbortSignal.timeout(timeout) });
    if (!r.ok) throw new Error();
    const { name, tag } = await r.json();
    if (typeof name !== "string" || !name) throw new Error();
    return typeof tag === "string" && tag ? `${name} [${tag}]` : name;
  }
  return {
    // Readable even if the API does not answer: the start of the id tells two guilds apart.
    fallback: (id) => `Guilde ${String(id).slice(0, 8)}… (nom indisponible)`,
    // Null if the name could not be read; it will be asked again next time.
    name(id) {
      if (!cache.has(id)) cache.set(id, fetchGuild(id).catch(() => (cache.delete(id), null)));
      return cache.get(id);
    },
  };
}
