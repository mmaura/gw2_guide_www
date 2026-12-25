// Mise en page des fiches déduite de leur structure, jamais du nom du boss.

// Une image du trash affichée jusqu'à cette largeur (px) reçoit son texte à côté. Au-delà,
// il resterait moins de la moitié d'une carte de 780 px : le texte va en dessous.
export const LARGEUR_MAX_A_COTE = 360;
const LARGEUR_MIN = 100; // en dessous, c'est une icône

const el = (tagName, properties, children) => ({ type: "element", tagName, properties, children });
const texte = (n) => (n.type === "text" ? n.value : (n.children || []).map(texte).join(""));
const vide = (n) => !n.tagName && !texte(n).trim();

// Paragraphe fait seulement d'images : les renvoie, sinon null.
function imagesSeules(n) {
  const contenu = n?.tagName === "p" ? n.children.filter((c) => !vide(c) && c.tagName !== "br") : n?.tagName === "img" ? [n] : [];
  return contenu.length && contenu.every((c) => c.tagName === "img" && c.properties.width >= LARGEUR_MIN) ? contenu : null;
}

// Dans la partie « Trash », met à côté d'une image les paragraphes et listes qui la suivent ou,
// à défaut, ceux qui la précèdent (elle passe alors à droite : l'ordre de lecture ne change pas).
export function texteACote(arbre) {
  const e = arbre.children;
  const debut = e.findIndex((n) => n.tagName === "h1" && /^trash/i.test(texte(n).trim()));
  if (debut < 0) return;
  for (let i = debut + 1; i < e.length && e[i].tagName !== "h1"; i++) {
    const images = imagesSeules(e[i]);
    if (!images) continue;
    if (images.length > 1 || images[0].properties.width > LARGEUR_MAX_A_COTE) continue;
    let fin = i + 1;
    while (fin < e.length && (vide(e[fin]) || (/^(p|ul|ol)$/.test(e[fin].tagName) && !imagesSeules(e[fin])))) fin++;
    const suite = e.slice(i + 1, fin);
    if (suite.every(vide)) {
      let d = i;
      while (d > debut + 1 && (vide(e[d - 1]) || (/^(p|ul|ol)$/.test(e[d - 1].tagName) && !imagesSeules(e[d - 1])))) d--;
      const avant = e.slice(d, i);
      if (avant.every(vide)) continue;
      e.splice(d, i - d + 1, el("div", { className: ["image-et-texte", "a-droite"] }, [el("div", {}, avant), images[0]]));
      i = d;
      continue;
    }
    e.splice(i, fin - i, el("div", { className: ["image-et-texte"] }, [images[0], el("div", {}, suite)]));
  }
}

// Retire la dernière section « Sources… » de l'arbre et la renvoie, sans la courte mention
// ArenaNet qu'elle contient : la mention complète est ajoutée par le bloc de crédits.
export function extraireSources(arbre) {
  const e = arbre.children;
  const i = e.findLastIndex((n) => /^h[1-6]$/.test(n.tagName));
  if (i < 0 || !/^sources/i.test(texte(e[i]).trim())) return null;
  const noeuds = e.splice(i);
  const alleger = (n) => {
    if (n.type === "text") n.value = n.value.replace(/Guild Wars 2, © ArenaNet, LLC\. Tous droits réservés\.\s*/, "");
    n.children?.forEach(alleger);
  };
  noeuds.forEach(alleger);
  return noeuds;
}

// Met en valeur la date de « à jour au 22 décembre 2026 » dans l'introduction, avant le premier titre.
export function marquerDate(arbre) {
  for (const n of arbre.children) {
    if (/^h[1-6]$/.test(n.tagName)) return false;
    if (n.tagName === "p" && marquer(n)) return true;
  }
  return false;
}
function marquer(n) {
  for (const [i, c] of n.children.entries()) {
    if (c.children && marquer(c)) return true;
    const m = c.type === "text" && c.value.match(/(?<=à jour (?:au|le) )\d{1,2}(?:er)?\s\p{L}+\s\d{4}/u);
    if (!m) continue;
    const t = (value) => ({ type: "text", value });
    n.children.splice(i, 1, t(c.value.slice(0, m.index)), el("span", { className: ["date-maj"] }, [t(m[0])]), t(c.value.slice(m.index + m[0].length)));
    return true;
  }
  return false;
}

// « Suivi de la fiche : [page de statut](statut.md). » : retire la phrase si elle termine son
// paragraphe et ne contient que ce lien. Une phrase rédigée autour du lien n'est pas touchée.
export function retirerSuivi(parent, lien) {
  const e = parent.children;
  const i = e.indexOf(lien);
  const avant = e[i - 1];
  const debut = avant?.type === "text" ? avant.value.match(/(?:^|(?<=[.!?])\s+)[^.!?]*:\s*$/) : null;
  if (!debut || !/^\s*\.?\s*$/.test(e.slice(i + 1).map(texte).join(""))) return false;
  avant.value = avant.value.slice(0, debut.index);
  e.splice(i);
  return true;
}
