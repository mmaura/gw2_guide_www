import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { deriver, fermerCoffre, normaliserCourriel, ouvrirCoffre } from "../src/lib/chiffrement.js";

const illisible = (p) => assert.rejects(p, { code: "vault_unreadable" });
const MOT = "Épée légendaire 42";
const joueur = await deriver("joueur@exemple.fr", MOT);

// Valeurs calculées à part, avec Python (hashlib, hmac, cryptography). Un changement ici rendrait
// tous les mots de passe et tous les coffres inutilisables.
const PREUVE = "w5pZJUYJOHZOE1IS6NUjI4jEeaIO8Lze5ZosT7qJh7w";
const COFFRE = "v1.AAECAwQFBgcICQoL.Fc6EsO1VA4oANZxIFxWy3jIZNf_wZDTcMJKS";

test("vecteurs fixes", async () => {
  assert.equal(joueur.preuve, PREUVE);
  assert.equal(await ouvrirCoffre(joueur.cleCoffre, "42", COFFRE), "cle de test");
  assert.equal(joueur.cleCoffre.extractable, false);
});

// Same file as TestPasswordProof in serveur/: the server computes the proof of an initial password itself.
test("vecteurs communs avec le serveur", async () => {
  const vectors = JSON.parse(readFileSync(new URL("../serveur/testdata/password-proof.json", import.meta.url)));
  assert.equal(vectors.length, 2);
  for (const { email, password, proof } of vectors) assert.equal((await deriver(email, password)).preuve, proof);
});

test("même mot de passe : majuscules et espaces de l'adresse, accents décomposés", async () => {
  assert.equal((await deriver("  Joueur@Exemple.FR ", MOT.normalize("NFD"))).preuve, PREUVE);
  assert.notEqual((await deriver("autre@exemple.fr", MOT)).preuve, PREUVE, "chaque adresse donne une autre preuve");
});

test("coffre : aller-retour, IV toujours nouveau", async () => {
  const a = await fermerCoffre(joueur.cleCoffre, "42", "secret");
  const b = await fermerCoffre(joueur.cleCoffre, "42", "secret");
  assert.notEqual(a.split(".")[1], b.split(".")[1]);
  assert.match(a, /^v1\.[\w-]{16}\.[\w-]+$/);
  assert.equal(await ouvrirCoffre(joueur.cleCoffre, "42", a), "secret");
});

test("coffre refusé : mauvais mot de passe, autre compte, contenu modifié", async () => {
  const autre = await deriver("joueur@exemple.fr", `${MOT}!`);
  await illisible(ouvrirCoffre(autre.cleCoffre, "42", COFFRE));
  await illisible(ouvrirCoffre(joueur.cleCoffre, "43", COFFRE));
  await illisible(ouvrirCoffre(joueur.cleCoffre, "42", COFFRE.replace("Fc6", "Fc7")));
  await illisible(ouvrirCoffre(joueur.cleCoffre, "42", COFFRE.replace("AAEC", "AAED")));
  for (const c of ["", null, "v2" + COFFRE.slice(2), COFFRE.slice(0, 30), "v1.a.b"]) await illisible(ouvrirCoffre(joueur.cleCoffre, "42", c));
});

test("adresse et longueur du mot de passe", async () => {
  assert.equal(normaliserCourriel(" A.B+c@Exemple.fr "), "a.b+c@exemple.fr");
  // « K » (signe kelvin) deviendrait un k ASCII une fois en minuscules.
  for (const a of ["", "a", "a@", "@b", "a b@c.fr", "é@c.fr", "\u212A@c.fr", "a@b@c", `${"a".repeat(250)}@b.fr`]) assert.throws(() => normaliserCourriel(a), { code: "invalid_email" });
  await assert.rejects(deriver("a@b.fr", "onze caract"), { code: "password_too_short" });
  await assert.rejects(deriver("a@b.fr", "e\u0301".repeat(11)), { code: "password_too_short" }, "comptés une fois composés");
});
