import assert from "node:assert/strict";
import { test } from "node:test";
import { creerCompte, etatSucces, FRAICHEUR, MESSAGES } from "../src/lib/compte.js";

const cle = (c) => `${c.repeat(8)}-${`${c.repeat(4)}-`.repeat(3)}${c.repeat(20)}-${`${c.repeat(4)}-`.repeat(3)}${c.repeat(12)}`;
const A = cle("A");
const B = cle("B");
const COMPTES = { [A]: "Un.1111", [B]: "Deux.2222" };
const SUCCES = [{ id: 1, done: true }, { id: 2, current: 3, max: 10, done: false }, { id: 3, current: 0, max: 5, done: false, repeated: 2 }, { id: 4, current: 0, max: 5, done: false }];

function banc({ reponse, bloque = false, enLigne = true } = {}) {
  const b = { appels: [], temps: 1e9, magasin: new Map(), reponse };
  const stockage = () => {
    if (bloque) throw new Error("SecurityError");
    return { getItem: (k) => b.magasin.get(k) ?? null, setItem: (k, v) => b.magasin.set(k, v), removeItem: (k) => b.magasin.delete(k), clear: () => b.magasin.clear() };
  };
  const fetch = async (url) => {
    const u = new URL(url);
    assert.equal(u.origin, "https://api.guildwars2.com");
    const chemin = u.pathname.slice(4);
    const k = u.searchParams.get("access_token");
    b.appels.push(chemin);
    const [statut, corps] = (await b.reponse?.(chemin, k)) || [200, { tokeninfo: { permissions: ["account", "progression"] }, account: { name: COMPTES[k] }, "account/achievements": SUCCES }[chemin]];
    return new Response(JSON.stringify(corps), { status: statut });
  };
  b.compte = creerCompte({ fetch, stockage, maintenant: () => b.temps, enLigne: () => enLigne });
  return b;
}

test("clé valable : compte, succès et cache", async () => {
  const b = banc();
  await b.compte.enregistrer(` ${A} `);
  const e = b.compte.etat();
  assert.equal(e.nom, "Un.1111");
  assert.deepEqual([1, 2, 3, 4, 5, 0].map((id) => etatSucces(e.succes, id).etat), ["fait", "encours", "fait", "non", "non", "inconnu"]);
  assert.equal(etatSucces(e.succes, 2).texte, "En cours : 3 sur 10");
  assert.equal(b.appels.length, 3);
  await b.compte.actualiser();
  assert.equal(b.appels.length, 3, "données récentes : aucun appel");
  await b.compte.actualiser(true);
  b.temps += FRAICHEUR + 1;
  await b.compte.actualiser();
  assert.deepEqual(b.appels.slice(3), ["account/achievements", "account/achievements"]);
  assert.ok(!JSON.stringify(b.compte.etat()).includes(A), "la clé ne sort pas de l'état");
});

test("format refusé sans appel", async () => {
  const b = banc();
  await b.compte.enregistrer("<img src=x>");
  assert.equal(b.compte.etat().erreur, "invalid_key_format");
  assert.equal(b.appels.length, 0);
});

for (const [nom, reponse, code] of [
  ["clé inconnue", () => [401, { text: "Invalid access token" }], "key_rejected"],
  ["clé mal formée", () => [400, { text: "invalid key" }], "key_rejected"],
  ["permission absente", (c) => c === "tokeninfo" && [200, { permissions: ["account"] }], "missing_permission"],
  ["débit", () => [429, { text: "too many requests" }], "rate_limited"],
  ["API en panne", () => [503, { text: "API not active" }], "gw2_api_unreachable"],
  ["réseau", () => { throw new TypeError("fetch"); }, "gw2_api_unreachable"],
])
  test(`${nom} : ${code}, rien d'enregistré`, async () => {
    const b = banc({ reponse });
    await b.compte.enregistrer(A);
    assert.equal(b.compte.etat().erreur, code);
    assert.equal(b.compte.etat().nom, null);
    assert.equal(b.magasin.size, 0);
    assert.ok(MESSAGES[code] && !MESSAGES[code].includes(A));
  });

test("hors ligne", async () => {
  const b = banc({ enLigne: false, reponse: () => { throw new TypeError("fetch"); } });
  await b.compte.enregistrer(A);
  assert.equal(b.compte.etat().erreur, "offline");
});

test("panne après coup : anciens succès gardés, pas d'essai à chaque page", async () => {
  const b = banc();
  await b.compte.enregistrer(A);
  b.reponse = () => [503, {}];
  b.temps += FRAICHEUR + 1;
  await b.compte.actualiser();
  assert.equal(b.compte.etat().erreur, "gw2_api_unreachable");
  assert.ok(b.compte.etat().succes.faits.has(1));
  await b.compte.actualiser();
  assert.equal(b.appels.length, 4);
  b.reponse = null;
  await b.compte.actualiser(true);
  assert.equal(b.compte.etat().erreur, null);
});

test("error code stored by an older version of the site: still explained", async () => {
  const b = banc();
  await b.compte.enregistrer(A);
  b.temps += FRAICHEUR + 1;
  b.magasin.set("gw2-compte", JSON.stringify({ ...JSON.parse(b.magasin.get("gw2-compte")), echec: b.temps, code: "debit" }));
  await b.compte.actualiser();
  assert.equal(b.compte.etat().erreur, "gw2_api_unreachable");
});

test("adresse : première clé acceptée, autre compte soumis à l'accord", async () => {
  const b = banc();
  await b.compte.recevoir(A);
  assert.equal(b.compte.etat().nom, "Un.1111");
  await b.compte.recevoir(B);
  assert.deepEqual([b.compte.etat().nom, b.compte.etat().proposition], ["Un.1111", "Deux.2222"]);
  await b.compte.repondre(false);
  assert.deepEqual([b.compte.etat().nom, b.compte.etat().proposition], ["Un.1111", null]);
  await b.compte.recevoir(B);
  await b.compte.repondre(true);
  assert.equal(b.compte.etat().nom, "Deux.2222");
});

test("adresse : autre clé du même compte remplacée, clé refusée ignorée", async () => {
  const b = banc();
  await b.compte.recevoir(A);
  b.reponse = (c, k) => k === B && [401, { text: "Invalid access token" }];
  await b.compte.recevoir(B);
  assert.deepEqual([b.compte.etat().nom, b.compte.etat().erreur], ["Un.1111", "key_rejected"]);
  assert.equal(b.compte.etat().lien, true);
  b.reponse = (c) => c === "account" && [200, { name: "Un.1111" }];
  await b.compte.recevoir(B);
  assert.equal(b.compte.etat().proposition, null);
  assert.equal(JSON.parse(b.magasin.get("gw2-compte")).cle, B);
});

test("effacement, même pendant une lecture", async () => {
  const b = banc();
  let liberer;
  b.reponse = async (c) => { if (c === "account/achievements") await new Promise((r) => (liberer = r)); };
  const fin = b.compte.enregistrer(A);
  while (!liberer) await new Promise((r) => setTimeout(r, 1));
  b.compte.effacer();
  liberer();
  await fin;
  assert.equal(b.magasin.size, 0);
  assert.equal(b.compte.etat().nom, null);
});

test("stockage bloqué : fonctionne en mémoire et le signale", async () => {
  const b = banc({ bloque: true });
  await b.compte.enregistrer(A);
  const e = b.compte.etat();
  assert.deepEqual([e.nom, e.bloque, e.succes.faits.has(1)], ["Un.1111", true, true]);
});
