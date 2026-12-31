import assert from "node:assert/strict";
import { test } from "node:test";
import { createAccount, HISTORY_KEY, openStorage } from "../src/lib/account.js";
import { createHistoryClient, describeGuildCount as describeCount, explain as explainIn } from "../src/lib/history.js";
import { t } from "../src/i18n/index.js";
import { createServer } from "./fake-server.mjs";

// The French texts, as the pages that only exist in French show them.
const french = (key, params) => t("fr", key, params);
const explain = (failure) => explainIn(failure, french);
const describeGuildCount = (count) => describeCount(count, french);

const makeKey = (c) => `${c.repeat(8)}-${`${c.repeat(4)}-`.repeat(3)}${c.repeat(20)}-${`${c.repeat(4)}-`.repeat(3)}${c.repeat(12)}`;
const [A, A2, B] = ["A", "C", "B"].map(makeKey);
const NAMES = { [A]: "Un.1111", [A2]: "Un.1111", [B]: "Deux.2222" };
const API = "https://historique.example";
const EMAIL = "joueur@exemple.fr";
const PASSWORD = "mot de passe un";
const PASSWORD2 = "mot de passe deux";

const clock = { t: Date.parse("2026-01-01T00:00:00Z") };
const now = () => clock.t;
const newServer = () => createServer({ now, names: { "sous-A": "Un.1111", "sous-C": "Un.1111", "sous-B": "Deux.2222" } });

// A browser: its storage, its session. Several can share a server.
function browser(server, { local = new Map(), tabStorage = new Map() } = {}) {
  const n = { local, tabStorage, before: null, gw2: true };
  const backend = (m) => () => ({ getItem: (k) => m.get(k) ?? null, setItem: (k, v) => m.set(k, v), removeItem: (k) => m.delete(k), clear: () => m.clear() });
  const json = (v, status = 200, headers = {}) => new Response(JSON.stringify(v), { status, headers });
  const fetch = async (url, options = {}) => {
    const u = new URL(url);
    if (u.hostname === "api.guildwars2.com") {
      if (!n.gw2) throw new TypeError("Failed to fetch");
      const k = u.searchParams.get("access_token");
      const path = u.pathname.slice(4);
      return json({ tokeninfo: { permissions: ["account", "progression"] }, account: { name: NAMES[k] }, "account/achievements": [], createsubtoken: { subtoken: `sous-${k[0]}` } }[path]);
    }
    assert.equal(u.origin, API);
    const sent = JSON.stringify([url, options]);
    for (const secret of [A, A2, B, PASSWORD, PASSWORD2]) assert.ok(!sent.includes(secret), "neither key nor password goes to the server");
    const call = `${options.method} ${u.pathname.slice(5)}`;
    await n.before?.(call);
    const [status, body, headers] = server.handle(options.method, u.pathname.slice(5), options.body && JSON.parse(options.body), options.headers.Authorization?.slice(7));
    return json(body, status, headers);
  };
  const storage = openStorage(backend(local), backend(tabStorage));
  n.account = createAccount({ fetch, storage, now });
  n.h = createHistoryClient({ api: API, fetch, storage, account: n.account, programPort: 28787, now });
  // Nothing written allows finding the password again or opening the vault.
  n.checkStorage = () => { for (const v of [...local.values(), ...tabStorage.values()]) for (const x of [PASSWORD, PASSWORD2, ...server.received.map((r) => r.body?.password_proof).filter(Boolean)]) assert.ok(!v.includes(x)); };
  return n;
}
async function verified(server, { vault = false } = {}) {
  const n = browser(server);
  await n.account.save(A);
  await n.h.requestSignup(` ${EMAIL.toUpperCase()} `);
  const { token: token } = server.mails.at(-1);
  await n.h.confirmLink(token, await n.h.previewLink(token), PASSWORD);
  if (vault) await n.h.saveVault(PASSWORD);
  return n;
}
const rejects = (p, code) => assert.rejects(p, { code });
const savedKey = (n) => JSON.parse(n.local.get("gw2-account") ?? "null")?.key;
const sessions = (s) => [...s.tokens.values()].filter((j) => j.kind !== "device").length;

