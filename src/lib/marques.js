// Repères des joueurs et icônes des boons de la page Historique, tirés des icônes des guides.
// Une image absente de la source n'est pas une erreur : la page a un repli.
import { existsSync, readdirSync } from "node:fs";
import path from "node:path";
import sharp from "sharp";
import { illustration } from "./illustrations.js";

const EFFETS = { 740: "might", 725: "fury", 1187: "quickness", 30328: "alacrity", 717: "protection", 718: "regeneration", 726: "vigor", 719: "swiftness", 873: "resolution", 743: "aegis", 1122: "stability", 26980: "resistance" };

// Official event icons of the game, copied unmodified into public/icons (see NOTICE.md).
const ENEMY_ICONS = { boss: "/icons/event-boss.png", add: "/icons/event-swords.png" };

// { enemies: { boss, add }, metiers: { herald: { plein, vide } }, boons: { 740: adresse } }. Les fichiers portent le nom anglais, comme Elite Insights.
export function marques(racine) {
  const metiers = {};
  // Une spécialisation d'élite n'a pas le nom d'une profession : l'ordre ne compte pas.
  for (const dossier of ["icones/professions", "icones/specialisations"]) {
    const d = path.join(racine, dossier);
    for (const f of existsSync(d) ? readdirSync(d).filter((x) => x.endsWith(".png")).sort() : [])
      metiers[f.slice(0, -4)] = { plein: illustration(`${dossier}/${f}`, "marque").src, vide: illustration(`${dossier}/${f}`, "contour").src };
  }
  const boons = {};
  for (const [id, nom] of Object.entries(EFFETS)) {
    const f = `icones/effets/${nom}.png`;
    if (existsSync(path.join(racine, f))) boons[id] = illustration(f, "icone").src;
  }
  return { metiers, boons, enemies: ENEMY_ICONS };
}

const COTE = 128;
// Dessine l'icône sans ses marges, inégales d'un métier à l'autre, ou seulement le contour de sa silhouette.
export async function produireMarque(fichier, taille, contour) {
  const brut = { raw: { width: COTE, height: COTE, channels: 4 } };
  const { data } = await sharp(fichier).resize(COTE, COTE, { fit: "contain", background: "#0000" }).ensureAlpha().raw().toBuffer({ resolveWithObject: true });
  // Le dessin est coloré ; le halo noir qui l'entoure n'en fait pas partie.
  const masque = Buffer.alloc(COTE * COTE);
  const somme = [0, 0, 0];
  for (let i = 0; i < masque.length; i++) {
    const [r, v, b, a] = data.subarray(4 * i, 4 * i + 4);
    if (a < 128 || Math.max(r, v, b) < 90) continue;
    masque[i] = 255;
    [r, v, b].forEach((x, k) => { somme[k] += x; });
  }
  const flouter = async (m, sigma) => sharp(m, { raw: { width: COTE, height: COTE, channels: 1 } }).blur(sigma).extractChannel(0).raw().toBuffer();
  const plein = (await flouter(masque, 4)).map((x) => (x > 70 ? 255 : 0));
  let [x0, y0, x1, y1] = [COTE, COTE, 0, 0];
  plein.forEach((x, i) => { if (x) { x0 = Math.min(x0, i % COTE); x1 = Math.max(x1, i % COTE); y0 = Math.min(y0, Math.floor(i / COTE)); y1 = Math.max(y1, Math.floor(i / COTE)); } });
  if (x1 < x0) [x0, y0, x1, y1] = [0, 0, COTE - 1, COTE - 1];
  const bord = await flouter(Buffer.from(plein), 3);
  // Le halo noir s'arrête à la silhouette : recadré, il formerait un carré.
  let image = Buffer.from(data);
  for (let i = 0; i < plein.length; i++) image[4 * i + 3] = Math.min(data[4 * i + 3], bord[i] * 2);
  if (contour) {
    const fort = Math.max(...somme, 1);
    const teinte = somme.map((x) => Math.round((x / fort) * 235));
    image = Buffer.alloc(data.length);
    plein.forEach((x, i) => {
      // Fond sombre dans la silhouette : le numéro reste lisible sur le plan.
      if (x) image.set(bord[i] < 235 ? [...teinte, 255] : [11, 14, 20, 200], 4 * i);
    });
  }
  const cote = Math.max(x1 - x0, y1 - y0) + 1;
  const [g, h] = [Math.floor((cote - (x1 - x0 + 1)) / 2), Math.floor((cote - (y1 - y0 + 1)) / 2)];
  const decoupe = await sharp(image, brut).extract({ left: x0, top: y0, width: x1 - x0 + 1, height: y1 - y0 + 1 })
    .extend({ left: g, right: cote - (x1 - x0 + 1) - g, top: h, bottom: cote - (y1 - y0 + 1) - h, background: "#0000" }).png().toBuffer();
  return sharp(decoupe).resize(taille, taille).webp({ quality: 85 }).toBuffer();
}
