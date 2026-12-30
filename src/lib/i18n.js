// Translation, usable both at generation time and in the browser (memoire/conventions.md).
// No catalogue is imported here, so a page script only gets the texts its page gives it.

export const LANGUAGES = ["fr", "en"];
export const DEFAULT_LANGUAGE = "fr";
// Each language under its own name: never translated.
export const LANGUAGE_NAMES = { fr: "Français", en: "English" };
// localStorage entry of the chosen language, only read when "/" is opened. Signing out erases it.
export const LANGUAGE_STORAGE_KEY = "gw2-language";

// British English: day before month, 24-hour clock.
const LOCALES = { fr: "fr-FR", en: "en-GB" };

export function localeOf(lang) {
  if (!Object.hasOwn(LOCALES, lang)) throw new Error(`Unknown language: ${lang}`);
  return LOCALES[lang];
}

export const formatNumber = (lang, number, options) => new Intl.NumberFormat(localeOf(lang), options).format(number);

// Date and time, according to the Intl.DateTimeFormat options ("dateStyle", "timeStyle"…).
export const formatDate = (lang, date, options) => new Intl.DateTimeFormat(localeOf(lang), options).format(new Date(date));

// Returns t(key, params) for one catalogue. A text is a sentence with "{name}" parameters,
// or {"one", "other"} chosen by "count". Numbers are written the way of the language:
// pass an identifier or a year as a string. An unknown key or a missing parameter throws.
export function createTranslator(lang, messages) {
  const plurals = new Intl.PluralRules(localeOf(lang));
  return (key, params = {}) => {
    if (!Object.hasOwn(messages, key)) throw new Error(`Unknown text key: ${key} (${lang})`);
    let text = messages[key];
    if (typeof text !== "string") {
      if (typeof params.count !== "number") throw new Error(`Missing parameter "count": ${key} (${lang})`);
      text = text[plurals.select(params.count)] ?? text.other;
    }
    return text.replace(/\{(\w+)\}/g, (_, name) => {
      if (params[name] === undefined) throw new Error(`Missing parameter "${name}": ${key} (${lang})`);
      return typeof params[name] === "number" ? formatNumber(lang, params[name]) : String(params[name]);
    });
  };
}

// In the browser: t(key, params) over the texts written by components/PageMessages.astro.
export function pageTranslator(root = document) {
  const element = root.getElementById("messages");
  return createTranslator(element.dataset.lang, JSON.parse(element.textContent));
}
