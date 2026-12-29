// Layout of the guides deduced from their structure, never from the boss name.

// A trash image shown up to this width (px) gets its text beside it. Beyond,
// less than half of a 780 px card would be left: the text goes below.
export const MAX_SIDE_WIDTH = 360;
const MIN_WIDTH = 100; // below this, it is an icon

const createNode = (tagName, properties, children) => ({ type: "element", tagName, properties, children });
const textOf = (n) => (n.type === "text" ? n.value : (n.children || []).map(textOf).join(""));
const isBlank = (n) => !n.tagName && !textOf(n).trim();

// Paragraph made only of images: returns them, otherwise null.
function loneImages(n) {
  const content = n?.tagName === "p" ? n.children.filter((c) => !isBlank(c) && c.tagName !== "br") : n?.tagName === "img" ? [n] : [];
  return content.length && content.every((c) => c.tagName === "img" && c.properties.width >= MIN_WIDTH) ? content : null;
}

// In the "Trash" part, puts beside an image the paragraphs and lists that follow it or,
// failing that, those that precede it (it then goes to the right: the reading order does not change).
export function placeTextBeside(tree) {
  const e = tree.children;
  const start = e.findIndex((n) => n.tagName === "h1" && /^trash/i.test(textOf(n).trim()));
  if (start < 0) return;
  for (let i = start + 1; i < e.length && e[i].tagName !== "h1"; i++) {
    const images = loneImages(e[i]);
    if (!images) continue;
    if (images.length > 1 || images[0].properties.width > MAX_SIDE_WIDTH) continue;
    let end = i + 1;
    while (end < e.length && (isBlank(e[end]) || (/^(p|ul|ol)$/.test(e[end].tagName) && !loneImages(e[end])))) end++;
    const following = e.slice(i + 1, end);
    if (following.every(isBlank)) {
      let d = i;
      while (d > start + 1 && (isBlank(e[d - 1]) || (/^(p|ul|ol)$/.test(e[d - 1].tagName) && !loneImages(e[d - 1])))) d--;
      const preceding = e.slice(d, i);
      if (preceding.every(isBlank)) continue;
      e.splice(d, i - d + 1, createNode("div", { className: ["image-and-text", "align-right"] }, [createNode("div", {}, preceding), images[0]]));
      i = d;
      continue;
    }
    e.splice(i, end - i, createNode("div", { className: ["image-and-text"] }, [images[0], createNode("div", {}, following)]));
  }
}

// Removes the last "Sources…" section from the tree and returns it, without the short ArenaNet
// notice it contains: the full notice is added by the credits block.
export function extractSources(tree) {
  const e = tree.children;
  const i = e.findLastIndex((n) => /^h[1-6]$/.test(n.tagName));
  if (i < 0 || !/^sources/i.test(textOf(e[i]).trim())) return null;
  const nodes = e.splice(i);
  const lighten = (n) => {
    if (n.type === "text") n.value = n.value.replace(/Guild Wars 2, © ArenaNet, LLC\. Tous droits réservés\.\s*/, "");
    n.children?.forEach(lighten);
  };
  nodes.forEach(lighten);
  return nodes;
}

// Highlights the date the guide is up to date on (the regular expression below) in the introduction, before the first heading.
export function markDate(tree) {
  for (const n of tree.children) {
    if (/^h[1-6]$/.test(n.tagName)) return false;
    if (n.tagName === "p" && markIn(n)) return true;
  }
  return false;
}
function markIn(n) {
  for (const [i, c] of n.children.entries()) {
    if (c.children && markIn(c)) return true;
    const m = c.type === "text" && c.value.match(/(?<=à jour (?:au|le) )\d{1,2}(?:er)?\s\p{L}+\s\d{4}/u);
    if (!m) continue;
    const t = (value) => ({ type: "text", value });
    n.children.splice(i, 1, t(c.value.slice(0, m.index)), createNode("span", { className: ["updated-on"] }, [t(m[0])]), t(c.value.slice(m.index + m[0].length)));
    return true;
  }
  return false;
}

// The tracking sentence of a guide (a colon, then a lone link to statut.md): removes it if it ends its
// paragraph and only contains this link. A sentence written around the link is left alone.
export function removeTrackingLine(parent, link) {
  const e = parent.children;
  const i = e.indexOf(link);
  const preceding = e[i - 1];
  const start = preceding?.type === "text" ? preceding.value.match(/(?:^|(?<=[.!?])\s+)[^.!?]*:\s*$/) : null;
  if (!start || !/^\s*\.?\s*$/.test(e.slice(i + 1).map(textOf).join(""))) return false;
  preceding.value = preceding.value.slice(0, start.index);
  e.splice(i);
  return true;
}
