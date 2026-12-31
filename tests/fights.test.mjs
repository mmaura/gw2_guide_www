import assert from "node:assert/strict";
import { test } from "node:test";
import { clampView, stepBounds, autoFrame, tileSize, wholeMap, fightTitle, joinTitle, writeUrl, stateAt, gridLines, gridStep, readUrl, roundCeiling, positionAt, stepMiddle, sortBoons, ratesPerSecond, groupSize, groupSteps, sumTargets, sqrtHeight, sqrtTicks, formatTime, stepIndex, valueAt, visibleAt, numberFormats } from "../src/lib/fights.js";

const { writeTick } = numberFormats("fr");
const actor = (x) => ({ player: null, main: false, start_ms: 600, end_ms: 1200, positions: [0, 0, 10, 20, 30, 20], downed: [], dead: [], absent: [], ...x });

test("address: an unknown value is ignored", () => {
  assert.deepEqual(readUrl("?combat=12"), { fight: 12, page: 1, result: "" });
  for (const v of ["0", "-1", "1e3", "1.5", "abc", "", " 1", "9".repeat(20), "<img>"]) assert.equal(readUrl(`?${new URLSearchParams({ combat: v })}`).fight, null, v);
  assert.deepEqual(readUrl("?page=3&resultat=try"), { fight: null, page: 3, result: "try" });
  assert.deepEqual(readUrl("?page=x&resultat=perdu"), { fight: null, page: 1, result: "" });
  assert.equal(writeUrl({ fight: 12, page: 3 }), "/historique/?combat=12");
  assert.equal(writeUrl({ fight: null, page: 2, result: "down" }), "/historique/?resultat=down&page=2");
  assert.equal(writeUrl({ page: 1 }), "/historique/");
});

test("instants and steps", () => {
  const d = { duration_ms: 12_500, step_ms: 5000 };
  assert.deepEqual([-5, 0, 4999, 5000, 12_500, 99_999].map((t) => stepIndex(d, t)), [0, 0, 0, 1, 2, 2]);
  assert.deepEqual(stepBounds(d, 2), [10_000, 12_500]);
  assert.equal(formatTime(165_652), "2:45");
  assert.equal(stepIndex({ duration_ms: 10_000, step_ms: 5000 }, 10_000), 1, "the exact end stays in the last step");
});

test("round scale", () => assert.deepEqual([0, 0.3, 1, 21, 25, 26, 99.9, 42_000].map(roundCeiling), [1, 0.5, 1, 25, 25, 50, 100, 50_000]));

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

test("positions between two samples, and outside the samples", () => {
  const a = actor();
  assert.deepEqual([0, 600, 750, 900, 1200, 9999].map((t) => positionAt(a, t, 300)), [[0, 0], [0, 0], [5, 10], [10, 20], [30, 20], [30, 20]]);
});

test("visibility and state", () => {
  const minion = actor({ dead: [[1100, 1200]] });
  assert.deepEqual([0, 600, 1000, 1150, 1300].map((t) => visibleAt(minion, t)), [false, true, true, false, false]);
  const player = actor({ player: 0, downed: [[700, 800]], dead: [[800, 900]], absent: [[1100, 1200]] });
  assert.deepEqual([600, 700, 800, 900, 1100].map((t) => stateAt(player, t)), ["debout", "a_terre", "mort", "debout", "absent"]);
  assert.deepEqual([850, 1100, 5000].map((t) => visibleAt(player, t)), [true, false, true]);
  assert.deepEqual([valueAt([[0, 100], [2000, 40]], 1999), valueAt([[0, 100], [2000, 40]], 2000), valueAt(null, 5)], [100, 40, null]);
});