test("language of the mails: the one of the page, then the one of the profile", async () => {
  const s = newServer();
  const n = browser(s);
  await n.account.save(A);
  await n.h.requestSignup(EMAIL, "en");
  assert.equal(s.received.find((r) => r.call === "POST email-links").body.language, "en");
  const { token } = s.mails[0];
  await n.h.confirmLink(token, await n.h.previewLink(token), PASSWORD);
  assert.equal((await n.h.profile()).language, "en");
  await n.h.setLanguage("fr");
  assert.equal((await n.h.profile()).language, "fr");
});

test("creation of the verified account", async () => {
  const s = newServer();
  const n = browser(s);
  await n.account.save(A);
  await n.h.requestSignup(EMAIL);
  assert.equal(n.h.session(), null, "the proof opens no session");
  assert.equal(sessions(s), 0);
  const request = s.received.find((r) => r.call === "POST email-links");
  assert.deepEqual(Object.keys(request.body).sort(), ["challenge", "email", "subtoken"]);
  assert.equal(request.body.subtoken, "sous-A");
  assert.equal(request.token, undefined);
  await rejects(n.h.pair(), "invalid_token");
  const { token: token } = s.mails[0];
  const preview = await n.h.previewLink(token);
  assert.deepEqual(preview, { email: EMAIL, account_name: "Un.1111", purpose: "signup" });
  await rejects(n.h.confirmLink(token, preview, "trop court"), "password_too_short");
  await n.h.confirmLink(token, preview, PASSWORD);
  assert.equal(n.h.session().accountName, "Un.1111");
  assert.equal(sessions(s), 1);
  await rejects(n.h.confirmLink(token, preview, PASSWORD), "invalid_link");
  const u = new URL((await n.h.pair()).url);
  assert.equal(u.origin + u.pathname, "http://127.0.0.1:28787/pair");
  assert.deepEqual(Object.fromEntries(u.searchParams), { server: API, code: "c&=1" });
  n.checkStorage();
});

test("creation refused: each attempt makes its proof again", async () => {
  const s = newServer();
  const n = browser(s);
  const requests = () => s.received.filter((r) => r.call === "POST email-links").map((r) => r.body.challenge);
  await rejects(n.h.requestSignup(EMAIL), "key_rejected"); // no key
  await n.account.save(A);
  await rejects(n.h.requestSignup("pas une adresse"), "invalid_email");
  assert.deepEqual(requests(), []);

  s.mailClosed = true;
  await rejects(n.h.requestSignup(EMAIL), "email_disabled");
  s.mailClosed = false;
  n.before = (a) => { if (a === "POST email-links") s.challenges.clear(); };
  await rejects(n.h.requestSignup(EMAIL), "invalid_challenge");
  n.before = null;
  s.mailWait = 90;
  await assert.rejects(n.h.requestSignup(EMAIL), (e) => e.code === "rate_limited" && explain(e) === "Trop de demandes. Réessayer dans 2 minutes.");
  s.mailWait = 0;
  assert.equal(s.mails.length, 0);
  await n.h.requestSignup(EMAIL);
  assert.equal(s.mails.length, 1);
  assert.equal(new Set(requests()).size, 4, "a new challenge at each attempt");
  assert.equal(savedKey(n), A);
});

test("a player without any guild: account, paired PC, nothing to assign", async () => {
  const s = newServer();
  s.guildless.add("Un.1111");
  const n = await verified(s);
  const profile = await n.h.profile();
  assert.equal(profile.guild_count, 0);
  assert.match(describeGuildCount(profile.guild_count), /tout fonctionne sans guilde/);
  assert.match((await n.h.pair()).url, /\/pair\?/);
  assert.deepEqual(await n.h.unassigned(), { total: 0, fights: [] });
});

test("guild texts agree with the count", () => {
  assert.match(describeGuildCount(1), /^1 guilde de ce compte est enregistrée/);
  assert.match(describeGuildCount(3), /^3 guildes de ce compte sont enregistrées/);
});

