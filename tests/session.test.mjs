import assert from "node:assert/strict";
import { test } from "node:test";
import { creerCompte, HISTORIQUE, ouvrir } from "../src/lib/compte.js";
import { creerHistorique, describeAssignments, describeGuildCount, expliquer } from "../src/lib/historique.js";
import { creerServeur } from "./serveur-simule.mjs";

const cle = (c) => `${c.repeat(8)}-${`${c.repeat(4)}-`.repeat(3)}${c.repeat(20)}-${`${c.repeat(4)}-`.repeat(3)}${c.repeat(12)}`;
const [A, A2, B] = ["A", "C", "B"].map(cle);
const NOMS = { [A]: "Un.1111", [A2]: "Un.1111", [B]: "Deux.2222" };
const API = "https://historique.example";
const COURRIEL = "joueur@exemple.fr";
const MOT = "mot de passe un";
const MOT2 = "mot de passe deux";

const horloge = { t: Date.parse("2026-01-01T00:00:00Z") };
const maintenant = () => horloge.t;
const nouveauServeur = () => creerServeur({ maintenant, noms: { "sous-A": "Un.1111", "sous-C": "Un.1111", "sous-B": "Deux.2222" } });

// Un navigateur : son stockage, sa session. Plusieurs peuvent partager un serveur.
function navigateur(serveur, { clair = new Map(), deSession = new Map() } = {}) {
  const n = { clair, deSession, avant: null, gw2: true };
  const stockage = (m) => () => ({ getItem: (k) => m.get(k) ?? null, setItem: (k, v) => m.set(k, v), removeItem: (k) => m.delete(k), clear: () => m.clear() });
  const json = (v, status = 200, headers = {}) => new Response(JSON.stringify(v), { status, headers });
  const fetch = async (url, options = {}) => {
    const u = new URL(url);
    if (u.hostname === "api.guildwars2.com") {
      if (!n.gw2) throw new TypeError("Failed to fetch");
      const k = u.searchParams.get("access_token");
      const chemin = u.pathname.slice(4);
      return json({ tokeninfo: { permissions: ["account", "progression"] }, account: { name: NOMS[k] }, "account/achievements": [], createsubtoken: { subtoken: `sous-${k[0]}` } }[chemin]);
    }
    assert.equal(u.origin, API);
    const envoi = JSON.stringify([url, options]);
    for (const secret of [A, A2, B, MOT, MOT2]) assert.ok(!envoi.includes(secret), "ni clé ni mot de passe ne part vers le serveur");
    const appel = `${options.method} ${u.pathname.slice(5)}`;
    await n.avant?.(appel);
    const [statut, corps, entetes] = serveur.traiter(options.method, u.pathname.slice(5), options.body && JSON.parse(options.body), options.headers.Authorization?.slice(7));
    return json(corps, statut, entetes);
  };
  const magasin = ouvrir(stockage(clair), stockage(deSession));
  n.compte = creerCompte({ fetch, magasin, maintenant });
  n.h = creerHistorique({ api: API, fetch, magasin, compte: n.compte, portProgramme: 28787, maintenant });
  // Rien d'écrit ne permet de retrouver le mot de passe ou d'ouvrir le coffre.
  n.controler = () => { for (const v of [...clair.values(), ...deSession.values()]) for (const x of [MOT, MOT2, ...serveur.recus.map((r) => r.corps?.password_proof).filter(Boolean)]) assert.ok(!v.includes(x)); };
  return n;
}
async function verifie(serveur, { coffre = false } = {}) {
  const n = navigateur(serveur);
  await n.compte.enregistrer(A);
  await n.h.associerCourriel(` ${COURRIEL.toUpperCase()} `);
  const { token: jeton } = serveur.mails.at(-1);
  await n.h.confirmerLien(jeton, await n.h.apercuLien(jeton), MOT);
  if (coffre) await n.h.enregistrerCoffre(MOT);
  return n;
}
const echoue = (p, code) => assert.rejects(p, { code });
const enregistree = (n) => JSON.parse(n.clair.get("gw2-compte") ?? "null")?.cle;
const sessions = (s) => [...s.tokens.values()].filter((j) => j.kind !== "device").length;

