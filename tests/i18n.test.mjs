import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import test from "node:test";
import { fileURLToPath } from "node:url";
import { catalogues, messagesFor, t } from "../src/i18n/index.js";
import { createTranslator, DEFAULT_LANGUAGE, formatDate, formatNumber, LANGUAGES, pageTranslator } from "../src/lib/i18n.js";
import { anchor, path, published, routes, switchLanguage } from "../src/routes.js";

const parameters = (text) => [...new Set([...JSON.stringify(text).matchAll(/\{(\w+)\}/g)].map((m) => m[1]))].sort();

const sourceRoot = fileURLToPath(new URL("../src/", import.meta.url));
const sources = readdirSync(sourceRoot, { recursive: true })
  .filter((file) => /\.(astro|js|ts)$/.test(file))
  .map((file) => readFileSync(`${sourceRoot}/${file}`, "utf8"))
  .join("\n");

test("both languages have the same keys, parameters and kinds of text", () => {
  assert.deepEqual(Object.keys(catalogues), LANGUAGES);
  assert.equal(DEFAULT_LANGUAGE, "fr");
  assert.deepEqual(Object.keys(catalogues.en).sort(), Object.keys(catalogues.fr).sort());
  for (const [key, text] of Object.entries(catalogues.fr)) {
    const other = catalogues.en[key];
    assert.equal(typeof other, typeof text, key);
    assert.deepEqual(parameters(other), parameters(text), key);
    for (const value of [text, other]) {
      if (typeof value === "string") assert.ok(value, key);
      else assert.deepEqual(Object.keys(value).sort(), ["one", "other"], key);
    }
  }
});

// A key is used as t(…, "key"), or kept in a property whose name ends with "Key".
test("no key used by the code is missing, and no key is unused", () => {
  const used = new Set([...sources.matchAll(/(?:\bt\(\s*(?:[^,()"']+,\s*|["'](?:fr|en)["'],\s*)?|\w*Key:\s*)["']([\w-]+(?:\.[\w-]+)+)["']/g)].map((m) => m[1]));
  const keys = Object.keys(catalogues.fr);
  assert.deepEqual([...used].filter((key) => !keys.includes(key)), [], "missing keys");
  assert.deepEqual(keys.filter((key) => !used.has(key)), [], "unused keys");
});

test("plural at 0, 1 and 2 in both languages", () => {
  const french = createTranslator("fr", { fights: { one: "{count} combat", other: "{count} combats" } });
  const english = createTranslator("en", { fights: { one: "{count} fight", other: "{count} fights" } });
  assert.deepEqual([0, 1, 2].map((count) => french("fights", { count })), ["0 combat", "1 combat", "2 combats"]);
  assert.deepEqual([0, 1, 2].map((count) => english("fights", { count })), ["0 fights", "1 fight", "2 fights"]);
});

test("parameters, numbers and dates follow the language", () => {
  const messages = { total: "Total: {value}" };
  assert.equal(createTranslator("en", messages)("total", { value: 1234.5 }), "Total: 1,234.5");
  assert.equal(createTranslator("en", messages)("total", { value: "2026" }), "Total: 2026");
  assert.equal(formatNumber("fr", 0.5), "0,5");
  const options = { dateStyle: "long", timeStyle: "short", timeZone: "UTC" };
  assert.match(formatDate("en", "2026-12-03T21:05:00Z", options), /^3 December 2026 at 21:05$/);
  assert.match(formatDate("fr", "2026-12-03T21:05:00Z", options), /^3 décembre 2026 à 21:05$/);
});

test("an unknown key, language or parameter fails loudly", () => {
  assert.throws(() => t("fr", "site.unknown"), /Unknown text key/);
  assert.throws(() => t("fr", "toString"), /Unknown text key/);
  assert.throws(() => t("de", "site.name"), /Unknown language/);
  assert.throws(() => createTranslator("fr", { a: "{name}" })("a"), /Missing parameter/);
  assert.throws(() => createTranslator("fr", { a: { one: "", other: "" } })("a"), /Missing parameter/);
  assert.throws(() => messagesFor("fr", ["unknown."]), /No text key/);
});

test("a page script gets the texts of its language only", () => {
  const messages = messagesFor("en", ["site."]);
  assert.deepEqual(messages, { "site.name": catalogues.en["site.name"] });
  const element = { dataset: { lang: "en" }, textContent: JSON.stringify(messages) };
  assert.equal(pageTranslator({ getElementById: () => element })("site.name"), "Guild Wars 2 Portal");
});

test("every address exists in both languages and switches back and forth", () => {
  for (const id of Object.keys(routes)) {
    assert.equal(switchLanguage(path(id, "fr"), "en"), path(id, "en"), id);
    assert.equal(switchLanguage(path(id, "en"), "fr"), path(id, "fr"), id);
  }
});

test("switching language translates the parameters and keeps their values", () => {
  assert.equal(switchLanguage("/historique/?combat=42", "en"), "/en/history/?fight=42");
  assert.equal(switchLanguage("/historique/?resultat=down&page=3", "en"), "/en/history/?result=down&page=3");
  assert.equal(switchLanguage("/en/history/?result=try&page=2#top", "fr"), "/historique/?resultat=try&page=2#top");
  assert.equal(switchLanguage("/historique/?combat=42", "fr"), "/historique/?combat=42");
  assert.equal(switchLanguage("/compte/?q=a+b", "en"), "/en/account/?q=a+b");
});

test("the anchors of the account page follow the language", () => {
  assert.equal(switchLanguage("/compte/#a-classer", "en"), "/en/account/#unassigned");
  assert.equal(switchLanguage("/en/account/#data-protection", "fr"), "/compte/#protection");
  for (const name of Object.keys(routes.account.anchors))
    assert.equal(switchLanguage(`/compte/#${anchor(name, "fr")}`, "en"), `/en/account/#${anchor(name, "en")}`);
});

test("a guide page leads to the single English page, and shared files do not move", () => {
  assert.equal(switchLanguage("/guides/raids/aile1/?q=x#phase-2", "en"), "/en/guides/");
  assert.equal(switchLanguage("/guides/raids/aile1/#phase-2", "fr"), "/guides/raids/aile1/#phase-2");
  assert.equal(switchLanguage("/en/guides/", "fr"), "/guides/");
  assert.equal(switchLanguage("/fichiers/a.png", "en"), "/fichiers/a.png");
});

test("a link to an English page not written yet leads to the English home page", () => {
  assert.equal(published("/en/history/?fight=42"), "/en/history/?fight=42");
  assert.equal(published("/en/account/"), "/en/account/");
  assert.equal(published("/en/mentor/"), "/en/");
  assert.equal(published("/en/guides/"), "/en/guides/");
  assert.equal(published("/en/search.json"), "/en/search.json");
  assert.equal(published("/en/credits/"), "/en/credits/");
  assert.equal(published("/historique/?combat=42"), "/historique/?combat=42");
});
