// Sessions and account on our server: password sign in, profile, vault, devices.
// Contracts: memoire/historique.md and memoire/compte-utilisateur.md. The token only goes to our server.
import { deriveKeys, sealVault, normalizeEmail, openVault } from "./encryption.js";
import { Failure, HISTORY_KEY, MESSAGES } from "./account.js";

const NOT_UNDERSTOOD = "Le serveur n'a pas compris la demande. Recharger la page, puis réessayer.";
const SERVER_DOWN = "Le serveur d'historique ne répond pas. Le reste du site fonctionne ; réessayer plus tard.";
export const HISTORY_MESSAGES = {
  server_unreachable: SERVER_DOWN,
  internal_error: SERVER_DOWN,
  database_unavailable: SERVER_DOWN,
  account_blocked: "Ce compte est bloqué sur ce serveur : il ne permet plus de s'inscrire, de se connecter ni d'envoyer des combats. Pour en connaître la raison, contacter le responsable du site.",
  device_limit_reached: "Ce compte a déjà le nombre maximal de PC associés. Révoquer un PC qui ne sert plus dans la liste « Accès en cours », puis cliquer de nouveau sur « Associer ce PC ».",
  invalid_token: "La session a pris fin. Se reconnecter pour continuer.",
  bad_request: NOT_UNDERSTOOD,
  invalid_parameter: NOT_UNDERSTOOD,
  invalid_challenge: "La demande a expiré. Réessayer.",
  invalid_subtoken: "Le serveur n'a pas pu vérifier le compte. Réessayer, ou enregistrer une autre clé.",
  gw2_unavailable: "L'API de Guild Wars 2 ne répond pas au serveur. Réessayer plus tard.",
  rate_limited: "Trop de demandes. Réessayer dans une minute.",
  device_not_found: "Cet appareil est déjà révoqué.",
  insufficient_scope: "Cette action demande d'être connecté avec son adresse mail et son mot de passe.",
  account_not_verified: "Cette action demande un compte vérifié : adresse mail confirmée et mot de passe créé.",
  membership_expired: "Ce compte Guild Wars 2 est à vérifier de nouveau : enregistrer sa clé API, puis revenir sur cette page.",
  different_account: MESSAGES.different_account,
  invalid_credentials: "Adresse mail ou mot de passe incorrect.",
  password_too_short: "Le mot de passe doit faire au moins 12 caractères.",
  invalid_email: "Cette adresse mail n'est pas valable. Les lettres accentuées n'y sont pas acceptées.",
  email_disabled: "Le serveur ne peut pas encore envoyer de mails. Réessayer plus tard.",
  email_taken: "Cette adresse mail sert déjà à un autre compte.",
  already_verified: "Ce compte Guild Wars 2 a déjà un compte sur ce site : se connecter avec son adresse mail et son mot de passe.",
  invalid_link: "Ce lien ne fonctionne plus : il a expiré, a déjà servi, ou un mail plus récent le remplace. En demander un nouveau.",
  not_assignable: "Un de ces combats n'est plus à classer, ou cette guilde n'est plus possible. La liste est à jour, recommencer.",
  vault_empty: "Aucune clé n'est gardée sur le serveur.",
  fight_not_found: "Ce combat n'existe pas, ou votre compte ne peut pas le lire.",
  details_unavailable: "Le détail de ce combat n'est pas disponible sur le serveur.",
  encryption_unavailable: "Ce navigateur ne peut pas chiffrer ici. Ouvrir le site avec une adresse qui commence par « https », dans un navigateur à jour.",
};
// Refusals after which the session of this browser is worth nothing. Blocking an account revokes all its accesses.
const SESSION_ENDED = new Set(["invalid_token", "account_blocked"]);
// Error of our server whose code this version of the site does not know.
const UNKNOWN_ERROR = "Le serveur d'historique a répondu par une erreur inattendue. Réessayer plus tard.";
// Same refusal as "rate_limited", when the server says how long to wait.
const RETRY_MESSAGES = {
  one: "Trop de demandes. Réessayer dans {count} minute.",
  other: "Trop de demandes. Réessayer dans {count} minutes.",
};
const plural = new Intl.PluralRules("fr");
const withCount = (messages, count) => (messages[plural.select(count)] ?? messages.other).replace("{count}", count);
function explainWait(seconds) {
  const count = Math.ceil(seconds / 60);
  return withCount(RETRY_MESSAGES, count);
}

const GUILD_COUNT_MESSAGES = {
  none: "Aucune guilde n'est connue pour ce compte. Ce n'est pas un problème : tout fonctionne sans guilde.",
  one: "{count} guilde de ce compte est enregistrée. Elle sert seulement à classer vos combats.",
  other: "{count} guildes de ce compte sont enregistrées. Elles servent seulement à classer vos combats.",
};
const ASSIGNMENT_MESSAGES = {
  one: "{count} combat peut être classé dans une de vos guildes, si vous le souhaitez.",
  other: "{count} combats peuvent être classés dans une de vos guildes, si vous le souhaitez.",
};
export const describeGuildCount = (count) => (count ? withCount(GUILD_COUNT_MESSAGES, count) : GUILD_COUNT_MESSAGES.none);
export const describeAssignments = (count) => withCount(ASSIGNMENT_MESSAGES, count);

export function explain({ code, retryAfter }) {
  if (code === "rate_limited" && retryAfter > 0) return explainWait(retryAfter);
  for (const messages of [HISTORY_MESSAGES, MESSAGES]) if (Object.hasOwn(messages, code)) return messages[code];
  // Anything else than a code is a failure of the browser or of the network.
  return code && typeof code === "string" ? UNKNOWN_ERROR : HISTORY_MESSAGES.server_unreachable;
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
    async requestSignup(input) {
      const email = normalizeEmail(input);
      const { accountName } = account.state();
      const proof = await prove();
      // The key was removed or replaced meanwhile: the player did not ask this for another account.
      if (account.state().accountName !== accountName) throw new Failure("invalid_subtoken");
      await callServer("POST", "email-links", { body: { email, ...proof } });
      return email;
    },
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
