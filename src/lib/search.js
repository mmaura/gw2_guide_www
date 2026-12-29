// Search in the browser, ignoring accents and case.
export const normalize = (s) =>
  s.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase().replaceAll("œ", "oe").replaceAll("æ", "ae").replaceAll("’", "'");

// All the words must be in the page; titles count more than the text.
export function search(index, input) {
  const terms = normalize(input).split(/\s+/).filter(Boolean);
  const results = [];
  for (const page of index) {
    page.n ??= { t: normalize(`${page.t} ${page.e || ""}`), s: page.s.map((s) => ({ t: normalize(s.t), x: normalize(s.x) })) };
    const found = new Set();
    let score = 0;
    for (const m of terms) if (page.n.t.includes(m)) { found.add(m); score += 20; }
    const sections = [];
    page.n.s.forEach((s, i) => {
      let points = 0;
      for (const m of terms) {
        const p = (s.t.includes(m) ? 5 : 0) + (s.x.includes(m) ? 1 : 0);
        if (p) { found.add(m); points += p + 3; }
      }
      if (points) sections.push([points, page.s[i]]);
    });
    if (found.size < terms.length) continue;
    sections.sort((a, b) => b[0] - a[0]);
    results.push({ page, score: score + (sections[0]?.[0] || 0), sections: sections.slice(0, 3).map((s) => s[1]) });
  }
  return { terms, results: results.sort((a, b) => b.score - a.score) };
}

// Returns nodes (text and <mark>); with "maxLength", an excerpt around the first word found.
export function highlight(text, terms, maxLength = 0) {
  let normalized = "";
  const positions = [];
  [...text].reduce((i, c) => {
    const n = normalize(c);
    for (let k = 0; k < n.length; k++) positions.push(i);
    normalized += n;
    return i + c.length;
  }, 0);
  positions.push(text.length);
  const zones = [];
  for (const m of terms)
    for (let i = normalized.indexOf(m); i >= 0; i = normalized.indexOf(m, i + m.length)) zones.push([positions[i], positions[i + m.length]]);
  zones.sort((a, b) => a[0] - b[0]);
  let start = 0;
  let end = text.length;
  if (maxLength && end > maxLength) {
    start = Math.max(0, (zones[0]?.[0] || 0) - 50);
    if (start) start = text.indexOf(" ", start) + 1;
    end = Math.min(text.length, start + maxLength);
  }
  const nodes = [start ? "… " : ""];
  let i = start;
  for (const [a, b] of zones) {
    if (a < i || b > end) continue;
    const mark = document.createElement("mark");
    mark.textContent = text.slice(a, b);
    nodes.push(text.slice(i, a), mark);
    i = b;
  }
  nodes.push(text.slice(i, end), end < text.length ? "…" : "");
  return nodes;
}