test("création du compte vérifié", async () => {
  const s = nouveauServeur();
  const n = navigateur(s);
  await n.compte.enregistrer(A);
  await n.h.associerCourriel(COURRIEL);
  assert.equal(n.h.session(), null, "la preuve n'ouvre pas de session");
  assert.equal(sessions(s), 0);
  const demande = s.recus.find((r) => r.appel === "POST email-links");
  assert.deepEqual(Object.keys(demande.corps).sort(), ["challenge", "email", "subtoken"]);
  assert.equal(demande.corps.subtoken, "sous-A");
  assert.equal(demande.token, undefined);
  await echoue(n.h.associer(), "invalid_token");
  const { token: jeton } = s.mails[0];
  const apercu = await n.h.apercuLien(jeton);
  assert.deepEqual(apercu, { email: COURRIEL, account_name: "Un.1111", purpose: "signup" });
  await echoue(n.h.confirmerLien(jeton, apercu, "trop court"), "password_too_short");
  await n.h.confirmerLien(jeton, apercu, MOT);
  assert.equal(n.h.session().compte, "Un.1111");
  assert.equal(sessions(s), 1);
  await echoue(n.h.confirmerLien(jeton, apercu, MOT), "invalid_link");
  const u = new URL((await n.h.associer()).adresse);
  assert.equal(u.origin + u.pathname, "http://127.0.0.1:28787/pair");
  assert.deepEqual(Object.fromEntries(u.searchParams), { server: API, code: "c&=1" });
  n.controler();
});

test("création refusée : chaque essai refait sa preuve", async () => {
  const s = nouveauServeur();
  const n = navigateur(s);
  const demandes = () => s.recus.filter((r) => r.appel === "POST email-links").map((r) => r.corps.challenge);
  await echoue(n.h.associerCourriel(COURRIEL), "key_rejected"); // aucune clé
  await n.compte.enregistrer(A);
  await echoue(n.h.associerCourriel("pas une adresse"), "invalid_email");
  assert.deepEqual(demandes(), []);

  s.mailClosed = true;
  await echoue(n.h.associerCourriel(COURRIEL), "email_disabled");
  s.mailClosed = false;
  n.avant = (a) => { if (a === "POST email-links") s.defis.clear(); };
  await echoue(n.h.associerCourriel(COURRIEL), "invalid_challenge");
  n.avant = null;
  s.mailWait = 90;
  await assert.rejects(n.h.associerCourriel(COURRIEL), (e) => e.code === "rate_limited" && expliquer(e) === "Trop de demandes. Réessayer dans 2 minutes.");
  s.mailWait = 0;
  assert.equal(s.mails.length, 0);
  await n.h.associerCourriel(COURRIEL);
  assert.equal(s.mails.length, 1);
  assert.equal(new Set(demandes()).size, 4, "un défi neuf à chaque essai");
  assert.equal(enregistree(n), A);
});

test("a player without any guild: account, paired PC, nothing to assign", async () => {
  const s = nouveauServeur();
  s.guildless.add("Un.1111");
  const n = await verifie(s);
  const profile = await n.h.profil();
  assert.equal(profile.guild_count, 0);
  assert.match(describeGuildCount(profile.guild_count), /tout fonctionne sans guilde/);
  assert.match((await n.h.associer()).adresse, /\/pair\?/);
  assert.deepEqual(await n.h.aClasser(), { total: 0, fights: [] });
});

test("guild texts agree with the count", () => {
  assert.match(describeGuildCount(1), /^1 guilde de ce compte est enregistrée/);
  assert.match(describeGuildCount(3), /^3 guildes de ce compte sont enregistrées/);
  assert.match(describeAssignments(1), /^1 combat peut être classé/);
  assert.match(describeAssignments(2), /^2 combats peuvent être classés/);
});

test("création : compte déjà vérifié, adresse déjà prise", async () => {
  const s = nouveauServeur();
  await verifie(s);
  const n = navigateur(s);
  await n.compte.enregistrer(A2);
  await echoue(n.h.associerCourriel("autre@exemple.fr"), "already_verified");
  assert.equal(n.h.session(), null);
  await n.compte.enregistrer(B);
  assert.equal(await n.h.associerCourriel(COURRIEL), COURRIEL, "rien ne dit que l'adresse est prise");
  assert.equal(s.mails.at(-1).purpose, "pris");
});

