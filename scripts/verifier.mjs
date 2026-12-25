// Contrôle le site généré : liens, images et ancres internes, pages internes non publiées.
import { existsSync, readdirSync, readFileSync, statSync } from "node:fs";
import path from "node:path";

const DIST = path.resolve("dist");
const html = readdirSync(DIST, { recursive: true }).filter((f) => f.endsWith(".html"));
const lu = new Map();
const lire = (f) => {
  if (!lu.has(f)) {
    const t = readFileSync(f, "utf8");
    lu.set(f, { t, ids: new Set([...t.matchAll(/\sid="([^"]+)"/g)].map((m) => m[1])) });
  }
  return lu.get(f);
};
const erreurs = new Set();
let liens = 0;
for (const f of html) {
  const absolu = path.join(DIST, f);
  for (const brut of [...lire(absolu).t.matchAll(/\s(?:href|src|srcset)="([^"]*)"/g)].flatMap((m) => (m[0].trim().startsWith("srcset") ? m[1].split(", ").map((x) => x.split(" ")[0]) : m[1]))) {
    if (/^([a-z][a-z0-9+.-]*:|\/\/)/i.test(brut)) continue;
    liens++;
    const [chemin, ancre] = brut.replaceAll("&#x26;", "&").replaceAll("&amp;", "&").split("#");
    let cible = chemin ? path.join(DIST, decodeURIComponent(chemin.split("?")[0])) : absolu;
    if (existsSync(cible) && statSync(cible).isDirectory()) cible = path.join(cible, "index.html");
    if (!existsSync(cible)) erreurs.add(`${f} : introuvable ${brut}`);
    else if (ancre && cible.endsWith(".html") && !lire(cible).ids.has(decodeURIComponent(ancre))) erreurs.add(`${f} : ancre introuvable ${brut}`);
    if (/statut|\.md$/.test(chemin)) erreurs.add(`${f} : lien vers une page non publiée ${brut}`);
  }
}

const guides = html.filter((f) => f.startsWith(`guides${path.sep}`)).length - 1;
console.log(`${guides} guides, ${html.length} pages, ${liens} liens internes, ${erreurs.size} erreur(s)`);
if (erreurs.size) {
  console.error([...erreurs].slice(0, 20).join("\n"));
  process.exit(1);
}
