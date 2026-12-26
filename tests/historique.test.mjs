import assert from "node:assert/strict";
import { test } from "node:test";
import { creerCompte, HISTORIQUE, ouvrir } from "../src/lib/compte.js";
import { creerHistorique } from "../src/lib/historique.js";

const CLE = `${"A".repeat(8)}-${"AAAA-".repeat(3)}${"A".repeat(20)}-${"AAAA-".repeat(3)}${"A".repeat(12)}`;
const CLE2 = CLE.replaceAll("A", "B");
const API = "https://historique.example";
const COURRIEL = "joueur@exemple.fr";
const MOT = "mot de passe un";
const T0 = Date.parse("2026-01-01T00:00:00Z");
const dans = (ms) => new Date(T0 + ms).toISOString();

async function banc({ defi, serveur } = {}) {
  const b = { appels: [], magasin: new Map(), serveur, n: 0 };
  const stockage = () => ({ getItem: (k) => b.magasin.get(k) ?? null, setItem: (k, v) => b.magasin.set(k, v), removeItem: (k) => b.magasin.delete(k), clear: () => b.magasin.clear() });
  const fetch = async (url, options = {}) => {
    const u = new URL(url);
    const json = (v, status = 200) => new Response(JSON.stringify(v), { status });
    if (u.origin === "https://api.guildwars2.com") {
      const k = u.searchParams.get("access_token");
      const chemin = u.pathname.slice(4);
      if (chemin === "createsubtoken") { b.sousCle = Object.fromEntries(u.searchParams); return json({ subtoken: "x.y.z" }); }
      return json({ tokeninfo: { permissions: ["account", "progression"] }, account: { name: k === CLE ? "Un.1111" : "Deux.2222" }, "account/achievements": [] }[chemin]);
    }
    assert.equal(u.origin, API);
    // Rien de ce qui part vers notre serveur ne contient la clé principale.
    assert.ok(!JSON.stringify([url, options]).includes(CLE) && !JSON.stringify([url, options]).includes(CLE2));
    const appel = `${options.method} ${u.pathname}`;
    b.appels.push(appel);
    const r = await b.serveur?.(appel, options);
    if (r) return json(...r);
    if (appel === "POST /api/challenges") return json({ challenge: "d", permissions: ["account"], urls: ["/v2/account", "/v2/account/historique-d"], expires_at: dans(300e3), ...defi });
    if (appel === "POST /api/sessions") return json({ token: `gw2h_${++b.n}`, id: b.n, account_name: "Un.1111", account_id: "7", verified: true, scopes: ["upload", "manage"], expires_at: dans(30 * 864e5) }, 201);
    if (appel === "POST /api/email-links") return json({ requested: true }, 202);
    if (appel === "GET /api/vault") return json({ code: "vault_empty" }, 404);
    if (appel === "POST /api/pairings") return json({ code: "c&=1", expires_at: dans(120e3) }, 201);
    return json({ tokens: [] });
  };
  const magasin = ouvrir(stockage);
  b.temps = T0;
  const maintenant = () => b.temps;
  b.compte = creerCompte({ fetch, magasin, maintenant });
  await b.compte.enregistrer(CLE);
  b.h = creerHistorique({ api: API, fetch, magasin, compte: b.compte, portProgramme: 28787, maintenant });
  b.entrer = () => b.h.connecterMotDePasse(COURRIEL, MOT);
  return b;
}
const echoue = (p, code) => assert.rejects(p, (e) => e.code === code && !e.message.includes(CLE));

test("création du compte : seule une sous-clé limitée part vers le serveur", async () => {
  const b = await banc();
  await b.h.associerCourriel(COURRIEL);
  assert.deepEqual(b.appels, ["POST /api/challenges", "POST /api/email-links"]);
  assert.deepEqual(b.sousCle, { access_token: CLE, permissions: "account", urls: "/v2/account,/v2/account/historique-d", expire: dans(300e3) });
  assert.equal(b.h.session(), null);
});

test("error answers: unknown code kept, no code means no server", async () => {
  const b = await banc();
  b.serveur = () => [{ code: "from_the_future", message: "x" }, 418];
  await echoue(b.h.oublier(COURRIEL), "from_the_future");
  for (const answer of [{}, { code: 7 }, null]) {
    b.serveur = () => [answer, 502];
    await echoue(b.h.oublier(COURRIEL), "server_unreachable");
  }
});

test("session : remplacée, puis expirée", async () => {
  const b = await banc();
  assert.equal(b.h.session(), null);
  await b.entrer();
  assert.equal(b.h.session().compte, "Un.1111");
  assert.ok(!JSON.stringify(b.h.session()).includes("gw2h_"), "le jeton ne sort pas de la session");
  await b.entrer();
  assert.ok(b.appels.includes("DELETE /api/tokens/1"), "l'ancienne session est révoquée");
  assert.equal(b.h.session().id, 2);
  b.temps += 31 * 864e5;
  assert.equal(b.h.session(), null, "session expirée");
});

for (const [nom, defi] of [["trop de droits", { permissions: ["account", "wallet"] }], ["sans limite d'adresses", { urls: [] }], ["trop longue", { expires_at: dans(48 * 3600e3) }]])
  test(`serveur trop curieux : ${nom}`, async () => {
    const b = await banc({ defi });
    await echoue(b.h.associerCourriel(COURRIEL), "gw2_api_unreachable");
    assert.equal(b.appels.includes("POST /api/email-links"), false);
    assert.equal(b.sousCle, undefined);
  });

test("la session suit la clé", async () => {
  const b = await banc();
  await b.entrer();
  await b.compte.enregistrer(CLE);
  assert.ok(b.h.session(), "même compte : gardée");
  await b.compte.enregistrer(CLE2);
  assert.equal(b.compte.etat().erreur, "different_account", "autre compte : clé refusée");
  assert.equal(b.compte.etat().nom, "Un.1111");
  assert.ok(b.h.session());
  b.compte.effacer();
  assert.equal(b.magasin.size, 0);
});

test("clé effacée pendant la connexion", async () => {
  const b = await banc();
  b.serveur = (appel) => { if (appel === "POST /api/sessions") b.compte.effacer(); };
  await echoue(b.entrer(), "invalid_token");
  assert.equal(b.appels.at(-1), "DELETE /api/tokens/1");
  assert.equal(b.magasin.size, 0);
});

test("refus et serveur absent", async () => {
  const b = await banc();
  b.serveur = (a) => a === "POST /api/email-links" && [{ code: "already_verified" }, 409];
  await echoue(b.h.associerCourriel(COURRIEL), "already_verified");
  b.serveur = () => { throw new TypeError("Failed to fetch"); };
  await echoue(b.h.associerCourriel(COURRIEL), "server_unreachable");
  b.serveur = () => ["Bad gateway", 502];
  await echoue(b.h.associerCourriel(COURRIEL), "server_unreachable");
  b.serveur = null;
  await b.entrer();
  b.serveur = () => { throw new TypeError("Failed to fetch"); };
  await echoue(b.h.appareils(), "server_unreachable");
  assert.ok(b.h.session(), "une panne ne déconnecte pas");
  b.serveur = () => [{ code: "invalid_token" }, 401];
  await echoue(b.h.appareils(), "invalid_token");
  assert.equal(b.h.session(), null);
});
