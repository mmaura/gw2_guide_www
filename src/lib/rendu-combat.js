// Affichage d'un combat : dégâts, boons et positions. Les noms viennent des logs : toujours insérés comme texte.
import { borner, bornes, cadrerAuto, carreau, carteEntiere, ecrireBoon, ecrireCourt, ecrireNombre, elargir, etatA, gridLines, gridStep, LARGEUR_MIN, milieu, plafond, positionA, rangerBoons, ratesPerSecond, regroupement, regrouper, sommer, sqrtHeight, sqrtTicks, temps, tranche, valeurA, visibleA, writeTick } from "./combats.js";
import { garderVisible } from "./barre-visible.js";
import { ajusterHauteur } from "./panneaux.js";

const SVG = "http://www.w3.org/2000/svg";
function remplir(e, attributs, enfants) {
  for (const [k, v] of Object.entries(attributs ?? {})) {
    if (k.startsWith("on")) e.addEventListener(k.slice(2), v);
    else if (v !== null && v !== undefined && v !== false) e.setAttribute(k, v === true ? "" : v);
  }
  e.append(...enfants.filter((x) => x !== null && x !== undefined));
  return e;
}
export const el = (nom, attributs, ...enfants) => remplir(document.createElement(nom), attributs, enfants);
const svg = (nom, attributs, ...enfants) => remplir(document.createElementNS(SVG, nom), attributs, enfants);

// L'instant est commun à toute la page : la barre, la lecture et les histogrammes le partagent.
// « vu » est l'instant montré : celui que survole le pointeur, sinon l'instant choisi.
function creerHorloge(duree) {
  const abonnes = [];
  let instant = 0, survol = null;
  const signaler = () => { for (const f of abonnes) f(survol ?? instant, instant); };
  return {
    duree,
    vitesse: 1,
    get instant() { return instant; },
    choisir(ms) { instant = Math.min(Math.max(ms, 0), duree); survol = null; signaler(); },
    survoler(ms) { survol = ms; signaler(); },
    abonner(f) { abonnes.push(f); f(survol ?? instant, instant); },
  };
}

// La seule barre de commande de la page. « targets » : choix des cibles, commun à toutes les sections.
function creerBarre(horloge, targets) {
  let image = 0, avant = 0;
  const bouton = el("button", { type: "button", class: "primary lire", onclick: () => (image ? arreter() : lancer()) });
  const montrer = (texte) => { bouton.setAttribute("aria-label", texte); bouton.title = texte; bouton.dataset.lecture = String(texte === "Pause"); };
  const arreter = () => { cancelAnimationFrame(image); image = 0; montrer("Lecture"); };
  const avancer = (t) => {
    // Un onglet mis de côté ne fait pas sauter la lecture.
    horloge.choisir(horloge.instant + Math.min(t - avant, 250) * horloge.vitesse);
    avant = t;
    if (horloge.instant >= horloge.duree) return arreter();
    image = requestAnimationFrame(avancer);
  };
  const lancer = () => {
    if (horloge.instant >= horloge.duree) horloge.choisir(0);
    avant = performance.now();
    montrer("Pause");
    image = requestAnimationFrame(avancer);
  };
  montrer("Lecture");
  const sauter = (s) => el("button", { type: "button", "aria-label": `${s < 0 ? "Reculer" : "Avancer"} de 10 secondes`, onclick: () => horloge.choisir(horloge.instant + s * 1000) }, `${s < 0 ? "−" : "+"}10 s`);
  const vitesse = el("select", { "aria-label": "Vitesse de lecture", onchange: () => { horloge.vitesse = Number(vitesse.value); } },
    ...[0.5, 1, 2, 4, 8, 16].map((v) => el("option", { value: v, selected: v === 1 }, `${v.toLocaleString("fr-FR")} ×`)));
  const sortie = el("output", { class: "instant-temps" });
  const entree = el("input", { type: "range", min: 0, max: horloge.duree, step: 100, value: 0, "aria-label": "Instant du combat",
    oninput: () => horloge.choisir(Number(entree.value)),
    // Le pas de 100 ms sert à la souris ; au clavier, une flèche avance d'une seconde.
    onkeydown: (e) => {
      const s = { ArrowLeft: -1, ArrowDown: -1, ArrowRight: 1, ArrowUp: 1, PageDown: -10, PageUp: 10 }[e.key];
      if (!s) return;
      e.preventDefault();
      horloge.choisir(horloge.instant + s * 1000);
    } });
  horloge.abonner((vu, instant) => {
    entree.value = instant;
    const texte = `${temps(instant)} / ${temps(horloge.duree)}`;
    if (sortie.textContent === texte) return;
    sortie.textContent = texte;
    entree.setAttribute("aria-valuetext", `${temps(instant)} sur ${temps(horloge.duree)}`);
  });
  return { arreter, element: el("div", { class: "commandes", role: "group", "aria-label": "Commandes du combat" }, bouton, sauter(-10), sauter(10), vitesse, targets, el("div", { class: "instant" }, entree, sortie)) };
}

const nommer = (j) => j.character_name || j.account_name;
const intervalle = (d, k) => bornes(d, k).map(temps).join("–");

