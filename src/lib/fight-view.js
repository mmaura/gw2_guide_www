// Display of a fight: damage, boons and positions. Names come from the logs: always inserted as text.
import { clampView, stepBounds, autoFrame, tileSize, wholeMap, formatBoon, formatShort, formatNumber, widenSteps, stateAt, gridLines, gridStep, MIN_WIDTH, stepMiddle, roundCeiling, positionAt, sortBoons, ratesPerSecond, groupSize, groupSteps, sumTargets, sqrtHeight, sqrtTicks, formatTime, stepIndex, valueAt, visibleAt, writeTick } from "./fights.js";
import { keepVisible } from "./visible-bar.js";
import { adjustHeight } from "./panels.js";

const SVG = "http://www.w3.org/2000/svg";
function fill(e, attributes, children) {
  for (const [k, v] of Object.entries(attributes ?? {})) {
    if (k.startsWith("on")) e.addEventListener(k.slice(2), v);
    else if (v !== null && v !== undefined && v !== false) e.setAttribute(k, v === true ? "" : v);
  }
  e.append(...children.filter((x) => x !== null && x !== undefined));
  return e;
}
export const el = (tag, attributes, ...children) => fill(document.createElement(tag), attributes, children);
const svg = (tag, attributes, ...children) => fill(document.createElementNS(SVG, tag), attributes, children);

// The instant is shared by the whole page: the command bar, the playback and the histograms use it.
// "shown" is the displayed instant: the one the pointer hovers, otherwise the chosen one.
function createClock(duration) {
  const subscribers = [];
  let instant = 0, hovered = null;
  const notify = () => { for (const f of subscribers) f(hovered ?? instant, instant); };
  return {
    duration,
    speed: 1,
    get instant() { return instant; },
    choose(ms) { instant = Math.min(Math.max(ms, 0), duration); hovered = null; notify(); },
    hover(ms) { hovered = ms; notify(); },
    subscribe(f) { subscribers.push(f); f(hovered ?? instant, instant); },
  };
}

// The only command bar of the page. "targets": choice of the targets, shared by all the sections.
function createCommandBar(clock, targets) {
  let image = 0, previous = 0;
  const button = el("button", { type: "button", class: "primary lire", onclick: () => (image ? stop() : play()) });
  const show = (text) => { button.setAttribute("aria-label", text); button.title = text; button.dataset.lecture = String(text === "Pause"); };
  const stop = () => { cancelAnimationFrame(image); image = 0; show("Lecture"); };
  const advance = (t) => {
    // A tab set aside does not make the playback jump.
    clock.choose(clock.instant + Math.min(t - previous, 250) * clock.speed);
    previous = t;
    if (clock.instant >= clock.duration) return stop();
    image = requestAnimationFrame(advance);
  };
  const play = () => {
    if (clock.instant >= clock.duration) clock.choose(0);
    previous = performance.now();
    show("Pause");
    image = requestAnimationFrame(advance);
  };
  show("Lecture");
  const skip = (s) => el("button", { type: "button", "aria-label": `${s < 0 ? "Reculer" : "Avancer"} de 10 secondes`, onclick: () => clock.choose(clock.instant + s * 1000) }, `${s < 0 ? "−" : "+"}10 s`);
  const speed = el("select", { "aria-label": "Vitesse de lecture", onchange: () => { clock.speed = Number(speed.value); } },
    ...[0.5, 1, 2, 4, 8, 16].map((v) => el("option", { value: v, selected: v === 1 }, `${v.toLocaleString("fr-FR")} ×`)));
  const output = el("output", { class: "instant-temps" });
  const input = el("input", { type: "range", min: 0, max: clock.duration, step: 100, value: 0, "aria-label": "Instant du combat",
    oninput: () => clock.choose(Number(input.value)),
    // The 100 ms step is for the mouse; at the keyboard, an arrow moves by one second.
    onkeydown: (e) => {
      const s = { ArrowLeft: -1, ArrowDown: -1, ArrowRight: 1, ArrowUp: 1, PageDown: -10, PageUp: 10 }[e.key];
      if (!s) return;
      e.preventDefault();
      clock.choose(clock.instant + s * 1000);
    } });
  clock.subscribe((shown, instant) => {
    input.value = instant;
    const text = `${formatTime(instant)} / ${formatTime(clock.duration)}`;
    if (output.textContent === text) return;
    output.textContent = text;
    input.setAttribute("aria-valuetext", `${formatTime(instant)} sur ${formatTime(clock.duration)}`);
  });
  return { stop, element: el("div", { class: "commandes", role: "group", "aria-label": "Commandes du combat" }, button, skip(-10), skip(10), speed, targets, el("div", { class: "instant" }, input, output)) };
}

const playerName = (j) => j.character_name || j.account_name;
const intervalLabel = (d, k) => stepBounds(d, k).map(formatTime).join("–");