test("title: boss and instance, without making anything up", () => {
  const fight = { boss_name: "Log Boss" };
  const t = (guide) => joinTitle(fightTitle(fight, guide));
  assert.equal(t(), "Log Boss");
  assert.equal(t({ name: "Gardien", en: "Guardian", instance: "Aile 1 : la Vallée", mission: false }), "Gardien - Aile 1 : la Vallée");
  assert.equal(t({ name: "Gardien", en: "", instance: "", mission: false }), "Gardien");
  assert.equal(t({ name: "Le Col", en: "The Pass", instance: "Un regroupement", mission: true }), "Log Boss - Le Col");
  assert.equal(t({ name: "Boss", en: "Log Boss", instance: "Un regroupement", mission: true }), "Boss");
});

// Plan of 1000 px at 0.1 px per unit: 10,000 units. One sample per second during 60 s.
const still = (x, y, plus) => actor({ start_ms: 0, end_ms: 60_000, positions: Array.from({ length: 61 }, () => [x, y]).flat(), ...plus });
const replayOf = (...actors) => ({ pixels_per_unit: 0.1, width: 1000, height: 900, step_ms: 1000, actors });
const contains = ([x, y, c], px, py) => px >= x && px <= x + c && py >= y && py <= y + c;

test("whole map and zoom limits", () => {
  const r = replayOf(still(500, 500, { player: 0 }), still(1100, 500, { main: true }), still(9999, 0));
  const e = wholeMap(r);
  assert.deepEqual(e, [0, -100, 1100], "enlarged to the boss, not to any enemy");
  assert.deepEqual(clampView([500, 500, 1], e, 0.1), [470.5, 470.5, 60], "600 units at least, same centre");
  assert.deepEqual(clampView([900, 900, 5000], e, 0.1), e);
  assert.deepEqual(clampView([1090, 500, 100], e, 0.1), [1000, 500, 100], "does not leave the map");
  assert.deepEqual([600, 1200, 5100, 10_000].map(tileSize), [100, 300, 600, 1200]);
});

test("automatic zoom", () => {
  const player = still(500, 500, { player: 0 });
  const auto = autoFrame(replayOf(player), 60_000);
  assert.equal(auto(30_000)[2], 60, "a tight group: 600 units");
  // A distant enemy appears at 20 s: the frame takes it in, then comes back.
  const appeared = autoFrame(replayOf(player, still(900, 500, { start_ms: 20_000 })), 60_000);
  assert.equal(appeared(10_000)[2], 60);
  for (const t of [20_000, 22_500, 24_900]) assert.ok(contains(appeared(t), 900, 500) && contains(appeared(t), 500, 500), `at ${t}`);
  assert.equal(appeared(40_000)[2], 60, "stayed far, it no longer counts");
  assert.ok(autoFrame(replayOf(player, still(600, 500)), 60_000)(40_000)[2] > 100, "close, it still counts");
  // A distant dead player does not hold the frame; with nobody alive, the frame stays in place.
  const deadPlayer = (x) => still(x, 500, { player: 1, dead: [[10_000, 60_000]] });
  assert.equal(autoFrame(replayOf(player, deadPlayer(900)), 60_000)(30_000)[2], 60);
  assert.ok(contains(autoFrame(replayOf(deadPlayer(900)), 60_000)(50_000), 900, 500));
  // Without jerks: from one half second to the next, the side changes little. By holds, it does not move for 10 s.
  let jump = 0;
  for (let t = 500; t <= 60_000; t += 500) jump = Math.max(jump, Math.abs(appeared(t)[2] - appeared(t - 500)[2]));
  assert.ok(jump < 70, String(jump));
  const byHolds = autoFrame(replayOf(player, still(900, 500, { start_ms: 20_000 })), 60_000, true);
  assert.deepEqual(byHolds(20_000), byHolds(29_900));
  assert.ok(contains(byHolds(22_000), 900, 500));
});

test("boons: fixed order, French names, unknown ones at the end", () => {
  const ids = [5, 717, 718, 719, 725, 726, 740, 743, 873, 1122, 1187, 26980, 30328];
  assert.deepEqual(sortBoons(ids.map((id) => ({ id, name: "New" }))).map((b) => b.name),
    ["Alacrité", "Célérité", "Stabilité", "Protection", "Égide", "Résistance", "Pouvoir", "Fureur", "Régénération", "Vigueur", "Rapidité", "Résolution", "New"]);
});