test("clé changée ou effacée pendant la preuve : rien n'est demandé", async () => {
  const s = nouveauServeur();
  for (const agir of [(n) => n.compte.enregistrer(B), (n) => n.compte.effacer()]) {
    const n = navigateur(s);
    await n.compte.enregistrer(A);
    n.avant = async (a) => { if (a === "POST challenges") await agir(n); };
    await assert.rejects(n.h.associerCourriel(COURRIEL));
  }
  assert.equal(s.recus.some((r) => r.appel === "POST email-links"), false);
});

test("attente annoncée par le serveur", () => {
  const texte = (retryAfter) => expliquer({ code: "rate_limited", retryAfter });
  assert.equal(texte(5), "Trop de demandes. Réessayer dans 1 minute.");
  assert.equal(texte(60), "Trop de demandes. Réessayer dans 1 minute.");
  assert.equal(texte(61), "Trop de demandes. Réessayer dans 2 minutes.");
  assert.equal(texte(undefined), "Trop de demandes. Réessayer dans une minute.");
});

test("server errors: a text for each code, a general text for an unknown one", async () => {
  const down = expliquer({ code: "server_unreachable" });
  assert.match(down, /ne répond pas/);
  for (const code of ["internal_error", "database_unavailable"]) assert.equal(expliquer({ code }), down);
  assert.equal(expliquer(new TypeError("fetch")), down, "no code");
  const unknown = expliquer({ code: "from_the_future" });
  assert.match(unknown, /erreur inattendue/);
  assert.equal(expliquer({ code: "constructor" }), unknown);
});

test("ancienne session par clé : effacée, la clé reste ; une session par mot de passe est gardée", async () => {
  const s = nouveauServeur();
  const n = await verifie(s);
  const gardee = JSON.parse(n.clair.get(HISTORIQUE));
  n.clair.set(HISTORIQUE, JSON.stringify({ ...gardee, scopes: ["upload", "manage"] }));
  assert.equal(navigateur(s, { clair: n.clair }).h.session().id, gardee.id);
  n.clair.set(HISTORIQUE, JSON.stringify({ ...gardee, login_method: "cle" }));
  const m = navigateur(s, { clair: n.clair });
  assert.equal(m.h.session(), null);
  assert.equal(n.clair.has(HISTORIQUE), false);
  assert.equal(enregistree(m), A);
  assert.ok(m.compte.etat().succes, "les succès restent affichés");
});

// The session as the site wrote it before its fields became English.
const oldSession = (n, changes) => {
  const { api, token, id, account_name, account_id, expires_at } = JSON.parse(n.clair.get(HISTORIQUE));
  n.clair.set(HISTORIQUE, JSON.stringify({ api, connexion: "mot_de_passe", jeton: token, id, compte: account_name, compte_id: account_id, expire_le: expires_at, ...changes }));
};

test("session with the old French fields: read, written again, still signed in", async () => {
  const s = nouveauServeur();
  const n = await verifie(s, { coffre: true });
  const before = n.clair.get(HISTORIQUE);
  // The API key is checked against the session first, or the session is read first.
  for (const start of [(m) => m.h.profil(), (m) => m.compte.enregistrer(A2), (m) => m.h.appareils()]) {
    oldSession(n);
    const m = navigateur(s, { clair: n.clair });
    await start(m);
    assert.deepEqual(JSON.parse(n.clair.get(HISTORIQUE)), JSON.parse(before));
    assert.equal(m.h.session().compte, "Un.1111");
    assert.equal((await m.h.profil()).email, COURRIEL);
  }
  oldSession(n);
  const other = navigateur(s, { clair: n.clair });
  await other.compte.enregistrer(B);
  assert.equal(other.compte.etat().erreur, "different_account", "still tied to its account");
  assert.equal(sessions(s), 1);
  oldSession(n);
  assert.equal(await navigateur(s, { clair: n.clair }).h.deconnecter(), true);
  assert.equal(sessions(s), 0, "closed on the server");
});

test("old session opened with the API key, or expired: not taken back", async () => {
  const s = nouveauServeur();
  const n = await verifie(s);
  oldSession(n, { expire_le: "2020-01-01T00:00:00Z" });
  assert.equal(navigateur(s, { clair: n.clair }).h.session(), null);
  oldSession(n, { connexion: "cle" });
  assert.equal(navigateur(s, { clair: n.clair }).h.session(), null);
  assert.equal(n.clair.has(HISTORIQUE), false);
});

