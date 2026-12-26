// Calculs de la page Historique, sans affichage : adresses, textes, instants et positions.
// Format des détails : serveur/LISEZMOI.md.

// Noms du jeu en français, dans l'ordre d'affichage. Les autres gardent leur nom anglais, à la suite.
export const BOONS = new Map([
  [30328, "Alacrité"], [1187, "Célérité"], [1122, "Stabilité"], [717, "Protection"], [743, "Égide"], [26980, "Résistance"],
  [740, "Pouvoir"], [725, "Fureur"], [718, "Régénération"], [726, "Vigueur"], [719, "Rapidité"], [873, "Résolution"],
]);
export function rangerBoons(boons) {
  const ordre = [...BOONS.keys()];
  const rang = (b) => (ordre.indexOf(b.id) + ordre.length + 1) % (ordre.length + 1);
  return boons.map((b) => ({ ...b, name: BOONS.get(b.id) ?? b.name })).sort((a, b) => rang(a) - rang(b) || a.name.localeCompare(b.name));
}

// Query parameters, in French: combat, or page and resultat for the list. An unknown value is ignored.
const entier = (v) => (/^[1-9]\d{0,14}$/.test(v ?? "") ? Number(v) : null);
export function lireAdresse(recherche) {
  const p = new URLSearchParams(recherche);
  const result = p.get("resultat");
  return { combat: entier(p.get("combat")), page: Math.min(entier(p.get("page")) ?? 1, 1e6), result: ["down", "try"].includes(result) ? result : "" };
}
export function ecrireAdresse({ combat, page = 1, result = "" }) {
  const p = new URLSearchParams(combat ? { combat } : { ...(result && { resultat: result }), ...(page > 1 && { page }) });
  return `/historique/${p.size ? `?${p}` : ""}`;
}

export function temps(ms) {
  const s = Math.floor(ms / 1000);
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;
}
const LOCALE = "fr-FR";
const nombre = (decimales) => new Intl.NumberFormat(LOCALE, { minimumFractionDigits: decimales, maximumFractionDigits: decimales });
const [N0, N1, N2] = [0, 1, 2].map(nombre);
export const ecrireNombre = (v) => N0.format(v);
export const ecrireCourt = (v) => (v >= 1e6 ? `${N2.format(v / 1e6)}\u00a0M` : v >= 1e4 ? `${N0.format(v / 1e3)}\u00a0k` : N0.format(v));
export const ecrireBoon = (v, cumulable) => (cumulable ? N1.format(v) : `${N1.format(v)} %`);

// Haut d'échelle rond, au moins égal à v.
export function plafond(v) {
  if (!(v > 0)) return 1;
  const p = 10 ** Math.floor(Math.log10(v));
  return [1, 2, 2.5, 5, 10].map((x) => x * p).find((x) => x >= v * (1 - 1e-9));
}

// Horizontal grid of a chart going from 0 to max: { minor, major }, with major = 2 × minor, or null without data.
// The preferred major step is kept while it gives at least one major line and at most MAX_LINES lines;
// otherwise the smallest round step (1, 2 or 5 × 10^n) that fits.
const MAX_LINES = 10;
export function gridStep(max, preferred) {
  if (!(max > 0)) return null;
  const fits = (major) => max / (major / 2) <= MAX_LINES * (1 + 1e-9);
  if (preferred <= max && fits(preferred)) return { minor: preferred / 2, major: preferred };
  const exponent = Math.floor(Math.log10(max)) - 1;
  // Dividing by a power of ten keeps small steps exact: 2 / 10, not 2 × 0.1.
  const scale = (x, e) => (e < 0 ? x / 10 ** -e : x * 10 ** e);
  const major = [exponent, exponent + 1].flatMap((e) => [1, 2, 5].map((x) => scale(x, e))).find(fits);
  return { minor: major / 2, major };
}
// Lines above 0, bottom to top: [{ value, major }].
export function gridLines(max, step) {
  if (!step) return [];
  const count = Math.floor(max / step.minor + 1e-9);
  return Array.from({ length: count }, (_, i) => ({ value: Number(((i + 1) * step.minor).toPrecision(12)), major: i % 2 === 1 }));
}
const TICK = new Intl.NumberFormat(LOCALE, { maximumFractionDigits: 3 });
export const writeTick = (v, unit = "") => `${v >= 1000 ? `${TICK.format(v / 1000)}\u00a0k` : TICK.format(v)}${unit && `\u00a0${unit}`}`;

