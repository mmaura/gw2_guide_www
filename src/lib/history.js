// Sessions and account on our server: password sign in, profile, vault, devices.
// Contracts: memoire/historique.md and memoire/compte-utilisateur.md. The token only goes to our server.
import { deriveKeys, sealVault, normalizeEmail, openVault } from "./encryption.js";
import { Failure, HISTORY_KEY } from "./account.js";

// Text key of each error code; "t" is the translator of the page.
// Errors about the API key, as the account panel says them.
export const ACCOUNT_ERRORS = {
  invalid_key_format: { textKey: "error.invalid_key_format" },
  key_rejected: { textKey: "error.key_rejected" },
  missing_permission: { textKey: "error.missing_permission" },
  rate_limited: { textKey: "error.api_rate_limited" },
  gw2_api_unreachable: { textKey: "error.gw2_api_unreachable" },
  offline: { textKey: "error.offline" },
  different_account: { textKey: "error.different_account" },
};
// Every code of our server, then those of the browser. A code also in ACCOUNT_ERRORS takes its text here.
export const HISTORY_ERRORS = {
  server_unreachable: { textKey: "error.server_down" },
  internal_error: { textKey: "error.server_down" },
  database_unavailable: { textKey: "error.server_down" },
  bad_request: { textKey: "error.not_understood" },
  invalid_parameter: { textKey: "error.not_understood" },
  account_blocked: { textKey: "error.account_blocked" },
  device_limit_reached: { textKey: "error.device_limit_reached" },
  invalid_token: { textKey: "error.invalid_token" },
  invalid_challenge: { textKey: "error.invalid_challenge" },
  invalid_subtoken: { textKey: "error.invalid_subtoken" },
  gw2_unavailable: { textKey: "error.gw2_unavailable" },
  rate_limited: { textKey: "error.rate_limited" },
  device_not_found: { textKey: "error.device_not_found" },
  insufficient_scope: { textKey: "error.insufficient_scope" },
  account_not_verified: { textKey: "error.account_not_verified" },
  membership_expired: { textKey: "error.membership_expired" },
  different_account: { textKey: "error.different_account" },
  invalid_credentials: { textKey: "error.invalid_credentials" },
  password_too_short: { textKey: "error.password_too_short" },
  invalid_email: { textKey: "error.invalid_email" },
  email_disabled: { textKey: "error.email_disabled" },
  email_taken: { textKey: "error.email_taken" },
  already_verified: { textKey: "error.already_verified" },
  invalid_link: { textKey: "error.invalid_link" },
  not_assignable: { textKey: "error.not_assignable" },
  vault_empty: { textKey: "error.vault_empty" },
  encryption_unavailable: { textKey: "error.encryption_unavailable" },
  fight_not_found: { textKey: "error.fight_not_found" },
  details_unavailable: { textKey: "error.details_unavailable" },
  // Answers to the PC program only: the site never asks for what they refuse.
  account_queue_full: { textKey: "error.unexpected" },
  invalid_code: { textKey: "error.unexpected" },
  invalid_device_name: { textKey: "error.unexpected" },
  invalid_log: { textKey: "error.unexpected" },
  log_not_found: { textKey: "error.unexpected" },
  log_too_large: { textKey: "error.unexpected" },
  queue_full: { textKey: "error.unexpected" },
  storage_full: { textKey: "error.unexpected" },
  upload_interrupted: { textKey: "error.unexpected" },
  upload_quota_exceeded: { textKey: "error.unexpected" },
};
// Refusals after which the session of this browser is worth nothing. Blocking an account revokes all its accesses.
const SESSION_ENDED = new Set(["invalid_token", "account_blocked"]);

export const describeGuildCount = (count, t) => (count ? t("account.guilds", { count }) : t("account.noGuild"));

export function explain({ code, retryAfter }, t) {
  // Same refusal as "rate_limited", when the server says how long to wait.
  if (code === "rate_limited" && retryAfter > 0) return t("error.retry_after", { count: Math.ceil(retryAfter / 60) });
  for (const errors of [HISTORY_ERRORS, ACCOUNT_ERRORS]) if (Object.hasOwn(errors, code)) return t(errors[code].textKey);
  // Anything else than a code is a failure of the browser or of the network.
  return code && typeof code === "string" ? t("error.unexpected") : t(HISTORY_ERRORS.server_unreachable.textKey);
}

// Address of the server without a final "/". PUBLIC_API can be "/", the origin of the page;
// the PC program, which receives this address, only takes an absolute one.
export const absoluteApi = (api, origin) => new URL(api, origin).href.replace(/\/$/, "");

