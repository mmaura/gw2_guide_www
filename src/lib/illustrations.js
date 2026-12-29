// Illustrations taken from the images of the source, reduced to WebP at build time.
import { existsSync, readdirSync } from "node:fs";
import path from "node:path";
import sharp from "sharp";
import { dimensions } from "./dimensions.js";

// Fixed proportions: the room is reserved before loading.
const FORMATS = {
  "banniere": { ratio: 2.6, widths: [440, 880] },
  "vignette": { ratio: 9 / 11, widths: [180, 360] },
  "mini": { ratio: 1, widths: [96] },
  "icone": { ratio: 1, widths: [32] },
  // Player markers, drawn by marks.js.
  "marque": { ratio: 1, widths: [72] },
  "contour": { ratio: 1, widths: [72] },
};
const variants = new Map();

export function illustration(source, format) {
  if (!source) return null;
  const { ratio, widths } = FORMATS[format];
  const urls = widths.map((l) => {
    const file = `${source.replace(/^fiches\//, "").replace(/\.\w+$/, "")}-${format}-${l}.webp`;
    variants.set(file, { source, width: l, height: Math.round(l / ratio), format });
    return `/illustrations/${file} ${l}w`;
  });
  return { src: urls[0].split(" ")[0], srcset: urls.join(", "), width: widths[0], height: Math.round(widths[0] / ratio) };
}

export const listVariants = () => [...variants];

export const produce = ({ source, width, height, format }, root) =>
  sharp(path.join(root, source))
    // Thumbnails show the head of the boss at the top; banners are cropped at the centre.
    .resize(width, height, { fit: "cover", position: format === "banniere" ? "centre" : "top" })
    .webp({ quality: 74 })
    .toBuffer();

// Choice of the images after their file name: no list of bosses.
export function images(root, folder) {
  const d = path.join(root, folder, "images");
  const names = existsSync(d) ? readdirSync(d).filter((f) => /\.(jpe?g|png)$/.test(f)).sort() : [];
  const firstMatch = (pattern, minWidth = 0) => {
    const n = names.find((f) => pattern.test(f) && (dimensions(path.join(d, f))?.[0] || 0) >= minWidth);
    return n && `${folder}/images/${n}`;
  };
  return {
    banner: firstMatch(/^banniere/) || null,
    place: firstMatch(/^capture/, 600) || null,
    portrait: firstMatch(/^portraits?-/) || null,
    cardImageOf: (name) => firstMatch(new RegExp(`^vignette-${name}\\.`)) || firstMatch(new RegExp(`^vignette-${name}-`)) || null,
  };
}