test("connexion par mot de passe : la clé du coffre revient, même API du jeu en panne", async () => {
  const s = nouveauServeur();
  await verifie(s, { coffre: true });
  assert.ok(!JSON.stringify([...s.comptes.values()]).includes(A));
  const n = navigateur(s);
  n.gw2 = false;
  await echoue(n.h.connecterMotDePasse(COURRIEL, MOT2), "invalid_credentials");
  assert.equal(await n.h.connecterMotDePasse(COURRIEL.toUpperCase(), MOT), "reprise");
  assert.equal(enregistree(n), A);
  assert.ok(n.compte.etat().coffre);
  assert.ok(await n.h.cleGardee());
  n.controler();
});

test("connexion par mot de passe sans clé, puis coffre illisible ou absent", async () => {
  const s = nouveauServeur();
  await verifie(s);
  const n = navigateur(s);
  assert.equal(await n.h.connecterMotDePasse(COURRIEL, MOT), "vide");
  assert.equal(n.h.session().compte, "Un.1111", "la session vaut sans clé");
  assert.equal((await n.h.profil()).email, COURRIEL);
  s.comptes.get("Un.1111").vault = "v1.AAAAAAAAAAAAAAAA.AAAA";
  assert.equal(await navigateur(s).h.connecterMotDePasse(COURRIEL, MOT), "illisible");
  const p = navigateur(s);
  p.avant = (a) => { if (a === "GET vault") throw new TypeError("Failed to fetch"); };
  assert.equal(await p.h.connecterMotDePasse(COURRIEL, MOT), "absente");
  assert.ok(p.h.session());
});

test("connexion par mot de passe avec une clé déjà là : reconnue seulement si c'est celle du coffre", async () => {
  const s = nouveauServeur();
  await verifie(s, { coffre: true });
  for (const [cle, gardee] of [[A, true], [A2, false]]) {
    const n = navigateur(s);
    await n.compte.enregistrer(cle);
    assert.equal(await n.h.connecterMotDePasse(COURRIEL, MOT), "gardee");
    assert.equal(enregistree(n), cle);
    assert.equal(await n.h.cleGardee(), gardee);
  }
});

test("deux comptes GW2 ne se mélangent jamais", async () => {
  const s = nouveauServeur();
  await verifie(s, { coffre: true });
  const avant = sessions(s);
  const n = navigateur(s);
  await n.compte.enregistrer(B);
  await echoue(n.h.connecterMotDePasse(COURRIEL, MOT), "different_account");
  assert.equal(n.h.session(), null);
  assert.equal(enregistree(n), B);
  assert.equal(sessions(s), avant, "la session refusée est fermée");

  const m = navigateur(s);
  await m.h.connecterMotDePasse(COURRIEL, MOT);
  await m.compte.enregistrer(B);
  assert.equal(m.compte.etat().erreur, "different_account");
  await m.compte.recevoir(B);
  assert.equal(m.compte.etat().proposition, null);
  assert.equal(enregistree(m), A);
  assert.ok(m.h.session(), "la session reste");

  // Lien du mail ouvert dans le navigateur d'un autre compte : refusé sans user le lien.
  await n.h.oublier(COURRIEL);
  const { token: jeton } = s.mails.at(-1);
  await echoue(n.h.confirmerLien(jeton, await n.h.apercuLien(jeton), MOT2), "different_account");
  assert.ok(s.liens.has(jeton));
});

test("coffre : mot de passe vérifié avant usage, sans session en trop", async () => {
  const s = nouveauServeur();
  const n = await verifie(s);
  await echoue(n.h.enregistrerCoffre(MOT2), "invalid_credentials");
  assert.equal(s.comptes.get("Un.1111").vault, null);
  assert.equal(await n.h.cleGardee(), false);
  await n.h.enregistrerCoffre(MOT);
  assert.equal(sessions(s), 1);
  assert.ok(await n.h.cleGardee());
  await n.compte.enregistrer(A2);
  assert.equal(await n.h.cleGardee(), false, "le coffre contient encore l'ancienne clé");
  await n.h.enregistrerCoffre(MOT);
  await n.h.effacerCoffre();
  assert.equal(await n.h.cleGardee(), false);
  assert.equal(enregistree(n), A2);
});

