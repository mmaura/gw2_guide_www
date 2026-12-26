// Illustrations tirées des images de la source, réduites en WebP à la génération.
import { existsSync, readdirSync } from "node:fs";
import path from "node:path";
import sharp from "sharp";
import { dimensions } from "./dimensions.js";

// Proportions fixes : la place est réservée avant le chargement.
const FORMATS = {
  banniere: { ratio: 2.6, largeurs: [440, 880] },
  vignette: { ratio: 9 / 11, largeurs: [180, 360] },
  mini: { ratio: 1, largeurs: [96] },
  icone: { ratio: 1, largeurs: [32] },
  // Repères des joueurs, dessinés par marques.js.
  marque: { ratio: 1, largeurs: [72] },
  contour: { ratio: 1, largeurs: [72] },
};
const variantes = new Map();

export function illustration(source, format) {
  if (!source) return null;
  const { ratio, largeurs } = FORMATS[format];
  const adresses = largeurs.map((l) => {
    const chemin = `${source.replace(/^fiches\//, "").replace(/\.\w+$/, "")}-${format}-${l}.webp`;
    variantes.set(chemin, { source, largeur: l, hauteur: Math.round(l / ratio), format });
    return `/illustrations/${chemin} ${l}w`;
  });
  return { src: adresses[0].split(" ")[0], srcset: adresses.join(", "), largeur: largeurs[0], hauteur: Math.round(largeurs[0] / ratio) };
}

export const listeVariantes = () => [...variantes];

export const produire = ({ source, largeur, hauteur, format }, racine) =>
  sharp(path.join(racine, source))
    // Les vignettes montrent la tête du boss en haut ; les bannières sont recadrées au centre.
    .resize(largeur, hauteur, { fit: "cover", position: format === "banniere" ? "centre" : "top" })
    .webp({ quality: 74 })
    .toBuffer();

// Choix des images d'après leur nom de fichier : aucune liste de boss.
export function images(racine, dossier) {
  const d = path.join(racine, dossier, "images");
  const noms = existsSync(d) ? readdirSync(d).filter((f) => /\.(jpe?g|png)$/.test(f)).sort() : [];
  const premier = (motif, largeurMin = 0) => {
    const n = noms.find((f) => motif.test(f) && (dimensions(path.join(d, f))?.[0] || 0) >= largeurMin);
    return n && `${dossier}/images/${n}`;
  };
  return {
    banniere: premier(/^banniere/) || null,
    lieu: premier(/^capture/, 600) || null,
    portrait: premier(/^portraits?-/) || null,
    vignetteDe: (nom) => premier(new RegExp(`^vignette-${nom}\\.`)) || premier(new RegExp(`^vignette-${nom}-`)) || null,
  };
}