export const tranche = (d, ms) => Math.min(Math.max(Math.floor(ms / d.step_ms), 0), Math.ceil(d.duration_ms / d.step_ms) - 1);
export const bornes = (d, i) => [i * d.step_ms, Math.min((i + 1) * d.step_ms, d.duration_ms)];
export const milieu = (d, i) => { const [a, b] = bornes(d, i); return (a + b) / 2; };

// Les histogrammes regroupent assez de tranches du serveur pour que chaque barre reste visible.
const LARGEUR_BARRE = 2.5;
export function regroupement(d, largeur) {
  const n = Math.ceil(d.duration_ms / d.step_ms);
  const min = Math.ceil((n * LARGEUR_BARRE) / Math.max(largeur, 1));
  return [1, 2, 3, 5, 10, 15, 20, 30].find((k) => k >= min) ?? min;
}
export const elargir = (d, k) => ({ duration_ms: d.duration_ms, step_ms: d.step_ms * k });
// « somme » : des quantités s'ajoutent ; sinon ce sont des moyennes, pesées par la durée des tranches.
export function regrouper(d, suite, k, somme) {
  if (!suite || k === 1) return suite;
  const r = [];
  for (let i = 0; i < suite.length; i += k) {
    let total = 0, duree = 0;
    for (let j = i; j < Math.min(i + k, suite.length); j++) {
      const [a, b] = bornes(d, j);
      total += somme ? suite[j] : suite[j] * (b - a);
      duree += b - a;
    }
    r.push(somme ? total : total / duree);
  }
  return r;
}

// DPS of each bar: its damage divided by its duration, counted as one second at least. Only the last bar can be
// shorter: a few hits in the last 20 ms stay what they are, instead of being multiplied by 50.
const MIN_RATE_MS = 1000;
export const ratesPerSecond = (d, sums) => sums.map((v, i) => { const [a, b] = bornes(d, i); return (v * 1000) / Math.max(b - a, MIN_RATE_MS); });

// Square root scale from 0 to max, as a share of the chart height: bursts stay visible without flattening the rest.
export const sqrtHeight = (v, max) => (max > 0 && v > 0 ? Math.sqrt(Math.min(v / max, 1)) : 0);
// Round values (1, 2 or 5 × 10^n) to label on that scale, top to bottom. The top is kept for the maximum itself,
// and TICK_GAP leaves room for the text between two labels; no label sits on the zero line (MIN_TICK).
const TICK_GAP = 0.22, MIN_TICK = 0.15;
export function sqrtTicks(max) {
  if (!(max > 0)) return [];
  const ticks = [];
  let above = 1;
  for (let e = Math.floor(Math.log10(max)); e >= 0; e--)
    for (const x of [5, 2, 1]) {
      const value = x * 10 ** e, height = sqrtHeight(value, max);
      if (value > max || above - height < TICK_GAP || height < MIN_TICK) continue;
      ticks.push(value);
      above = height;
    }
  return ticks;
}

// Somme des cibles cochées. Une évolution inconnue le reste, sauf si la cible n'a rien reçu.
export function sommer(quantites, choix, n) {
  const l = quantites.filter((q, i) => q && choix.has(i));
  const total = l.reduce((s, q) => s + q.total, 0);
  if (l.some((q) => !q.timeline)) return { total, timeline: null };
  const timeline = Array(n).fill(0);
  for (const q of l) q.timeline.forEach((v, i) => { timeline[i] += v; });
  return { total, timeline };
}