// Repère d'un joueur : icône de son métier et numéro. Pleine debout, contour à terre, barrée à la mort.
// Sans icône, un disque la remplace. Rayon utile : 17.
function dessinRepere(j, i, reperes) {
  const icone = reperes.metiers[j.specialization?.toLowerCase()];
  const image = (href, classe) => svg("image", { class: classe, href, x: -17, y: -17, width: 34, height: 34 });
  return svg("g", { class: "repere-joueur" },
    ...(icone ? [image(icone.plein, "plein"), image(icone.vide, "vide")] : [svg("circle", { class: "plein", r: 14 }), svg("circle", { class: "vide", r: 13 })]),
    svg("path", { class: "croix-bord", d: "M-15 -15L15 15M15 -15L-15 15" }), svg("path", { class: "croix", d: "M-15 -15L15 15M15 -15L-15 15" }),
    svg("text", { y: 5 }, String(i + 1)));
}
const repereSeul = (j, i, reperes, etat) => svg("svg", { class: "repere-ligne", viewBox: "-18 -18 36 36", "aria-hidden": "true", "data-etat": etat }, dessinRepere(j, i, reperes));
const identite = (j, i, reperes) => [repereSeul(j, i, reperes), el("span", { class: "nom", title: nommer(j) }, nommer(j))];

const GRID_TEXT = " Lignes tous les {minor}, plus visibles tous les {major}.";
const RATE_TEXT = "DPS par tranche de {seconds} s, de 0 au maximum du joueur, écrit en haut à gauche. Échelle en racine carrée (la mi-hauteur vaut le quart du maximum), propre à chaque joueur : ne pas comparer les hauteurs entre joueurs.";
const DEFIANCE_TEXT = "défiance brisée par tranche de {seconds} s, de 0 à {max}.";
const AXIS_WIDTH = 40; // px, same as --axis-width in combats.css
// A scale is { height, lines }: height(v) is a share of the chart height, lines are [{ value, major, label, top }].
const linearScale = (max, lines, unit) => ({ height: (v) => Math.min(v / max, 1), lines: lines.map((l) => ({ ...l, label: l.major && writeTick(l.value, unit) })) });
// Square root scale of one player, up to their own maximum, which is written at the top.
const ownScale = (max) => ({ height: (v) => sqrtHeight(v, max),
  lines: [{ value: max, label: ecrireCourt(max), top: true }, ...sqrtTicks(max).map((value) => ({ value, major: true, label: writeTick(value) }))] });
const gridPath = (lines, height, large) => lines.map(({ value }) => `M0 ${(1 - height(value)).toFixed(4)}H${large}`).join("");
// Labels of the lines, left of the chart. The chart itself has a full text alternative.
const drawAxis = ({ height, lines }) => el("div", { class: "chart-axis", "aria-hidden": "true" },
  ...lines.filter((l) => l.label).map(({ value, label, top }) => el("span", { class: top && "chart-max", style: `bottom: ${height(value) * 100}%` }, label)));

function dessinHistogramme(d, evolution, { height, lines }) {
  const large = d.duration_ms / d.step_ms;
  // Un blanc entre les barres seulement si elles sont assez larges.
  let trace = "";
  evolution.forEach((v, i) => {
    const l = Math.min(1, large - i);
    if (v > 0) trace += `M${(i + l * 0.1).toFixed(2)} 1V${(1 - height(v)).toFixed(3)}h${(l * 0.8).toFixed(2)}V1z`;
  });
  return svg("svg", { viewBox: `0 0 ${large} 1`, preserveAspectRatio: "none", "aria-hidden": "true" },
    svg("path", { class: "grid-minor", d: gridPath(lines.filter((l) => !l.major), height, large) }),
    svg("path", { class: "grid-major", d: gridPath(lines.filter((l) => l.major), height, large) }),
    svg("path", { class: "bars", d: trace }));
}

