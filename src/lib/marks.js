// Player markers and boon icons of the History page, taken from the icons of the guides.
// An image missing from the source is not an error: the page has a fallback.
import { existsSync, readdirSync } from "node:fs";
import path from "node:path";
import sharp from "sharp";
import { illustration } from "./illustrations.js";

const BOON_ICONS = { 740: "might", 725: "fury", 1187: "quickness", 30328: "alacrity", 717: "protection", 718: "regeneration", 726: "vigor", 719: "swiftness", 873: "resolution", 743: "aegis", 1122: "stability", 26980: "resistance" };

// Official event icons of the game, copied unmodified into public/icons (see NOTICE.md).
const ENEMY_ICONS = { boss: "/icons/event-boss.png", add: "/icons/event-swords.png" };

// { enemies: { boss, add }, professions: { herald: { solid, empty } }, boons: { 740: url } }. Files bear the English name, like Elite Insights.
export function marks(root) {
  const professions = {};
  // An elite specialization does not have the name of a profession: the order does not matter.
  for (const folder of ["icones/professions", "icones/specialisations"]) {
    const d = path.join(root, folder);
    for (const f of existsSync(d) ? readdirSync(d).filter((x) => x.endsWith(".png")).sort() : [])
      professions[f.slice(0, -4)] = { solid: illustration(`${folder}/${f}`, "marque").src, empty: illustration(`${folder}/${f}`, "contour").src };
  }
  const boons = {};
  for (const [id, name] of Object.entries(BOON_ICONS)) {
    const f = `icones/effets/${name}.png`;
    if (existsSync(path.join(root, f))) boons[id] = illustration(f, "icone").src;
  }
  return { professions, boons, enemies: ENEMY_ICONS };
}

const SIDE = 128;
// Draws the icon without its margins, uneven from one profession to another, or only the outline of its shape.
export async function produceMark(file, size, outline) {
  const rawInput = { raw: { width: SIDE, height: SIDE, channels: 4 } };
  const { data } = await sharp(file).resize(SIDE, SIDE, { fit: "contain", background: "#0000" }).ensureAlpha().raw().toBuffer({ resolveWithObject: true });
  // The drawing is coloured; the black halo around it is not part of it.
  const mask = Buffer.alloc(SIDE * SIDE);
  const sum = [0, 0, 0];
  for (let i = 0; i < mask.length; i++) {
    const [r, green, b, a] = data.subarray(4 * i, 4 * i + 4);
    if (a < 128 || Math.max(r, green, b) < 90) continue;
    mask[i] = 255;
    [r, green, b].forEach((x, k) => { sum[k] += x; });
  }
  const blur = async (m, sigma) => sharp(m, { raw: { width: SIDE, height: SIDE, channels: 1 } }).blur(sigma).extractChannel(0).raw().toBuffer();
  const solid = (await blur(mask, 4)).map((x) => (x > 70 ? 255 : 0));
  let [x0, y0, x1, y1] = [SIDE, SIDE, 0, 0];
  solid.forEach((x, i) => { if (x) { x0 = Math.min(x0, i % SIDE); x1 = Math.max(x1, i % SIDE); y0 = Math.min(y0, Math.floor(i / SIDE)); y1 = Math.max(y1, Math.floor(i / SIDE)); } });
  if (x1 < x0) [x0, y0, x1, y1] = [0, 0, SIDE - 1, SIDE - 1];
  const edge = await blur(Buffer.from(solid), 3);
  // The black halo stops at the shape: cropped, it would form a square.
  let image = Buffer.from(data);
  for (let i = 0; i < solid.length; i++) image[4 * i + 3] = Math.min(data[4 * i + 3], edge[i] * 2);
  if (outline) {
    const strongest = Math.max(...sum, 1);
    const tint = sum.map((x) => Math.round((x / strongest) * 235));
    image = Buffer.alloc(data.length);
    solid.forEach((x, i) => {
      // Dark background inside the shape: the number stays readable on the map.
      if (x) image.set(edge[i] < 235 ? [...tint, 255] : [11, 14, 20, 200], 4 * i);
    });
  }
  const side = Math.max(x1 - x0, y1 - y0) + 1;
  const [left, top] = [Math.floor((side - (x1 - x0 + 1)) / 2), Math.floor((side - (y1 - y0 + 1)) / 2)];
  const cropped = await sharp(image, rawInput).extract({ left: x0, top: y0, width: x1 - x0 + 1, height: y1 - y0 + 1 })
    .extend({ left, right: side - (x1 - x0 + 1) - left, top, bottom: side - (y1 - y0 + 1) - top, background: "#0000" }).png().toBuffer();
  return sharp(cropped).resize(size, size).webp({ quality: 85 }).toBuffer();
}
