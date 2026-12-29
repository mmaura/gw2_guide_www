// The player's API key, shared by every feature of the portal (memoire/compte-api.md).
// The key is only sent to api.guildwars2.com. No error message contains it.
// The history server only gets a temporary subtoken (subtoken, below).
const API = "https://api.guildwars2.com/v2/";
const ACCOUNT_KEY = "gw2-account";
const ACHIEVEMENTS_KEY = "gw2-achievements";
export const HISTORY_KEY = "gw2-history"; // history session, tied to this account (history.js)
const FORMAT = /^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{20}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/i;
export const PERMISSIONS = ["account", "progression"];
export const FRESHNESS = 30 * 60e3; // beyond this, the achievements are read again when a page opens
const COOLDOWN = 2 * 60e3; // after a failure, delay before a new automatic attempt

export const MESSAGES = {
  invalid_key_format: "Ce n'est pas une clé API Guild Wars 2 : elle doit être copiée en entier, tirets compris.",
  key_rejected: "Clé refusée par l'API : elle est peut-être supprimée ou mal copiée.",
  missing_permission: "Il manque la permission « progression » à cette clé. Créer une clé avec « account » et « progression ».",
  rate_limited: "Trop de demandes à l'API. Réessayer dans une minute.",
  gw2_api_unreachable: "L'API de Guild Wars 2 ne répond pas. Réessayer plus tard.",
  offline: "Pas de connexion à Internet.",
  different_account: "Cette clé et la session ouverte ici sont celles de deux comptes Guild Wars 2 différents. Se déconnecter, puis recommencer.",
};
export class Failure extends Error {
  // "retryAfter": seconds to wait before a new attempt, when the server gives them.
  constructor(code, retryAfter) { super(code); this.code = code; this.retryAfter = retryAfter; }
}

// Storage can be blocked, especially in an iframe: the data then stays in memory.
// "sessionBackend": second storage, only emptied.
export function openStorage(backend, sessionBackend = () => null) {
  const memory = new Map();
  let blocked = false;
  let epoch = 0;
  const attempt = (f) => { try { return f(backend()); } catch { blocked = true; return undefined; } };
  const store = {
    get blocked() { return blocked; },
    // Changes at each emptying: a response arriving after a sign out must not write anything any more.
    get epoch() { return epoch; },
    read(name) {
      const v = memory.get(name) ?? attempt((s) => s.getItem(name));
      try { return v ? JSON.parse(v) : null; } catch { return null; }
    },
    write(name, value) {
      const v = JSON.stringify(value);
      memory.set(name, v);
      attempt((s) => { s.setItem(name, v); memory.delete(name); });
    },
    erase(name) { memory.delete(name); attempt((s) => s.removeItem(name)); },
    // "elsewhere": another tab has just emptied the shared storage, only what belongs to this one is left.
    empty(elsewhere = false) {
      epoch++;
      memory.clear();
      if (!elsewhere) attempt((s) => s.clear());
      try { sessionBackend()?.clear(); } catch {}
    },
  };
  moveLegacyValues(store);
  return store;
}

// Values stored by an earlier version of the site, under French names: read once, written again under the
// new ones, then erased, so that no API key or token is left behind. A value already there under the new name wins.
function moveLegacyValues(store) {
  for (const [legacyName, name, convert] of LEGACY_VALUES) {
    const old = store.read(legacyName);
    if (old === null) continue;
    if (store.read(name) === null) store.write(name, convert(old));
    store.erase(legacyName);
  }
}
const renameFields = (value, fields) => Object.fromEntries(Object.entries(value).map(([name, v]) => [fields[name] ?? name, v]));
const ACCOUNT_FIELDS = { cle: "key", nom: "accountName", coffre: "vault", echec: "failedAt" };
const ACHIEVEMENT_FIELDS = { nom: "accountName", faits: "done", encours: "inProgress" };
const SESSION_FIELDS = { connexion: "login_method", jeton: "token", compte: "account_name", compte_id: "account_id", expire_le: "expires_at" };
const SECTION_NAMES = { degats: "damage", "boons-recus": "boons-received", "boons-donnes": "boons-given" };
const LEGACY_VALUES = [
  ["gw2-compte", ACCOUNT_KEY, (v) => renameFields(v, ACCOUNT_FIELDS)],
  ["gw2-succes", ACHIEVEMENTS_KEY, (v) => renameFields(v, ACHIEVEMENT_FIELDS)],
  ["gw2-historique", HISTORY_KEY, (v) => {
    const session = renameFields(v, SESSION_FIELDS);
    if (session.login_method === "mot_de_passe") session.login_method = "password";
    return session;
  }],
  ["historique-sections", "history-sections", (v) => (Array.isArray(v) ? v.map((id) => SECTION_NAMES[id] ?? id) : [])],
];

