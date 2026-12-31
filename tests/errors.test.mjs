import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { catalogues, t } from "../src/i18n/index.js";
import { ACCOUNT_CODES } from "../src/lib/account.js";
import { ACCOUNT_ERRORS, explain, HISTORY_ERRORS } from "../src/lib/history.js";
import { LANGUAGES } from "../src/lib/i18n.js";

// The closed list of the server, kept by its own test.
const source = readFileSync(new URL("../serveur/error_codes_test.go", import.meta.url), "utf8");
const list = source.match(/var errorCodes = map\[string\]string\{([\s\S]*?)\n\}/)[1];
const serverCodes = [...list.matchAll(/^\s*"(\w+)":/gm)].map((m) => m[1]);
const translator = (lang) => (key, params) => t(lang, key, params);

test("every error code of the server has a text in both languages", () => {
  assert.ok(serverCodes.length > 30, "list not read");
  assert.deepEqual(serverCodes.filter((code) => !Object.hasOwn(HISTORY_ERRORS, code)), []);
  for (const [code, { textKey }] of [...Object.entries(HISTORY_ERRORS), ...Object.entries(ACCOUNT_ERRORS)])
    for (const lang of LANGUAGES) assert.ok(catalogues[lang][textKey], `${code} (${lang})`);
});

test("every code of the account module has a text", () => {
  assert.deepEqual(Object.keys(ACCOUNT_ERRORS).sort(), [...ACCOUNT_CODES].sort());
});

test("an unknown code gets a general text, in both languages", () => {
  for (const lang of LANGUAGES) {
    assert.equal(explain({ code: "from_the_future" }, translator(lang)), catalogues[lang]["error.unexpected"]);
    assert.equal(explain(new TypeError("fetch"), translator(lang)), catalogues[lang]["error.server_down"]);
  }
  assert.equal(explain({ code: "rate_limited", retryAfter: 90 }, translator("en")), "Too many requests. Try again in 2 minutes.");
});