export function createHistoryClient({ api, fetch, storage, account, programPort, now = Date.now, timeout = 20e3 }) {
  async function callServer(method, path, { body, token } = {}) {
    let r, v;
    try {
      r = await fetch(`${api}/api/${path}`, {
        method: method, keepalive: method === "DELETE", cache: "no-store", credentials: "omit", referrerPolicy: "no-referrer", signal: AbortSignal.timeout(timeout),
        headers: { ...(body && { "Content-Type": "application/json" }), ...(token && { Authorization: `Bearer ${token}` }) },
        body: body && JSON.stringify(body),
      });
      v = await r.json();
    } catch {
      throw new Failure("server_unreachable");
    }
    if (r.ok) return v;
    // A proxy may answer instead of the server: without a code, the server is unreachable.
    // An unknown code is kept, and "explain" gives it a general text.
    throw new Failure(v?.code && typeof v.code === "string" ? v.code : "server_unreachable", Number(r.headers.get("Retry-After")) || undefined);
  }

  // A session is only valid if the saved key, when there is one, belongs to the same account.
  function session() {
    const s = storage.read(HISTORY_KEY);
    // Left by an older version of the site, which could sign in with the API key: the server no longer knows it.
    if (s && s.login_method !== "password") {
      storage.erase(HISTORY_KEY);
      return null;
    }
    if (!s || s.api !== api || !(Date.parse(s.expires_at) > now())) return null;
    const { accountName } = account.state();
    return !accountName || s.account_name === accountName ? s : null;
  }
  function forgetSession() {
    storage.erase(HISTORY_KEY);
    account.notifyChange();
  }
  async function withSession(method, path, body, s = session()) {
    if (!s) throw new Failure("invalid_token");
    try {
      return await callServer(method, path, { body, token: s.token });
    } catch (e) {
      if (SESSION_ENDED.has(e.code) && storage.read(HISTORY_KEY)?.token === s.token) forgetSession();
      throw e;
    }
  }
  // Each session is closed with its own token.
  // False if the server did not answer; a refused token is already closed.
  async function close(s) {
    try {
      await callServer("DELETE", `tokens/${Number(s.id)}`, { token: s.token });
    } catch (e) {
      return SESSION_ENDED.has(e.code) || e.code === "device_not_found";
    }
    return true;
  }

  // Replaces the session of this browser, unless the player signed out while waiting or the
  // saved key belongs to another account.
  async function install(v, epoch) {
    const { accountName } = account.state();
    const refusal = epoch !== storage.epoch ? "invalid_token" : (accountName ?? v.account_name) !== v.account_name ? "different_account" : null;
    if (refusal) {
      await close(v);
      throw new Failure(refusal);
    }
    const previous = storage.read(HISTORY_KEY);
    const { token, id, account_name, account_id, expires_at } = v;
    storage.write(HISTORY_KEY, { api, login_method: "password", token, id, account_name, account_id: String(account_id), expires_at });
    account.notifyChange();
    if (previous?.api === api) await close(previous);
  }

  // Proof of the GW2 account, by a subtoken that only this challenge makes usable. A challenge is used once:
  // each attempt asks for a new one.
  async function prove() {
    const { challenge, permissions, urls, expires_at } = await callServer("POST", "challenges");
    return { challenge, subtoken: await account.subtoken({ permissions, urls, expiresAt: expires_at }) };
  }

  const requireSession = () => {
    const s = session();
    if (!s) throw new Failure("invalid_token");
    return s;
  };
  const readProfile = () => withSession("GET", "account");
  const readVault = async (s) => {
    try {
      return (await withSession("GET", "vault", undefined, s)).vault;
    } catch (e) {
      if (e.code === "vault_empty") return null;
      throw e;
    }
  };

  const client = {
    // The token does not come out of it.
    session() {
      const s = session();
      return s && { id: s.id, accountName: s.account_name, expiresAt: new Date(s.expires_at) };
    },
    // True if this browser already holds a GW2 account other than this one.
    isOtherAccount(accountName) {
      const current = account.state().accountName ?? session()?.accountName;
      return !!current && current !== accountName;
    },
    // Returns what became of the vault key: "resumed", "kept" (the browser's one
    // is already in use), "empty", "unreadable" or "absent" (silent server).
    async signinWithPassword(input, password) {
      const { epoch } = storage;
      const email = normalizeEmail(input);
      const { proof, vaultKey } = await deriveKeys(email, password);
      const v = await callServer("POST", "sessions", { body: { email, password_proof: proof } });
      await install(v, epoch);
      const present = !!account.state().accountName;
      try {
        const vault = await readVault(v);
        if (!vault) return present ? "kept" : "empty";
        const key = await openVault(vaultKey, String(v.account_id), vault);
        if (session()?.token !== v.token) return "kept";
        if (account.state().accountName) {
          account.markVault(true, key); // only if it is the same key
          return "kept";
        }
        account.resume(key, v.account_name); // the achievements are read on without us
        return "resumed";
      } catch (e) {
        if (present) return "kept";
        return e.code === "vault_unreadable" ? "unreadable" : "absent";
      }
    },
    // Closes the session and empties the browser, even if the server does not answer (then returns false).
    async signout() {
      const s = storage.read(HISTORY_KEY);
      account.erase();
      return s?.api === api ? close(s) : true;
    },
    // True only if the server confirms that it keeps this browser's key: it can then be erased.
    async keyKept() {
      if (!account.state().vault || !session()) return false;
      return readProfile().then((p) => p.vault === true, () => false);
    },

    // Profile, after proving the guild memberships again if the key is there. The server
    // keeps them 30 days: once a day is enough, and a joined guild is seen the next day.
    async profile() {
      const p = await readProfile();
      if (!session() || !account.state().accountName) return p;
      if (Date.parse(p.membership_expires_at) - now() > 29 * 864e5) return p;
      try {
        return await withSession("POST", "membership", await prove());
      } catch (e) {
        return { ...p, failure: e.code };
      }
    },
    // Asks for the mail that creates the account: the key proves the GW2 account, without opening a session.
    async requestSignup(input, language) {
      const email = normalizeEmail(input);
      const { accountName } = account.state();
      const proof = await prove();
      // The key was removed or replaced meanwhile: the player did not ask this for another account.
      if (account.state().accountName !== accountName) throw new Failure("invalid_subtoken");
      await callServer("POST", "email-links", { body: { email, language, ...proof } });
      return email;
    },
    // Language of the mails sent to the account.
    setLanguage: (language) => withSession("PUT", "account/language", { language }),
    requestPasswordReset: (input) => callServer("POST", "password-resets", { body: { email: normalizeEmail(input) } }),
    previewLink: (token) => callServer("POST", "email-links/preview", { body: { token: token } }),
    async confirmLink(token, { email, account_name: accountName }, password) {
      // Before using up the link, which works only once.
      if (client.isOtherAccount(accountName)) throw new Failure("different_account");
      const { epoch } = storage;
      const { proof } = await deriveKeys(email, password);
      if (epoch !== storage.epoch) throw new Failure("invalid_token");
      const v = await callServer("POST", "email-links/confirm", { body: { token: token, password_proof: proof } });
      // The vault is empty after a creation as well as after a reset.
      account.markVault(false);
      await install(v, epoch);
    },
    // Returns false if the vault key could not follow: the vault is then emptied.
    async changePassword(oldPassword, newPassword) {
      const s = requireSession();
      const { email, vault: filled } = await readProfile();
      const before = await deriveKeys(email, oldPassword);
      const after = await deriveKeys(email, newPassword);
      const current = filled ? await readVault(s) : null;
      let vault = null;
      if (current) {
        try {
          vault = await sealVault(after.vaultKey, s.account_id, await openVault(before.vaultKey, s.account_id, current));
        } catch (e) {
          // Wrong old password, most of the time: the server then refuses the request without changing anything.
          if (e.code !== "vault_unreadable") throw e;
        }
      }
      await withSession("PUT", "password", { password_proof: before.proof, new_password_proof: after.proof, vault: vault }, s);
      if (!vault) account.markVault(false);
      return !current || !!vault;
    },
    // The password is kept nowhere, so it is asked again and checked: a typo
    // would give a vault impossible to open again. The checking session is the one that stores the
    // key, then it is closed.
    async saveVault(password) {
      const s = requireSession();
      const { email: email } = await readProfile();
      const { proof, vaultKey } = await deriveKeys(email, password);
      const v = await callServer("POST", "sessions", { body: { email, password_proof: proof } });
      try {
        if (String(v.account_id) !== s.account_id || session()?.token !== s.token) throw new Failure("invalid_token");
        await account.entrust(async (key) => {
          const vault = await sealVault(vaultKey, s.account_id, key);
          await callServer("PUT", "vault", { body: { vault: vault }, token: v.token });
        });
      } finally {
        await close(v);
      }
    },
    async eraseVault() {
      await withSession("DELETE", "vault", undefined, requireSession());
      account.markVault(false);
    },
    // The browser's key stays: the site can be used without an account.
    async deleteAccount(password) {
      const s = requireSession();
      const { email: email } = await readProfile();
      const { proof } = await deriveKeys(email, password);
      await withSession("POST", "account/deletion", { password_proof: proof }, s);
      account.markVault(false);
      forgetSession();
    },
    // Fights whose guild the player has to choose: { total, fights }, at most one hundred at a time.
    unassigned: async () => withSession("GET", "assignments", undefined, requireSession()),
    assign: async (logs, guildId) => withSession("POST", "assignments", { logs: logs.map(Number), guild_id: guildId }, requireSession()),
    fights: ({ page = 1, result = "" } = {}) => withSession("GET", `fights?${new URLSearchParams({ page, ...(result && { result }) })}`),
    fight: (id) => withSession("GET", `fights/${Number(id)}`),
    fightDetails: (id) => withSession("GET", `fights/${Number(id)}/details`),
    devices: async () => (await withSession("GET", "tokens")).tokens,
    revoke: (id) => withSession("DELETE", `tokens/${Number(id)}`),
    // Address to open in a tab: the PC program waits for the code there.
    async pair() {
      const { code, expires_at } = await withSession("POST", "pairings", undefined, requireSession());
      return { url: `http://127.0.0.1:${programPort}/pair?${new URLSearchParams({ server: api, code })}`, expiresAt: Date.parse(expires_at) };
    },
  };
  return client;
}