export function createAccount({ fetch, backend, storage = openStorage(backend), now = Date.now, online = () => true, timeout = 15e3 }) {
  const s = storage;
  const subscribers = new Set();
  let turn = 0; // changes at each erasure or new key: a late response is then ignored
  let busy = false;
  let error = null;
  let proposal = null;
  let fromLink = false; // the error is about a key received in the address, not about the saved key
  const notify = () => subscribers.forEach((f) => f());
  // A password session designates an account on its own: no key of another account beside it.
  const isForeign = (accountName) => {
    const h = s.read(HISTORY_KEY);
    return h?.login_method === "password" && Date.parse(h.expires_at) > now() && h.account_name !== accountName;
  };

  async function callApi(path, key, params = {}) {
    let r, body;
    try {
      r = await fetch(`${API}${path}?${new URLSearchParams({ access_token: key, ...params })}`, {
        cache: "no-store", credentials: "omit", referrerPolicy: "no-referrer", signal: AbortSignal.timeout(timeout),
      });
      body = await r.json().catch(() => null);
    } catch {
      throw new Failure(online() ? "gw2_api_unreachable" : "offline");
    }
    if (r.status === 200 && body) return body;
    const text = String(body?.text || "");
    if (r.status === 429) throw new Failure("rate_limited");
    if (/scope|permission/i.test(text)) throw new Failure("missing_permission");
    if (r.status === 401 || /invalid (key|access token)/i.test(text)) throw new Failure("key_rejected");
    throw new Failure("gw2_api_unreachable");
  }

  async function identify(key) {
    const rights = await callApi("tokeninfo", key);
    if (!Array.isArray(rights.permissions)) throw new Failure("gw2_api_unreachable");
    if (PERMISSIONS.some((p) => !rights.permissions.includes(p))) throw new Failure("missing_permission");
    const account = await callApi("account", key);
    if (typeof account.name !== "string") throw new Failure("gw2_api_unreachable");
    return account.name;
  }

  async function readAchievements(key, accountName, myTurn) {
    const list = await callApi("account/achievements", key);
    if (!Array.isArray(list)) throw new Failure("gw2_api_unreachable");
    if (myTurn !== turn || s.read(ACCOUNT_KEY)?.key !== key) return;
    const done = [];
    const inProgress = {};
    for (const a of list) {
      if (a.done || a.repeated > 0) done.push(a.id);
      else if (a.current > 0) inProgress[a.id] = [a.current, a.max];
    }
    s.write(ACHIEVEMENTS_KEY, { date: now(), accountName, done, inProgress });
  }

  // One request at a time; an error becomes a code of MESSAGES.
  async function run(job) {
    const myTurn = ++turn;
    busy = true;
    fromLink = false;
    error = null;
    notify();
    try {
      await job(myTurn);
    } catch (e) {
      if (myTurn === turn) error = e.code || "gw2_api_unreachable";
    }
    if (myTurn !== turn) return;
    busy = false;
    notify();
  }

  // "vault": the server also keeps this key, encrypted.
  async function adopt(key, accountName, myTurn, vault = false) {
    if (myTurn !== turn) return;
    if (isForeign(accountName)) throw new Failure("different_account");
    s.erase(ACHIEVEMENTS_KEY);
    // Without a saved key, the password session of the same account stays.
    if (s.read(HISTORY_KEY)?.account_name !== accountName) s.erase(HISTORY_KEY);
    s.write(ACCOUNT_KEY, { key, accountName, ...(vault && { vault }) });
    notify();
    await readAchievements(key, accountName, myTurn);
  }

  const account = {
    subscribe(f) { subscribers.add(f); f(); },
    // Reads the storage again at each call: another tab may have changed it. The key does not come out of it.
    state() {
      const c = s.read(ACCOUNT_KEY);
      const a = c && s.read(ACHIEVEMENTS_KEY);
      return {
        accountName: c?.accountName ?? null,
        vault: !!c?.vault,
        achievements: a && a.accountName === c.accountName ? { ...a, done: new Set(a.done) } : null,
        busy, error, fromLink, proposal: proposal?.accountName ?? null, blocked: s.blocked,
      };
    },
    async save(input) {
      const key = input.trim();
      proposal = null;
      fromLink = false;
      if (!FORMAT.test(key)) { error = "invalid_key_format"; return notify(); }
      await run(async (t) => adopt(key, await identify(key), t));
    },
    // Key received in the address: it never replaces another account's one without consent.
    async receive(key) {
      const current = s.read(ACCOUNT_KEY);
      if (!current) return account.save(key);
      if (key === current.key) return account.refresh();
      proposal = null;
      if (!FORMAT.test(key)) { error = "invalid_key_format"; fromLink = true; return notify(); }
      await run(async (t) => {
        const accountName = await identify(key);
        if (t !== turn) return;
        if (accountName === current.accountName || isForeign(accountName)) return adopt(key, accountName, t);
        proposal = { key, accountName };
      });
      if (error && s.read(ACCOUNT_KEY)?.key === current.key) { fromLink = true; notify(); }
    },
    async respond(accept) {
      const p = proposal;
      proposal = null;
      if (!p || !accept) return notify();
      await run((t) => adopt(p.key, p.accountName, t));
    },
    // Without "force", asks nothing if the data is recent or if a failure has just happened.
    async refresh(force = false) {
      const c = s.read(ACCOUNT_KEY);
      if (!c || (busy && !force)) return;
      const a = s.read(ACHIEVEMENTS_KEY);
      if (!force && now() - Math.max(a?.date || 0, 0) < FRESHNESS) return;
      // The stored code may come from an older version of the site, whose codes had other names.
      if (!force && now() - (c.failedAt || 0) < COOLDOWN) { error ??= Object.hasOwn(MESSAGES, c.code ?? "") ? c.code : "gw2_api_unreachable"; return notify(); }
      await run((t) => readAchievements(c.key, c.accountName, t));
      const after = s.read(ACCOUNT_KEY);
      if (after?.key !== c.key) return;
      if (error) s.write(ACCOUNT_KEY, { ...after, failedAt: now(), code: error });
      else if (c.failedAt) s.write(ACCOUNT_KEY, { ...after, failedAt: undefined, code: undefined });
    },
    // Sign out: nothing from the site stays in the browser.
    erase(elsewhere = false) {
      turn++;
      busy = false;
      error = proposal = null;
      fromLink = false;
      s.empty(elsewhere);
      notify();
    },
    // Key taken out of the vault: already checked when it went in, it works even if the API is down.
    // It is stored before the return; the promise also waits for the achievements to be read.
    resume(key, accountName) {
      if (!FORMAT.test(key)) throw new Failure("vault_unreadable");
      return run((t) => adopt(key, accountName, t, true));
    },
    // Lends the key to "store", which encrypts it and sends it to the vault.
    async entrust(store) {
      const c = s.read(ACCOUNT_KEY);
      if (!c) throw new Failure("key_rejected");
      await store(c.key);
      account.markVault(true, c.key);
    },
    markVault(vault, key) {
      const c = s.read(ACCOUNT_KEY);
      if (c && (!key || c.key === key)) s.write(ACCOUNT_KEY, { ...c, vault: vault || undefined });
      notify();
    },
    // Limited and short-lived subtoken: the only form in which a server other than
    // ArenaNet's can check the account. The saved key does not leave this place.
    async subtoken({ permissions, urls, expiresAt }) {
      const c = s.read(ACCOUNT_KEY);
      if (!c) throw new Failure("key_rejected");
      // Never more than the name and the guilds, whatever the server asks for.
      if (String(permissions) !== "account" || !urls?.length || !(Date.parse(expiresAt) - now() < 24 * 3600e3)) throw new Failure("gw2_api_unreachable");
      const { subtoken } = await callApi("createsubtoken", c.key, { permissions: "account", urls: urls.join(), expire: expiresAt });
      if (typeof subtoken !== "string" || !subtoken || subtoken.includes(c.key)) throw new Failure("gw2_api_unreachable");
      return subtoken;
    },
    notifyChange: notify,
  };
  return account;
}

// State of an achievement: "done", "in-progress", "no", or "unknown" without an id.
export function achievementState(achievements, id) {
  if (!id) return { state: "unknown", text: "État inconnu" };
  if (achievements.done.has(id)) return { state: "done", text: "Obtenu" };
  const p = achievements.inProgress[id];
  return p ? { state: "in-progress", text: `En cours : ${p[0]} sur ${p[1]}` } : { state: "no", text: "Non obtenu" };
}