test("steps grouped after the width, without losing anything", () => {
  const long = { duration_ms: 600_000, step_ms: 2000 };
  assert.deepEqual([836, 276, 1].map((l) => groupSize(long, l)), [1, 3, 750]);
  const d = { duration_ms: 4500, step_ms: 1000 };
  assert.deepEqual(groupSteps(d, [1, 2, 3, 4, 5], 2, true), [3, 7, 5]);
  assert.deepEqual(groupSteps(d, [10, 20, 30, 40, 50], 3, false), [20, (40_000 + 25_000) / 1500], "the last step, shorter, weighs less");
  assert.equal(groupSteps(d, null, 2, true), null);
  assert.equal(stepMiddle(d, 4), 4250);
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

test("sum of the checked targets", () => {
  const l = [{ total: 5, timeline: [2, 3] }, null, { total: 4, timeline: [4, 0] }, { total: 1, timeline: null }];
  assert.deepEqual(sumTargets(l, new Set([0, 1, 2]), 2), { total: 9, timeline: [6, 3] });
  assert.deepEqual(sumTargets(l, new Set([1]), 2), { total: 0, timeline: [0, 0] });
  assert.deepEqual(sumTargets(l, new Set([0, 3]), 2), { total: 6, timeline: null });
});

test("English address and parameters, each language reading its own only", () => {
  assert.deepEqual(readUrl("?fight=12", "en"), { fight: 12, page: 1, result: "" });
  assert.deepEqual(readUrl("?page=3&result=try", "en"), { fight: null, page: 3, result: "try" });
  assert.deepEqual(readUrl("?combat=12&resultat=try", "en"), { fight: null, page: 1, result: "" });
  assert.equal(writeUrl({ fight: 12, page: 3 }, "en"), "/en/history/?fight=12");
  assert.equal(writeUrl({ page: 2, result: "down" }, "en"), "/en/history/?result=down&page=2");
  assert.equal(writeUrl({}, "en"), "/en/history/");
});

test("English title: English name of the guide or name of the log, never the French instance", () => {
  const fight = { boss_name: "Log Boss" };
  const t = (guide) => joinTitle(fightTitle(fight, guide, "en"));
  assert.equal(t(), "Log Boss");
  assert.equal(t({ name: "Gardien", en: "Guardian", instance: "Aile 1 : la Vallée", mission: false }), "Guardian");
  assert.equal(t({ name: "Gardien", en: "", instance: "Aile 1 : la Vallée", mission: false }), "Log Boss");
  assert.equal(t({ name: "Le Col", en: "The Pass", instance: "Un regroupement", mission: true }), "Log Boss");
  assert.equal(t({ name: "Boss", en: "Log Boss", instance: "", mission: true }), "Log Boss");
});

test("English numbers and boons", () => {
  const fr = numberFormats("fr"), en = numberFormats("en");
  assert.deepEqual([fr.formatNumber(12_345), en.formatNumber(12_345)], ["12\u202f345", "12,345"]);
  assert.deepEqual([fr.formatShort(1_500_000), en.formatShort(1_500_000)], ["1,50\u00a0M", "1.50\u00a0M"]);
  assert.deepEqual([fr.formatBoon(12.5), en.formatBoon(12.5), en.formatBoon(12.5, true)], ["12,5 %", "12.5%", "12.5"]);
  assert.deepEqual([fr.writeTick(20, "%"), en.writeTick(20, "%"), en.writeTick(2500)], ["20\u00a0%", "20%", "2.5\u00a0k"]);
  assert.deepEqual(sortBoons([{ id: 5, name: "New" }, { id: 740, name: "Might" }, { id: 1187, name: "Quickness" }], "en").map((b) => b.name), ["Quickness", "Might", "New"]);
});
