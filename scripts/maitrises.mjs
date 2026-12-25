// À la main, hors génération : écrit src/data/maitrises.json, { succès: région du point de maîtrise, ou "" }.
import { readdirSync, readFileSync, writeFileSync } from "node:fs";
import path from "node:path";

const racine = path.join(process.env.GUIDES_DIR || "source", "fiches");
const ids = [...new Set(readdirSync(racine, { recursive: true })
  .filter((f) => path.basename(f) === "donnees.json")
  .flatMap((f) => (JSON.parse(readFileSync(path.join(racine, f), "utf8")).succes || []).map((s) => s.id).filter(Boolean)))].sort((a, b) => a - b);
const table = {};
for (let i = 0; i < ids.length; i += 150) {
  const r = await fetch(`https://api.guildwars2.com/v2/achievements?ids=${ids.slice(i, i + 150)}`, { signal: AbortSignal.timeout(20e3) });
  if (!r.ok) throw new Error(`API : ${r.status}`);
  for (const a of await r.json()) {
    const points = (a.rewards || []).filter((x) => x.type === "Mastery");
    if (points.length > 1) throw new Error(`Succès ${a.id} : plusieurs points de maîtrise, format à revoir`);
    table[a.id] = points[0]?.region || "";
  }
  await new Promise((ok) => setTimeout(ok, 500));
}
writeFileSync("src/data/maitrises.json", `${JSON.stringify(table, null, 1)}\n`);
const regions = {};
for (const r of Object.values(table)) regions[r || "aucun"] = (regions[r || "aucun"] || 0) + 1;
console.log(`${Object.keys(table).length} succès sur ${ids.length} :`, JSON.stringify(regions));
