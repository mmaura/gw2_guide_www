import { openSync, readSync, closeSync, fstatSync } from "node:fs";

// Largeur et hauteur d'un PNG ou d'un JPEG, pour réserver la place des images. null si inconnu.
export function dimensions(fichier) {
  const fd = openSync(fichier, "r");
  try {
    const b = Buffer.alloc(Math.min(fstatSync(fd).size, 262144));
    readSync(fd, b, 0, b.length, 0);
    if (b.length > 24 && b.readUInt32BE(0) === 0x89504e47) return [b.readUInt32BE(16), b.readUInt32BE(20)];
    if (b.length > 4 && b.readUInt16BE(0) === 0xffd8) {
      let i = 2;
      while (i + 9 < b.length && b[i] === 0xff) {
        const m = b[i + 1];
        if (m >= 0xc0 && m <= 0xcf && ![0xc4, 0xc8, 0xcc].includes(m)) return [b.readUInt16BE(i + 7), b.readUInt16BE(i + 5)];
        i += 2 + b.readUInt16BE(i + 2);
      }
    }
    return null;
  } finally {
    closeSync(fd);
  }
}