// Marker of a player: icon of their profession and number. Solid when standing, outline when downed, crossed out at death.
// Without an icon, a disc replaces it. Useful radius: 17.
function drawMarker(j, i, markers) {
  const icon = markers.professions[j.specialization?.toLowerCase()];
  const image = (href, className) => svg("image", { class: className, href, x: -17, y: -17, width: 34, height: 34 });
  return svg("g", { class: "repere-joueur" },
    ...(icon ? [image(icon.solid, "plein"), image(icon.empty, "vide")] : [svg("circle", { class: "plein", r: 14 }), svg("circle", { class: "vide", r: 13 })]),
    svg("path", { class: "croix-bord", d: "M-15 -15L15 15M15 -15L-15 15" }), svg("path", { class: "croix", d: "M-15 -15L15 15M15 -15L-15 15" }),
    svg("text", { y: 5 }, String(i + 1)));
}
const standaloneMarker = (j, i, markers, state) => svg("svg", { class: "repere-ligne", viewBox: "-18 -18 36 36", "aria-hidden": "true", "data-etat": state }, drawMarker(j, i, markers));
const identity = (j, i, markers) => [standaloneMarker(j, i, markers), el("span", { class: "nom", title: playerName(j) }, playerName(j))];

const GRID_TEXT = " Lignes tous les {minor}, plus visibles tous les {major}.";
const RATE_TEXT = "DPS par tranche de {seconds} s, de 0 au maximum du joueur, écrit en haut à gauche. Échelle en racine carrée (la mi-hauteur vaut le quart du maximum), propre à chaque joueur : ne pas comparer les hauteurs entre joueurs.";
const DEFIANCE_TEXT = "défiance brisée par tranche de {seconds} s, de 0 à {max}.";
const AXIS_WIDTH = 40; // px, same as --axis-width in combats.css
// A scale is { height, lines }: height(v) is a share of the chart height, lines are [{ value, major, label, top }].
const linearScale = (max, lines, unit) => ({ height: (v) => Math.min(v / max, 1), lines: lines.map((l) => ({ ...l, label: l.major && writeTick(l.value, unit) })) });
// Square root scale of one player, up to their own maximum, which is written at the top.
const ownScale = (max) => ({ height: (v) => sqrtHeight(v, max),
  lines: [{ value: max, label: formatShort(max), top: true }, ...sqrtTicks(max).map((value) => ({ value, major: true, label: writeTick(value) }))] });
const gridPath = (lines, height, width) => lines.map(({ value }) => `M0 ${(1 - height(value)).toFixed(4)}H${width}`).join("");
// Labels of the lines, left of the chart. The chart itself has a full text alternative.
const drawAxis = ({ height, lines }) => el("div", { class: "chart-axis", "aria-hidden": "true" },
  ...lines.filter((l) => l.label).map(({ value, label, top }) => el("span", { class: top && "chart-max", style: `bottom: ${height(value) * 100}%` }, label)));

function drawHistogram(d, timeline, { height, lines }) {
  const span = d.duration_ms / d.step_ms;
  // A gap between the bars only if they are wide enough.
  let path = "";
  timeline.forEach((v, i) => {
    const l = Math.min(1, span - i);
    if (v > 0) path += `M${(i + l * 0.1).toFixed(2)} 1V${(1 - height(v)).toFixed(3)}h${(l * 0.8).toFixed(2)}V1z`;
  });
  return svg("svg", { viewBox: `0 0 ${span} 1`, preserveAspectRatio: "none", "aria-hidden": "true" },
    svg("path", { class: "grid-minor", d: gridPath(lines.filter((l) => !l.major), height, span) }),
    svg("path", { class: "grid-major", d: gridPath(lines.filter((l) => l.major), height, span) }),
    svg("path", { class: "bars", d: path }));
}

