// Serveur des comptes en mémoire, d'après memoire/compte-utilisateur.md : sert aux tests, sans réseau.
// Il reste naïf : une seule personne à la fois, ni limite de débit, ni lien expiré.
export function creerServeur({ maintenant = Date.now, noms = {} } = {}) {
  const s = { comptes: new Map(), jetons: new Map(), liens: new Map(), defis: new Set(), mails: [], recus: [], prochain: 100 };
  const dans = (ms) => new Date(maintenant() + ms).toISOString();
  const JOUR = 864e5;
  const erreur = (statut, code) => [statut, { erreur: code, code }];
  const compteDe = (nom) => {
    if (!s.comptes.has(nom)) s.comptes.set(nom, { id: s.prochain++, nom, courriel: null, preuve: null, coffre: null, guildes: 0, fin: null, envois: [] });
    return s.comptes.get(nom);
  };
  const ouvrir = (c, genre, nom = "") => {
    const id = s.prochain++;
    const j = { jeton: `gw2h_${id}`, id, c, genre, nom, cree_le: dans(0), expire_le: dans(30 * JOUR) };
    s.jetons.set(j.jeton, j);
    const portees = { cle: ["lecture"], mot_de_passe: ["lecture", "envoi", "gestion"], appareil: ["envoi"] }[genre];
    return { jeton: j.jeton, id, compte: c.nom, compte_id: String(c.id), verifie: !!c.preuve, portees, expire_le: j.expire_le };
  };
  const fermer = (garder) => { for (const [k, j] of s.jetons) if (garder(j)) s.jetons.delete(k); };
  const parCourriel = (courriel) => [...s.comptes.values()].find((c) => c.preuve && c.courriel === courriel);
  const profil = (c, j) => ({
    compte_id: String(c.id), compte: c.nom, verifie: !!c.preuve, courriel: j.genre === "cle" ? null : c.courriel, coffre: !!c.coffre,
    connexion: j.genre, guildes: c.guildes, appartenance_expire_le: c.fin,
  });
  const prouver = ({ defi, sous_cle }) => {
    if (!s.defis.delete(defi)) return null;
    return noms[sous_cle] ?? null;
  };
  const appartenir = (c) => { c.guildes = 1; c.fin = dans(30 * JOUR); };

  const publiques = {
    "POST defis": () => {
      const defi = `d${s.prochain++}`;
      s.defis.add(defi);
      return [201, { defi, permissions: ["account"], urls: ["/v2/tokeninfo", "/v2/account", `/v2/account/historique-${defi}`], expire_le: dans(300e3) }];
    },
    "POST connexions": (corps) => {
      const nom = prouver(corps);
      if (!nom) return erreur(403, "sous_cle");
      const c = compteDe(nom);
      appartenir(c);
      return [201, ouvrir(c, "cle")];
    },
    "POST sessions": ({ courriel, preuve }) => {
      const c = parCourriel(courriel);
      return c?.preuve === preuve ? [201, ouvrir(c, "mot_de_passe")] : erreur(403, "identifiants");
    },
    "POST oublis": ({ courriel }) => {
      const c = parCourriel(courriel);
      if (c) envoyer(c, courriel, "reinitialisation");
      return [202, {}];
    },
    "POST courriels/apercu": ({ jeton }) => {
      const l = s.liens.get(jeton);
      return l ? [200, { courriel: l.courriel, compte: l.c.nom, but: l.but }] : erreur(400, "lien");
    },
    "POST courriels/confirmer": ({ jeton, preuve }) => {
      const l = s.liens.get(jeton);
      if (!l) return erreur(400, "lien");
      s.liens.delete(jeton);
      if (l.but === "creation" && parCourriel(l.courriel)) return erreur(409, "courriel_pris");
      Object.assign(l.c, { courriel: l.courriel, preuve, coffre: null });
      fermer((j) => j.c === l.c && j.genre !== "appareil");
      return [201, ouvrir(l.c, "mot_de_passe")];
    },
  };
  const envoyer = (c, courriel, but) => {
    for (const [k, l] of s.liens) if (l.c === c) s.liens.delete(k);
    const jeton = `lien${s.prochain++}`;
    s.liens.set(jeton, { c, courriel, but });
    s.mails.push({ courriel, but, jeton });
  };
  const privees = {
    "GET compte": (_, j) => [200, profil(j.c, j)],
    "GET jetons": (_, j) => [200, {
      jetons: [...s.jetons.values()].filter((x) => x === j || (j.genre !== "cle" && x.c === j.c))
        .map((x) => ({ id: x.id, genre: x.genre === "appareil" ? "appareil" : "site", nom: x.nom, cree_le: x.cree_le, expire_le: x.expire_le, vu_le: null, actuel: x === j })),
    }],
    "DELETE jetons": (_, j, id) => {
      const x = [...s.jetons.values()].find((y) => y.id === Number(id) && y.c === j.c);
      if (!x) return erreur(404, "inconnu");
      if (j.genre === "cle" && x !== j) return erreur(403, "portee");
      s.jetons.delete(x.jeton);
      return [200, {}];
    },
    "POST courriels": ({ courriel }, j) => {
      if (j.c.preuve) return erreur(409, "deja_verifie");
      if (!parCourriel(courriel)) envoyer(j.c, courriel, "creation");
      return [202, {}];
    },
  };
  const gestion = {
    "POST appartenance": (corps, j) => {
      const nom = prouver(corps);
      if (!nom) return erreur(403, "sous_cle");
      if (nom !== j.c.nom) return erreur(409, "autre_compte");
      appartenir(j.c);
      return [200, profil(j.c, j)];
    },
    "PUT mot-de-passe": ({ preuve, nouvelle_preuve, coffre }, j) => {
      if (preuve !== j.c.preuve) return erreur(403, "identifiants");
      Object.assign(j.c, { preuve: nouvelle_preuve, coffre });
      fermer((x) => x.c === j.c && x !== j && x.genre !== "appareil");
      return [200, {}];
    },
    "GET coffre": (_, j) => (j.c.coffre ? [200, { coffre: j.c.coffre }] : erreur(404, "coffre_vide")),
    "PUT coffre": ({ coffre }, j) => { j.c.coffre = coffre; return [200, {}]; },
    "DELETE coffre": (_, j) => { j.c.coffre = null; return [200, {}]; },
    "POST compte/suppression": ({ preuve }, j) => {
      if (preuve !== j.c.preuve) return erreur(403, "identifiants");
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
      if (l.length !== logs.length) return erreur(409, "classement");
      for (const e of l) e.guilde = guilde;
      return [200, { classes: l.length }];
    },
    "POST associations": () => [201, { code: "c&=1", expire_le: dans(120e3) }],
  };

  // Rend [statut, corps]. « chemin » est donné sans « /api/ ».
  s.traiter = (methode, chemin, corps = {}, jeton) => {
    s.recus.push({ appel: `${methode} ${chemin}`, corps, jeton });
    const [, racine, id] = /^(jetons)\/(\d+)$/.exec(chemin) ?? [null, chemin];
    const appel = `${methode} ${racine}`;
    if (publiques[appel]) return publiques[appel](corps);
    const j = s.jetons.get(jeton);
    if (!j) return erreur(401, "jeton");
    if (gestion[appel]) return j.genre === "mot_de_passe" ? gestion[appel](corps, j) : erreur(403, "portee");
    return privees[appel]?.(corps, j, id) ?? erreur(404, "inconnu");
  };
  s.ajouterAppareil = (nom, appareil) => ouvrir(compteDe(nom), "appareil", appareil);
  s.ajouterAClasser = (nom, guildes, boss_nom = "Boss") => {
    const e = { log_id: s.prochain++, boss_id: 1, boss_nom, resultat: "down", debut: dans(0), duree_ms: 165652, guildes };
    compteDe(nom).envois.unshift(e);
    return e.log_id;
  };
  return s;
}