test("creation: account already verified, address already taken", async () => {
  const s = newServer();
  await verified(s);
  const n = browser(s);
  await n.account.save(A2);
  await rejects(n.h.requestSignup("autre@exemple.fr"), "already_verified");
  assert.equal(n.h.session(), null);
  await n.account.save(B);
  assert.equal(await n.h.requestSignup(EMAIL), EMAIL, "nothing says that the address is taken");
  assert.equal(s.mails.at(-1).purpose, "taken");
});

test("key changed or erased during the proof: nothing is requested", async () => {
  const s = newServer();
  for (const act of [(n) => n.account.save(B), (n) => n.account.erase()]) {
    const n = browser(s);
    await n.account.save(A);
    n.before = async (a) => { if (a === "POST challenges") await act(n); };
    await assert.rejects(n.h.requestSignup(EMAIL));
  }
  assert.equal(s.received.some((r) => r.call === "POST email-links"), false);
});

test("wait announced by the server", () => {
  const text = (retryAfter) => explain({ code: "rate_limited", retryAfter });
  assert.equal(text(5), "Trop de demandes. Réessayer dans 1 minute.");
  assert.equal(text(60), "Trop de demandes. Réessayer dans 1 minute.");
  assert.equal(text(61), "Trop de demandes. Réessayer dans 2 minutes.");
  assert.equal(text(undefined), "Trop de demandes. Réessayer dans une minute.");
});

test("server errors: a text for each code, a general text for an unknown one", async () => {
  const down = explain({ code: "server_unreachable" });
  assert.match(down, /ne répond pas/);
  for (const code of ["internal_error", "database_unavailable"]) assert.equal(explain({ code }), down);
  assert.equal(explain(new TypeError("fetch")), down, "no code");
  const unknown = explain({ code: "from_the_future" });
  assert.match(unknown, /erreur inattendue/);
  assert.equal(explain({ code: "constructor" }), unknown);
});

test("old session opened by key: erased, the key stays; a password session is kept", async () => {
  const s = newServer();
  const n = await verified(s);
  const kept = JSON.parse(n.local.get(HISTORY_KEY));
  n.local.set(HISTORY_KEY, JSON.stringify({ ...kept, scopes: ["upload", "manage"] }));
  assert.equal(browser(s, { local: n.local }).h.session().id, kept.id);
  n.local.set(HISTORY_KEY, JSON.stringify({ ...kept, login_method: "cle" }));
  const m = browser(s, { local: n.local });
  assert.equal(m.h.session(), null);
  assert.equal(n.local.has(HISTORY_KEY), false);
  assert.equal(savedKey(m), A);
  assert.ok(m.account.state().achievements, "the achievements stay shown");
});

// The session as the site wrote it before its names became English.
const oldSession = (n, changes) => {
  const { api, token, id, account_name, account_id, expires_at } = JSON.parse(n.local.get(HISTORY_KEY) ?? n.oldSession);
  n.oldSession = JSON.stringify({ api, token, id, account_name, account_id, expires_at });
  n.local.delete(HISTORY_KEY);
  n.local.set("gw2-historique", JSON.stringify({ api, connexion: "mot_de_passe", jeton: token, id, compte: account_name, compte_id: account_id, expire_le: expires_at, ...changes }));
};

test("session with the old French fields: read, written again, still signed in", async () => {
  const s = newServer();
  const n = await verified(s, { vault: true });
  const before = n.local.get(HISTORY_KEY);
  // The API key is checked against the session first, or the session is read first.
  for (const start of [(m) => m.h.profile(), (m) => m.account.save(A2), (m) => m.h.devices()]) {
    oldSession(n);
    const m = browser(s, { local: n.local });
    await start(m);
    assert.deepEqual(JSON.parse(n.local.get(HISTORY_KEY)), JSON.parse(before));
    assert.equal(m.h.session().accountName, "Un.1111");
    assert.equal((await m.h.profile()).email, EMAIL);
  }
  oldSession(n);
  const other = browser(s, { local: n.local });
  await other.account.save(B);
  assert.equal(other.account.state().error, "different_account", "still tied to its account");
  assert.equal(sessions(s), 1);
  oldSession(n);
  assert.equal(await browser(s, { local: n.local }).h.signout(), true);
  assert.equal(sessions(s), 0, "closed on the server");
});