test("changement de mot de passe : le coffre suit", async () => {
  const s = nouveauServeur();
  const n = await verifie(s, { coffre: true });
  const autre = navigateur(s);
  await autre.h.connecterMotDePasse(COURRIEL, MOT);
  await echoue(n.h.changerMotDePasse(MOT2, MOT2), "invalid_credentials");
  assert.equal(await navigateur(s).h.connecterMotDePasse(COURRIEL, MOT), "reprise", "un refus ne change rien");
  assert.equal(await n.h.changerMotDePasse(MOT, MOT2), true);
  assert.ok(n.h.session());
  await echoue(autre.h.profil(), "invalid_token");
  assert.equal(autre.h.session(), null);
  await echoue(navigateur(s).h.connecterMotDePasse(COURRIEL, MOT), "invalid_credentials");
  const m = navigateur(s);
  assert.equal(await m.h.connecterMotDePasse(COURRIEL, MOT2), "reprise");
  assert.equal(enregistree(m), A);
  s.comptes.get("Un.1111").vault = "v1.AAAAAAAAAAAAAAAA.AAAA";
  assert.equal(await n.h.changerMotDePasse(MOT2, MOT), false, "coffre illisible : vidé, et signalé");
  assert.equal(s.comptes.get("Un.1111").vault, null);
});

test("oubli : le coffre est perdu, la clé du navigateur reste", async () => {
  const s = nouveauServeur();
  const n = await verifie(s, { coffre: true });
  await n.h.oublier("inconnu@exemple.fr");
  assert.equal(s.mails.length, 1);
  await n.h.oublier(COURRIEL);
  const { token: jeton } = s.mails.at(-1);
  await n.h.confirmerLien(jeton, await n.h.apercuLien(jeton), MOT2);
  assert.equal(enregistree(n), A);
  assert.equal(n.compte.etat().coffre, false);
  assert.equal(await navigateur(s).h.connecterMotDePasse(COURRIEL, MOT2), "vide");
});

test("suppression du compte", async () => {
  const s = nouveauServeur();
  const n = await verifie(s, { coffre: true });
  await echoue(n.h.supprimer(MOT2), "invalid_credentials");
  await n.h.supprimer(MOT);
  assert.equal(n.h.session(), null);
  assert.equal(sessions(s), 0);
  assert.equal(enregistree(n), A);
  assert.equal(n.compte.etat().coffre, false);
});

test("appartenance renouvelée seule, une fois par jour, si la clé est là", async () => {
  const s = nouveauServeur();
  const n = await verifie(s);
  const sans = navigateur(s);
  await sans.h.connecterMotDePasse(COURRIEL, MOT);
  const preuves = () => s.recus.filter((r) => r.appel === "POST membership").length;
  await n.h.profil();
  assert.equal(preuves(), 0);
  horloge.t += 2 * 864e5;
  await sans.h.profil();
  assert.equal(preuves(), 0);
  const p = await n.h.profil();
  assert.equal(preuves(), 1);
  assert.equal(Date.parse(p.membership_expires_at), horloge.t + 30 * 864e5);
  horloge.t += 2 * 864e5;
  n.gw2 = false;
  assert.equal((await n.h.profil()).echec, "gw2_api_unreachable", "une panne n'empêche pas de voir son profil");
});

test("déconnexion : session fermée, stockages vides", async () => {
  const s = nouveauServeur();
  const n = await verifie(s, { coffre: true });
  n.clair.set("autre-reglage", "1");
  n.deSession.set("hote-iframe", "x");
  assert.equal(await n.h.deconnecter(), true);
  assert.equal(n.clair.size + n.deSession.size, 0);
  assert.equal(sessions(s), 0);
  await n.h.connecterMotDePasse(COURRIEL, MOT);
  n.avant = () => { throw new TypeError("Failed to fetch"); };
  assert.equal(await n.h.deconnecter(), false, "serveur muet : signalé");
  assert.equal(n.clair.size, 0);
  assert.equal(n.h.session(), null);
});

test("déconnexion pendant une connexion, dans cet onglet ou un autre", async () => {
  const s = nouveauServeur();
  await verifie(s);
  const avant = sessions(s);
  for (const ailleurs of [false, true]) {
    const n = navigateur(s);
    n.avant = (a) => { if (a === "POST sessions") { n.clair.clear(); n.compte.effacer(ailleurs); } };
    await echoue(n.h.connecterMotDePasse(COURRIEL, MOT), "invalid_token");
    assert.equal(n.clair.has(HISTORIQUE), false);
    assert.equal(sessions(s), avant);
  }
});

