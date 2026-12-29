// Reads and checks the donnees.json of the guides (format: memoire/donnees-fiches.md).
// Missing or null value: warning, so that a recent guide can be published. Invalid: error.
const DATE = /^\d{4}-\d{2}-\d{2}$/;
const isPositiveInteger = (v) => Number.isInteger(v) && v > 0;
const isIdList = (v) => Array.isArray(v) && v.every((x) => x && (x.id === null || isPositiveInteger(x.id)) && typeof x.nom === "string" && x.nom);
const SHAPES = {
  nom_en: (v) => typeof v === "string" && v.trim() !== "",
  succes: isIdList,
  verifie_le: (v) => DATE.test(v) && !Number.isNaN(Date.parse(v)),
  boss_ids: (v) => Array.isArray(v) && v.length > 0 && v.every(isPositiveInteger),
  modes: (v) => Array.isArray(v) && v.length > 0 && v.every((m) => ["normal", "cm"].includes(m)),
  raid_id: (v) => /^[a-z_]+$/.test(v),
  killproof_items: isIdList,
};
const COMMON = ["nom_en", "succes", "verifie_le"];
export const simplify = (s) => s.toLowerCase().replaceAll("’", "'").replace(/[\s\u00a0\u202f]+/g, " ").replace(/\*$/, "").trim();

// boss: boss guide, as opposed to a wing or fractal page.
// bold: bold texts of the page; tableNames: names of its achievement tables.
export function readGuideData({ raw, file, boss, bold, tableNames }, errors, warnings) {
  if (raw === null) {
    if (boss || tableNames.length) warnings.push(`${file} : absent`);
    return {};
  }
  let j;
  try {
    j = JSON.parse(raw);
  } catch (e) {
    errors.push(`${file} : JSON illisible (${e.message})`);
    return {};
  }
  const required = boss ? [...COMMON, "boss_ids", "modes", ...(file.startsWith("fiches/raids/") ? ["raid_id"] : [])] : COMMON;
  for (const c of required) if (!(c in j)) errors.push(`${file} : champ « ${c} » absent`);
  for (const [c, v] of Object.entries(j)) {
    if (!SHAPES[c]) errors.push(`${file} : champ inconnu « ${c} »`);
    else if (v === null) warnings.push(`${file} : « ${c} » non renseigné`);
    else if (!SHAPES[c](v)) errors.push(`${file} : valeur invalide pour « ${c} »`);
  }
  if (isIdList(j.succes)) {
    const known = new Set(bold.map(simplify));
    for (const s of j.succes) if (!known.has(simplify(s.nom))) errors.push(`${file} : succès « ${s.nom} » introuvable dans la page`);
    const ids = j.succes.map((s) => s.id).filter((id) => id !== null);
    if (ids.length < j.succes.length) warnings.push(`${file} : ${j.succes.length - ids.length} succès sans identifiant`);
    if (new Set(ids).size < ids.length) errors.push(`${file} : identifiant de succès en double`);
  }
  return j;
}

// A displayed achievement must be in the data of its page or of a page of the same wing or fractal.
export function checkTables(list, errors) {
  const byGroup = new Map();
  const groupKey = (p) => (p.boss ? p.folder.replace(/\/[^/]+$/, "") : p.folder);
  for (const p of list)
    for (const s of p.data.succes || []) byGroup.set(groupKey(p), (byGroup.get(groupKey(p)) || new Set()).add(simplify(s.nom)));
  for (const p of list) {
    const known = byGroup.get(groupKey(p));
    if (p.data.succes && known) for (const t of p.tableNames) if (!known.has(simplify(t))) errors.push(`${p.folder}/donnees.json : succès « ${t} » de la page absent des données`);
  }
}

// Gives each table row its achievement identifier (0: unknown), and each page its list
// of achievements for the summary: those of its data, otherwise those of its tables.
export function linkAchievements(list, masteries, warnings) {
  const groupKey = (p) => (p.boss ? p.folder.replace(/\/[^/]+$/, "") : p.folder);
  const missing = new Set();
  const describe = ({ id, nom: name }) => {
    if (id && !(id in masteries)) missing.add(id);
    return { id: id || 0, name, mastery: id ? masteries[id] || "" : "" };
  };
  for (const p of list) {
    const find = (nom, pages) => pages.flatMap((q) => q.data.succes || []).find((s) => simplify(s.nom) === simplify(nom));
    const sameGroup = list.filter((q) => groupKey(q) === groupKey(p));
    const rows = p.achievementRows || [];
    for (const l of rows) {
      l.id = (find(l.nom, [p]) || find(l.nom, sameGroup))?.id || 0;
      l.node.properties.dataAchievements = String(l.id);
    }
    p.achievements = (p.data.succes?.length ? p.data.succes : rows).map(describe);
    delete p.achievementRows;
  }
  if (missing.size) warnings.push(`src/data/masteries.json : ${missing.size} succès absent(s), lancer « npm run maitrises »`);
}