test("old session opened with the API key, or expired: not taken back", async () => {
  const s = newServer();
  const n = await verified(s);
  oldSession(n, { expire_le: "2020-01-01T00:00:00Z" });
  assert.equal(browser(s, { local: n.local }).h.session(), null);
  oldSession(n, { connexion: "cle" });
  assert.equal(browser(s, { local: n.local }).h.session(), null);
  assert.equal(n.local.has(HISTORY_KEY), false);
});

test("password sign in: the vault key comes back, even with the game API down", async () => {
  const s = newServer();
  await verified(s, { vault: true });
  assert.ok(!JSON.stringify([...s.accounts.values()]).includes(A));
  const n = browser(s);
  n.gw2 = false;
  await rejects(n.h.signinWithPassword(EMAIL, PASSWORD2), "invalid_credentials");
  assert.equal(await n.h.signinWithPassword(EMAIL.toUpperCase(), PASSWORD), "resumed");
  assert.equal(savedKey(n), A);
  assert.ok(n.account.state().vault);
  assert.ok(await n.h.keyKept());
  n.checkStorage();
});

test("password sign in without a key, then unreadable or absent vault", async () => {
  const s = newServer();
  await verified(s);
  const n = browser(s);
  assert.equal(await n.h.signinWithPassword(EMAIL, PASSWORD), "empty");
  assert.equal(n.h.session().accountName, "Un.1111", "the session is valid without a key");
  assert.equal((await n.h.profile()).email, EMAIL);
  s.accounts.get("Un.1111").vault = "v1.AAAAAAAAAAAAAAAA.AAAA";
  assert.equal(await browser(s).h.signinWithPassword(EMAIL, PASSWORD), "unreadable");
  const p = browser(s);
  p.before = (a) => { if (a === "GET vault") throw new TypeError("Failed to fetch"); };
  assert.equal(await p.h.signinWithPassword(EMAIL, PASSWORD), "absent");
  assert.ok(p.h.session());
});

test("password sign in with a key already there: recognised only if it is the vault one", async () => {
  const s = newServer();
  await verified(s, { vault: true });
  for (const [key, kept] of [[A, true], [A2, false]]) {
    const n = browser(s);
    await n.account.save(key);
    assert.equal(await n.h.signinWithPassword(EMAIL, PASSWORD), "kept");
    assert.equal(savedKey(n), key);
    assert.equal(await n.h.keyKept(), kept);
  }
});

test("two GW2 accounts never mix", async () => {
  const s = newServer();
  await verified(s, { vault: true });
  const before = sessions(s);
  const n = browser(s);
  await n.account.save(B);
  await rejects(n.h.signinWithPassword(EMAIL, PASSWORD), "different_account");
  assert.equal(n.h.session(), null);
  assert.equal(savedKey(n), B);
  assert.equal(sessions(s), before, "the refused session is closed");

  const m = browser(s);
  await m.h.signinWithPassword(EMAIL, PASSWORD);
  await m.account.save(B);
  assert.equal(m.account.state().error, "different_account");
  await m.account.receive(B);
  assert.equal(m.account.state().proposal, null);
  assert.equal(savedKey(m), A);
  assert.ok(m.h.session(), "the session stays");

  // Mail link opened in another account's browser: refused without using up the link.
  await n.h.requestPasswordReset(EMAIL);
  const { token: token } = s.mails.at(-1);
  await rejects(n.h.confirmLink(token, await n.h.previewLink(token), PASSWORD2), "different_account");
  assert.ok(s.links.has(token));
});

test("vault: password checked before use, without an extra session", async () => {
  const s = newServer();
  const n = await verified(s);
  await rejects(n.h.saveVault(PASSWORD2), "invalid_credentials");
  assert.equal(s.accounts.get("Un.1111").vault, null);
  assert.equal(await n.h.keyKept(), false);
  await n.h.saveVault(PASSWORD);
  assert.equal(sessions(s), 1);
  assert.ok(await n.h.keyKept());
  await n.account.save(A2);
  assert.equal(await n.h.keyKept(), false, "the vault still holds the old key");
  await n.h.saveVault(PASSWORD);
  await n.h.eraseVault();
  assert.equal(await n.h.keyKept(), false);
  assert.equal(savedKey(n), A2);
});

