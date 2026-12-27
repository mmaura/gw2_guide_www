// Serveur des comptes en mémoire, d'après memoire/compte-utilisateur.md : sert aux tests, sans réseau.
// Il reste naïf : une seule personne à la fois, ni lien expiré. Réglages des tests : « guildless », joueurs
// sans aucune guilde ; « mailClosed », envoi de mails non réglé ; « mailWait », secondes d'attente imposées ;
// « blocked », joueurs bloqués ; « maxDevices », PC associés au plus.
export function creerServeur({ maintenant = Date.now, noms = {} } = {}) {
  const s = { comptes: new Map(), tokens: new Map(), liens: new Map(), defis: new Set(), mails: [], recus: [], prochain: 100, guildless: new Set(), mailClosed: false, mailWait: 0, blocked: new Set(), maxDevices: 5 };
  const dans = (ms) => new Date(maintenant() + ms).toISOString();
  const JOUR = 864e5;
  const erreur = (statut, code) => [statut, { code, message: code }];
  const compteDe = (nom) => {
    if (!s.comptes.has(nom)) s.comptes.set(nom, { id: s.prochain++, name: nom, email: null, password_proof: null, vault: null, guild_count: 0, fin: null, envois: [] });
    return s.comptes.get(nom);
  };
  const ouvrir = (c, kind, name = "") => {
    const id = s.prochain++;
    const j = { token: `gw2h_${id}`, id, c, kind, name, created_at: dans(0), expires_at: dans(30 * JOUR) };
    s.tokens.set(j.token, j);
    const scopes = { password: ["upload", "manage"], device: ["upload"] }[kind];
    return { token: j.token, id, account_name: c.name, account_id: String(c.id), verified: !!c.password_proof, scopes, expires_at: j.expires_at };
  };
  const fermer = (garder) => { for (const [k, j] of s.tokens) if (garder(j)) s.tokens.delete(k); };
  const parCourriel = (email) => [...s.comptes.values()].find((c) => c.password_proof && c.email === email);
  const profil = (c, j) => ({
    account_id: String(c.id), account_name: c.name, verified: !!c.password_proof, email: c.email, vault: !!c.vault,
    login_method: j.kind, guild_count: c.guild_count, membership_expires_at: c.fin,
  });
  // Rend { name } ou { refus }. Le défi est consommé dès qu'il est lu, même si la sous-clé est ensuite refusée.
  const prouver = ({ challenge, subtoken }) => {
    if (!subtoken) return { refus: erreur(403, "invalid_subtoken") };
    if (!s.defis.delete(challenge)) return { refus: erreur(403, "invalid_challenge") };
    return noms[subtoken] ? { name: noms[subtoken] } : { refus: erreur(403, "invalid_subtoken") };
  };
  const appartenir = (c) => { c.guild_count = s.guildless.has(c.name) ? 0 : 1; c.fin = dans(30 * JOUR); };

  const publiques = {
    "POST challenges": () => {
      const defi = `d${s.prochain++}`;
      s.defis.add(defi);
      return [200, { challenge: defi, permissions: ["account"], urls: ["/v2/tokeninfo", "/v2/account", `/v2/account/historique-${defi}`], expires_at: dans(300e3) }];
    },
    // Même ordre de contrôles que le serveur : adresse, envoi de mails, preuve, compte, débit.
    "POST email-links": ({ email, ...corps }) => {
      if (!/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(email ?? "")) return erreur(400, "invalid_email");
      if (s.mailClosed) return erreur(503, "email_disabled");
      const { name: nom, refus } = prouver(corps);
      if (refus) return refus;
      if (s.blocked.has(nom)) return erreur(403, "account_blocked");
      if (s.comptes.get(nom)?.password_proof) return erreur(409, "already_verified");
      const c = compteDe(nom);
      appartenir(c);
      if (s.mailWait) return [...erreur(429, "rate_limited"), { "Retry-After": String(s.mailWait) }];
      envoyer(c, email, parCourriel(email) ? "pris" : "signup");
      return [202, { requested: true }];
    },
    "POST sessions": ({ email, password_proof }) => {
      const c = parCourriel(email);
      // Only told to who knows the password.
      if (c?.password_proof === password_proof && s.blocked.has(c.name)) return erreur(403, "account_blocked");
      return c?.password_proof === password_proof ? [201, ouvrir(c, "password")] : erreur(403, "invalid_credentials");
    },
    "POST password-resets": ({ email }) => {
      const c = parCourriel(email);
      if (c) envoyer(c, email, "password_reset");
      return [202, { requested: true }];
    },
    "POST email-links/preview": ({ token }) => {
      const l = s.liens.get(token);
      return l ? [200, { email: l.email, account_name: l.c.name, purpose: l.purpose }] : erreur(403, "invalid_link");
    },
    "POST email-links/confirm": ({ token, password_proof }) => {
      const l = s.liens.get(token);
      if (!l) return erreur(403, "invalid_link");
      if (s.blocked.has(l.c.name)) return erreur(403, "account_blocked");
      s.liens.delete(token);
      if (l.purpose === "signup" && parCourriel(l.email)) return erreur(409, "email_taken");
      Object.assign(l.c, { email: l.email, password_proof, vault: null });
      fermer((j) => j.c === l.c && j.kind !== "device");
      return [201, ouvrir(l.c, "password")];
    },
  };
  // Une adresse déjà prise reçoit un mail sans lien ; l'ancien lien du compte est annulé quand même.
  const envoyer = (c, email, purpose) => {
    for (const [k, l] of s.liens) if (l.c === c) s.liens.delete(k);
    if (purpose === "pris") return s.mails.push({ email, purpose });
    const token = `lien${s.prochain++}`;
    s.liens.set(token, { c, email, purpose });
    s.mails.push({ email, purpose, token });
  };
  // Routes d'une session du site ; un appareil ne peut qu'envoyer des logs.
  const gestion = {
    "GET account": (_, j) => [200, profil(j.c, j)],
    "GET tokens": (_, j) => [200, {
      tokens: [...s.tokens.values()].filter((x) => x.c === j.c)
        .map((x) => ({ id: x.id, kind: x.kind === "device" ? "device" : "site", name: x.name, created_at: x.created_at, expires_at: x.expires_at, last_seen_at: null, current: x === j })),
    }],
    "DELETE tokens": (_, j, id) => {
      const x = [...s.tokens.values()].find((y) => y.id === Number(id) && y.c === j.c);
      if (!x) return erreur(404, "device_not_found");
      s.tokens.delete(x.token);
      return [200, {}];
    },
    "POST membership": (corps, j) => {
      const { name: nom, refus } = prouver(corps);
      if (refus) return refus;
      if (nom !== j.c.name) return erreur(409, "different_account");
      appartenir(j.c);
      return [200, profil(j.c, j)];
    },
    "PUT password": ({ password_proof, new_password_proof, vault }, j) => {
      if (password_proof !== j.c.password_proof) return erreur(403, "invalid_credentials");
      Object.assign(j.c, { password_proof: new_password_proof, vault });
      fermer((x) => x.c === j.c && x !== j && x.kind !== "device");
      return [200, {}];
    },
    "GET vault": (_, j) => (j.c.vault ? [200, { vault: j.c.vault }] : erreur(404, "vault_empty")),
    "PUT vault": ({ vault }, j) => { j.c.vault = vault; return [200, {}]; },
    "DELETE vault": (_, j) => { j.c.vault = null; return [200, {}]; },
    "POST account/deletion": ({ password_proof }, j) => {
      if (password_proof !== j.c.password_proof) return erreur(403, "invalid_credentials");
      Object.assign(j.c, { email: null, password_proof: null, vault: null, guild_count: 0, fin: null });
      fermer((x) => x.c === j.c);
      return [200, {}];
    },
    "GET assignments": (_, j) => {
      const l = j.c.envois.filter((e) => !e.guild_id);
      return [200, { total: l.length, fights: l.slice(0, 100).map(({ guild_id, ...e }) => e) }];
    },
    "POST assignments": ({ logs, guild_id }, j) => {
      const l = j.c.envois.filter((e) => logs.includes(e.log_id) && !e.guild_id && e.guild_ids.includes(guild_id));
      if (l.length !== logs.length) return erreur(409, "not_assignable");
      for (const e of l) e.guild_id = guild_id;
      return [200, { assigned: l.length }];
    },
    "POST pairings": (_, j) => [...s.tokens.values()].filter((x) => x.c === j.c && x.kind === "device").length >= s.maxDevices
      ? erreur(409, "device_limit_reached") : [201, { code: "c&=1", expires_at: dans(120e3) }],
  };

  // Rend [statut, corps, en-têtes]. « chemin » est donné sans « /api/ ».
  s.traiter = (methode, chemin, corps = {}, token) => {
    s.recus.push({ appel: `${methode} ${chemin}`, corps, token });
    const [, racine, id] = /^(tokens)\/(\d+)$/.exec(chemin) ?? [null, chemin];
    const appel = `${methode} ${racine}`;
    if (publiques[appel]) return publiques[appel](corps);
    const j = s.tokens.get(token);
    if (!j) return erreur(401, "invalid_token");
    if (s.blocked.has(j.c.name)) return erreur(403, "account_blocked");
    if (!gestion[appel]) return erreur(404, "device_not_found");
    return j.kind === "password" ? gestion[appel](corps, j, id) : erreur(403, "insufficient_scope");
  };
  s.ajouterAppareil = (nom, appareil) => ouvrir(compteDe(nom), "device", appareil);
  s.ajouterAClasser = (nom, guild_ids, boss_name = "Boss") => {
    const e = { log_id: s.prochain++, boss_id: 1, boss_name, result: "down", started_at: dans(0), duration_ms: 165652, guild_ids };
    compteDe(nom).envois.unshift(e);
    return e.log_id;
  };
  return s;
}
