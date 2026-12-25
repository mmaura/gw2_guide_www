// Recherche dans le navigateur, sans tenir compte des accents ni de la casse.
export const normaliser = (s) =>
  s.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase().replaceAll("œ", "oe").replaceAll("æ", "ae").replaceAll("’", "'");

// Tous les mots doivent être présents dans la page ; les titres comptent plus que le texte.
export function chercher(index, saisie) {
  const mots = normaliser(saisie).split(/\s+/).filter(Boolean);
  const resultats = [];
  for (const page of index) {
    page.n ??= { t: normaliser(`${page.t} ${page.e || ""}`), s: page.s.map((s) => ({ t: normaliser(s.t), x: normaliser(s.x) })) };
    const trouves = new Set();
    let score = 0;
    for (const m of mots) if (page.n.t.includes(m)) { trouves.add(m); score += 20; }
    const sections = [];
    page.n.s.forEach((s, i) => {
      let points = 0;
      for (const m of mots) {
        const p = (s.t.includes(m) ? 5 : 0) + (s.x.includes(m) ? 1 : 0);
        if (p) { trouves.add(m); points += p + 3; }
      }
      if (points) sections.push([points, page.s[i]]);
    });
    if (trouves.size < mots.length) continue;
    sections.sort((a, b) => b[0] - a[0]);
    resultats.push({ page, score: score + (sections[0]?.[0] || 0), sections: sections.slice(0, 3).map((s) => s[1]) });
  }
  return { mots, resultats: resultats.sort((a, b) => b.score - a.score) };
}

// Renvoie des nœuds (texte et <mark>) ; avec « taille », un extrait autour du premier mot trouvé.
export function surligner(texte, mots, taille = 0) {
  let norme = "";
  const positions = [];
  [...texte].reduce((i, c) => {
    const n = normaliser(c);
    for (let k = 0; k < n.length; k++) positions.push(i);
    norme += n;
    return i + c.length;
  }, 0);
  positions.push(texte.length);
  const zones = [];
  for (const m of mots)
    for (let i = norme.indexOf(m); i >= 0; i = norme.indexOf(m, i + m.length)) zones.push([positions[i], positions[i + m.length]]);
  zones.sort((a, b) => a[0] - b[0]);
  let debut = 0;
  let fin = texte.length;
  if (taille && fin > taille) {
    debut = Math.max(0, (zones[0]?.[0] || 0) - 50);
    if (debut) debut = texte.indexOf(" ", debut) + 1;
    fin = Math.min(texte.length, debut + taille);
  }
  const noeuds = [debut ? "… " : ""];
  let i = debut;
  for (const [a, b] of zones) {
    if (a < i || b > fin) continue;
    const mark = document.createElement("mark");
    mark.textContent = texte.slice(a, b);
    noeuds.push(texte.slice(i, a), mark);
    i = b;
  }
  noeuds.push(texte.slice(i, fin), fin < texte.length ? "…" : "");
  return noeuds;
}