test("un autre onglet qui suit une déconnexion n'efface pas ce qui a été écrit depuis", async () => {
  const n = navigateur(nouveauServeur());
  await n.compte.enregistrer(A);
  n.deSession.set("x", "1");
  n.compte.effacer(true);
  assert.equal(enregistree(n), A);
  assert.equal(n.deSession.size, 0);
});

test("se reconnecter ferme l'ancienne session ; une autre clé du même compte la garde", async () => {
  const s = nouveauServeur();
  const n = await verifie(s);
  await n.h.connecterMotDePasse(COURRIEL, MOT);
  assert.equal(sessions(s), 1, "l'ancienne est fermée avec son propre jeton");
  await n.compte.enregistrer(A2);
  assert.ok(n.h.session());
});

test("combats à classer : un choix pour plusieurs, une seule fois", async () => {
  const s = nouveauServeur();
  const n = await verifie(s);
  assert.deepEqual(await n.h.aClasser(), { total: 0, fights: [] });
  const [a, b] = [1, 2].map(() => s.ajouterAClasser("Un.1111", ["G1", "G2"]));
  const autre = s.ajouterAClasser("Deux.2222", ["G1", "G2"]);
  assert.deepEqual((await n.h.aClasser()).fights.map((c) => c.log_id), [b, a]);
  await echoue(n.h.classer([a], "G3"), "not_assignable");
  await echoue(n.h.classer([a, autre], "G1"), "not_assignable");
  assert.equal((await n.h.aClasser()).total, 2, "tout ou rien");
  await n.h.classer([String(a), String(b)], "G1");
  assert.equal((await n.h.aClasser()).total, 0);
  await echoue(n.h.classer([a], "G2"), "not_assignable");

  const lecteur = navigateur(s);
  await lecteur.compte.enregistrer(A);
  await echoue(lecteur.h.aClasser(), "invalid_token");
});

test("blocked account: refused everywhere, local session closed, API key kept", async () => {
  const s = nouveauServeur();
  const n = await verifie(s);
  s.blocked.add("Un.1111");
  await echoue(n.h.appareils(), "account_blocked");
  assert.equal(n.h.session(), null);
  assert.ok(!JSON.stringify([...n.clair, ...n.deSession]).includes("gw2h_"), "no token left");
  assert.equal(enregistree(n), A);
  const count = s.recus.length;
  await echoue(n.h.appareils(), "invalid_token");
  assert.equal(s.recus.length, count, "nothing more is sent");
  await echoue(n.h.connecterMotDePasse(COURRIEL, MOT), "account_blocked");
  await echoue(n.h.connecterMotDePasse(COURRIEL, MOT2), "invalid_credentials");
  assert.equal(n.h.session(), null);
  await echoue(n.h.associerCourriel(COURRIEL), "account_blocked");
  assert.match(expliquer({ code: "account_blocked" }), /bloqué/);
  s.blocked.clear();
  await n.h.connecterMotDePasse(COURRIEL, MOT);
  assert.ok(n.h.session(), "unblocked: signs in again");
});

test("account blocked between the mail and its link", async () => {
  const s = nouveauServeur();
  const n = navigateur(s);
  await n.compte.enregistrer(A);
  await n.h.associerCourriel(COURRIEL);
  const { token } = s.mails[0];
  const preview = await n.h.apercuLien(token);
  s.blocked.add("Un.1111");
  await echoue(n.h.confirmerLien(token, preview, MOT), "account_blocked");
  assert.equal(n.h.session(), null);
});

test("signing out of a blocked account is complete", async () => {
  const s = nouveauServeur();
  const n = await verifie(s);
  s.blocked.add("Un.1111");
  assert.equal(await n.h.deconnecter(), true, "the server has already closed the session");
  assert.equal(n.clair.size + n.deSession.size, 0);
});

test("too many devices: refused with what to do, then accepted once one is revoked", async () => {
  const s = nouveauServeur();
  const n = await verifie(s);
  const devices = Array.from({ length: s.maxDevices }, (_, k) => s.ajouterAppareil("Un.1111", `PC ${k}`));
  await echoue(n.h.associer(), "device_limit_reached");
  assert.match(expliquer({ code: "device_limit_reached" }), /Révoquer un PC/);
  assert.ok(n.h.session(), "the session stays");
  await n.h.revoquer(devices[0].id);
  assert.ok((await n.h.associer()).adresse);
});