const dedans = (intervalles, ms) => intervalles.some(([a, b]) => ms >= a && ms < b);
export function etatA(acteur, ms) {
  if (dedans(acteur.dead, ms)) return "mort";
  if (dedans(acteur.downed, ms)) return "a_terre";
  return dedans(acteur.absent, ms) ? "absent" : "debout";
}
// Position au temps donné, entre deux relevés. Avant le premier et après le dernier, la plus proche.
export function positionA(acteur, ms, pas) {
  const p = acteur.positions;
  const dernier = p.length / 2 - 1;
  const k = Math.min(Math.max((ms - acteur.start_ms) / pas, 0), dernier);
  const i = Math.floor(k), j = Math.min(i + 1, dernier), f = k - i;
  return [p[2 * i] + (p[2 * j] - p[2 * i]) * f, p[2 * i + 1] + (p[2 * j + 1] - p[2 * i + 1]) * f];
}
// Un joueur et un boss restent visibles jusqu'au bout ; un autre ennemi, seulement tant qu'il est en vie.
export const visibleA = (acteur, ms) => {
  const etat = etatA(acteur, ms);
  if (acteur.player !== null || acteur.main) return etat !== "absent" && ms >= acteur.start_ms;
  return etat === "debout" && ms >= acteur.start_ms && ms <= acteur.end_ms;
};
// Dernière valeur connue d'une suite [instant, valeur].
export const valeurA = (suite, ms) => suite?.findLast(([t]) => t <= ms)?.[1] ?? suite?.[0]?.[1] ?? null;

// Titre d'un combat. « guide » : { nom, en, instance, mission } de la fiche, ou rien. La fiche d'une mission
// d'attaque porte le nom de la mission : le boss vient alors du log, sauf si c'est le même nom.
export function intituler(combat, guide) {
  if (!guide) return { boss: combat.boss_name, instance: "" };
  if (guide.mission) return [guide.nom, guide.en].includes(combat.boss_name) ? { boss: guide.nom, instance: "" } : { boss: combat.boss_name, instance: guide.nom };
  return { boss: guide.nom, instance: guide.instance };
}
export const joindre = ({ boss, instance }) => (instance ? `${boss} - ${instance}` : boss);

export const LARGEUR_MIN = 600; // unités du jeu
const CARREAUX = [100, 300, 600, 1200, 2400, 4800, 9600];
export const carreau = (largeur) => CARREAUX.find((c) => largeur / c <= 9) ?? CARREAUX.at(-1);

// Toute la carte : le plan d'Elite Insights, agrandi si un joueur ou un boss en sort. Carré [x, y, côté], en pixels du plan.
export function carteEntiere({ actors, width, height, pixels_per_unit: u }) {
  let [x0, y0, x1, y1] = [0, 0, width, height];
  for (const { positions: p } of actors.filter((a) => a.player !== null || a.main))
    for (let i = 0; i < p.length; i += 2) {
      x0 = Math.min(x0, p[i]); x1 = Math.max(x1, p[i]);
      y0 = Math.min(y0, p[i + 1]); y1 = Math.max(y1, p[i + 1]);
    }
  const cote = Math.max(x1 - x0, y1 - y0, LARGEUR_MIN * u);
  return [(x0 + x1 - cote) / 2, (y0 + y1 - cote) / 2, cote];
}

