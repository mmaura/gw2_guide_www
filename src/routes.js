// The only table of the addresses of the site and of their parameters, by language
// (memoire/conventions.md). /fichiers/ and /illustrations/ are shared by both languages.
import { LANGUAGES, localeOf } from "./lib/i18n.js";

export const routes = {
  home: { fr: "/", en: "/en/" },
  // In English, a single page: the guides only exist in French.
  guides: { fr: "/guides/", en: "/en/guides/" },
  history: { fr: "/historique/", en: "/en/history/", params: { fight: { fr: "combat", en: "fight" }, result: { fr: "resultat", en: "result" }, page: { fr: "page", en: "page" } } },
  account: { fr: "/compte/", en: "/en/account/" },
  credits: { fr: "/credits/", en: "/en/credits/" },
  mentor: { fr: "/mentor/", en: "/en/mentor/" },
  searchIndex: { fr: "/recherche.json", en: "/en/search.json" },
};

export function path(id, lang) {
  localeOf(lang);
  return routes[id][lang];
}

// The same address (path, query and fragment) in another language. An address
// which is not in the table is shared by both languages and stays as it is.
export function switchLanguage(address, lang) {
  localeOf(lang);
  const url = new URL(address, "http://site.invalid");
  // A guide page has no English version, and its parameters and anchors make no sense elsewhere.
  if (url.pathname.startsWith(routes.guides.fr) && url.pathname !== routes.guides.fr)
    return lang === "fr" ? url.pathname + url.search + url.hash : routes.guides[lang];
  for (const route of Object.values(routes)) {
    const from = LANGUAGES.find((l) => route[l] === url.pathname);
    if (!from) continue;
    if (from === lang) break;
    const names = new Map(Object.values(route.params ?? {}).map((param) => [param[from], param[lang]]));
    const query = new URLSearchParams([...url.searchParams].map(([name, value]) => [names.get(name) ?? name, value])).toString();
    return route[lang] + (query && `?${query}`) + url.hash;
  }
  return url.pathname + url.search + url.hash;
}
