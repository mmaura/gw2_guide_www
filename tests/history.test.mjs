import assert from "node:assert/strict";
import { test } from "node:test";
import { createAccount, HISTORY_KEY, openStorage } from "../src/lib/account.js";
import { createHistoryClient } from "../src/lib/history.js";

const KEY = `${"A".repeat(8)}-${"AAAA-".repeat(3)}${"A".repeat(20)}-${"AAAA-".repeat(3)}${"A".repeat(12)}`;
const KEY2 = KEY.replaceAll("A", "B");
const API = "https://historique.example";
const EMAIL = "joueur@exemple.fr";
const PASSWORD = "mot de passe un";
const T0 = Date.parse("2026-01-01T00:00:00Z");
const inMs = (ms) => new Date(T0 + ms).toISOString();

async function bench({ challenge, server } = {}) {
  const b = { calls: [], storage: new Map(), server, n: 0 };
  const backend = () => ({ getItem: (k) => b.storage.get(k) ?? null, setItem: (k, v) => b.storage.set(k, v), removeItem: (k) => b.storage.delete(k), clear: () => b.storage.clear() });
  const fetch = async (url, options = {}) => {
    const u = new URL(url);
    const json = (v, status = 200) => new Response(JSON.stringify(v), { status });
    if (u.origin === "https://api.guildwars2.com") {
      const k = u.searchParams.get("access_token");
      const path = u.pathname.slice(4);
      if (path === "createsubtoken") { b.subtoken = Object.fromEntries(u.searchParams); return json({ subtoken: "x.y.z" }); }
      return json({ tokeninfo: { permissions: ["account", "progression"] }, account: { name: k === KEY ? "Un.1111" : "Deux.2222" }, "account/achievements": [] }[path]);
    }
    assert.equal(u.origin, API);
    // Nothing that goes to our server contains the main key.
    assert.ok(!JSON.stringify([url, options]).includes(KEY) && !JSON.stringify([url, options]).includes(KEY2));
    const call = `${options.method} ${u.pathname}`;
    b.calls.push(call);
    const r = await b.server?.(call, options);
    if (r) return json(...r);
    if (call === "POST /api/challenges") return json({ challenge: "d", permissions: ["account"], urls: ["/v2/account", "/v2/account/historique-d"], expires_at: inMs(300e3), ...challenge });
    if (call === "POST /api/sessions") return json({ token: `gw2h_${++b.n}`, id: b.n, account_name: "Un.1111", account_id: "7", verified: true, scopes: ["upload", "manage"], expires_at: inMs(30 * 864e5) }, 201);
    if (call === "POST /api/email-links") return json({ requested: true }, 202);
    if (call === "GET /api/vault") return json({ code: "vault_empty" }, 404);
    if (call === "POST /api/pairings") return json({ code: "c&=1", expires_at: inMs(120e3) }, 201);
    return json({ tokens: [] });
  };
  const storage = openStorage(backend);
  b.time = T0;
  const now = () => b.time;
  b.account = createAccount({ fetch, storage, now });
  await b.account.save(KEY);
  b.h = createHistoryClient({ api: API, fetch, storage, account: b.account, programPort: 28787, now });
  b.signin = () => b.h.signinWithPassword(EMAIL, PASSWORD);
  return b;
}
const rejects = (p, code) => assert.rejects(p, (e) => e.code === code && !e.message.includes(KEY));

test("account creation: only a limited subtoken goes to the server", async () => {
  const b = await bench();
  await b.h.requestSignup(EMAIL);
  assert.deepEqual(b.calls, ["POST /api/challenges", "POST /api/email-links"]);
  assert.deepEqual(b.subtoken, { access_token: KEY, permissions: "account", urls: "/v2/account,/v2/account/historique-d", expire: inMs(300e3) });
  assert.equal(b.h.session(), null);
});

test("error answers: unknown code kept, no code means no server", async () => {
  const b = await bench();
  b.server = () => [{ code: "from_the_future", message: "x" }, 418];
  await rejects(b.h.requestPasswordReset(EMAIL), "from_the_future");
  for (const answer of [{}, { code: 7 }, null]) {
    b.server = () => [answer, 502];
    await rejects(b.h.requestPasswordReset(EMAIL), "server_unreachable");
  }
});

test("session: replaced, then expired", async () => {
  const b = await bench();
  assert.equal(b.h.session(), null);
  await b.signin();
  assert.equal(b.h.session().accountName, "Un.1111");
  assert.ok(!JSON.stringify(b.h.session()).includes("gw2h_"), "the token does not come out of the session");
  await b.signin();
  assert.ok(b.calls.includes("DELETE /api/tokens/1"), "the old session is revoked");
  assert.equal(b.h.session().id, 2);
  b.time += 31 * 864e5;
  assert.equal(b.h.session(), null, "expired session");
});

for (const [label, challenge] of [["too many permissions", { permissions: ["account", "wallet"] }], ["no address limit", { urls: [] }], ["too long", { expires_at: inMs(48 * 3600e3) }]])
  test(`too curious server: ${label}`, async () => {
    const b = await bench({ challenge });
    await rejects(b.h.requestSignup(EMAIL), "gw2_api_unreachable");
    assert.equal(b.calls.includes("POST /api/email-links"), false);
    assert.equal(b.subtoken, undefined);
  });

test("the session follows the key", async () => {
  const b = await bench();
  await b.signin();
  await b.account.save(KEY);
  assert.ok(b.h.session(), "same account: kept");
  await b.account.save(KEY2);
  assert.equal(b.account.state().error, "different_account", "other account: key refused");
  assert.equal(b.account.state().accountName, "Un.1111");
  assert.ok(b.h.session());
  b.account.erase();
  assert.equal(b.storage.size, 0);
});

test("key erased during the sign in", async () => {
  const b = await bench();
  b.server = (call) => { if (call === "POST /api/sessions") b.account.erase(); };
  await rejects(b.signin(), "invalid_token");
  assert.equal(b.calls.at(-1), "DELETE /api/tokens/1");
  assert.equal(b.storage.size, 0);
});

test("refusals and absent server", async () => {
  const b = await bench();
  b.server = (a) => a === "POST /api/email-links" && [{ code: "already_verified" }, 409];
  await rejects(b.h.requestSignup(EMAIL), "already_verified");
  b.server = () => { throw new TypeError("Failed to fetch"); };
  await rejects(b.h.requestSignup(EMAIL), "server_unreachable");
  b.server = () => ["Bad gateway", 502];
  await rejects(b.h.requestSignup(EMAIL), "server_unreachable");
  b.server = null;
  await b.signin();
  b.server = () => { throw new TypeError("Failed to fetch"); };
  await rejects(b.h.devices(), "server_unreachable");
  assert.ok(b.h.session(), "an outage does not sign out");
  b.server = () => [{ code: "invalid_token" }, 401];
  await rejects(b.h.devices(), "invalid_token");
  assert.equal(b.h.session(), null);
});
