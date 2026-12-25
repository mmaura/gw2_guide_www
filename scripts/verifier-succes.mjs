// À la main, hors génération : compare les succès des donnees.json à l'API officielle (sans clé).
import { readdirSync, readFileSync } from "node:fs";
import path from "node:path";

const racine = path.join(process.env.GUIDES_DIR || "source", "fiches");
const attendus = readdirSync(racine, { recursive: true })
  .filter((f) => path.basename(f) === "donnees.json")
  .flatMap((f) => (JSON.parse(readFileSync(path.join(racine, f), "utf8")).succes || []).map((s) => ({ ...s, f })));
const sans = attendus.filter((s) => s.id === null);
const ids = [...new Set(attendus.map((s) => s.id).filter(Boolean))];
const noms = new Map();
const simplifier = (s) => s.toLowerCase().replaceAll("’", "'").replace(/\s+/g, " ").trim();
for (let i = 0; i < ids.length; i += 150) {
  const r = await fetch(`https://api.guildwars2.com/v2/achievements?lang=fr&ids=${ids.slice(i, i + 150)}`);
  if (!r.ok && r.status !== 404) throw new Error(`API : ${r.status}`);
  for (const a of r.status === 404 ? [] : await r.json()) noms.set(a.id, a.name);
  await new Promise((ok) => setTimeout(ok, 1000));
}
const ecarts = attendus.filter((s) => s.id !== null && simplifier(noms.get(s.id) || "") !== simplifier(s.nom));
console.log(`${attendus.length} succès, ${ids.length} identifiants, ${sans.length} non renseigné(s), ${ecarts.length} écart(s)`);
for (const s of ecarts) console.log(`- ${s.f} : ${s.id} « ${s.nom} », API : ${noms.has(s.id) ? `« ${noms.get(s.id)} »` : "introuvable"}`);
process.exit(ecarts.length ? 1 : 0);