// Une ligne par joueur : total et barre, puis histogramme, tous à la même échelle sauf « rates ».
// montrer({ lignes: [{ i, valeur, total, evolution }], ecrire, somme, rates, legende, gridMajor, axisUnit }) remplace le contenu.
//   gridMajor: usual step of the visible grid lines; axisUnit: unit written on the axis.
//   evolution : par tranche du serveur, quantités (somme) ou moyennes.
//   rates: shows quantities as rates per second, each player on their own square root scale.
function creerMesures(d, horloge, reperes) {
  const legende = el("p", { class: "discret mesures-legende" });
  const liste = el("ol", { class: "mesures" });
  const element = el("div", null, legende, liste);
  let m = null, vu = 0, actives = [], derniere = -1, groupe = 0;

  function marquer() {
    const e = elargir(d, groupe);
    const k = tranche(e, vu);
    if (k === derniere) return;
    derniere = k;
    const gauche = `${(milieu(e, k) / d.duration_ms) * 100}%`;
    const quand = intervalle(e, k);
    for (const { trait, sortie, valeurs } of actives) {
      trait.style.left = gauche;
      sortie.textContent = `${quand} : ${m.ecrire(valeurs[k])}`;
    }
  }
  function dessiner() {
    const e = elargir(d, groupe);
    const lignes = m.lignes.map((l) => {
      const valeurs = regrouper(d, l.evolution, groupe, m.somme);
      return { ...l, valeurs: valeurs && m.rates ? ratesPerSecond(e, valeurs) : valeurs };
    });
    const maxTemps = plafond(lignes.reduce((x, l) => (l.valeurs ?? []).reduce((y, v) => Math.max(y, v), x), 0));
    const maxTotal = m.memeEchelle ? Math.max(maxTemps, plafond(Math.max(...lignes.map((l) => l.valeur)))) : Math.max(...lignes.map((l) => l.valeur), 0) || 1;
    const hasData = lignes.some((l) => l.valeurs?.some((v) => v > 0));
    const step = hasData && !m.rates ? gridStep(maxTemps, m.gridMajor) : null;
    const shared = linearScale(maxTemps, gridLines(maxTemps, step), m.axisUnit);
    legende.textContent = m.legende(e.step_ms / 1000, maxTemps)
      + (step ? GRID_TEXT.replace("{minor}", writeTick(step.minor, m.axisUnit)).replace("{major}", writeTick(step.major, m.axisUnit)) : "");
    actives = [];
    liste.replaceChildren(...lignes.map(({ i, valeur, total, valeurs }) => {
      const j = d.players[i];
      const barre = el("span", { class: "barre" }, el("span"));
      barre.firstChild.style.width = `${Math.min(valeur / maxTotal, 1) * 100}%`;
      const sortie = el("span", { class: "mesure-instant" });
      let trace = el("p", { class: "discret mesure-temps" }, "Évolution non disponible");
      if (valeurs) {
        const haut = valeurs.reduce((h, v, k) => (v > valeurs[h] ? k : h), 0);
        const scale = m.rates ? ownScale(valeurs[haut]) : shared;
        const trait = el("span", { class: "trait" });
        const chart = el("div", { class: "histogramme", role: "img",
          "aria-label": `${nommer(j)}, évolution : ${m.ecrire(valeur)} sur le combat, au plus ${m.ecrire(valeurs[haut])} de ${intervalle(e, haut).replace("–", " à ")}` },
          dessinHistogramme(e, valeurs, scale), trait);
        trace = el("div", { class: "mesure-temps chart" }, drawAxis(scale), chart);
        const lire = (x) => {
          const r = chart.getBoundingClientRect();
          return Math.min(Math.max((x.clientX - r.left) / r.width, 0), 1) * d.duration_ms;
        };
        chart.addEventListener("pointermove", (x) => (x.buttons ? horloge.choisir(lire(x)) : horloge.survoler(lire(x))));
        chart.addEventListener("pointerdown", (x) => horloge.choisir(lire(x)));
        chart.addEventListener("pointerleave", () => horloge.survoler(null));
        actives.push({ trait, sortie, valeurs });
      }
      return el("li", null,
        el("div", { class: "mesure-joueur" }, ...identite(j, i, reperes), el("span", { class: "discret" }, [j.specialization, j.account_name].filter(Boolean).join(" · "))),
        el("div", { class: "mesure-total" }, el("strong", null, m.ecrire(valeur)), total && el("span", { class: "discret" }, ` ${total}`), barre),
        sortie, trace);
    }));
    derniere = -1;
    marquer();
  }
  const taille = new ResizeObserver(() => {
    const l = Math.max(element.getBoundingClientRect().width - AXIS_WIDTH, 0);
    const g = l && regroupement(d, l);
    if (!g || g === groupe) return;
    groupe = g;
    if (m) dessiner();
  });
  taille.observe(element);
  horloge.abonner((v) => { vu = v; if (m && groupe) marquer(); });
  return { element, montrer(x) { m = x; if (groupe) dessiner(); }, arreter: () => taille.disconnect() };
}

function choix(titre, options, changer) {
  const s = el("select", { onchange: () => changer(s.value) }, ...options.map(([valeur, texte]) => el("option", { value: valeur }, texte)));
  return el("label", { class: "filtre" }, el("span", null, titre), s);
}

// Liste surgissante de cases à cocher : boss, puis autres ennemis réunis par nom.
// Un seul choix pour toute la page : « abonner » appelle f(coches) tout de suite, puis à chaque changement.
function creerCibles(d, icons) {
  const abonnes = [];
  const { targets: cibles } = d;
  const coches = new Set(cibles.flatMap((c, i) => (c.main ? [i] : [])));
  if (!coches.size) cibles.forEach((_, i) => coches.add(i));
  const nom = (c) => (c.other ? "Autres ennemis" : c.count > 1 ? `${c.name} (${c.count})` : c.name);
  const kind = (c) => (c.main ? "boss" : "add");
  // Decorative: the name, and "boss" in the list, are always written.
  const icon = (k) => el("img", { class: "enemy-icon", src: icons[k], alt: "", width: 24, height: 24 });
  const chosenIcons = el("span", { class: "chosen-icons" });
  const resume = el("span", { class: "nom" });
  const id = "cibles-panneau";
  const bouton = el("button", { type: "button", "aria-expanded": "false", "aria-controls": id, onclick: () => ouvrir(panneau.hidden) }, chosenIcons, resume, el("span", { class: "fleche", "aria-hidden": "true" }));
  const cases = cibles.map((c, i) => el("input", { type: "checkbox", onchange: (e) => { if (e.target.checked) coches.add(i); else coches.delete(i); signaler(); } }));
  const raccourci = (texte, garder) => el("button", { type: "button", onclick: () => { coches.clear(); cibles.forEach((c, i) => garder(c) && coches.add(i)); signaler(); } }, texte);
  const panneau = el("div", { class: "cibles-panneau", id, role: "group", "aria-label": "Cibles à compter", hidden: true },
    el("div", { class: "cibles-raccourcis" }, cibles.some((c) => c.main) ? raccourci("Boss seul", (c) => c.main) : null, raccourci("Toutes", () => true)),
    ...cibles.map((c, i) => el("label", null, cases[i], icon(kind(c)), el("span", { class: "target-name" }, nom(c), c.main ? el("span", { class: "discret" }, " · boss") : null),
      el("span", { class: "discret" }, ecrireCourt(d.players.reduce((s, j) => s + (j.damage[i]?.total ?? 0), 0))))),
    cibles.some((c) => c.other) ? el("p", { class: "discret" }, "« Autres ennemis » : ce que le log compte dans le total sans nommer la cible.") : null);
  const zone = el("div", { class: "cibles" }, el("span", { class: "cibles-titre" }, "Cibles"), bouton, panneau);
  const dehors = (e) => { if (!zone.contains(e.target)) ouvrir(false); };
  function ouvrir(oui) {
    panneau.hidden = !oui;
    bouton.setAttribute("aria-expanded", String(oui));
    document[oui ? "addEventListener" : "removeEventListener"]("pointerdown", dehors);
    ajusterHauteur(panneau);
  }
  zone.addEventListener("keydown", (e) => {
    if (e.key !== "Escape" || panneau.hidden) return;
    e.stopPropagation();
    ouvrir(false);
    bouton.focus();
  });
  // Au clavier, quitter la liste la ferme. Un clic dans la liste, hors d'une case, n'est pas une sortie.
  zone.addEventListener("focusout", (e) => { if (e.relatedTarget && !zone.contains(e.relatedTarget)) ouvrir(false); });
  function signaler() {
    cases.forEach((c, i) => { c.checked = coches.has(i); });
    const l = [...coches].sort((a, b) => a - b).map((i) => nom(cibles[i]));
    resume.textContent = !l.length ? "Aucune" : l.length === cibles.length && l.length > 1 ? "Toutes" : l.length > 2 ? `${l[0]} et ${l.length - 1} autres` : l.join(", ");
    chosenIcons.replaceChildren(...["boss", "add"].filter((k) => [...coches].some((i) => kind(cibles[i]) === k)).map(icon));
    bouton.setAttribute("aria-label", `Cibles : ${resume.textContent}`);
    for (const f of abonnes) f(coches);
  }
  signaler();
  return { element: zone, abonner(f) { abonnes.push(f); f(coches); }, arreter: () => ouvrir(false) };
}

