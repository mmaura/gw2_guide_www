// Lit et contrôle les donnees.json des guides (format : memoire/donnees-fiches.md).
// Absent ou valeur null : avertissement, pour pouvoir publier une fiche récente. Invalide : erreur.
const DATE = /^\d{4}-\d{2}-\d{2}$/;
const entier = (v) => Number.isInteger(v) && v > 0;
const couples = (v) => Array.isArray(v) && v.every((x) => x && (x.id === null || entier(x.id)) && typeof x.nom === "string" && x.nom);
const FORMES = {
  nom_en: (v) => typeof v === "string" && v.trim() !== "",
  succes: couples,
  verifie_le: (v) => DATE.test(v) && !Number.isNaN(Date.parse(v)),
  boss_ids: (v) => Array.isArray(v) && v.length > 0 && v.every(entier),
  modes: (v) => Array.isArray(v) && v.length > 0 && v.every((m) => ["normal", "cm"].includes(m)),
  raid_id: (v) => /^[a-z_]+$/.test(v),
  killproof_items: couples,
};
const COMMUNS = ["nom_en", "succes", "verifie_le"];
export const simplifier = (s) => s.toLowerCase().replaceAll("’", "'").replace(/[\s\u00a0\u202f]+/g, " ").replace(/\*$/, "").trim();

// boss : fiche de boss, par opposition à une page d'aile ou de fractale.
// gras : textes en gras de la page ; tableau : noms de ses tableaux de succès.
export function lireDonnees({ brut, chemin, boss, gras, tableau }, erreurs, avertissements) {
  if (brut === null) {
    if (boss || tableau.length) avertissements.push(`${chemin} : absent`);
    return {};
  }
  let j;
  try {
    j = JSON.parse(brut);
  } catch (e) {
    erreurs.push(`${chemin} : JSON illisible (${e.message})`);
    return {};
  }
  const requis = boss ? [...COMMUNS, "boss_ids", "modes", ...(chemin.startsWith("fiches/raids/") ? ["raid_id"] : [])] : COMMUNS;
  for (const c of requis) if (!(c in j)) erreurs.push(`${chemin} : champ « ${c} » absent`);
  for (const [c, v] of Object.entries(j)) {
    if (!FORMES[c]) erreurs.push(`${chemin} : champ inconnu « ${c} »`);
    else if (v === null) avertissements.push(`${chemin} : « ${c} » non renseigné`);
    else if (!FORMES[c](v)) erreurs.push(`${chemin} : valeur invalide pour « ${c} »`);
  }
  if (couples(j.succes)) {
    const connus = new Set(gras.map(simplifier));
    for (const s of j.succes) if (!connus.has(simplifier(s.nom))) erreurs.push(`${chemin} : succès « ${s.nom} » introuvable dans la page`);
    const ids = j.succes.map((s) => s.id).filter((id) => id !== null);
    if (ids.length < j.succes.length) avertissements.push(`${chemin} : ${j.succes.length - ids.length} succès sans identifiant`);
    if (new Set(ids).size < ids.length) erreurs.push(`${chemin} : identifiant de succès en double`);
  }
  return j;
}

// Un succès affiché doit être dans les données de sa page ou d'une page de la même aile ou fractale.
export function controlerTableaux(liste, erreurs) {
  const parGroupe = new Map();
  const groupe = (p) => (p.boss ? p.dossier.replace(/\/[^/]+$/, "") : p.dossier);
  for (const p of liste)
    for (const s of p.donnees.succes || []) parGroupe.set(groupe(p), (parGroupe.get(groupe(p)) || new Set()).add(simplifier(s.nom)));
  for (const p of liste) {
    const connus = parGroupe.get(groupe(p));
    if (p.donnees.succes && connus) for (const t of p.tableau) if (!connus.has(simplifier(t))) erreurs.push(`${p.dossier}/donnees.json : succès « ${t} » de la page absent des données`);
  }
}

// Attribue à chaque ligne de tableau son identifiant de succès (0 : inconnu), et à chaque page sa liste
// de succès pour le résumé : ceux de ses données, sinon ceux de ses tableaux.
export function relierSucces(liste, maitrises, avertissements) {
  const groupe = (p) => (p.boss ? p.dossier.replace(/\/[^/]+$/, "") : p.dossier);
  const absents = new Set();
  const decrire = ({ id, nom }) => {
    if (id && !(id in maitrises)) absents.add(id);
    return { id: id || 0, nom, maitrise: id ? maitrises[id] || "" : "" };
  };
  for (const p of liste) {
    const trouver = (nom, pages) => pages.flatMap((q) => q.donnees.succes || []).find((s) => simplifier(s.nom) === simplifier(nom));
    const memeGroupe = liste.filter((q) => groupe(q) === groupe(p));
    const lignes = p.lignesSucces || [];
    for (const l of lignes) {
      l.id = (trouver(l.nom, [p]) || trouver(l.nom, memeGroupe))?.id || 0;
      l.noeud.properties.dataSucces = String(l.id);
    }
    p.succes = (p.donnees.succes?.length ? p.donnees.succes : lignes).map(decrire);
    delete p.lignesSucces;
  }
  if (absents.size) avertissements.push(`src/data/maitrises.json : ${absents.size} succès absent(s), lancer « npm run maitrises »`);
}
