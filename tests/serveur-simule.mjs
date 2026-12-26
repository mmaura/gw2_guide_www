// Serveur des comptes en mémoire, d'après memoire/compte-utilisateur.md : sert aux tests, sans réseau.
// Il reste naïf : une seule personne à la fois, ni lien expiré. Réglages des tests : « guildless », joueurs
// sans guilde admise ; « mailClosed », envoi de mails non réglé ; « mailWait », secondes d'attente imposées.
export function creerServeur({ maintenant = Date.now, noms = {} } = {}) {
  const s = { comptes: new Map(), jetons: new Map(), liens: new Map(), defis: new Set(), mails: [], recus: [], prochain: 100, guildless: new Set(), mailClosed: false, mailWait: 0 };
  const dans = (ms) => new Date(maintenant() + ms).toISOString();
  const JOUR = 864e5;
  const erreur = (statut, code) => [statut, { code, message: code }];
  const compteDe = (nom) => {
    if (!s.comptes.has(nom)) s.comptes.set(nom, { id: s.prochain++, nom, courriel: null, preuve: null, coffre: null, guildes: 0, fin: null, envois: [] });
    return s.comptes.get(nom);
  };
  const ouvrir = (c, genre, nom = "") => {
    const id = s.prochain++;
    const j = { jeton: `gw2h_${id}`, id, c, genre, nom, cree_le: dans(0), expire_le: dans(30 * JOUR) };
    s.jetons.set(j.jeton, j);
    const portees = { mot_de_passe: ["envoi", "gestion"], appareil: ["envoi"] }[genre];
    return { jeton: j.jeton, id, compte: c.nom, compte_id: String(c.id), verifie: !!c.preuve, portees, expire_le: j.expire_le };
  };
  const fermer = (garder) => { for (const [k, j] of s.jetons) if (garder(j)) s.jetons.delete(k); };
  const parCourriel = (courriel) => [...s.comptes.values()].find((c) => c.preuve && c.courriel === courriel);
  const profil = (c, j) => ({
    compte_id: String(c.id), compte: c.nom, verifie: !!c.preuve, courriel: c.courriel, coffre: !!c.coffre,
    connexion: j.genre, guildes: c.guildes, appartenance_expire_le: c.fin,
  });
  // Rend { nom } ou { refus }. Le défi est consommé dès qu'il est lu, même si la sous-clé est ensuite refusée.
  const prouver = ({ defi, sous_cle }) => {
    if (!sous_cle) return { refus: erreur(403, "invalid_subtoken") };
    if (!s.defis.delete(defi)) return { refus: erreur(403, "invalid_challenge") };
    return noms[sous_cle] ? { nom: noms[sous_cle] } : { refus: erreur(403, "invalid_subtoken") };
  };
  const appartenir = (c) => { c.guildes = s.guildless.has(c.nom) ? 0 : 1; c.fin = dans(30 * JOUR); };

  const publiques = {
    "POST defis": () => {
      const defi = `d${s.prochain++}`;
      s.defis.add(defi);
      return [200, { defi, permissions: ["account"], urls: ["/v2/tokeninfo", "/v2/account", `/v2/account/historique-${defi}`], expire_le: dans(300e3) }];
    },
    // Même ordre de contrôles que le serveur : adresse, envoi de mails, preuve, compte, guilde, débit.
    "POST courriels": ({ courriel, ...corps }) => {
      if (!/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(courriel ?? "")) return erreur(400, "invalid_email");
      if (s.mailClosed) return erreur(503, "email_disabled");
      const { nom, refus } = prouver(corps);
      if (refus) return refus;
      if (s.comptes.get(nom)?.preuve) return erreur(409, "already_verified");
      if (s.guildless.has(nom)) {
        if (s.comptes.has(nom)) appartenir(s.comptes.get(nom));
        return erreur(403, "not_in_guild");
      }
      const c = compteDe(nom);
      appartenir(c);
      if (s.mailWait) return [...erreur(429, "rate_limited"), { "Retry-After": String(s.mailWait) }];
      envoyer(c, courriel, parCourriel(courriel) ? "pris" : "creation");
      return [202, { demande: true }];
    },
    "POST sessions": ({ courriel, preuve }) => {
      const c = parCourriel(courriel);
      return c?.preuve === preuve ? [201, ouvrir(c, "mot_de_passe")] : erreur(403, "invalid_credentials");
    },
    "POST oublis": ({ courriel }) => {
      const c = parCourriel(courriel);
      if (c) envoyer(c, courriel, "reinitialisation");
      return [202, { demande: true }];
    },
    "POST courriels/apercu": ({ jeton }) => {
      const l = s.liens.get(jeton);
      return l ? [200, { courriel: l.courriel, compte: l.c.nom, but: l.but }] : erreur(403, "invalid_link");
    },
    "POST courriels/confirmer": ({ jeton, preuve }) => {
      const l = s.liens.get(jeton);
      if (!l) return erreur(403, "invalid_link");
      s.liens.delete(jeton);
      if (l.but === "creation" && parCourriel(l.courriel)) return erreur(409, "email_taken");
      Object.assign(l.c, { courriel: l.courriel, preuve, coffre: null });
      fermer((j) => j.c === l.c && j.genre !== "appareil");
      return [201, ouvrir(l.c, "mot_de_passe")];
    },
  };
  // Une adresse déjà prise reçoit un mail sans lien ; l'ancien lien du compte est annulé quand même.
  const envoyer = (c, courriel, but) => {
    for (const [k, l] of s.liens) if (l.c === c) s.liens.delete(k);
    if (but === "pris") return s.mails.push({ courriel, but });
    const jeton = `lien${s.prochain++}`;
    s.liens.set(jeton, { c, courriel, but });
    s.mails.push({ courriel, but, jeton });
  };
  // Routes d'une session du site ; un appareil ne peut qu'envoyer des logs.
  const gestion = {
    "GET compte": (_, j) => [200, profil(j.c, j)],
    "GET jetons": (_, j) => [200, {
      jetons: [...s.jetons.values()].filter((x) => x.c === j.c)
        .map((x) => ({ id: x.id, genre: x.genre === "appareil" ? "appareil" : "site", nom: x.nom, cree_le: x.cree_le, expire_le: x.expire_le, vu_le: null, actuel: x === j })),
    }],
    "DELETE jetons": (_, j, id) => {
      const x = [...s.jetons.values()].find((y) => y.id === Number(id) && y.c === j.c);
      if (!x) return erreur(404, "device_not_found");
      s.jetons.delete(x.jeton);
      return [200, {}];
    },
    "POST appartenance": (corps, j) => {
      const { nom, refus } = prouver(corps);
      if (refus) return refus;
      if (nom !== j.c.nom) return erreur(409, "different_account");
      appartenir(j.c);
      return [200, profil(j.c, j)];
    },
    "PUT mot-de-passe": ({ preuve, nouvelle_preuve, coffre }, j) => {
      if (preuve !== j.c.preuve) return erreur(403, "invalid_credentials");
      Object.assign(j.c, { preuve: nouvelle_preuve, coffre });
      fermer((x) => x.c === j.c && x !== j && x.genre !== "appareil");
      return [200, {}];
    },
    "GET coffre": (_, j) => (j.c.coffre ? [200, { coffre: j.c.coffre }] : erreur(404, "vault_empty")),
    "PUT coffre": ({ coffre }, j) => { j.c.coffre = coffre; return [200, {}]; },
    "DELETE coffre": (_, j) => { j.c.coffre = null; return [200, {}]; },
    "POST compte/suppression": ({ preuve }, j) => {
      if (preuve !== j.c.preuve) return erreur(403, "invalid_credentials");
      Object.assign(j.c, { courriel: null, preuve: null, coffre: null, guildes: 0, fin: null });
      fermer((x) => x.c === j.c);
      return [200, {}];
    },
    "GET classements": (_, j) => {
      const l = j.c.envois.filter((e) => !e.guilde);
      return [200, { total: l.length, combats: l.slice(0, 100).map(({ guilde, ...e }) => e) }];
    },
    "POST classements": ({ logs, guilde }, j) => {
      const l = j.c.envois.filter((e) => logs.includes(e.log_id) && !e.guilde && e.guildes.includes(guilde));
      if (l.length !== logs.length) return erreur(409, "not_assignable");
      for (const e of l) e.guilde = guilde;
      return [200, { classes: l.length }];
    },
    "POST associations": () => [201, { code: "c&=1", expire_le: dans(120e3) }],
  };

  // Rend [statut, corps, en-têtes]. « chemin » est donné sans « /api/ ».
  s.traiter = (methode, chemin, corps = {}, jeton) => {
    s.recus.push({ appel: `${methode} ${chemin}`, corps, jeton });
    const [, racine, id] = /^(jetons)\/(\d+)$/.exec(chemin) ?? [null, chemin];
    const appel = `${methode} ${racine}`;
    if (publiques[appel]) return publiques[appel](corps);
    const j = s.jetons.get(jeton);
    if (!j) return erreur(401, "invalid_token");
    if (!gestion[appel]) return erreur(404, "device_not_found");
    return j.genre === "mot_de_passe" ? gestion[appel](corps, j, id) : erreur(403, "insufficient_scope");
  };
  s.ajouterAppareil = (nom, appareil) => ouvrir(compteDe(nom), "appareil", appareil);
  s.ajouterAClasser = (nom, guildes, boss_nom = "Boss") => {
    const e = { log_id: s.prochain++, boss_id: 1, boss_nom, resultat: "down", debut: dans(0), duree_ms: 165652, guildes };
    compteDe(nom).envois.unshift(e);
    return e.log_id;
  };
  return s;
}