// One row per player: total and bar, then histogram, all on the same scale except with "rates".
// show({ rows: [{ i, value, total, timeline }], format, isSum, rates, caption, gridMajor, axisUnit }) replaces the content.
//   gridMajor: usual step of the visible grid lines; axisUnit: unit written on the axis.
//   timeline: per server step, quantities (isSum) or averages.
//   rates: shows quantities as rates per second, each player on their own square root scale.
function createMetrics(d, clock, markers) {
  const caption = el("p", { class: "discret mesures-legende" });
  const list = el("ol", { class: "mesures" });
  const element = el("div", null, caption, list);
  let m = null, shown = 0, active = [], lastStep = -1, groupBy = 0;

  function mark() {
    const e = widenSteps(d, groupBy);
    const k = stepIndex(e, shown);
    if (k === lastStep) return;
    lastStep = k;
    const left = `${(stepMiddle(e, k) / d.duration_ms) * 100}%`;
    const when = intervalLabel(e, k);
    for (const { cursorLine, output, values } of active) {
      cursorLine.style.left = left;
      output.textContent = `${when} : ${m.format(values[k])}`;
    }
  }
  function draw() {
    const e = widenSteps(d, groupBy);
    const rows = m.rows.map((l) => {
      const values = groupSteps(d, l.timeline, groupBy, m.isSum);
      return { ...l, values: values && m.rates ? ratesPerSecond(e, values) : values };
    });
    const seriesMax = roundCeiling(rows.reduce((x, l) => (l.values ?? []).reduce((y, v) => Math.max(y, v), x), 0));
    const maxTotal = m.sameScale ? Math.max(seriesMax, roundCeiling(Math.max(...rows.map((l) => l.value)))) : Math.max(...rows.map((l) => l.value), 0) || 1;
    const hasData = rows.some((l) => l.values?.some((v) => v > 0));
    const step = hasData && !m.rates ? gridStep(seriesMax, m.gridMajor) : null;
    const shared = linearScale(seriesMax, gridLines(seriesMax, step), m.axisUnit);
    caption.textContent = m.caption(e.step_ms / 1000, seriesMax)
      + (step ? GRID_TEXT.replace("{minor}", writeTick(step.minor, m.axisUnit)).replace("{major}", writeTick(step.major, m.axisUnit)) : "");
    active = [];
    list.replaceChildren(...rows.map(({ i, value, total, values }) => {
      const j = d.players[i];
      const bar = el("span", { class: "barre" }, el("span"));
      bar.firstChild.style.width = `${Math.min(value / maxTotal, 1) * 100}%`;
      const output = el("span", { class: "mesure-instant" });
      let path = el("p", { class: "discret mesure-temps" }, "Évolution non disponible");
      if (values) {
        const peak = values.reduce((h, v, k) => (v > values[h] ? k : h), 0);
        const scale = m.rates ? ownScale(values[peak]) : shared;
        const cursorLine = el("span", { class: "trait" });
        const chart = el("div", { class: "histogramme", role: "img",
          "aria-label": `${playerName(j)}, évolution : ${m.format(value)} sur le combat, au plus ${m.format(values[peak])} de ${intervalLabel(e, peak).replace("–", " à ")}` },
          drawHistogram(e, values, scale), cursorLine);
        path = el("div", { class: "mesure-temps chart" }, drawAxis(scale), chart);
        const read = (x) => {
          const r = chart.getBoundingClientRect();
          return Math.min(Math.max((x.clientX - r.left) / r.width, 0), 1) * d.duration_ms;
        };
        chart.addEventListener("pointermove", (x) => (x.buttons ? clock.choose(read(x)) : clock.hover(read(x))));
        chart.addEventListener("pointerdown", (x) => clock.choose(read(x)));
        chart.addEventListener("pointerleave", () => clock.hover(null));
        active.push({ cursorLine, output, values });
      }
      return el("li", null,
        el("div", { class: "mesure-joueur" }, ...identity(j, i, markers), el("span", { class: "discret" }, [j.specialization, j.account_name].filter(Boolean).join(" · "))),
        el("div", { class: "mesure-total" }, el("strong", null, m.format(value)), total && el("span", { class: "discret" }, ` ${total}`), bar),
        output, path);
    }));
    lastStep = -1;
    mark();
  }
  const widthWatcher = new ResizeObserver(() => {
    const l = Math.max(element.getBoundingClientRect().width - AXIS_WIDTH, 0);
    const g = l && groupSize(d, l);
    if (!g || g === groupBy) return;
    groupBy = g;
    if (m) draw();
  });
  widthWatcher.observe(element);
  clock.subscribe((v) => { shown = v; if (m && groupBy) mark(); });
  return { element, show(x) { m = x; if (groupBy) draw(); }, stop: () => widthWatcher.disconnect() };
}

function filterSelect(title, options, onChange) {
  const s = el("select", { onchange: () => onChange(s.value) }, ...options.map(([value, text]) => el("option", { value: value }, text)));
  return el("label", { class: "filtre" }, el("span", null, title), s);
}

// Popup list of checkboxes: bosses, then other enemies gathered by name.
// A single choice for the whole page: "subscribe" calls f(checked) right away, then at each change.
function createTargetPicker(d, icons) {
  const subscribers = [];
  const { targets } = d;
  const checked = new Set(targets.flatMap((c, i) => (c.main ? [i] : [])));
  if (!checked.size) targets.forEach((_, i) => checked.add(i));
  const targetLabel = (c) => (c.other ? "Autres ennemis" : c.count > 1 ? `${c.name} (${c.count})` : c.name);
  const kind = (c) => (c.main ? "boss" : "add");
  // Decorative: the name, and "boss" in the list, are always written.
  const icon = (k) => el("img", { class: "enemy-icon", src: icons[k], alt: "", width: 24, height: 24 });
  const chosenIcons = el("span", { class: "chosen-icons" });
  const summary = el("span", { class: "nom" });
  const id = "cibles-panneau";
  const button = el("button", { type: "button", "aria-expanded": "false", "aria-controls": id, onclick: () => setOpen(panel.hidden) }, chosenIcons, summary, el("span", { class: "fleche", "aria-hidden": "true" }));
  const boxes = targets.map((c, i) => el("input", { type: "checkbox", onchange: (e) => { if (e.target.checked) checked.add(i); else checked.delete(i); notify(); } }));
  const shortcut = (text, keep) => el("button", { type: "button", onclick: () => { checked.clear(); targets.forEach((c, i) => keep(c) && checked.add(i)); notify(); } }, text);
  const panel = el("div", { class: "cibles-panneau", id, role: "group", "aria-label": "Cibles à compter", hidden: true },
    el("div", { class: "cibles-raccourcis" }, targets.some((c) => c.main) ? shortcut("Boss seul", (c) => c.main) : null, shortcut("Toutes", () => true)),
    ...targets.map((c, i) => el("label", null, boxes[i], icon(kind(c)), el("span", { class: "target-name" }, targetLabel(c), c.main ? el("span", { class: "discret" }, " · boss") : null),
      el("span", { class: "discret" }, formatShort(d.players.reduce((s, j) => s + (j.damage[i]?.total ?? 0), 0))))),
    targets.some((c) => c.other) ? el("p", { class: "discret" }, "« Autres ennemis » : ce que le log compte dans le total sans nommer la cible.") : null);
  const zone = el("div", { class: "cibles" }, el("span", { class: "cibles-titre" }, "Cibles"), button, panel);
  const onOutside = (e) => { if (!zone.contains(e.target)) setOpen(false); };
  function setOpen(open) {
    panel.hidden = !open;
    button.setAttribute("aria-expanded", String(open));
    document[open ? "addEventListener" : "removeEventListener"]("pointerdown", onOutside);
    adjustHeight(panel);
  }
  zone.addEventListener("keydown", (e) => {
    if (e.key !== "Escape" || panel.hidden) return;
    e.stopPropagation();
    setOpen(false);
    button.focus();
  });
  // At the keyboard, leaving the list closes it. A click in the list, outside a box, is not leaving it.
  zone.addEventListener("focusout", (e) => { if (e.relatedTarget && !zone.contains(e.relatedTarget)) setOpen(false); });
  function notify() {
    boxes.forEach((c, i) => { c.checked = checked.has(i); });
    const l = [...checked].sort((a, b) => a - b).map((i) => targetLabel(targets[i]));
    summary.textContent = !l.length ? "Aucune" : l.length === targets.length && l.length > 1 ? "Toutes" : l.length > 2 ? `${l[0]} et ${l.length - 1} autres` : l.join(", ");
    chosenIcons.replaceChildren(...["boss", "add"].filter((k) => [...checked].some((i) => kind(targets[i]) === k)).map(icon));
    button.setAttribute("aria-label", `Cibles : ${summary.textContent}`);
    for (const f of subscribers) f(checked);
  }
  notify();
  return { element: zone, subscribe(f) { subscribers.push(f); f(checked); }, stop: () => setOpen(false) };
}

