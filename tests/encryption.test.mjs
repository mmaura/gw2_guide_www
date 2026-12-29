import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { deriveKeys, sealVault, normalizeEmail, openVault } from "../src/lib/encryption.js";

const unreadable = (p) => assert.rejects(p, { code: "vault_unreadable" });
const PASSWORD = "Épée légendaire 42";
const player = await deriveKeys("joueur@exemple.fr", PASSWORD);

// Values computed separately, with Python (hashlib, hmac, cryptography). A change here would make
// every password and every vault unusable.
const PROOF = "w5pZJUYJOHZOE1IS6NUjI4jEeaIO8Lze5ZosT7qJh7w";
const VAULT = "v1.AAECAwQFBgcICQoL.Fc6EsO1VA4oANZxIFxWy3jIZNf_wZDTcMJKS";

test("fixed vectors", async () => {
  assert.equal(player.proof, PROOF);
  assert.equal(await openVault(player.vaultKey, "42", VAULT), "cle de test");
  assert.equal(player.vaultKey.extractable, false);
});

// Same file as TestPasswordProof in serveur/: the server computes the proof of an initial password itself.
test("vectors shared with the server", async () => {
  const vectors = JSON.parse(readFileSync(new URL("../serveur/testdata/password-proof.json", import.meta.url)));
  assert.equal(vectors.length, 2);
  for (const { email, password, proof } of vectors) assert.equal((await deriveKeys(email, password)).proof, proof);
});

test("same password: capitals and spaces of the address, decomposed accents", async () => {
  assert.equal((await deriveKeys("  Joueur@Exemple.FR ", PASSWORD.normalize("NFD"))).proof, PROOF);
  assert.notEqual((await deriveKeys("autre@exemple.fr", PASSWORD)).proof, PROOF, "each address gives another proof");
});

test("vault: round trip, always a new IV", async () => {
  const a = await sealVault(player.vaultKey, "42", "secret");
  const b = await sealVault(player.vaultKey, "42", "secret");
  assert.notEqual(a.split(".")[1], b.split(".")[1]);
  assert.match(a, /^v1\.[\w-]{16}\.[\w-]+$/);
  assert.equal(await openVault(player.vaultKey, "42", a), "secret");
});

test("vault refused: wrong password, other account, altered content", async () => {
  const other = await deriveKeys("joueur@exemple.fr", `${PASSWORD}!`);
  await unreadable(openVault(other.vaultKey, "42", VAULT));
  await unreadable(openVault(player.vaultKey, "43", VAULT));
  await unreadable(openVault(player.vaultKey, "42", VAULT.replace("Fc6", "Fc7")));
  await unreadable(openVault(player.vaultKey, "42", VAULT.replace("AAEC", "AAED")));
  for (const c of ["", null, "v2" + VAULT.slice(2), VAULT.slice(0, 30), "v1.a.b"]) await unreadable(openVault(player.vaultKey, "42", c));
});

test("address and password length", async () => {
  assert.equal(normalizeEmail(" A.B+c@Exemple.fr "), "a.b+c@exemple.fr");
  // "K" (kelvin sign) would become an ASCII k once lowercased.
  for (const a of ["", "a", "a@", "@b", "a b@c.fr", "é@c.fr", "\u212A@c.fr", "a@b@c", `${"a".repeat(250)}@b.fr`]) assert.throws(() => normalizeEmail(a), { code: "invalid_email" });
  await assert.rejects(deriveKeys("a@b.fr", "onze caract"), { code: "password_too_short" });
  await assert.rejects(deriveKeys("a@b.fr", "e\u0301".repeat(11)), { code: "password_too_short" }, "counted once composed");
});
