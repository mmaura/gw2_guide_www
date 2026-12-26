import assert from "node:assert/strict";
import { test } from "node:test";
import { creerCompte, HISTORIQUE, ouvrir } from "../src/lib/compte.js";
import { creerHistorique, expliquer } from "../src/lib/historique.js";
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
  n.controler = () => { for (const v of [...clair.values(), ...deSession.values()]) for (const x of [MOT, MOT2, ...serveur.recus.map((r) => r.corps?.preuve).filter(Boolean)]) assert.ok(!v.includes(x)); };
  return n;
}
async function verifie(serveur, { coffre = false } = {}) {
  const n = navigateur(serveur);
  await n.compte.enregistrer(A);
  await n.h.associerCourriel(` ${COURRIEL.toUpperCase()} `);
  const { jeton } = serveur.mails.at(-1);
  await n.h.confirmerLien(jeton, await n.h.apercuLien(jeton), MOT);
  if (coffre) await n.h.enregistrerCoffre(MOT);
  return n;
}
const echoue = (p, code) => assert.rejects(p, { code });
const enregistree = (n) => JSON.parse(n.clair.get("gw2-compte") ?? "null")?.cle;
const sessions = (s) => [...s.jetons.values()].filter((j) => j.genre !== "appareil").length;

test("création du compte vérifié", async () => {
  const s = nouveauServeur();
  const n = navigateur(s);
  await n.compte.enregistrer(A);
  await n.h.associerCourriel(COURRIEL);
  assert.equal(n.h.session(), null, "la preuve n'ouvre pas de session");
  assert.equal(sessions(s), 0);
  const demande = s.recus.find((r) => r.appel === "POST courriels");
  assert.deepEqual(Object.keys(demande.corps).sort(), ["courriel", "defi", "sous_cle"]);
  assert.equal(demande.corps.sous_cle, "sous-A");
  assert.equal(demande.jeton, undefined);
  await echoue(n.h.associer(), "invalid_token");
  const { jeton } = s.mails[0];
  const apercu = await n.h.apercuLien(jeton);
  assert.deepEqual(apercu, { courriel: COURRIEL, compte: "Un.1111", but: "creation" });
  await echoue(n.h.confirmerLien(jeton, apercu, "trop court"), "password_too_short");
  await n.h.confirmerLien(jeton, apercu, MOT);
  assert.equal(n.h.session().compte, "Un.1111");
  assert.equal(sessions(s), 1);
  await echoue(n.h.confirmerLien(jeton, apercu, MOT), "invalid_link");
  const u = new URL((await n.h.associer()).adresse);
  assert.equal(u.origin + u.pathname, "http://127.0.0.1:28787/associer");
  assert.deepEqual(Object.fromEntries(u.searchParams), { serveur: API, code: "c&=1" });
  n.controler();
});

test("création refusée : chaque essai refait sa preuve", async () => {
  const s = nouveauServeur();
  const n = navigateur(s);
  const demandes = () => s.recus.filter((r) => r.appel === "POST courriels").map((r) => r.corps.defi);
  await echoue(n.h.associerCourriel(COURRIEL), "key_rejected"); // aucune clé
  await n.compte.enregistrer(A);
  await echoue(n.h.associerCourriel("pas une adresse"), "invalid_email");
  assert.deepEqual(demandes(), []);

  s.mailClosed = true;
  await echoue(n.h.associerCourriel(COURRIEL), "email_disabled");
  s.mailClosed = false;
  n.avant = (a) => { if (a === "POST courriels") s.defis.clear(); };
  await echoue(n.h.associerCourriel(COURRIEL), "invalid_challenge");
  n.avant = null;
  s.guildless.add("Un.1111");
  await echoue(n.h.associerCourriel(COURRIEL), "not_in_guild");
  assert.equal(s.comptes.has("Un.1111"), false);
  s.guildless.clear();
  s.mailWait = 90;
  await assert.rejects(n.h.associerCourriel(COURRIEL), (e) => e.code === "rate_limited" && expliquer(e) === "Trop de demandes. Réessayer dans 2 minutes.");
  s.mailWait = 0;
  assert.equal(s.mails.length, 0);
  await n.h.associerCourriel(COURRIEL);
  assert.equal(s.mails.length, 1);
  assert.equal(new Set(demandes()).size, 5, "un défi neuf à chaque essai");
  assert.equal(enregistree(n), A);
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
  assert.equal(s.mails.at(-1).but, "pris");
});

