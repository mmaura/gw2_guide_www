// Password and vault of the API key: contract in memoire/compte-utilisateur.md.
// Everything is computed here: neither the password nor the vault key leave the browser.
import { Failure } from "./account.js";

const VERSION = "gw2-portail-v1";
const ROUNDS = 600_000;
export const MIN_LENGTH = 12;

const bytes = (text) => new TextEncoder().encode(text);
const toBase64url = (buffer) => btoa(String.fromCharCode(...new Uint8Array(buffer))).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
const fromBase64url = (text) => Uint8Array.from(atob(text.replace(/-/g, "+").replace(/_/g, "/")), (c) => c.charCodeAt(0));

// Outside https and localhost, the browser offers no encryption.
function webcrypto() {
  if (!globalThis.crypto?.subtle) throw new Failure("encryption_unavailable");
  return crypto.subtle;
}

export function normalizeEmail(input) {
  const address = input.trim();
  // ASCII checked before lowercasing, which turns some foreign letters into ASCII.
  if (address.length > 254 || !/^[!-?A-~]+@[!-?A-~]+$/.test(address)) throw new Failure("invalid_email");
  return address.toLowerCase();
}

// A single input gives two independent secrets: the proof, sent, and the vault key, kept.
export async function deriveKeys(email, password) {
  const c = webcrypto();
  const address = normalizeEmail(email);
  const normalized = password.normalize("NFC");
  if ([...normalized].length < MIN_LENGTH) throw new Failure("password_too_short");
  const salt = await c.digest("SHA-256", bytes(`${VERSION}|${address}`));
  const secret = await c.importKey("raw", bytes(normalized), "PBKDF2", false, ["deriveBits"]);
  const bits = await c.deriveBits({ name: "PBKDF2", hash: "SHA-256", salt: salt, iterations: ROUNDS }, secret, 256);
  const base = await c.importKey("raw", bits, "HKDF", false, ["deriveBits", "deriveKey"]);
  const branch = (label) => ({ name: "HKDF", hash: "SHA-256", salt: new Uint8Array(), info: bytes(`${VERSION}|${label}`) });
  return {
    proof: toBase64url(await c.deriveBits(branch("preuve"), base, 256)),
    // Not extractable: no script can read its bytes back.
    vaultKey: await c.deriveKey(branch("coffre"), base, { name: "AES-GCM", length: 256 }, false, ["encrypt", "decrypt"]),
  };
}

// The vault is tied to the account: another account's one, swapped in the database, does not open.
const settings = (iv, accountId) => ({ name: "AES-GCM", iv, additionalData: bytes(`gw2-coffre-v1|${accountId}`) });

export async function sealVault(vaultKey, accountId, text) {
  const iv = crypto.getRandomValues(new Uint8Array(12));
  return `v1.${toBase64url(iv)}.${toBase64url(await webcrypto().encrypt(settings(iv, accountId), vaultKey, bytes(text)))}`;
}

export async function openVault(vaultKey, accountId, vault) {
  try {
    const [, iv, content] = /^v1\.([\w-]{16})\.([\w-]+)$/.exec(vault);
    return new TextDecoder().decode(await webcrypto().decrypt(settings(fromBase64url(iv), accountId), vaultKey, fromBase64url(content)));
  } catch {
    throw new Failure("vault_unreadable");
  }
}