// Damage and defiance: same rows, sorted, for the checked targets.
function renderQuantities(d, clock, markers, targets, { key, units, format, value, detail, rates, caption }) {
  const metrics = createMetrics(d, clock, markers);
  const n = Math.ceil(d.duration_ms / d.step_ms);
  targets.subscribe((checked) => {
    const rows = d.players.map((j, i) => {
      const q = sumTargets(j[key], checked, n);
      return { i, value: value(q.total), total: detail(q.total), timeline: q.timeline };
    }).sort((a, b) => b.value - a.value || a.i - b.i);
    const teamTotal = format(rows.reduce((s, l) => s + l.value, 0));
    metrics.show({ rows, format, isSum: true, rates,
      caption: (step, max) => (checked.size ? `Équipe : ${teamTotal} ${units}. Histogrammes : ${caption.replace("{seconds}", step).replace("{max}", format(max))}` : "Aucune cible choisie.") });
  });
  return { content: [metrics.element], stop: metrics.stop };
}

const VISIBLE_BOONS = 3;
// Table of the totals, one boon per row; the chosen boon is detailed below.
// Three boons are visible, the others come by scrolling.
function renderBoons(d, clock, markers, { read, explanation, scopes }) {
  const boons = sortBoons(d.boons);
  if (!boons.length) return { content: [el("p", null, "Ce combat n'a pas de données de boons.")], stop() {} };
  const metrics = createMetrics(d, clock, markers);
  // The name is always written next to the icon.
  const boonLabel = (b) => [markers.boons[b.id] ? el("img", { src: markers.boons[b.id], alt: "", width: 24, height: 24 }) : null, b.name];
  const title = el("h3", { class: "titre-boon" });
  const table = el("div", { class: "tableau tableau-boons", tabindex: "0", role: "region", "aria-label": "Totaux par boon et par joueur" });
  // Row heights depend on fonts and zoom, so the visible height is measured.
  const fitHeight = () => {
    const [head, ...rows] = table.querySelectorAll("tr");
    const { top, height: headHeight } = head.getBoundingClientRect();
    if (!headHeight) return; // folded section
    // Row tops and bottoms move together when scrolled; the sticky header cells do not matter here.
    const height = rows[Math.min(VISIBLE_BOONS, rows.length) - 1].getBoundingClientRect().bottom - top;
    table.style.setProperty("--head-height", `${headHeight}px`);
    // A horizontal scrollbar takes its room inside the box.
    table.style.maxHeight = rows.length > VISIBLE_BOONS ? `${height + table.offsetHeight - table.clientHeight}px` : "";
  };
  const resize = new ResizeObserver(fitHeight);
  resize.observe(table);
  // At the keyboard, the whole table comes out from under the command bar, not only the focused boon.
  table.addEventListener("focusin", (e) => { if (e.target.matches(":focus-visible")) table.scrollIntoView({ block: "nearest" }); });
  let chosen = boons[0].id, scope = scopes?.[0][0];
  const values = (b) => d.players.map((_, i) => read(b, i, scope));

  function show() {
    const { scrollTop, scrollLeft } = table;
    table.replaceChildren(el("table", null,
      el("thead", null, el("tr", null, el("th", { scope: "col" }, "Boon"),
        ...d.players.map((j, i) => el("th", { scope: "col" }, el("span", { class: "colonne" }, ...identity(j, i, markers)))))),
      el("tbody", null, ...boons.map((b) => el("tr", { class: b.id === chosen && "choisi" },
        el("th", { scope: "row" }, el("button", { type: "button", title: b.name, "data-boon": b.id, "aria-pressed": String(b.id === chosen), onclick: () => choose(b.id) }, ...boonLabel(b).filter(Boolean))),
        ...values(b).map((m) => el("td", { class: !m?.value && "rien" }, m?.value ? formatBoon(m.value, b.stackable) : "0")))))));
    fitHeight();
    table.scrollTo(scrollLeft, scrollTop);
    const b = boons.find((x) => x.id === chosen);
    title.replaceChildren(...boonLabel(b).filter(Boolean));
    const zero = Array(Math.ceil(d.duration_ms / d.step_ms)).fill(0);
    metrics.show({
      rows: values(b).map((m, i) => ({ i, value: m?.value ?? 0, timeline: m ? m.timeline : zero,
        total: b.stackable ? `cumuls${m?.presence ? ` · présent ${formatBoon(m.presence)}` : ""}` : "du temps" })),
      format: (v) => formatBoon(v, b.stackable), sameScale: true, gridMajor: b.stackable ? 10 : 20, axisUnit: b.stackable ? "" : "%",
      caption: (step, max) => `Histogrammes : tranches de ${step} s, de 0 à ${max.toLocaleString("fr-FR")} ${b.stackable ? (max > 1 ? "cumuls" : "cumul") : "%"}.`,
    });
  }
  function choose(id) {
    chosen = id;
    show();
    table.querySelector(`[data-boon="${id}"]`).focus({ preventScroll: true });
  }
  show();
  return { stop() { resize.disconnect(); metrics.stop(); }, content: [el("p", { class: "discret" }, explanation),
    scopes && filterSelect("Donnés", scopes, (v) => { scope = v; show(); }), table, title, metrics.element] };
}

