import assert from "node:assert/strict";
import { test } from "node:test";
import { borner, bornes, cadrerAuto, carreau, carteEntiere, intituler, joindre, ecrireAdresse, etatA, gridLines, gridStep, lireAdresse, plafond, positionA, milieu, rangerBoons, ratesPerSecond, regroupement, regrouper, sommer, sqrtHeight, sqrtTicks, temps, tranche, valeurA, visibleA, writeTick } from "../src/lib/combats.js";

const acteur = (x) => ({ player: null, main: false, start_ms: 600, end_ms: 1200, positions: [0, 0, 10, 20, 30, 20], downed: [], dead: [], absent: [], ...x });

test("adresse : une valeur inconnue est ignorée", () => {
  assert.deepEqual(lireAdresse("?combat=12"), { combat: 12, page: 1, result: "" });
  for (const v of ["0", "-1", "1e3", "1.5", "abc", "", " 1", "9".repeat(20), "<img>"]) assert.equal(lireAdresse(`?${new URLSearchParams({ combat: v })}`).combat, null, v);
  assert.deepEqual(lireAdresse("?page=3&resultat=try"), { combat: null, page: 3, result: "try" });
  assert.deepEqual(lireAdresse("?page=x&resultat=perdu"), { combat: null, page: 1, result: "" });
  assert.equal(ecrireAdresse({ combat: 12, page: 3 }), "/historique/?combat=12");
  assert.equal(ecrireAdresse({ combat: null, page: 2, result: "down" }), "/historique/?resultat=down&page=2");
  assert.equal(ecrireAdresse({ page: 1 }), "/historique/");
});

test("instants et tranches", () => {
  const d = { duration_ms: 12_500, step_ms: 5000 };
  assert.deepEqual([-5, 0, 4999, 5000, 12_500, 99_999].map((t) => tranche(d, t)), [0, 0, 0, 1, 2, 2]);
  assert.deepEqual(bornes(d, 2), [10_000, 12_500]);
  assert.equal(temps(165_652), "2:45");
  assert.equal(tranche({ duration_ms: 10_000, step_ms: 5000 }, 10_000), 1, "la fin exacte reste dans la dernière tranche");
});

test("échelle ronde", () => assert.deepEqual([0, 0.3, 1, 21, 25, 26, 99.9, 42_000].map(plafond), [1, 0.5, 1, 25, 25, 50, 100, 50_000]));

test("chart grid: usual step kept, round steps at extreme scales", () => {
  const steps = (max, preferred) => { const s = gridStep(max, preferred); return [s.minor, s.major]; };
  for (const max of [10_000, 20_000, 25_000, 50_000]) assert.deepEqual(steps(max, 10_000), [5000, 10_000], String(max));
  assert.deepEqual([100_000, 250_000, 1e6, 5000, 2000].map((m) => steps(m, 10_000)), [[10_000, 20_000], [25_000, 50_000], [100_000, 200_000], [500, 1000], [250, 500]]);
  assert.deepEqual([steps(100, 20), steps(50, 20), steps(25, 10), steps(1, 10)], [[10, 20], [10, 20], [5, 10], [0.1, 0.2]]);
  assert.equal(gridStep(0, 10_000), null);
  assert.deepEqual(gridLines(1, null), []);
  // Every scale the page can use: enough lines to read, never too many, always one major line.
  for (let e = -2; e <= 7; e++) for (const x of [1, 2, 2.5, 5]) for (const preferred of [undefined, 10, 20, 10_000]) {
    const max = x * 10 ** e, lines = gridLines(max, gridStep(max, preferred));
    assert.ok(lines.length >= 2 && lines.length <= 10 && lines.some((l) => l.major) && lines.at(-1).value <= max * (1 + 1e-9), `${max} ${preferred}`);
  }
  assert.deepEqual(gridLines(25, gridStep(25, 10)), [5, 10, 15, 20, 25].map((value, i) => ({ value, major: i % 2 === 1 })));
  assert.deepEqual([writeTick(10_000), writeTick(2500), writeTick(20, "%"), writeTick(0.2)], ["10\u00a0k", "2,5\u00a0k", "20\u00a0%", "0,2"]);
});

test("positions entre deux relevés, et hors des relevés", () => {
  const a = acteur();
  assert.deepEqual([0, 600, 750, 900, 1200, 9999].map((t) => positionA(a, t, 300)), [[0, 0], [0, 0], [5, 10], [10, 20], [30, 20], [30, 20]]);
});

