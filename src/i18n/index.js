// The catalogues of the site, for generation time only: a page script uses lib/i18n.js.
import { createTranslator, localeOf } from "../lib/i18n.js";
import en from "./en.json" with { type: "json" };
import fr from "./fr.json" with { type: "json" };

export const catalogues = { fr, en };

const translators = Object.fromEntries(Object.entries(catalogues).map(([lang, messages]) => [lang, createTranslator(lang, messages)]));

export function t(lang, key, params) {
  localeOf(lang);
  return translators[lang](key, params);
}

// The texts of one language whose key starts with one of the prefixes, for a page script.
export function messagesFor(lang, prefixes) {
  localeOf(lang);
  const entries = Object.entries(catalogues[lang]);
  for (const prefix of prefixes)
    if (!entries.some(([key]) => key.startsWith(prefix))) throw new Error(`No text key starts with: ${prefix} (${lang})`);
  return Object.fromEntries(entries.filter(([key]) => prefixes.some((prefix) => key.startsWith(prefix))));
}
