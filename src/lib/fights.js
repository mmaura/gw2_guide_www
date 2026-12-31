// Computations of the History page, without display: addresses, texts, instants and positions.
// Format of the details: serveur/LISEZMOI.md.
import { localeOf } from "./i18n.js";
import { path, routes } from "../routes.js";

// French names of the game, in display order. The others keep their English name, after them.
// In English, every name is the one of Elite Insights, in the same order.
export const BOONS = new Map([
  [30328, "Alacrité"], [1187, "Célérité"], [1122, "Stabilité"], [717, "Protection"], [743, "Égide"], [26980, "Résistance"],
  [740, "Pouvoir"], [725, "Fureur"], [718, "Régénération"], [726, "Vigueur"], [719, "Rapidité"], [873, "Résolution"],
]);
export function sortBoons(boons, lang = "fr") {
  const locale = localeOf(lang);
  const order = [...BOONS.keys()];
  const rank = (b) => (order.indexOf(b.id) + order.length + 1) % (order.length + 1);
  return boons.map((b) => ({ ...b, name: (lang === "fr" && BOONS.get(b.id)) || b.name })).sort((a, b) => rank(a) - rank(b) || a.name.localeCompare(b.name, locale));
}

// Query parameters, by language (routes.js): the fight, or the page and result of the list. An unknown value is ignored.
const toId = (v) => (/^[1-9]\d{0,14}$/.test(v ?? "") ? Number(v) : null);
export function readUrl(search, lang = "fr") {
  localeOf(lang);
  const names = routes.history.params;
  const p = new URLSearchParams(search);
  const result = p.get(names.result[lang]);
  return { fight: toId(p.get(names.fight[lang])), page: Math.min(toId(p.get(names.page[lang])) ?? 1, 1e6), result: ["down", "try"].includes(result) ? result : "" };
}
export function writeUrl({ fight, page = 1, result = "" }, lang = "fr") {
  const address = path("history", lang);
  const names = routes.history.params;
  const p = new URLSearchParams(fight ? { [names.fight[lang]]: fight } : { ...(result && { [names.result[lang]]: result }), ...(page > 1 && { [names.page[lang]]: page }) });
  return `${address}${p.size ? `?${p}` : ""}`;
}

export function formatTime(ms) {
  const s = Math.floor(ms / 1000);
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;
}
// Numbers of one language.
export function numberFormats(lang) {
  const locale = localeOf(lang);
  const fixed = (decimals) => new Intl.NumberFormat(locale, { minimumFractionDigits: decimals, maximumFractionDigits: decimals });
  const [n0, n1, n2] = [0, 1, 2].map(fixed);
  const tick = new Intl.NumberFormat(locale, { maximumFractionDigits: 3 });
  // French puts a space before "%", English does not.
  const percent = lang === "fr" ? "\u00a0%" : "%";
  return {
    formatNumber: (v) => n0.format(v),
    formatShort: (v) => (v >= 1e6 ? `${n2.format(v / 1e6)}\u00a0M` : v >= 1e4 ? `${n0.format(v / 1e3)}\u00a0k` : n0.format(v)),
    formatBoon: (v, stackable) => (stackable ? n1.format(v) : `${n1.format(v)}${lang === "fr" ? " %" : "%"}`),
    writeTick: (v, unit = "") => `${v >= 1000 ? `${tick.format(v / 1000)}\u00a0k` : tick.format(v)}${unit === "%" ? percent : unit && `\u00a0${unit}`}`,
  };
}