// Cadre automatique. À chaque relevé il contient :
// - les joueurs vivants, à terre compris ; un mort ne compte plus ;
// - les ennemis pendant 5 s après leur apparition, où qu'ils soient ;
// - ensuite, ceux à moins de 1 500 unités d'un joueur vivant.
// Il est élargi à ce qui arrive 2 s avant et après, puis moyenné sur la même durée : il s'ouvre avant
// l'événement, bouge doucement, et ne perd jamais ce qu'il doit contenir. Il ne dépend que de l'instant.
// « paliers » : au lieu de bouger, il reste fixe pendant 10 s (mouvement réduit demandé par le système).
const APPARITION = 5000, PROCHE = 1500, ELAN = 2000, PALIER = 10_000, MARGE = 0.12;
export function cadrerAuto(r, duree, paliers = false) {
  const u = r.pixels_per_unit;
  const n = Math.floor(duree / r.step_ms) + 1;
  const joueurs = r.actors.filter((a) => a.player !== null);
  const ennemis = r.actors.filter((a) => a.player === null);
  const bruts = [];
  for (let k = 0; k < n; k++) {
    const t = k * r.step_ms;
    const vivants = joueurs.filter((a) => visibleA(a, t) && etatA(a, t) !== "mort").map((a) => positionA(a, t, r.step_ms));
    const vus = ennemis.filter((a) => visibleA(a, t) && etatA(a, t) !== "mort").map((a) => [a, positionA(a, t, r.step_ms)])
      .filter(([a, [x, y]]) => t - a.start_ms < APPARITION || vivants.some(([p, q]) => Math.hypot(p - x, q - y) < PROCHE * u)).map(([, p]) => p);
    const points = [...vivants, ...vus];
    // Plus personne : le cadre précédent reste.
    bruts.push(points.length ? [Math.min(...points.map((p) => p[0])), Math.min(...points.map((p) => p[1])), Math.max(...points.map((p) => p[0])), Math.max(...points.map((p) => p[1]))] : bruts.at(-1));
  }
  const premier = bruts.find(Boolean);
  if (!premier) return () => carteEntiere(r);
  for (let k = 0; k < n && !bruts[k]; k++) bruts[k] = premier;

  const reunir = (a, b) => {
    const c = [...bruts[a]];
    for (let k = a + 1; k <= b; k++) for (let i = 0; i < 4; i++) c[i] = i < 2 ? Math.min(c[i], bruts[k][i]) : Math.max(c[i], bruts[k][i]);
    return c;
  };
  const elan = Math.max(1, Math.round(ELAN / r.step_ms)), parPalier = Math.max(1, Math.round(PALIER / r.step_ms));
  let cadres;
  if (paliers) cadres = bruts.map((_, k) => { const a = Math.floor(k / parPalier) * parPalier; return k === a ? reunir(a, Math.min(n - 1, a + parPalier)) : null; }).map((c, k, l) => c ?? l[Math.floor(k / parPalier) * parPalier]);
  else {
    // Un relevé de plus que la moyenne : rien ne sort du cadre, même entre deux relevés.
    const larges = bruts.map((_, k) => reunir(Math.max(0, k - elan - 1), Math.min(n - 1, k + elan + 1)));
    cadres = larges.map((_, k) => {
      const l = larges.slice(Math.max(0, k - elan), k + elan + 1);
      return [0, 1, 2, 3].map((i) => l.reduce((s, c) => s + c[i], 0) / l.length);
    });
  }
  const [, , max] = carteEntiere(r);
  return (ms) => {
    const k = Math.min(Math.max(ms / r.step_ms, 0), n - 1), i = Math.floor(k), f = paliers ? 0 : k - i;
    const [x0, y0, x1, y1] = cadres[i].map((v, j) => v + (cadres[Math.min(i + 1, n - 1)][j] - v) * f);
    const cote = Math.min(Math.max(Math.max(x1 - x0, y1 - y0) * (1 + 2 * MARGE) + 100 * u, LARGEUR_MIN * u), max);
    return [(x0 + x1 - cote) / 2, (y0 + y1 - cote) / 2, cote];
  };
}
// Garde le cadre entre 600 unités et toute la carte, sans en sortir. Le centre voulu est conservé si possible.
export function borner([x, y, cote], entiere, u) {
  const [ex, ey, max] = entiere;
  const c = Math.min(Math.max(cote, LARGEUR_MIN * u), max);
  const serrer = (v, e) => Math.min(Math.max(v + (cote - c) / 2, e), e + max - c);
  return [serrer(x, ex), serrer(y, ey), c];
}