test("password change: the vault follows", async () => {
  const s = newServer();
  const n = await verified(s, { vault: true });
  const other = browser(s);
  await other.h.signinWithPassword(EMAIL, PASSWORD);
  await rejects(n.h.changePassword(PASSWORD2, PASSWORD2), "invalid_credentials");
  assert.equal(await browser(s).h.signinWithPassword(EMAIL, PASSWORD), "resumed", "a refusal changes nothing");
  assert.equal(await n.h.changePassword(PASSWORD, PASSWORD2), true);
  assert.ok(n.h.session());
  await rejects(other.h.profile(), "invalid_token");
  assert.equal(other.h.session(), null);
  await rejects(browser(s).h.signinWithPassword(EMAIL, PASSWORD), "invalid_credentials");
  const m = browser(s);
  assert.equal(await m.h.signinWithPassword(EMAIL, PASSWORD2), "resumed");
  assert.equal(savedKey(m), A);
  s.accounts.get("Un.1111").vault = "v1.AAAAAAAAAAAAAAAA.AAAA";
  assert.equal(await n.h.changePassword(PASSWORD2, PASSWORD), false, "unreadable vault: emptied, and reported");
  assert.equal(s.accounts.get("Un.1111").vault, null);
});

test("reset: the vault is lost, the browser key stays", async () => {
  const s = newServer();
  const n = await verified(s, { vault: true });
  await n.h.requestPasswordReset("inconnu@exemple.fr");
  assert.equal(s.mails.length, 1);
  await n.h.requestPasswordReset(EMAIL);
  const { token: token } = s.mails.at(-1);
  await n.h.confirmLink(token, await n.h.previewLink(token), PASSWORD2);
  assert.equal(savedKey(n), A);
  assert.equal(n.account.state().vault, false);
  assert.equal(await browser(s).h.signinWithPassword(EMAIL, PASSWORD2), "empty");
});

test("account deletion", async () => {
  const s = newServer();
  const n = await verified(s, { vault: true });
  await rejects(n.h.deleteAccount(PASSWORD2), "invalid_credentials");
  await n.h.deleteAccount(PASSWORD);
  assert.equal(n.h.session(), null);
  assert.equal(sessions(s), 0);
  assert.equal(savedKey(n), A);
  assert.equal(n.account.state().vault, false);
});

test("membership renewed on its own, once a day, if the key is there", async () => {
  const s = newServer();
  const n = await verified(s);
  const other = browser(s);
  await other.h.signinWithPassword(EMAIL, PASSWORD);
  const proofs = () => s.received.filter((r) => r.call === "POST membership").length;
  await n.h.profile();
  assert.equal(proofs(), 0);
  clock.t += 2 * 864e5;
  await other.h.profile();
  assert.equal(proofs(), 0);
  const p = await n.h.profile();
  assert.equal(proofs(), 1);
  assert.equal(Date.parse(p.membership_expires_at), clock.t + 30 * 864e5);
  clock.t += 2 * 864e5;
  n.gw2 = false;
  assert.equal((await n.h.profile()).failure, "gw2_api_unreachable", "an outage does not prevent seeing the profile");
});

test("sign out: session closed, storages empty", async () => {
  const s = newServer();
  const n = await verified(s, { vault: true });
  n.local.set("autre-reglage", "1");
  n.tabStorage.set("iframe-host", "x");
  assert.equal(await n.h.signout(), true);
  assert.equal(n.local.size + n.tabStorage.size, 0);
  assert.equal(sessions(s), 0);
  await n.h.signinWithPassword(EMAIL, PASSWORD);
  n.before = () => { throw new TypeError("Failed to fetch"); };
  assert.equal(await n.h.signout(), false, "silent server: reported");
  assert.equal(n.local.size, 0);
  assert.equal(n.h.session(), null);
});

test("sign out during a sign in, in this tab or another one", async () => {
  const s = newServer();
  await verified(s);
  const before = sessions(s);
  for (const elsewhere of [false, true]) {
    const n = browser(s);
    n.before = (a) => { if (a === "POST sessions") { n.local.clear(); n.account.erase(elsewhere); } };
    await rejects(n.h.signinWithPassword(EMAIL, PASSWORD), "invalid_token");
    assert.equal(n.local.has(HISTORY_KEY), false);
    assert.equal(sessions(s), before);
  }
});