// Round top of a scale, at least equal to v.
export function roundCeiling(v) {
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

export const stepIndex = (d, ms) => Math.min(Math.max(Math.floor(ms / d.step_ms), 0), Math.ceil(d.duration_ms / d.step_ms) - 1);
export const stepBounds = (d, i) => [i * d.step_ms, Math.min((i + 1) * d.step_ms, d.duration_ms)];
export const stepMiddle = (d, i) => { const [a, b] = stepBounds(d, i); return (a + b) / 2; };

// Histograms group enough server steps for each bar to stay visible.
const BAR_WIDTH = 2.5;
export function groupSize(d, width) {
  const n = Math.ceil(d.duration_ms / d.step_ms);
  const min = Math.ceil((n * BAR_WIDTH) / Math.max(width, 1));
  return [1, 2, 3, 5, 10, 15, 20, 30].find((k) => k >= min) ?? min;
}
export const widenSteps = (d, k) => ({ duration_ms: d.duration_ms, step_ms: d.step_ms * k });
// "isSum": quantities add up; otherwise they are averages, weighted by the duration of the steps.
export function groupSteps(d, series, k, isSum) {
  if (!series || k === 1) return series;
  const r = [];
  for (let i = 0; i < series.length; i += k) {
    let total = 0, duration = 0;
    for (let j = i; j < Math.min(i + k, series.length); j++) {
      const [a, b] = stepBounds(d, j);
      total += isSum ? series[j] : series[j] * (b - a);
      duration += b - a;
    }
    r.push(isSum ? total : total / duration);
  }
  return r;
}

// DPS of each bar: its damage divided by its duration, counted as one second at least. Only the last bar can be
// shorter: a few hits in the last 20 ms stay what they are, instead of being multiplied by 50.
const MIN_RATE_MS = 1000;
export const ratesPerSecond = (d, sums) => sums.map((v, i) => { const [a, b] = stepBounds(d, i); return (v * 1000) / Math.max(b - a, MIN_RATE_MS); });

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

// Sum of the checked targets. An unknown timeline stays unknown, unless the target received nothing.
export function sumTargets(quantities, chosen, n) {
  const l = quantities.filter((q, i) => q && chosen.has(i));
  const total = l.reduce((s, q) => s + q.total, 0);
  if (l.some((q) => !q.timeline)) return { total, timeline: null };
  const timeline = Array(n).fill(0);
  for (const q of l) q.timeline.forEach((v, i) => { timeline[i] += v; });
  return { total, timeline };
}

const isWithin = (intervals, ms) => intervals.some(([a, b]) => ms >= a && ms < b);
export function stateAt(actor, ms) {
  if (isWithin(actor.dead, ms)) return "mort";
  if (isWithin(actor.downed, ms)) return "a_terre";
  return isWithin(actor.absent, ms) ? "absent" : "debout";
}
// Position at the given time, between two samples. Before the first and after the last one, the nearest.
export function positionAt(actor, ms, stepMs) {
  const p = actor.positions;
  const last = p.length / 2 - 1;
  const k = Math.min(Math.max((ms - actor.start_ms) / stepMs, 0), last);
  const i = Math.floor(k), j = Math.min(i + 1, last), f = k - i;
  return [p[2 * i] + (p[2 * j] - p[2 * i]) * f, p[2 * i + 1] + (p[2 * j + 1] - p[2 * i + 1]) * f];
}
// A player and a boss stay visible until the end; another enemy, only while it is alive.
export const visibleAt = (actor, ms) => {
  const state = stateAt(actor, ms);
  if (actor.player !== null || actor.main) return state !== "absent" && ms >= actor.start_ms;
  return state === "debout" && ms >= actor.start_ms && ms <= actor.end_ms;
};
// Last known value of a series of [instant, value].
export const valueAt = (series, ms) => series?.findLast(([t]) => t <= ms)?.[1] ?? series?.[0]?.[1] ?? null;

// Title of a fight. "guide": { name, en, instance, mission } of the guide page, or nothing. The page of a strike
// mission bears the name of the mission: the boss then comes from the log, unless it is the same name.
// In English: the English name of the guide, otherwise the one of the log; the instance, only known in French, is not shown.
export function fightTitle(fight, guide, lang = "fr") {
  localeOf(lang);
  if (!guide) return { boss: fight.boss_name, instance: "" };
  if (lang !== "fr") {
    const isBoss = !guide.mission || [guide.name, guide.en].includes(fight.boss_name);
    return { boss: (isBoss && guide.en) || fight.boss_name, instance: "" };
  }
  if (guide.mission) return [guide.name, guide.en].includes(fight.boss_name) ? { boss: guide.name, instance: "" } : { boss: fight.boss_name, instance: guide.name };
  return { boss: guide.name, instance: guide.instance };
}
export const joinTitle = ({ boss, instance }) => (instance ? `${boss} - ${instance}` : boss);

export const MIN_WIDTH = 600; // game units
const TILE_SIZES = [100, 300, 600, 1200, 2400, 4800, 9600];
export const tileSize = (width) => TILE_SIZES.find((c) => width / c <= 9) ?? TILE_SIZES.at(-1);

// Whole map: the Elite Insights plan, enlarged if a player or a boss leaves it. Square [x, y, side], in plan pixels.
export function wholeMap({ actors, width, height, pixels_per_unit: u }) {
  let [x0, y0, x1, y1] = [0, 0, width, height];
  for (const { positions: p } of actors.filter((a) => a.player !== null || a.main))
    for (let i = 0; i < p.length; i += 2) {
      x0 = Math.min(x0, p[i]); x1 = Math.max(x1, p[i]);
      y0 = Math.min(y0, p[i + 1]); y1 = Math.max(y1, p[i + 1]);
    }
  const side = Math.max(x1 - x0, y1 - y0, MIN_WIDTH * u);
  return [(x0 + x1 - side) / 2, (y0 + y1 - side) / 2, side];
}

// Automatic frame. At each sample it contains:
// - the living players, downed ones included; a dead one no longer counts;
// - the enemies during 5 s after they appear, wherever they are;
// - then, those within 1,500 units of a living player.
// It is widened to what happens 2 s before and after, then averaged over the same duration: it opens before
// the event, moves smoothly, and never loses what it must contain. It depends only on the instant.
// "byHolds": instead of moving, it stays still for 10 s (reduced motion requested by the system).
const APPEARANCE = 5000, NEAR = 1500, MOMENTUM = 2000, HOLD = 10_000, MARGIN = 0.12;
export function autoFrame(r, duration, byHolds = false) {
  const u = r.pixels_per_unit;
  const n = Math.floor(duration / r.step_ms) + 1;
  const players = r.actors.filter((a) => a.player !== null);
  const enemies = r.actors.filter((a) => a.player === null);
  const rawFrames = [];
  for (let k = 0; k < n; k++) {
    const t = k * r.step_ms;
    const alive = players.filter((a) => visibleAt(a, t) && stateAt(a, t) !== "mort").map((a) => positionAt(a, t, r.step_ms));
    const seenEnemies = enemies.filter((a) => visibleAt(a, t) && stateAt(a, t) !== "mort").map((a) => [a, positionAt(a, t, r.step_ms)])
      .filter(([a, [x, y]]) => t - a.start_ms < APPEARANCE || alive.some(([p, q]) => Math.hypot(p - x, q - y) < NEAR * u)).map(([, p]) => p);
    const points = [...alive, ...seenEnemies];
    // Nobody left: the previous frame stays.
    rawFrames.push(points.length ? [Math.min(...points.map((p) => p[0])), Math.min(...points.map((p) => p[1])), Math.max(...points.map((p) => p[0])), Math.max(...points.map((p) => p[1]))] : rawFrames.at(-1));
  }
  const first = rawFrames.find(Boolean);
  if (!first) return () => wholeMap(r);
  for (let k = 0; k < n && !rawFrames[k]; k++) rawFrames[k] = first;

  const union = (a, b) => {
    const c = [...rawFrames[a]];
    for (let k = a + 1; k <= b; k++) for (let i = 0; i < 4; i++) c[i] = i < 2 ? Math.min(c[i], rawFrames[k][i]) : Math.max(c[i], rawFrames[k][i]);
    return c;
  };
  const momentum = Math.max(1, Math.round(MOMENTUM / r.step_ms)), perHold = Math.max(1, Math.round(HOLD / r.step_ms));
  let frames;
  if (byHolds) frames = rawFrames.map((_, k) => { const a = Math.floor(k / perHold) * perHold; return k === a ? union(a, Math.min(n - 1, a + perHold)) : null; }).map((c, k, l) => c ?? l[Math.floor(k / perHold) * perHold]);
  else {
    // One sample more than the average: nothing leaves the frame, even between two samples.
    const widened = rawFrames.map((_, k) => union(Math.max(0, k - momentum - 1), Math.min(n - 1, k + momentum + 1)));
    frames = widened.map((_, k) => {
      const l = widened.slice(Math.max(0, k - momentum), k + momentum + 1);
      return [0, 1, 2, 3].map((i) => l.reduce((s, c) => s + c[i], 0) / l.length);
    });
  }
  const [, , max] = wholeMap(r);
  return (ms) => {
    const k = Math.min(Math.max(ms / r.step_ms, 0), n - 1), i = Math.floor(k), f = byHolds ? 0 : k - i;
    const [x0, y0, x1, y1] = frames[i].map((v, j) => v + (frames[Math.min(i + 1, n - 1)][j] - v) * f);
    const side = Math.min(Math.max(Math.max(x1 - x0, y1 - y0) * (1 + 2 * MARGIN) + 100 * u, MIN_WIDTH * u), max);
    return [(x0 + x1 - side) / 2, (y0 + y1 - side) / 2, side];
  };
}
// Keeps the frame between 600 units and the whole map, without leaving it. The wanted centre is kept if possible.
export function clampView([x, y, side], whole, u) {
  const [ex, ey, max] = whole;
  const c = Math.min(Math.max(side, MIN_WIDTH * u), max);
  const clampAxis = (v, e) => Math.min(Math.max(v + (side - c) / 2, e), e + max - c);
  return [clampAxis(x, ex), clampAxis(y, ey), c];
}