// Dégâts et défiance : mêmes lignes, triées, pour les cibles cochées.
function rendreQuantites(d, horloge, reperes, cibles, { cle, unites, ecrire, valeur, detail, rates, legende }) {
  const mesures = creerMesures(d, horloge, reperes);
  const n = Math.ceil(d.duration_ms / d.step_ms);
  cibles.abonner((coches) => {
    const lignes = d.players.map((j, i) => {
      const q = sommer(j[cle], coches, n);
      return { i, valeur: valeur(q.total), total: detail(q.total), evolution: q.timeline };
    }).sort((a, b) => b.valeur - a.valeur || a.i - b.i);
    const equipe = ecrire(lignes.reduce((s, l) => s + l.valeur, 0));
    mesures.montrer({ lignes, ecrire, somme: true, rates,
      legende: (pas, max) => (coches.size ? `Équipe : ${equipe} ${unites}. Histogrammes : ${legende.replace("{seconds}", pas).replace("{max}", ecrire(max))}` : "Aucune cible choisie.") });
  });
  return { contenu: [mesures.element], arreter: mesures.arreter };
}

const VISIBLE_BOONS = 3;
// Tableau des totaux, un boon par ligne ; le boon choisi est détaillé dessous.
// Trois boons sont visibles, les autres viennent en défilant.
function rendreBoons(d, horloge, reperes, { lire, explication, portees }) {
  const boons = rangerBoons(d.boons);
  if (!boons.length) return { contenu: [el("p", null, "Ce combat n'a pas de données de boons.")], arreter() {} };
  const mesures = creerMesures(d, horloge, reperes);
  // Le nom est toujours écrit à côté de l'icône.
  const nommerBoon = (b) => [reperes.boons[b.id] ? el("img", { src: reperes.boons[b.id], alt: "", width: 24, height: 24 }) : null, b.name];
  const titre = el("h3", { class: "titre-boon" });
  const tableau = el("div", { class: "tableau tableau-boons", tabindex: "0", role: "region", "aria-label": "Totaux par boon et par joueur" });
  // Row heights depend on fonts and zoom, so the visible height is measured.
  const fitHeight = () => {
    const [head, ...rows] = tableau.querySelectorAll("tr");
    const { top, height: headHeight } = head.getBoundingClientRect();
    if (!headHeight) return; // folded section
    // Row tops and bottoms move together when scrolled; the sticky header cells do not matter here.
    const height = rows[Math.min(VISIBLE_BOONS, rows.length) - 1].getBoundingClientRect().bottom - top;
    tableau.style.setProperty("--head-height", `${headHeight}px`);
    // A horizontal scrollbar takes its room inside the box.
    tableau.style.maxHeight = rows.length > VISIBLE_BOONS ? `${height + tableau.offsetHeight - tableau.clientHeight}px` : "";
  };
  const resize = new ResizeObserver(fitHeight);
  resize.observe(tableau);
  // At the keyboard, the whole table comes out from under the command bar, not only the focused boon.
  tableau.addEventListener("focusin", (e) => { if (e.target.matches(":focus-visible")) tableau.scrollIntoView({ block: "nearest" }); });
  let choisi = boons[0].id, portee = portees?.[0][0];
  const valeurs = (b) => d.players.map((_, i) => lire(b, i, portee));

  function montrer() {
    const { scrollTop, scrollLeft } = tableau;
    tableau.replaceChildren(el("table", null,
      el("thead", null, el("tr", null, el("th", { scope: "col" }, "Boon"),
        ...d.players.map((j, i) => el("th", { scope: "col" }, el("span", { class: "colonne" }, ...identite(j, i, reperes)))))),
      el("tbody", null, ...boons.map((b) => el("tr", { class: b.id === choisi && "choisi" },
        el("th", { scope: "row" }, el("button", { type: "button", title: b.name, "data-boon": b.id, "aria-pressed": String(b.id === choisi), onclick: () => choisir(b.id) }, ...nommerBoon(b).filter(Boolean))),
        ...valeurs(b).map((m) => el("td", { class: !m?.value && "rien" }, m?.value ? ecrireBoon(m.value, b.stackable) : "0")))))));
    fitHeight();
    tableau.scrollTo(scrollLeft, scrollTop);
    const b = boons.find((x) => x.id === choisi);
    titre.replaceChildren(...nommerBoon(b).filter(Boolean));
    const zero = Array(Math.ceil(d.duration_ms / d.step_ms)).fill(0);
    mesures.montrer({
      lignes: valeurs(b).map((m, i) => ({ i, valeur: m?.value ?? 0, evolution: m ? m.timeline : zero,
        total: b.stackable ? `cumuls${m?.presence ? ` · présent ${ecrireBoon(m.presence)}` : ""}` : "du temps" })),
      ecrire: (v) => ecrireBoon(v, b.stackable), memeEchelle: true, gridMajor: b.stackable ? 10 : 20, axisUnit: b.stackable ? "" : "%",
      legende: (pas, max) => `Histogrammes : tranches de ${pas} s, de 0 à ${max.toLocaleString("fr-FR")} ${b.stackable ? (max > 1 ? "cumuls" : "cumul") : "%"}.`,
    });
  }
  function choisir(id) {
    choisi = id;
    montrer();
    tableau.querySelector(`[data-boon="${id}"]`).focus({ preventScroll: true });
  }
  montrer();
  return { arreter() { resize.disconnect(); mesures.arreter(); }, contenu: [el("p", { class: "discret" }, explication),
    portees && choix("Donnés", portees, (v) => { portee = v; montrer(); }), tableau, titre, mesures.element] };
}

