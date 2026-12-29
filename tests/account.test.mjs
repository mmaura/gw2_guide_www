import assert from "node:assert/strict";
import { test } from "node:test";
import { createAccount, achievementState, FRESHNESS, MESSAGES } from "../src/lib/account.js";

const makeKey = (c) => `${c.repeat(8)}-${`${c.repeat(4)}-`.repeat(3)}${c.repeat(20)}-${`${c.repeat(4)}-`.repeat(3)}${c.repeat(12)}`;
const A = makeKey("A");
const B = makeKey("B");
const ACCOUNTS = { [A]: "Un.1111", [B]: "Deux.2222" };
const ACHIEVEMENTS = [{ id: 1, done: true }, { id: 2, current: 3, max: 10, done: false }, { id: 3, current: 0, max: 5, done: false, repeated: 2 }, { id: 4, current: 0, max: 5, done: false }];

function bench({ response, blocked = false, online = true } = {}) {
  const b = { calls: [], time: 1e9, storage: new Map(), response };
  const backend = () => {
    if (blocked) throw new Error("SecurityError");
    return { getItem: (k) => b.storage.get(k) ?? null, setItem: (k, v) => b.storage.set(k, v), removeItem: (k) => b.storage.delete(k), clear: () => b.storage.clear() };
  };
  const fetch = async (url) => {
    const u = new URL(url);
    assert.equal(u.origin, "https://api.guildwars2.com");
    const path = u.pathname.slice(4);
    const k = u.searchParams.get("access_token");
    b.calls.push(path);
    const [status, body] = (await b.response?.(path, k)) || [200, { tokeninfo: { permissions: ["account", "progression"] }, account: { name: ACCOUNTS[k] }, "account/achievements": ACHIEVEMENTS }[path]];
    return new Response(JSON.stringify(body), { status: status });
  };
  b.account = createAccount({ fetch, backend, now: () => b.time, online: () => online });
  return b;
}

test("valid key: account, achievements and cache", async () => {
  const b = bench();
  await b.account.save(` ${A} `);
  const e = b.account.state();
  assert.equal(e.accountName, "Un.1111");
  assert.deepEqual([1, 2, 3, 4, 5, 0].map((id) => achievementState(e.achievements, id).state), ["done", "in-progress", "done", "no", "no", "unknown"]);
  assert.equal(achievementState(e.achievements, 2).text, "En cours : 3 sur 10");
  assert.equal(b.calls.length, 3);
  await b.account.refresh();
  assert.equal(b.calls.length, 3, "recent data: no call");
  await b.account.refresh(true);
  b.time += FRESHNESS + 1;
  await b.account.refresh();
  assert.deepEqual(b.calls.slice(3), ["account/achievements", "account/achievements"]);
  assert.ok(!JSON.stringify(b.account.state()).includes(A), "the key does not come out of the state");
});

test("bad format refused without a call", async () => {
  const b = bench();
  await b.account.save("<img src=x>");
  assert.equal(b.account.state().error, "invalid_key_format");
  assert.equal(b.calls.length, 0);
});

for (const [label, response, code] of [
  ["unknown key", () => [401, { text: "Invalid access token" }], "key_rejected"],
  ["malformed key", () => [400, { text: "invalid key" }], "key_rejected"],
  ["missing permission", (c) => c === "tokeninfo" && [200, { permissions: ["account"] }], "missing_permission"],
  ["rate", () => [429, { text: "too many requests" }], "rate_limited"],
  ["API down", () => [503, { text: "API not active" }], "gw2_api_unreachable"],
  ["network", () => { throw new TypeError("fetch"); }, "gw2_api_unreachable"],
])
  test(`${label}: ${code}, nothing saved`, async () => {
    const b = bench({ response });
    await b.account.save(A);
    assert.equal(b.account.state().error, code);
    assert.equal(b.account.state().accountName, null);
    assert.equal(b.storage.size, 0);
    assert.ok(MESSAGES[code] && !MESSAGES[code].includes(A));
  });

test("offline", async () => {
  const b = bench({ online: false, response: () => { throw new TypeError("fetch"); } });
  await b.account.save(A);
  assert.equal(b.account.state().error, "offline");
});

test("later outage: old achievements kept, no attempt on every page", async () => {
  const b = bench();
  await b.account.save(A);
  b.response = () => [503, {}];
  b.time += FRESHNESS + 1;
  await b.account.refresh();
  assert.equal(b.account.state().error, "gw2_api_unreachable");
  assert.ok(b.account.state().achievements.done.has(1));
  await b.account.refresh();
  assert.equal(b.calls.length, 4);
  b.response = null;
  await b.account.refresh(true);
  assert.equal(b.account.state().error, null);
});