test("visibilité et état", () => {
  const sbire = acteur({ dead: [[1100, 1200]] });
  assert.deepEqual([0, 600, 1000, 1150, 1300].map((t) => visibleA(sbire, t)), [false, true, true, false, false]);
  const joueur = acteur({ player: 0, downed: [[700, 800]], dead: [[800, 900]], absent: [[1100, 1200]] });
  assert.deepEqual([600, 700, 800, 900, 1100].map((t) => etatA(joueur, t)), ["debout", "a_terre", "mort", "debout", "absent"]);
  assert.deepEqual([850, 1100, 5000].map((t) => visibleA(joueur, t)), [true, false, true]);
  assert.deepEqual([valeurA([[0, 100], [2000, 40]], 1999), valeurA([[0, 100], [2000, 40]], 2000), valeurA(null, 5)], [100, 40, null]);
});

test("titre : boss et instance, sans rien inventer", () => {
  const combat = { boss_name: "Log Boss" };
  const t = (guide) => joindre(intituler(combat, guide));
  assert.equal(t(), "Log Boss");
  assert.equal(t({ nom: "Gardien", en: "Guardian", instance: "Aile 1 : la Vallée", mission: false }), "Gardien - Aile 1 : la Vallée");
  assert.equal(t({ nom: "Gardien", en: "", instance: "", mission: false }), "Gardien");
  assert.equal(t({ nom: "Le Col", en: "The Pass", instance: "Un regroupement", mission: true }), "Log Boss - Le Col");
  assert.equal(t({ nom: "Boss", en: "Log Boss", instance: "Un regroupement", mission: true }), "Boss");
});

// Plan de 1000 px à 0,1 px par unité : 10 000 unités. Un relevé par seconde pendant 60 s.
const fixe = (x, y, plus) => acteur({ start_ms: 0, end_ms: 60_000, positions: Array.from({ length: 61 }, () => [x, y]).flat(), ...plus });
const plan = (...acteurs) => ({ pixels_per_unit: 0.1, width: 1000, height: 900, step_ms: 1000, actors: acteurs });
const contient = ([x, y, c], px, py) => px >= x && px <= x + c && py >= y && py <= y + c;

test("carte entière et bornes du zoom", () => {
  const r = plan(fixe(500, 500, { player: 0 }), fixe(1100, 500, { main: true }), fixe(9999, 0));
  const e = carteEntiere(r);
  assert.deepEqual(e, [0, -100, 1100], "agrandie au boss, pas à un ennemi quelconque");
  assert.deepEqual(borner([500, 500, 1], e, 0.1), [470.5, 470.5, 60], "600 unités au moins, même centre");
  assert.deepEqual(borner([900, 900, 5000], e, 0.1), e);
  assert.deepEqual(borner([1090, 500, 100], e, 0.1), [1000, 500, 100], "ne sort pas de la carte");
  assert.deepEqual([600, 1200, 5100, 10_000].map(carreau), [100, 300, 600, 1200]);
});

test("zoom automatique", () => {
  const joueur = fixe(500, 500, { player: 0 });
  const auto = cadrerAuto(plan(joueur), 60_000);
  assert.equal(auto(30_000)[2], 60, "un groupe serré : 600 unités");
  // Un ennemi lointain apparaît à 20 s : le cadre l'accueille, puis revient.
  const apparu = cadrerAuto(plan(joueur, fixe(900, 500, { start_ms: 20_000 })), 60_000);
  assert.equal(apparu(10_000)[2], 60);
  for (const t of [20_000, 22_500, 24_900]) assert.ok(contient(apparu(t), 900, 500) && contient(apparu(t), 500, 500), `à ${t}`);
  assert.equal(apparu(40_000)[2], 60, "resté loin, il ne compte plus");
  assert.ok(cadrerAuto(plan(joueur, fixe(600, 500)), 60_000)(40_000)[2] > 100, "proche, il compte toujours");
  // Un mort lointain ne retient pas le cadre ; sans vivant, le cadre reste en place.
  const mort = (x) => fixe(x, 500, { player: 1, dead: [[10_000, 60_000]] });
  assert.equal(cadrerAuto(plan(joueur, mort(900)), 60_000)(30_000)[2], 60);
  assert.ok(contient(cadrerAuto(plan(mort(900)), 60_000)(50_000), 900, 500));
  // Sans à-coup : d'une demi-seconde à l'autre, le côté change peu. Par paliers, il ne bouge pas pendant 10 s.
  let saut = 0;
  for (let t = 500; t <= 60_000; t += 500) saut = Math.max(saut, Math.abs(apparu(t)[2] - apparu(t - 500)[2]));
  assert.ok(saut < 70, String(saut));
  const paliers = cadrerAuto(plan(joueur, fixe(900, 500, { start_ms: 20_000 })), 60_000, true);
  assert.deepEqual(paliers(20_000), paliers(29_900));
  assert.ok(contient(paliers(22_000), 900, 500));
});

