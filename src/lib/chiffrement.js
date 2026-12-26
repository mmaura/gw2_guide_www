// Mot de passe et coffre de la clé API : contrat dans memoire/compte-utilisateur.md.
// Tout se calcule ici : ni le mot de passe ni la clé du coffre ne quittent le navigateur.
import { Echec } from "./compte.js";

const VERSION = "gw2-portail-v1";
const TOURS = 600_000;
export const LONGUEUR = 12;

const octets = (texte) => new TextEncoder().encode(texte);
const enBase64 = (tampon) => btoa(String.fromCharCode(...new Uint8Array(tampon))).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
const deBase64 = (texte) => Uint8Array.from(atob(texte.replace(/-/g, "+").replace(/_/g, "/")), (c) => c.charCodeAt(0));

// Hors https et localhost, le navigateur n'offre pas de chiffrement.
function webcrypto() {
  if (!globalThis.crypto?.subtle) throw new Echec("encryption_unavailable");
  return crypto.subtle;
}

export function normaliserCourriel(saisie) {
  const adresse = saisie.trim();
  // ASCII contrôlé avant la mise en minuscules, qui change certaines lettres étrangères en ASCII.
  if (adresse.length > 254 || !/^[!-?A-~]+@[!-?A-~]+$/.test(adresse)) throw new Echec("invalid_email");
  return adresse.toLowerCase();
}

// Une seule saisie donne deux secrets indépendants : la preuve, envoyée, et la clé du coffre, gardée.
export async function deriver(courriel, motDePasse) {
  const c = webcrypto();
  const adresse = normaliserCourriel(courriel);
  const mot = motDePasse.normalize("NFC");
  if ([...mot].length < LONGUEUR) throw new Echec("password_too_short");
  const sel = await c.digest("SHA-256", octets(`${VERSION}|${adresse}`));
  const secret = await c.importKey("raw", octets(mot), "PBKDF2", false, ["deriveBits"]);
  const bits = await c.deriveBits({ name: "PBKDF2", hash: "SHA-256", salt: sel, iterations: TOURS }, secret, 256);
  const base = await c.importKey("raw", bits, "HKDF", false, ["deriveBits", "deriveKey"]);
  const branche = (nom) => ({ name: "HKDF", hash: "SHA-256", salt: new Uint8Array(), info: octets(`${VERSION}|${nom}`) });
  return {
    preuve: enBase64(await c.deriveBits(branche("preuve"), base, 256)),
    // Non extractible : aucun script ne peut en relire les octets.
    cleCoffre: await c.deriveKey(branche("coffre"), base, { name: "AES-GCM", length: 256 }, false, ["encrypt", "decrypt"]),
  };
}

// Le coffre est lié au compte : celui d'un autre, substitué dans la base, ne s'ouvre pas.
const reglages = (iv, compteId) => ({ name: "AES-GCM", iv, additionalData: octets(`gw2-coffre-v1|${compteId}`) });

export async function fermerCoffre(cleCoffre, compteId, texte) {
  const iv = crypto.getRandomValues(new Uint8Array(12));
  return `v1.${enBase64(iv)}.${enBase64(await webcrypto().encrypt(reglages(iv, compteId), cleCoffre, octets(texte)))}`;
}

export async function ouvrirCoffre(cleCoffre, compteId, coffre) {
  try {
    const [, iv, contenu] = /^v1\.([\w-]{16})\.([\w-]+)$/.exec(coffre);
    return new TextDecoder().decode(await webcrypto().decrypt(reglages(deBase64(iv), compteId), cleCoffre, deBase64(contenu)));
  } catch {
    throw new Echec("vault_unreadable");
  }
}
