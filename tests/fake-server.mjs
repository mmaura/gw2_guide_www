// In-memory account server, after memoire/compte-utilisateur.md: used by the tests, without network.
// It stays naive: one person at a time, no expired link. Test settings: "guildless", players
// without any guild; "mailClosed", mail sending not set up; "mailWait", seconds of waiting imposed;
// "blocked", blocked players; "maxDevices", paired PCs at most.
export function createServer({ now = Date.now, names = {} } = {}) {
  const s = { accounts: new Map(), tokens: new Map(), links: new Map(), challenges: new Set(), mails: [], received: [], nextId: 100, guildless: new Set(), mailClosed: false, mailWait: 0, blocked: new Set(), maxDevices: 5 };
  const inMs = (ms) => new Date(now() + ms).toISOString();
  const DAY = 864e5;
  const error = (status, code) => [status, { code, message: code }];
  const accountOf = (name) => {
    if (!s.accounts.has(name)) s.accounts.set(name, { id: s.nextId++, name: name, email: null, password_proof: null, vault: null, guild_count: 0, membershipExpiresAt: null, uploads: [] });
    return s.accounts.get(name);
  };
  const openSession = (c, kind, name = "") => {
    const id = s.nextId++;
    const j = { token: `gw2h_${id}`, id, c, kind, name, created_at: inMs(0), expires_at: inMs(30 * DAY) };
    s.tokens.set(j.token, j);
    const scopes = { password: ["upload", "manage"], device: ["upload"] }[kind];
    return { token: j.token, id, account_name: c.name, account_id: String(c.id), verified: !!c.password_proof, scopes, expires_at: j.expires_at };
  };
  const closeSessions = (matches) => { for (const [k, j] of s.tokens) if (matches(j)) s.tokens.delete(k); };
  const byEmail = (email) => [...s.accounts.values()].find((c) => c.password_proof && c.email === email);
  const profileOf = (c, j) => ({
    account_id: String(c.id), account_name: c.name, verified: !!c.password_proof, email: c.email, vault: !!c.vault,
    language: c.language ?? "fr", login_method: j.kind, guild_count: c.guild_count, membership_expires_at: c.membershipExpiresAt,
  });
  // Returns { name } or { refusal }. The challenge is used up as soon as it is read, even if the subtoken is then refused.
  const prove = ({ challenge, subtoken }) => {
    if (!subtoken) return { refusal: error(403, "invalid_subtoken") };
    if (!s.challenges.delete(challenge)) return { refusal: error(403, "invalid_challenge") };
    return names[subtoken] ? { name: names[subtoken] } : { refusal: error(403, "invalid_subtoken") };
  };
  const renewMembership = (c) => { c.guild_count = s.guildless.has(c.name) ? 0 : 1; c.membershipExpiresAt = inMs(30 * DAY); };

  const publicRoutes = {
    "POST challenges": () => {
      const challengeId = `d${s.nextId++}`;
      s.challenges.add(challengeId);
      return [200, { challenge: challengeId, permissions: ["account"], urls: ["/v2/tokeninfo", "/v2/account", `/v2/account/historique-${challengeId}`], expires_at: inMs(300e3) }];
    },
    // Same order of checks as the server: address, mail sending, proof, account, rate.
    "POST email-links": ({ email, language = "fr", ...body }) => {
      if (!/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(email ?? "")) return error(400, "invalid_email");
      if (s.mailClosed) return error(503, "email_disabled");
      const { name: name, refusal } = prove(body);
      if (refusal) return refusal;
      if (s.blocked.has(name)) return error(403, "account_blocked");
      if (s.accounts.get(name)?.password_proof) return error(409, "already_verified");
      const c = accountOf(name);
      renewMembership(c);
      if (s.mailWait) return [...error(429, "rate_limited"), { "Retry-After": String(s.mailWait) }];
      c.language = language;
      sendMail(c, email, byEmail(email) ? "taken" : "signup");
      return [202, { requested: true }];
    },
    "POST sessions": ({ email, password_proof }) => {
      const c = byEmail(email);
      // Only told to who knows the password.
      if (c?.password_proof === password_proof && s.blocked.has(c.name)) return error(403, "account_blocked");
      return c?.password_proof === password_proof ? [201, openSession(c, "password")] : error(403, "invalid_credentials");
    },
    "POST password-resets": ({ email }) => {
      const c = byEmail(email);
      if (c) sendMail(c, email, "password_reset");
      return [202, { requested: true }];
    },
    "POST email-links/preview": ({ token }) => {
      const l = s.links.get(token);
      return l ? [200, { email: l.email, account_name: l.c.name, purpose: l.purpose }] : error(403, "invalid_link");
    },
    "POST email-links/confirm": ({ token, password_proof }) => {
      const l = s.links.get(token);
      if (!l) return error(403, "invalid_link");
      if (s.blocked.has(l.c.name)) return error(403, "account_blocked");
      s.links.delete(token);
      if (l.purpose === "signup" && byEmail(l.email)) return error(409, "email_taken");
      Object.assign(l.c, { email: l.email, password_proof, vault: null });
      closeSessions((j) => j.c === l.c && j.kind !== "device");
      return [201, openSession(l.c, "password")];
    },
  };
  // An address already taken gets a mail without a link; the old link of the account is cancelled anyway.
  const sendMail = (c, email, purpose) => {
    for (const [k, l] of s.links) if (l.c === c) s.links.delete(k);
    if (purpose === "taken") return s.mails.push({ email, purpose });
    const token = `link${s.nextId++}`;
    s.links.set(token, { c, email, purpose });
    s.mails.push({ email, purpose, token });
  };
  // Routes of a site session; a device can only send logs.
  const sessionRoutes = {
    "GET account": (_, j) => [200, profileOf(j.c, j)],
    "GET tokens": (_, j) => [200, {
      tokens: [...s.tokens.values()].filter((x) => x.c === j.c)
        .map((x) => ({ id: x.id, kind: x.kind === "device" ? "device" : "site", name: x.name, created_at: x.created_at, expires_at: x.expires_at, last_seen_at: null, current: x === j })),
    }],
    "DELETE tokens": (_, j, id) => {
      const x = [...s.tokens.values()].find((y) => y.id === Number(id) && y.c === j.c);
      if (!x) return error(404, "device_not_found");
      s.tokens.delete(x.token);
      return [200, {}];
    },
    "POST membership": (body, j) => {
      const { name: name, refusal } = prove(body);
      if (refusal) return refusal;
      if (name !== j.c.name) return error(409, "different_account");
      renewMembership(j.c);
      return [200, profileOf(j.c, j)];
    },
    "PUT account/language": ({ language }, j) => { j.c.language = language; return [200, { language }]; },
    "PUT password": ({ password_proof, new_password_proof, vault }, j) => {
      if (password_proof !== j.c.password_proof) return error(403, "invalid_credentials");
      Object.assign(j.c, { password_proof: new_password_proof, vault });
      closeSessions((x) => x.c === j.c && x !== j && x.kind !== "device");
      return [200, {}];
    },
    "GET vault": (_, j) => (j.c.vault ? [200, { vault: j.c.vault }] : error(404, "vault_empty")),
    "PUT vault": ({ vault }, j) => { j.c.vault = vault; return [200, {}]; },
    "DELETE vault": (_, j) => { j.c.vault = null; return [200, {}]; },
    "POST account/deletion": ({ password_proof }, j) => {
      if (password_proof !== j.c.password_proof) return error(403, "invalid_credentials");
      Object.assign(j.c, { email: null, password_proof: null, vault: null, guild_count: 0, membershipExpiresAt: null });
      closeSessions((x) => x.c === j.c);
      return [200, {}];
    },
    "GET assignments": (_, j) => {
      const l = j.c.uploads.filter((e) => !e.guild_id);
      return [200, { total: l.length, fights: l.slice(0, 100).map(({ guild_id, ...e }) => e) }];
    },
    "POST assignments": ({ logs, guild_id }, j) => {
      const l = j.c.uploads.filter((e) => logs.includes(e.log_id) && !e.guild_id && e.guild_ids.includes(guild_id));
      if (l.length !== logs.length) return error(409, "not_assignable");
      for (const e of l) e.guild_id = guild_id;
      return [200, { assigned: l.length }];
    },
    "POST pairings": (_, j) => [...s.tokens.values()].filter((x) => x.c === j.c && x.kind === "device").length >= s.maxDevices
      ? error(409, "device_limit_reached") : [201, { code: "c&=1", expires_at: inMs(120e3) }],
  };

  // Returns [status, body, headers]. "path" is given without "/api/".
  s.handle = (method, path, body = {}, token) => {
    s.received.push({ call: `${method} ${path}`, body, token });
    const [, root, id] = /^(tokens)\/(\d+)$/.exec(path) ?? [null, path];
    const call = `${method} ${root}`;
    if (publicRoutes[call]) return publicRoutes[call](body);
    const j = s.tokens.get(token);
    if (!j) return error(401, "invalid_token");
    if (s.blocked.has(j.c.name)) return error(403, "account_blocked");
    if (!sessionRoutes[call]) return error(404, "device_not_found");
    return j.kind === "password" ? sessionRoutes[call](body, j, id) : error(403, "insufficient_scope");
  };
  s.addDevice = (name, deviceName) => openSession(accountOf(name), "device", deviceName);
  s.addUnassigned = (name, guild_ids, boss_name = "Boss") => {
    const e = { log_id: s.nextId++, boss_id: 1, boss_name, result: "down", started_at: inMs(0), duration_ms: 165652, guild_ids };
    accountOf(name).uploads.unshift(e);
    return e.log_id;
  };
  return s;
}