const ETATS = { debout: "", a_terre: "à terre", mort: "mort", absent: "absent" };
// Drawn for this site: a warning sign. Bosses and adds use the official event icons, see marques.js.
const PICTOS = {
  mecanique: () => [svg("path", { class: "corps", d: "M0 -10L11 9H-11Z" }), svg("path", { class: "creux", d: "M-1.500 -4H1.500L1 3H-1ZM-1.200 5H1.200V7H-1.200Z" })],
};
const picto = (nom) => svg("g", { class: `picto ${nom}` }, ...PICTOS[nom]());
const ENEMY_SIZES = { boss: 38, add: 28 };
const enemyMark = (kind, { enemies }) => {
  const size = ENEMY_SIZES[kind];
  return svg("image", { href: enemies[kind], x: -size / 2, y: -size / 2, width: size, height: size });
};
const enLigne = (...enfants) => svg("svg", { class: "repere-ligne", viewBox: "-19 -19 38 38", "aria-hidden": "true" }, ...enfants);

function rendrePositions(d, horloge, reperes) {
  const r = d.replay;
  if (!r) return { contenu: [el("p", null, "Ce combat n'a pas de données de position.")], arreter() {}, ouvrir() {} };
  const u = r.pixels_per_unit;
  const entiere = carteEntiere(r);
  const calme = matchMedia("(prefers-reduced-motion: reduce)");
  let auto = cadrerAuto(r, d.duration_ms, calme.matches);
  const tracer = (p) => p.reduce((s, v, i) => s + (i ? (i % 2 ? " " : "L") : "M") + v, "");
  const joueurs = r.actors.filter((a) => a.player !== null).sort((a, b) => a.player - b.player);
  const boss = r.actors.filter((a) => a.main);
  const trajet = svg("path", { class: "trajet" });
  const grille = svg("path", { class: "grille" });
  const couche = svg("g");
  const plan = svg("svg", { class: "plan", tabindex: 0, role: "application",
    "aria-label": "Carte vue de dessus. Flèches : déplacer. Plus et moins : zoomer. 0 : toute la carte. A : zoom automatique. La liste des joueurs, plus bas, donne leur état." },
    grille, svg("path", { class: "passages", d: joueurs.map((a) => tracer(a.positions)).join("") }), trajet, couche);
  // Ennemis dessous, puis boss, puis joueurs.
  const marques = [...r.actors.filter((a) => a.player === null && !a.main), ...boss, ...joueurs].map((a) => {
    const g = svg("g", { class: `acteur ${a.player !== null ? "joueur" : a.main ? "boss" : "ennemi"}` }, svg("title", null, a.name));
    if (a.player !== null) g.append(svg("circle", { class: "anneau", r: 19 }), dessinRepere(d.players[a.player], a.player, reperes));
    else g.append(enemyMark(a.main ? "boss" : "add", reperes), a.main ? svg("path", { class: "croix", d: "M-14 -14L14 14M14 -14L-14 14" }) : "");
    couche.append(g);
    return { a, g };
  });

  // Mécaniques : un signe au-dessus de l'acteur touché, avec leur nom, pendant 2 s de lecture au moins.
  const evenements = r.mechanics.flatMap((m) => m.events.map(([t, i]) => ({ t, a: r.actors[i], m }))).sort((p, q) => p.t - q.t);
  const signes = svg("g");
  couche.append(signes);
  const annonce = el("p", { class: "discret mecaniques" });
  let montrees = "";
  function signaler(ms) {
    const actives = evenements.filter(({ t }) => t <= ms && ms < t + 2000 * Math.max(1, horloge.vitesse / 2));
    const cle = actives.map(({ t, a, m }) => `${t} ${a.name} ${m.name}`).join();
    if (cle !== montrees) {
      montrees = cle;
      const noms = new Map();
      for (const { m, a } of actives) noms.set(m, (noms.get(m) ?? new Set()).add(a.player === null ? a.name : nommer(d.players[a.player])));
      annonce.textContent = [...noms].map(([m, l]) => `${m.name} : ${[...l].join(", ")}`).join(" · ");
      const nommees = new Set(), parActeur = new Map();
      signes.replaceChildren(...actives.filter(({ m, a }) => { const l = parActeur.get(a) ?? new Set(); const neuf = !l.has(m); parActeur.set(a, l.add(m)); return neuf; }).map(({ a, m }) => {
        // Le nom n'est écrit qu'une fois quand plusieurs joueurs sont touchés.
        const rang = [...parActeur.get(a)].indexOf(m);
        const g = svg("g", { class: "signe" }, svg("g", { transform: `translate(0 ${-27 - rang * 20})` }, picto("mecanique"), nommees.has(m) ? "" : svg("text", { y: 5 }, m.name)));
        nommees.add(m);
        g.acteur = a;
        return g;
      }));
    }
    for (const g of signes.children) {
      // Près du bord droit, le nom s'écrit à gauche du signe.
      const x = poser(g, g.acteur, ms);
      g.classList.toggle("inverse", x > vue[0] + vue[2] * 0.65);
    }
  }

  let suivi = null;
  const suivre = (a) => {
    suivi = suivi === a ? null : a;
    trajet.setAttribute("d", suivi ? tracer(suivi.positions) : "");
    for (const m of marques) m.g.classList.toggle("suivi", m.a === suivi);
    for (const e of etats) e.bouton.setAttribute("aria-pressed", String(e.a === suivi));
  };
  const etats = joueurs.map((a) => {
    const texte = el("span", { class: "discret" });
    const bouton = el("button", { type: "button", "aria-pressed": "false", onclick: () => suivre(a) }, ...identite(d.players[a.player], a.player, reperes), texte);
    return { a, bouton, texte, repere: bouton.querySelector(".repere-ligne") };
  });
  const vies = boss.map((a) => ({ a, texte: el("strong") }));

  // Vue : [x, y, côté] en pixels du plan d'Elite Insights.
  let vue = entiere, automatique = true, taille = 0, echelle = 1, ecrit = -1, ouvert = true, pasGrille = 0, transition = 0;
  const poser = (g, a, ms) => {
    const [px, py] = positionA(a, ms, r.step_ms);
    g.setAttribute("transform", `translate(${px.toFixed(2)} ${py.toFixed(2)}) scale(${echelle.toFixed(4)})`);
    return px;
  };
  const [ex, ey, max] = entiere;
  const curseurZoom = el("input", { type: "range", min: 0, max: 100, step: 1, "aria-label": "Zoom de la carte", oninput: () => zoomer(max * (LARGEUR_MIN * u / max) ** (curseurZoom.value / 100)) });
  const largeurVue = el("output");
  const boutonAuto = el("button", { type: "button", onclick: () => reglerAuto() }, "Zoom auto");
  const boutonEntier = el("button", { type: "button", onclick: () => manuel(entiere, true) }, "Toute la carte");

  function cadrer(v) {
    vue = v;
    const [x, y, cote] = v;
    plan.setAttribute("viewBox", `${x.toFixed(2)} ${y.toFixed(2)} ${cote.toFixed(2)} ${cote.toFixed(2)}`);
    // Repères de taille constante à l'écran, un peu plus petits sur un petit plan.
    echelle = taille ? (cote / taille) * Math.min(1, Math.max(0.72, taille / 480)) : 1;
    const c = carreau(cote / u);
    if (c !== pasGrille) {
      pasGrille = c;
      const p = c * u;
      let trace = "";
      for (let g = ex; g <= ex + max; g += p) trace += `M${g} ${ey}v${max}`;
      for (let g = ey; g <= ey + max; g += p) trace += `M${ex} ${g}h${max}`;
      grille.setAttribute("d", trace);
    }
    const texte = `${ecrireNombre(Math.round(cote / u / 10) * 10)} unités de large, carreaux de ${ecrireNombre(c)}`;
    if (largeurVue.textContent !== texte) {
      largeurVue.textContent = texte;
      curseurZoom.value = max > LARGEUR_MIN * u ? (Math.log(max / cote) / Math.log(max / (LARGEUR_MIN * u))) * 100 : 0;
      curseurZoom.setAttribute("aria-valuetext", texte);
    }
  }
  // Passe en douceur à une autre vue ; d'un coup si le système demande moins de mouvement.
  function glisserVers(cible) {
    cancelAnimationFrame(transition);
    if (calme.matches || !ouvert) { cadrer(cible()); return dessiner(horloge.instant); }
    const depart = vue, debut = performance.now();
    const image = (t) => {
      const f = Math.min(Math.max((t - debut) / 350, 0), 1), g = f * f * (3 - 2 * f), but = cible();
      transition = f < 1 ? requestAnimationFrame(image) : 0;
      cadrer(depart.map((v, i) => v + (but[i] - v) * g));
      dessiner(horloge.instant);
    };
    transition = requestAnimationFrame(image);
  }
  const vueAuto = () => borner(auto(horloge.instant), entiere, u);
  function reglerAuto() {
    automatique = true;
    boutonAuto.setAttribute("aria-pressed", "true");
    glisserVers(vueAuto);
  }
  function manuel(v, doux = false) {
    automatique = false;
    boutonAuto.setAttribute("aria-pressed", "false");
    const cible = borner(v, entiere, u);
    if (doux) return glisserVers(() => cible);
    cancelAnimationFrame(transition);
    transition = 0;
    cadrer(cible);
    dessiner(horloge.instant);
  }
  // fx, fy : point de la vue qui ne bouge pas, entre 0 et 1.
  function zoomer(cote, fx = 0.5, fy = 0.5) {
    const c = Math.min(Math.max(cote, LARGEUR_MIN * u), max);
    manuel([vue[0] + (vue[2] - c) * fx, vue[1] + (vue[2] - c) * fy, c]);
  }
  const deplacer = (dx, dy) => manuel([vue[0] + dx, vue[1] + dy, vue[2]]);
  const fraction = (x, y) => { const b = plan.getBoundingClientRect(); return [(x - b.left) / b.width, (y - b.top) / b.height]; };

  // La molette seule fait défiler la page ; avec Ctrl, ou en pinçant un pavé tactile, elle zoome.
  plan.addEventListener("wheel", (e) => {
    if (!e.ctrlKey && !e.metaKey) return;
    e.preventDefault();
    zoomer(vue[2] * Math.exp(Math.min(Math.max(e.deltaY, -60), 60) * 0.006), ...fraction(e.clientX, e.clientY));
  }, { passive: false });
  // Souris : glisser déplace la carte.
  plan.addEventListener("pointerdown", (e) => { if (e.pointerType !== "touch" && e.button === 0) plan.setPointerCapture(e.pointerId); });
  plan.addEventListener("pointermove", (e) => {
    if (plan.hasPointerCapture(e.pointerId) && e.pointerType !== "touch" && (e.movementX || e.movementY)) deplacer((-e.movementX / taille) * vue[2], (-e.movementY / taille) * vue[2]);
  });
  // Écran tactile : un doigt fait défiler la page, deux déplacent et zooment.
  let doigts = null;
  const lireDoigts = ([a, b]) => ({ ecart: Math.max(Math.hypot(a.clientX - b.clientX, a.clientY - b.clientY), 1), milieu: fraction((a.clientX + b.clientX) / 2, (a.clientY + b.clientY) / 2) });
  plan.addEventListener("touchstart", (e) => { doigts = e.touches.length === 2 ? lireDoigts(e.touches) : null; if (doigts) e.preventDefault(); }, { passive: false });
  plan.addEventListener("touchmove", (e) => {
    if (!doigts || e.touches.length !== 2) return;
    e.preventDefault();
    const n = lireDoigts(e.touches);
    const cote = Math.min(Math.max((vue[2] * doigts.ecart) / n.ecart, LARGEUR_MIN * u), max);
    manuel([vue[0] + doigts.milieu[0] * vue[2] - n.milieu[0] * cote, vue[1] + doigts.milieu[1] * vue[2] - n.milieu[1] * cote, cote]);
    doigts = n;
  }, { passive: false });
  plan.addEventListener("touchend", () => { doigts = null; });
  plan.addEventListener("keydown", (e) => {
    if (e.ctrlKey || e.metaKey || e.altKey) return;
    const pas = vue[2] / 8;
    const action = { ArrowLeft: () => deplacer(-pas, 0), ArrowRight: () => deplacer(pas, 0), ArrowUp: () => deplacer(0, -pas), ArrowDown: () => deplacer(0, pas),
      "+": () => zoomer(vue[2] / 1.25), "=": () => zoomer(vue[2] / 1.25), "-": () => zoomer(vue[2] * 1.25), 0: () => manuel(entiere, true), a: reglerAuto, A: reglerAuto }[e.key];
    if (!action) return;
    e.preventDefault();
    action();
  });

  function dessiner(ms) {
    for (const { a, g } of marques) {
      const vu = visibleA(a, ms);
      g.style.display = vu ? "" : "none";
      if (!vu) continue;
      poser(g, a, ms);
      g.dataset.etat = etatA(a, ms);
    }
    signaler(ms);
    // Les textes suivent cinq fois par seconde : assez pour les lire.
    const pasTexte = Math.floor(ms / 200);
    if (pasTexte === ecrit) return;
    ecrit = pasTexte;
    for (const { a, texte } of vies) {
      const vie = valeurA(a.health, ms);
      texte.textContent = vie === null ? "" : `${Math.round(vie)} % de vie`;
    }
    const cibles = boss.filter((a) => visibleA(a, ms)).map((a) => positionA(a, ms, r.step_ms));
    for (const { a, texte, repere } of etats) {
      repere.dataset.etat = etatA(a, ms);
      const [px, py] = positionA(a, ms, r.step_ms);
      const loin = cibles.length ? Math.min(...cibles.map(([bx, by]) => Math.hypot(bx - px, by - py))) / u : null;
      texte.textContent = ETATS[etatA(a, ms)] || (loin === null ? "" : `à ${ecrireNombre(Math.round(loin / 10) * 10)} du boss`);
    }
  }
  const actualiser = () => {
    if (!ouvert) return;
    // Pendant une transition, celle-ci cadre déjà.
    if (automatique && !transition) cadrer(vueAuto());
    dessiner(horloge.instant);
  };
  const mesurer = new ResizeObserver(() => {
    const l = plan.getBoundingClientRect().width;
    if (!l) return;
    taille = l;
    cadrer(vue);
    actualiser();
  });
  mesurer.observe(plan);
  const changerCalme = () => { auto = cadrerAuto(r, d.duration_ms, calme.matches); actualiser(); };
  calme.addEventListener("change", changerCalme);
  boutonAuto.setAttribute("aria-pressed", "true");
  let dernier = -1;
  horloge.abonner((vu, instant) => { if (instant !== dernier) { dernier = instant; actualiser(); } });

  const chutes = joueurs.flatMap((a) => [["à terre", a.downed], ["mort", a.dead]].flatMap(([quoi, l]) => l.map(([t]) => ({ a, quoi, t })))).sort((p, q) => p.t - q.t);
  const exemple = joueurs[0].player;
  return {
    arreter() { cancelAnimationFrame(transition); mesurer.disconnect(); calme.removeEventListener("change", changerCalme); },
    // Repliée, la carte n'est plus dessinée ; rouverte, elle rattrape l'instant courant.
    ouvrir(oui) { ouvert = oui; ecrit = -1; actualiser(); },
    contenu: [
      vies.length ? el("p", { class: "vies" }, ...vies.flatMap(({ a, texte }, i) => [i ? " · " : "", `${a.name} : `, texte])) : null,
      el("div", { class: "zoom" }, boutonAuto, boutonEntier, curseurZoom, largeurVue),
      plan,
      annonce,
      el("ul", { class: "plan-legende" },
        ...[["debout", "debout"], ["a_terre", "à terre"], ["mort", "mort"]].map(([etat, texte]) => el("li", null, repereSeul(d.players[exemple], exemple, reperes, etat), `Joueur ${texte}`)),
        el("li", null, enLigne(enemyMark("boss", reperes)), "Boss"), el("li", null, enLigne(enemyMark("add", reperes)), "Trash et autres ennemis"),
        evenements.length ? el("li", null, enLigne(picto("mecanique")), "Mécanique, sur qui la subit") : null),
      el("p", { class: "discret" }, "Distances en unités du jeu. En fond, tous les passages du groupe. Zoom\u00a0: curseur, Ctrl et molette, ou deux doigts\u00a0; glisser déplace la carte."),
      el("h3", null, "Joueurs"),
      el("p", { class: "discret" }, "Choisir un joueur montre son trajet."),
      el("ul", { class: "suivis" }, ...etats.map((e) => el("li", null, e.bouton))),
      el("h3", null, "Joueurs tombés"),
      chutes.length ? el("ul", { class: "suivis" }, ...chutes.map(({ a, quoi, t }) => el("li", null,
        el("button", { type: "button", onclick: () => horloge.choisir(t) }, temps(t), ...identite(d.players[a.player], a.player, reperes), el("span", { class: "discret" }, quoi)))))
        : el("p", null, "Personne n'est tombé."),
    ],
  };
}