test("clé changée ou effacée pendant la preuve : rien n'est demandé", async () => {
  const s = nouveauServeur();
  for (const agir of [(n) => n.compte.enregistrer(B), (n) => n.compte.effacer()]) {
    const n = navigateur(s);
    await n.compte.enregistrer(A);
    n.avant = async (a) => { if (a === "POST defis") await agir(n); };
    await assert.rejects(n.h.associerCourriel(COURRIEL));
  }
  assert.equal(s.recus.some((r) => r.appel === "POST courriels"), false);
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
  n.clair.set(HISTORIQUE, JSON.stringify({ ...gardee, portees: ["lecture", "envoi", "gestion"] }));
  assert.equal(navigateur(s, { clair: n.clair }).h.session().id, gardee.id);
  n.clair.set(HISTORIQUE, JSON.stringify({ ...gardee, connexion: "cle" }));
  const m = navigateur(s, { clair: n.clair });
  assert.equal(m.h.session(), null);
  assert.equal(n.clair.has(HISTORIQUE), false);
  assert.equal(enregistree(m), A);
  assert.ok(m.compte.etat().succes, "les succès restent affichés");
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
  assert.equal((await n.h.profil()).courriel, COURRIEL);
  s.comptes.get("Un.1111").coffre = "v1.AAAAAAAAAAAAAAAA.AAAA";
  assert.equal(await navigateur(s).h.connecterMotDePasse(COURRIEL, MOT), "illisible");
  const p = navigateur(s);
  p.avant = (a) => { if (a === "GET coffre") throw new TypeError("Failed to fetch"); };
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
  const { jeton } = s.mails.at(-1);
  await echoue(n.h.confirmerLien(jeton, await n.h.apercuLien(jeton), MOT2), "different_account");
  assert.ok(s.liens.has(jeton));
});

test("coffre : mot de passe vérifié avant usage, sans session en trop", async () => {
  const s = nouveauServeur();
  const n = await verifie(s);
  await echoue(n.h.enregistrerCoffre(MOT2), "invalid_credentials");
  assert.equal(s.comptes.get("Un.1111").coffre, null);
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
  s.comptes.get("Un.1111").coffre = "v1.AAAAAAAAAAAAAAAA.AAAA";
  assert.equal(await n.h.changerMotDePasse(MOT2, MOT), false, "coffre illisible : vidé, et signalé");
  assert.equal(s.comptes.get("Un.1111").coffre, null);
});

test("oubli : le coffre est perdu, la clé du navigateur reste", async () => {
  const s = nouveauServeur();
  const n = await verifie(s, { coffre: true });
  await n.h.oublier("inconnu@exemple.fr");
  assert.equal(s.mails.length, 1);
  await n.h.oublier(COURRIEL);
  const { jeton } = s.mails.at(-1);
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
  const preuves = () => s.recus.filter((r) => r.appel === "POST appartenance").length;
  await n.h.profil();
  assert.equal(preuves(), 0);
  horloge.t += 2 * 864e5;
  await sans.h.profil();
  assert.equal(preuves(), 0);
  const p = await n.h.profil();
  assert.equal(preuves(), 1);
  assert.equal(Date.parse(p.appartenance_expire_le), horloge.t + 30 * 864e5);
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
  assert.deepEqual(await n.h.aClasser(), { total: 0, combats: [] });
  const [a, b] = [1, 2].map(() => s.ajouterAClasser("Un.1111", ["G1", "G2"]));
  const autre = s.ajouterAClasser("Deux.2222", ["G1", "G2"]);
  assert.deepEqual((await n.h.aClasser()).combats.map((c) => c.log_id), [b, a]);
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