const STATES = { "debout": "", "a_terre": "à terre", "mort": "mort", "absent": "absent" };
// Drawn for this site: a warning sign. Bosses and adds use the official event icons, see marks.js.
const PICTOGRAMS = {
  "mecanique": () => [svg("path", { class: "corps", d: "M0 -10L11 9H-11Z" }), svg("path", { class: "creux", d: "M-1.500 -4H1.500L1 3H-1ZM-1.200 5H1.200V7H-1.200Z" })],
};
const pictogram = (name) => svg("g", { class: `picto ${name}` }, ...PICTOGRAMS[name]());
const ENEMY_SIZES = { boss: 38, add: 28 };
const enemyMark = (kind, { enemies }) => {
  const size = ENEMY_SIZES[kind];
  return svg("image", { href: enemies[kind], x: -size / 2, y: -size / 2, width: size, height: size });
};
const inlineIcon = (...children) => svg("svg", { class: "repere-ligne", viewBox: "-19 -19 38 38", "aria-hidden": "true" }, ...children);

function renderPositions(d, clock, markers) {
  const r = d.replay;
  if (!r) return { content: [el("p", null, "Ce combat n'a pas de données de position.")], stop() {}, setOpen() {} };
  const u = r.pixels_per_unit;
  const whole = wholeMap(r);
  const reducedMotion = matchMedia("(prefers-reduced-motion: reduce)");
  let auto = autoFrame(r, d.duration_ms, reducedMotion.matches);
  const pathData = (p) => p.reduce((s, v, i) => s + (i ? (i % 2 ? " " : "L") : "M") + v, "");
  const players = r.actors.filter((a) => a.player !== null).sort((a, b) => a.player - b.player);
  const boss = r.actors.filter((a) => a.main);
  const trail = svg("path", { class: "trajet" });
  const grid = svg("path", { class: "grille" });
  const layer = svg("g");
  const mapView = svg("svg", { class: "plan", tabindex: 0, role: "application",
    "aria-label": "Carte vue de dessus. Flèches : déplacer. Plus et moins : zoomer. 0 : toute la carte. A : zoom automatique. La liste des joueurs, plus bas, donne leur état." },
    grid, svg("path", { class: "passages", d: players.map((a) => pathData(a.positions)).join("") }), trail, layer);
  // Enemies below, then bosses, then players.
  const marks = [...r.actors.filter((a) => a.player === null && !a.main), ...boss, ...players].map((a) => {
    const g = svg("g", { class: `acteur ${a.player !== null ? "joueur" : a.main ? "boss" : "ennemi"}` }, svg("title", null, a.name));
    if (a.player !== null) g.append(svg("circle", { class: "anneau", r: 19 }), drawMarker(d.players[a.player], a.player, markers));
    else g.append(enemyMark(a.main ? "boss" : "add", markers), a.main ? svg("path", { class: "croix", d: "M-14 -14L14 14M14 -14L-14 14" }) : "");
    layer.append(g);
    return { a, g };
  });

  // Mechanics: a sign above the actor hit, with their name, for at least 2 s of playback.
  const events = r.mechanics.flatMap((m) => m.events.map(([t, i]) => ({ t, a: r.actors[i], m }))).sort((p, q) => p.t - q.t);
  const signs = svg("g");
  layer.append(signs);
  const announcement = el("p", { class: "discret mecaniques" });
  let shownKey = "";
  function notify(ms) {
    const active = events.filter(({ t }) => t <= ms && ms < t + 2000 * Math.max(1, clock.speed / 2));
    const key = active.map(({ t, a, m }) => `${t} ${a.name} ${m.name}`).join();
    if (key !== shownKey) {
      shownKey = key;
      const names = new Map();
      for (const { m, a } of active) names.set(m, (names.get(m) ?? new Set()).add(a.player === null ? a.name : playerName(d.players[a.player])));
      announcement.textContent = [...names].map(([m, l]) => `${m.name} : ${[...l].join(", ")}`).join(" · ");
      const named = new Set(), byActor = new Map();
      signs.replaceChildren(...active.filter(({ m, a }) => { const l = byActor.get(a) ?? new Set(); const isNew = !l.has(m); byActor.set(a, l.add(m)); return isNew; }).map(({ a, m }) => {
        // The name is written only once when several players are hit.
        const rank = [...byActor.get(a)].indexOf(m);
        const g = svg("g", { class: "signe" }, svg("g", { transform: `translate(0 ${-27 - rank * 20})` }, pictogram("mecanique"), named.has(m) ? "" : svg("text", { y: 5 }, m.name)));
        named.add(m);
        g.actor = a;
        return g;
      }));
    }
    for (const g of signs.children) {
      // Near the right edge, the name is written left of the sign.
      const x = place(g, g.actor, ms);
      g.classList.toggle("inverse", x > view[0] + view[2] * 0.65);
    }
  }

  let followed = null;
  const follow = (a) => {
    followed = followed === a ? null : a;
    trail.setAttribute("d", followed ? pathData(followed.positions) : "");
    for (const m of marks) m.g.classList.toggle("suivi", m.a === followed);
    for (const e of playerStates) e.button.setAttribute("aria-pressed", String(e.a === followed));
  };
  const playerStates = players.map((a) => {
    const text = el("span", { class: "discret" });
    const button = el("button", { type: "button", "aria-pressed": "false", onclick: () => follow(a) }, ...identity(d.players[a.player], a.player, markers), text);
    return { a, button, text, marker: button.querySelector(".repere-ligne") };
  });
  const healthLines = boss.map((a) => ({ a, text: el("strong") }));

  // View: [x, y, side] in pixels of the Elite Insights plan.
  let view = whole, isAuto = true, size = 0, scale = 1, writtenTick = -1, isOpen = true, gridSpacing = 0, transition = 0;
  const place = (g, a, ms) => {
    const [px, py] = positionAt(a, ms, r.step_ms);
    g.setAttribute("transform", `translate(${px.toFixed(2)} ${py.toFixed(2)}) scale(${scale.toFixed(4)})`);
    return px;
  };
  const [ex, ey, max] = whole;
  const zoomSlider = el("input", { type: "range", min: 0, max: 100, step: 1, "aria-label": "Zoom de la carte", oninput: () => zoom(max * (MIN_WIDTH * u / max) ** (zoomSlider.value / 100)) });
  const viewWidth = el("output");
  const autoButton = el("button", { type: "button", onclick: () => setAuto() }, "Zoom auto");
  const wholeButton = el("button", { type: "button", onclick: () => setView(whole, true) }, "Toute la carte");

  function frameView(v) {
    view = v;
    const [x, y, side] = v;
    mapView.setAttribute("viewBox", `${x.toFixed(2)} ${y.toFixed(2)} ${side.toFixed(2)} ${side.toFixed(2)}`);
    // Markers of constant size on screen, a bit smaller on a small map.
    scale = size ? (side / size) * Math.min(1, Math.max(0.72, size / 480)) : 1;
    const c = tileSize(side / u);
    if (c !== gridSpacing) {
      gridSpacing = c;
      const p = c * u;
      let path = "";
      for (let g = ex; g <= ex + max; g += p) path += `M${g} ${ey}v${max}`;
      for (let g = ey; g <= ey + max; g += p) path += `M${ex} ${g}h${max}`;
      grid.setAttribute("d", path);
    }
    const text = `${formatNumber(Math.round(side / u / 10) * 10)} unités de large, carreaux de ${formatNumber(c)}`;
    if (viewWidth.textContent !== text) {
      viewWidth.textContent = text;
      zoomSlider.value = max > MIN_WIDTH * u ? (Math.log(max / side) / Math.log(max / (MIN_WIDTH * u))) * 100 : 0;
      zoomSlider.setAttribute("aria-valuetext", text);
    }
  }
  // Moves smoothly to another view; at once if the system asks for less motion.
  function slideTo(target) {
    cancelAnimationFrame(transition);
    if (reducedMotion.matches || !isOpen) { frameView(target()); return draw(clock.instant); }
    const from = view, startedAt = performance.now();
    const image = (t) => {
      const f = Math.min(Math.max((t - startedAt) / 350, 0), 1), g = f * f * (3 - 2 * f), goal = target();
      transition = f < 1 ? requestAnimationFrame(image) : 0;
      frameView(from.map((v, i) => v + (goal[i] - v) * g));
      draw(clock.instant);
    };
    transition = requestAnimationFrame(image);
  }
  const autoView = () => clampView(auto(clock.instant), whole, u);
  function setAuto() {
    isAuto = true;
    autoButton.setAttribute("aria-pressed", "true");
    slideTo(autoView);
  }
  function setView(v, smooth = false) {
    isAuto = false;
    autoButton.setAttribute("aria-pressed", "false");
    const target = clampView(v, whole, u);
    if (smooth) return slideTo(() => target);
    cancelAnimationFrame(transition);
    transition = 0;
    frameView(target);
    draw(clock.instant);
  }
  // fx, fy: point of the view that does not move, between 0 and 1.
  function zoom(side, fx = 0.5, fy = 0.5) {
    const c = Math.min(Math.max(side, MIN_WIDTH * u), max);
    setView([view[0] + (view[2] - c) * fx, view[1] + (view[2] - c) * fy, c]);
  }
  const pan = (dx, dy) => setView([view[0] + dx, view[1] + dy, view[2]]);
  const fraction = (x, y) => { const b = mapView.getBoundingClientRect(); return [(x - b.left) / b.width, (y - b.top) / b.height]; };

  // The wheel alone scrolls the page; with Ctrl, or by pinching a touchpad, it zooms.
  mapView.addEventListener("wheel", (e) => {
    if (!e.ctrlKey && !e.metaKey) return;
    e.preventDefault();
    zoom(view[2] * Math.exp(Math.min(Math.max(e.deltaY, -60), 60) * 0.006), ...fraction(e.clientX, e.clientY));
  }, { passive: false });
  // Mouse: dragging moves the map.
  mapView.addEventListener("pointerdown", (e) => { if (e.pointerType !== "touch" && e.button === 0) mapView.setPointerCapture(e.pointerId); });
  mapView.addEventListener("pointermove", (e) => {
    if (mapView.hasPointerCapture(e.pointerId) && e.pointerType !== "touch" && (e.movementX || e.movementY)) pan((-e.movementX / size) * view[2], (-e.movementY / size) * view[2]);
  });
  // Touch screen: one finger scrolls the page, two move and zoom.
  let fingers = null;
  const readFingers = ([a, b]) => ({ gap: Math.max(Math.hypot(a.clientX - b.clientX, a.clientY - b.clientY), 1), center: fraction((a.clientX + b.clientX) / 2, (a.clientY + b.clientY) / 2) });
  mapView.addEventListener("touchstart", (e) => { fingers = e.touches.length === 2 ? readFingers(e.touches) : null; if (fingers) e.preventDefault(); }, { passive: false });
  mapView.addEventListener("touchmove", (e) => {
    if (!fingers || e.touches.length !== 2) return;
    e.preventDefault();
    const n = readFingers(e.touches);
    const side = Math.min(Math.max((view[2] * fingers.gap) / n.gap, MIN_WIDTH * u), max);
    setView([view[0] + fingers.center[0] * view[2] - n.center[0] * side, view[1] + fingers.center[1] * view[2] - n.center[1] * side, side]);
    fingers = n;
  }, { passive: false });
  mapView.addEventListener("touchend", () => { fingers = null; });
  mapView.addEventListener("keydown", (e) => {
    if (e.ctrlKey || e.metaKey || e.altKey) return;
    const step = view[2] / 8;
    const action = { ArrowLeft: () => pan(-step, 0), ArrowRight: () => pan(step, 0), ArrowUp: () => pan(0, -step), ArrowDown: () => pan(0, step),
      "+": () => zoom(view[2] / 1.25), "=": () => zoom(view[2] / 1.25), "-": () => zoom(view[2] * 1.25), 0: () => setView(whole, true), a: setAuto, A: setAuto }[e.key];
    if (!action) return;
    e.preventDefault();
    action();
  });

  function draw(ms) {
    for (const { a, g } of marks) {
      const shown = visibleAt(a, ms);
      g.style.display = shown ? "" : "none";
      if (!shown) continue;
      place(g, a, ms);
      g.dataset.etat = stateAt(a, ms);
    }
    notify(ms);
    // Texts follow five times per second: enough to read them.
    const textTick = Math.floor(ms / 200);
    if (textTick === writtenTick) return;
    writtenTick = textTick;
    for (const { a, text } of healthLines) {
      const health = valueAt(a.health, ms);
      text.textContent = health === null ? "" : `${Math.round(health)} % de vie`;
    }
    const bossPositions = boss.filter((a) => visibleAt(a, ms)).map((a) => positionAt(a, ms, r.step_ms));
    for (const { a, text, marker } of playerStates) {
      marker.dataset.etat = stateAt(a, ms);
      const [px, py] = positionAt(a, ms, r.step_ms);
      const distance = bossPositions.length ? Math.min(...bossPositions.map(([bx, by]) => Math.hypot(bx - px, by - py))) / u : null;
      text.textContent = STATES[stateAt(a, ms)] || (distance === null ? "" : `à ${formatNumber(Math.round(distance / 10) * 10)} du boss`);
    }
  }
  const refresh = () => {
    if (!isOpen) return;
    // During a transition, it already frames.
    if (isAuto && !transition) frameView(autoView());
    draw(clock.instant);
  };
  const mapResize = new ResizeObserver(() => {
    const l = mapView.getBoundingClientRect().width;
    if (!l) return;
    size = l;
    frameView(view);
    refresh();
  });
  mapResize.observe(mapView);
  const onMotionChange = () => { auto = autoFrame(r, d.duration_ms, reducedMotion.matches); refresh(); };
  reducedMotion.addEventListener("change", onMotionChange);
  autoButton.setAttribute("aria-pressed", "true");
  let lastInstant = -1;
  clock.subscribe((shown, instant) => { if (instant !== lastInstant) { lastInstant = instant; refresh(); } });

  const falls = players.flatMap((a) => [["à terre", a.downed], ["mort", a.dead]].flatMap(([what, l]) => l.map(([t]) => ({ a, what, t })))).sort((p, q) => p.t - q.t);
  const sample = players[0].player;
  return {
    stop() { cancelAnimationFrame(transition); mapResize.disconnect(); reducedMotion.removeEventListener("change", onMotionChange); },
    // Folded, the map is no longer drawn; reopened, it catches up with the current instant.
    setOpen(open) { isOpen = open; writtenTick = -1; refresh(); },
    content: [
      healthLines.length ? el("p", { class: "vies" }, ...healthLines.flatMap(({ a, text }, i) => [i ? " · " : "", `${a.name} : `, text])) : null,
      el("div", { class: "zoom" }, autoButton, wholeButton, zoomSlider, viewWidth),
      mapView,
      announcement,
      el("ul", { class: "plan-legende" },
        ...[["debout", "debout"], ["a_terre", "à terre"], ["mort", "mort"]].map(([state, text]) => el("li", null, standaloneMarker(d.players[sample], sample, markers, state), `Joueur ${text}`)),
        el("li", null, inlineIcon(enemyMark("boss", markers)), "Boss"), el("li", null, inlineIcon(enemyMark("add", markers)), "Trash et autres ennemis"),
        events.length ? el("li", null, inlineIcon(pictogram("mecanique")), "Mécanique, sur qui la subit") : null),
      el("p", { class: "discret" }, "Distances en unités du jeu. En fond, tous les passages du groupe. Zoom\u00a0: curseur, Ctrl et molette, ou deux doigts\u00a0; glisser déplace la carte."),
      el("h3", null, "Joueurs"),
      el("p", { class: "discret" }, "Choisir un joueur montre son trajet."),
      el("ul", { class: "suivis" }, ...playerStates.map((e) => el("li", null, e.button))),
      el("h3", null, "Joueurs tombés"),
      falls.length ? el("ul", { class: "suivis" }, ...falls.map(({ a, what, t }) => el("li", null,
        el("button", { type: "button", onclick: () => clock.choose(t) }, formatTime(t), ...identity(d.players[a.player], a.player, markers), el("span", { class: "discret" }, what)))))
        : el("p", null, "Personne n'est tombé."),
    ],
  };
}