test("error code stored by an older version of the site: still explained", async () => {
  const b = bench();
  await b.account.save(A);
  b.time += FRESHNESS + 1;
  b.storage.set("gw2-account", JSON.stringify({ ...JSON.parse(b.storage.get("gw2-account")), failedAt: b.time, code: "debit" }));
  await b.account.refresh();
  assert.equal(b.account.state().error, "gw2_api_unreachable");
});

test("address: first key accepted, another account needs consent", async () => {
  const b = bench();
  await b.account.receive(A);
  assert.equal(b.account.state().accountName, "Un.1111");
  await b.account.receive(B);
  assert.deepEqual([b.account.state().accountName, b.account.state().proposal], ["Un.1111", "Deux.2222"]);
  await b.account.respond(false);
  assert.deepEqual([b.account.state().accountName, b.account.state().proposal], ["Un.1111", null]);
  await b.account.receive(B);
  await b.account.respond(true);
  assert.equal(b.account.state().accountName, "Deux.2222");
});

test("address: another key of the same account replaces it, refused key ignored", async () => {
  const b = bench();
  await b.account.receive(A);
  b.response = (c, k) => k === B && [401, { text: "Invalid access token" }];
  await b.account.receive(B);
  assert.deepEqual([b.account.state().accountName, b.account.state().error], ["Un.1111", "key_rejected"]);
  assert.equal(b.account.state().fromLink, true);
  b.response = (c) => c === "account" && [200, { name: "Un.1111" }];
  await b.account.receive(B);
  assert.equal(b.account.state().proposal, null);
  assert.equal(JSON.parse(b.storage.get("gw2-account")).key, B);
});

test("erasure, even during a read", async () => {
  const b = bench();
  let release;
  b.response = async (c) => { if (c === "account/achievements") await new Promise((r) => (release = r)); };
  const pending = b.account.save(A);
  while (!release) await new Promise((r) => setTimeout(r, 1));
  b.account.erase();
  release();
  await pending;
  assert.equal(b.storage.size, 0);
  assert.equal(b.account.state().accountName, null);
});

test("blocked storage: works in memory and says so", async () => {
  const b = bench({ blocked: true });
  await b.account.save(A);
  const e = b.account.state();
  assert.deepEqual([e.accountName, e.blocked, e.achievements.done.has(1)], ["Un.1111", true, true]);
});

test("values stored under the former French names: taken over, then erased", async () => {
  const b = bench();
  await b.account.save(A);
  const written = [...b.storage];
  const { key, accountName } = JSON.parse(b.storage.get("gw2-account"));
  const { date, done, inProgress } = JSON.parse(b.storage.get("gw2-achievements"));
  const old = new Map([
    ["gw2-compte", JSON.stringify({ cle: key, nom: accountName, coffre: true, echec: 5, code: "offline" })],
    ["gw2-succes", JSON.stringify({ date, nom: accountName, faits: done, encours: inProgress })],
    ["historique-sections", JSON.stringify(["degats", "defiance", "boons-recus", "boons-donnes", "positions"])],
  ]);
  const backend = () => ({ getItem: (k) => old.get(k) ?? null, setItem: (k, v) => old.set(k, v), removeItem: (k) => old.delete(k), clear: () => old.clear() });
  const state = createAccount({ fetch: () => assert.fail("no call"), backend }).state();
  assert.deepEqual([state.accountName, state.vault, state.achievements.done.has(1)], ["Un.1111", true, true]);
  assert.deepEqual([...old.keys()].sort(), ["gw2-account", "gw2-achievements", "history-sections"]);
  assert.deepEqual(JSON.parse(old.get("gw2-account")), { key: A, accountName: "Un.1111", vault: true, failedAt: 5, code: "offline" });
  assert.equal(old.get("gw2-achievements"), written.find(([name]) => name === "gw2-achievements")[1]);
  assert.deepEqual(JSON.parse(old.get("history-sections")), ["damage", "defiance", "boons-received", "boons-given", "positions"]);
  // Written again by a tab still open on the earlier version: dropped, the newer value wins.
  old.set("gw2-compte", JSON.stringify({ cle: B, nom: "Deux.2222" }));
  assert.equal(createAccount({ fetch: () => assert.fail("no call"), backend }).state().accountName, "Un.1111");
  assert.equal(old.has("gw2-compte"), false);
});