test("boons : ordre fixe, noms français, inconnus à la fin", () => {
  const ids = [5, 717, 718, 719, 725, 726, 740, 743, 873, 1122, 1187, 26980, 30328];
  assert.deepEqual(rangerBoons(ids.map((id) => ({ id, name: "New" }))).map((b) => b.name),
    ["Alacrité", "Célérité", "Stabilité", "Protection", "Égide", "Résistance", "Pouvoir", "Fureur", "Régénération", "Vigueur", "Rapidité", "Résolution", "New"]);
});

test("tranches regroupées selon la largeur, sans rien perdre", () => {
  const long = { duration_ms: 600_000, step_ms: 2000 };
  assert.deepEqual([836, 276, 1].map((l) => regroupement(long, l)), [1, 3, 750]);
  const d = { duration_ms: 4500, step_ms: 1000 };
  assert.deepEqual(regrouper(d, [1, 2, 3, 4, 5], 2, true), [3, 7, 5]);
  assert.deepEqual(regrouper(d, [10, 20, 30, 40, 50], 3, false), [20, (40_000 + 25_000) / 1500], "la dernière tranche, plus courte, pèse moins");
  assert.equal(regrouper(d, null, 2, true), null);
  assert.equal(milieu(d, 4), 4250);
});

test("DPS of each bar: raw values, no spike from a very short last slice", () => {
  // 126.02 s fight: the last slice lasts 20 ms, 3,000 damage there is not 150,000 DPS.
  const d = { duration_ms: 126_020, step_ms: 1000 };
  const rates = ratesPerSecond(d, Array(127).fill(1000).with(61, 250_000).with(126, 3000));
  assert.deepEqual([rates.length, rates[60], rates[61], rates[62], rates[126]], [127, 1000, 250_000, 1000, 3000]);
  // Longer bars are divided by their real duration, the last one too once it lasts a second.
  assert.deepEqual(ratesPerSecond({ duration_ms: 7500, step_ms: 3000 }, [6000, 3000, 3000]), [2000, 1000, 2000]);
  assert.deepEqual(ratesPerSecond({ duration_ms: 6010, step_ms: 3000 }, [6000, 3000, 500]), [2000, 1000, 500]);
});

test("square root scale: from 0 to the player's maximum", () => {
  assert.deepEqual([0, 2500, 10_000, 40_000].map((v) => sqrtHeight(v, 40_000)), [0, 0.25, 0.5, 1]);
  assert.deepEqual([sqrtHeight(0, 0), sqrtHeight(5, 0)], [0, 0], "no damage at all");
  assert.deepEqual([0, 0.4].map(sqrtTicks), [[], []]);
  assert.deepEqual([253_000, 100_000, 40_000, 22_000, 900, 1].map(sqrtTicks), [[100_000, 20_000], [50_000, 20_000, 5000], [20_000, 5000], [10_000, 2000], [500, 200, 50], []]);
  // Whatever the maximum: few labels, never on top of each other nor of the maximum.
  for (let max = 20; max < 2e6; max *= 1.07) {
    const heights = [1, ...sqrtTicks(max).map((v) => sqrtHeight(v, max))];
    assert.ok(heights.length >= 3 && heights.length <= 5, `${max}: ${heights}`);
    heights.slice(1).forEach((h, i) => assert.ok(heights[i] - h >= 0.219 && h >= 0.15, `${max}: ${heights}`));
  }
});

test("somme des cibles cochées", () => {
  const l = [{ total: 5, timeline: [2, 3] }, null, { total: 4, timeline: [4, 0] }, { total: 1, timeline: null }];
  assert.deepEqual(sommer(l, new Set([0, 1, 2]), 2), { total: 9, timeline: [6, 3] });
  assert.deepEqual(sommer(l, new Set([1]), 2), { total: 0, timeline: [0, 0] });
  assert.deepEqual(sommer(l, new Set([0, 3]), 2), { total: 6, timeline: null });
});