test("another tab following a sign out does not erase what was written since", async () => {
  const n = browser(newServer());
  await n.account.save(A);
  n.tabStorage.set("x", "1");
  n.account.erase(true);
  assert.equal(savedKey(n), A);
  assert.equal(n.tabStorage.size, 0);
});

test("signing in again closes the old session; another key of the same account keeps it", async () => {
  const s = newServer();
  const n = await verified(s);
  await n.h.signinWithPassword(EMAIL, PASSWORD);
  assert.equal(sessions(s), 1, "the old one is closed with its own token");
  await n.account.save(A2);
  assert.ok(n.h.session());
});

test("fights to assign: one choice for several, only once", async () => {
  const s = newServer();
  const n = await verified(s);
  assert.deepEqual(await n.h.unassigned(), { total: 0, fights: [] });
  const [a, b] = [1, 2].map(() => s.addUnassigned("Un.1111", ["G1", "G2"]));
  const other = s.addUnassigned("Deux.2222", ["G1", "G2"]);
  assert.deepEqual((await n.h.unassigned()).fights.map((c) => c.log_id), [b, a]);
  await rejects(n.h.assign([a], "G3"), "not_assignable");
  await rejects(n.h.assign([a, other], "G1"), "not_assignable");
  assert.equal((await n.h.unassigned()).total, 2, "all or nothing");
  await n.h.assign([String(a), String(b)], "G1");
  assert.equal((await n.h.unassigned()).total, 0);
  await rejects(n.h.assign([a], "G2"), "not_assignable");

  const reader = browser(s);
  await reader.account.save(A);
  await rejects(reader.h.unassigned(), "invalid_token");
});

test("blocked account: refused everywhere, local session closed, API key kept", async () => {
  const s = newServer();
  const n = await verified(s);
  s.blocked.add("Un.1111");
  await rejects(n.h.devices(), "account_blocked");
  assert.equal(n.h.session(), null);
  assert.ok(!JSON.stringify([...n.local, ...n.tabStorage]).includes("gw2h_"), "no token left");
  assert.equal(savedKey(n), A);
  const count = s.received.length;
  await rejects(n.h.devices(), "invalid_token");
  assert.equal(s.received.length, count, "nothing more is sent");
  await rejects(n.h.signinWithPassword(EMAIL, PASSWORD), "account_blocked");
  await rejects(n.h.signinWithPassword(EMAIL, PASSWORD2), "invalid_credentials");
  assert.equal(n.h.session(), null);
  await rejects(n.h.requestSignup(EMAIL), "account_blocked");
  assert.match(explain({ code: "account_blocked" }), /bloqué/);
  s.blocked.clear();
  await n.h.signinWithPassword(EMAIL, PASSWORD);
  assert.ok(n.h.session(), "unblocked: signs in again");
});

test("account blocked between the mail and its link", async () => {
  const s = newServer();
  const n = browser(s);
  await n.account.save(A);
  await n.h.requestSignup(EMAIL);
  const { token } = s.mails[0];
  const preview = await n.h.previewLink(token);
  s.blocked.add("Un.1111");
  await rejects(n.h.confirmLink(token, preview, PASSWORD), "account_blocked");
  assert.equal(n.h.session(), null);
});

test("signing out of a blocked account is complete", async () => {
  const s = newServer();
  const n = await verified(s);
  s.blocked.add("Un.1111");
  assert.equal(await n.h.signout(), true, "the server has already closed the session");
  assert.equal(n.local.size + n.tabStorage.size, 0);
});

test("too many devices: refused with what to do, then accepted once one is revoked", async () => {
  const s = newServer();
  const n = await verified(s);
  const devices = Array.from({ length: s.maxDevices }, (_, k) => s.addDevice("Un.1111", `PC ${k}`));
  await rejects(n.h.pair(), "device_limit_reached");
  assert.match(explain({ code: "device_limit_reached" }), /Révoquer un PC/);
  assert.ok(n.h.session(), "the session stays");
  await n.h.revoke(devices[0].id);
  assert.ok((await n.h.pair()).url);
});