const SECTIONS = "historique-sections"; // sections repliées, gardées dans ce navigateur

// Remplit « zone » avec le détail d'un combat. « reperes » : voir marques.js ; « magasin » : voir compte.js.
// Rend la fonction qui arrête tout.
export function rendreCombat(zone, d, reperes, magasin) {
  const horloge = creerHorloge(d.duration_ms);
  const groupes = new Set(d.players.map((j) => j.subgroup)).size > 1;
  const secondes = d.duration_ms / 1000;
  const cibles = creerCibles(d, reperes.enemies);
  const parties = [
    ["degats", "Dégâts par joueur", rendreQuantites(d, horloge, reperes, cibles, { cle: "damage", unites: "DPS", ecrire: ecrireNombre, legende: RATE_TEXT, rates: true,
      valeur: (total) => total / secondes, detail: (total) => `DPS · ${ecrireCourt(total)} dégâts` })],
    ["defiance", "Brisure de défiance", d.defiance ? rendreQuantites(d, horloge, reperes, cibles, { cle: "defiance", unites: "de défiance brisée", ecrire: ecrireNombre, legende: DEFIANCE_TEXT,
      valeur: (total) => total, detail: () => "de défiance" }) : { contenu: [el("p", null, "Ce combat n'a pas de données de défiance.")], arreter() {} }],
    ["boons-recus", "Boons reçus", rendreBoons(d, horloge, reperes, {
      lire: (b, i) => b.received[i],
      explication: "Part du combat avec le boon ; pour Pouvoir et Stabilité, nombre moyen de cumuls. Choisir un boon montre son évolution.",
    })],
    ["boons-donnes", "Boons donnés", rendreBoons(d, horloge, reperes, {
      lire: (b, i, portee) => b.given[i][portee],
      explication: "Ce que chaque joueur apporte, en moyenne, à un joueur qui reçoit : part du combat, ou cumuls pour Pouvoir et Stabilité.",
      portees: [["squad", groupes ? "Aux autres joueurs de l'escouade" : "Aux autres joueurs"], ...(groupes ? [["subgroup", "Aux autres joueurs de son groupe"]] : []), ["self", "À lui-même"]],
    })],
    ["positions", "Carte", rendrePositions(d, horloge, reperes)],
  ];
  const barre = creerBarre(horloge, cibles.element);
  const lues = magasin.lire(SECTIONS);
  const fermees = new Set(Array.isArray(lues) ? lues : []);
  zone.replaceChildren(barre.element, ...parties.map(([id, titre, { contenu, ouvrir }]) => {
    ouvrir?.(!fermees.has(id));
    const section = el("details", { class: "card combat-carte", id, open: !fermees.has(id), ontoggle: () => {
      if (fermees.has(id) === !section.open) return;
      if (section.open) fermees.delete(id); else fermees.add(id);
      magasin.ecrire(SECTIONS, [...fermees]);
      ouvrir?.(section.open);
    } }, el("summary", null, el("h2", null, titre)), el("div", { class: "combat-contenu" }, ...contenu.filter(Boolean)));
    return section;
  }));
  const lacher = garderVisible(barre.element, zone);
  return () => { barre.arreter(); cibles.arreter(); lacher(); for (const [, , p] of parties) p.arreter(); };
}
