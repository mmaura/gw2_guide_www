// The only table of the addresses of the site and of their parameters, by language
// (memoire/conventions.md). /fichiers/ and /illustrations/ are shared by both languages.
import { LANGUAGES, localeOf } from "./lib/i18n.js";

export const routes = {
  home: { fr: "/", en: "/en/" },
  // In English, a single page: the guides only exist in French.
  guides: { fr: "/guides/", en: "/en/guides/" },
  history: { fr: "/historique/", en: "/en/history/", params: { fight: { fr: "combat", en: "fight" }, result: { fr: "resultat", en: "result" }, page: { fr: "page", en: "page" } } },
  account: {
    fr: "/compte/", en: "/en/account/",
    anchors: {
      signIn: { fr: "connexion", en: "sign-in" }, apiKey: { fr: "cle-api", en: "api-key" },
      profile: { fr: "profil", en: "profile" }, unassigned: { fr: "a-classer", en: "unassigned" },
      devices: { fr: "appareils", en: "devices" }, upload: { fr: "import", en: "upload" },
      features: { fr: "possibilites", en: "features" }, dataProtection: { fr: "protection", en: "data-protection" },
    },
  },
  credits: { fr: "/credits/", en: "/en/credits/" },
  mentor: { fr: "/mentor/", en: "/en/mentor/" },
  searchIndex: { fr: "/recherche.json", en: "/en/search.json" },
};

export function path(id, lang) {
  localeOf(lang);
  return routes[id][lang];
}

// Identifier of a section of a page, without "#".
export function anchor(name, lang) {
  localeOf(lang);
  return Object.values(routes).find((route) => route.anchors?.[name]).anchors[name][lang];
}

// English pages not written yet: their links lead to the English home page.
// Each lot of the translation removes its own (memoire/a-faire.md).
const PENDING = ["mentor"].map((id) => routes[id].en);

// The address itself, or the English home page if it does not exist yet.
export function published(address) {
  return PENDING.includes(new URL(address, "http://site.invalid").pathname) ? routes.home.en : address;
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
    const anchors = new Map(Object.values(route.anchors ?? {}).map((names) => [`#${names[from]}`, `#${names[lang]}`]));
    return route[lang] + (query && `?${query}`) + (anchors.get(url.hash) ?? url.hash);
  }
  return url.pathname + url.search + url.hash;
}