const SECTIONS = "history-sections"; // folded sections, kept in this browser

// Fills "zone" with the detail of a fight. "markers": see marks.js; "storage": see account.js.
// Returns the function that stops everything.
export function renderFight(zone, d, markers, storage) {
  const clock = createClock(d.duration_ms);
  const hasGroups = new Set(d.players.map((j) => j.subgroup)).size > 1;
  const seconds = d.duration_ms / 1000;
  const targets = createTargetPicker(d, markers.enemies);
  const parts = [
    ["damage", "Dégâts par joueur", renderQuantities(d, clock, markers, targets, { key: "damage", units: "DPS", format: formatNumber, caption: RATE_TEXT, rates: true,
      value: (total) => total / seconds, detail: (total) => `DPS · ${formatShort(total)} dégâts` })],
    ["defiance", "Brisure de défiance", d.defiance ? renderQuantities(d, clock, markers, targets, { key: "defiance", units: "de défiance brisée", format: formatNumber, caption: DEFIANCE_TEXT,
      value: (total) => total, detail: () => "de défiance" }) : { content: [el("p", null, "Ce combat n'a pas de données de défiance.")], stop() {} }],
    ["boons-received", "Boons reçus", renderBoons(d, clock, markers, {
      read: (b, i) => b.received[i],
      explanation: "Part du combat avec le boon ; pour Pouvoir et Stabilité, nombre moyen de cumuls. Choisir un boon montre son évolution.",
    })],
    ["boons-given", "Boons donnés", renderBoons(d, clock, markers, {
      read: (b, i, scope) => b.given[i][scope],
      explanation: "Ce que chaque joueur apporte, en moyenne, à un joueur qui reçoit : part du combat, ou cumuls pour Pouvoir et Stabilité.",
      scopes: [["squad", hasGroups ? "Aux autres joueurs de l'escouade" : "Aux autres joueurs"], ...(hasGroups ? [["subgroup", "Aux autres joueurs de son groupe"]] : []), ["self", "À lui-même"]],
    })],
    ["positions", "Carte", renderPositions(d, clock, markers)],
  ];
  const bar = createCommandBar(clock, targets.element);
  const saved = storage.read(SECTIONS);
  const closed = new Set(Array.isArray(saved) ? saved : []);
  zone.replaceChildren(bar.element, ...parts.map(([id, title, { content, setOpen }]) => {
    setOpen?.(!closed.has(id));
    const section = el("details", { class: "card combat-carte", id, open: !closed.has(id), ontoggle: () => {
      if (closed.has(id) === !section.open) return;
      if (section.open) closed.delete(id); else closed.add(id);
      storage.write(SECTIONS, [...closed]);
      setOpen?.(section.open);
    } }, el("summary", null, el("h2", null, title)), el("div", { class: "combat-contenu" }, ...content.filter(Boolean)));
    return section;
  }));
  const release = keepVisible(bar.element, zone);
  return () => { bar.stop(); targets.stop(); release(); for (const [, , p] of parts) p.stop(); };
}
