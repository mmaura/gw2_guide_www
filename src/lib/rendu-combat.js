// Affichage d'un combat : dégâts, boons et positions. Les noms viennent des logs : toujours insérés comme texte.
import { borner, bornes, cadrerAuto, carreau, carteEntiere, ecrireBoon, ecrireCourt, ecrireNombre, elargir, etatA, LARGEUR_MIN, milieu, plafond, positionA, rangerBoons, regroupement, regrouper, sommer, temps, tranche, valeurA, visibleA } from "./combats.js";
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

// La seule barre de commande de la page.
function creerBarre(horloge) {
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
  return { arreter, element: el("div", { class: "commandes", role: "group", "aria-label": "Lecture du combat" }, bouton, sauter(-10), sauter(10), vitesse, el("div", { class: "instant" }, entree, sortie)) };
}

const nommer = (j) => j.personnage || j.compte;
const intervalle = (d, k) => bornes(d, k).map(temps).join("–");

// Repère d'un joueur : icône de son métier et numéro. Pleine debout, contour à terre, barrée à la mort.
// Sans icône, un disque la remplace. Rayon utile : 17.
function dessinRepere(j, i, reperes) {
  const icone = reperes.metiers[j.specialisation?.toLowerCase()];
  const image = (href, classe) => svg("image", { class: classe, href, x: -17, y: -17, width: 34, height: 34 });
  return svg("g", { class: "repere-joueur" },
    ...(icone ? [image(icone.plein, "plein"), image(icone.vide, "vide")] : [svg("circle", { class: "plein", r: 14 }), svg("circle", { class: "vide", r: 13 })]),
    svg("path", { class: "croix-bord", d: "M-15 -15L15 15M15 -15L-15 15" }), svg("path", { class: "croix", d: "M-15 -15L15 15M15 -15L-15 15" }),
    svg("text", { y: 5 }, String(i + 1)));
}
const repereSeul = (j, i, reperes, etat) => svg("svg", { class: "repere-ligne", viewBox: "-18 -18 36 36", "aria-hidden": "true", "data-etat": etat }, dessinRepere(j, i, reperes));
const identite = (j, i, reperes) => [repereSeul(j, i, reperes), el("span", { class: "nom", title: nommer(j) }, nommer(j))];

function dessinHistogramme(d, evolution, max) {
  const large = d.duree_ms / d.pas_ms;
  // Un blanc entre les barres seulement si elles sont assez larges.
  let trace = "";
  evolution.forEach((v, i) => {
    const l = Math.min(1, large - i);
    if (v > 0) trace += `M${(i + l * 0.1).toFixed(2)} 1V${(1 - Math.min(v / max, 1)).toFixed(3)}h${(l * 0.8).toFixed(2)}V1z`;
  });
  return svg("svg", { viewBox: `0 0 ${large} 1`, preserveAspectRatio: "none", "aria-hidden": "true" }, svg("path", { d: trace }));
}

// Une ligne par joueur : total et barre, puis histogramme, tous à la même échelle.
// montrer({ lignes: [{ i, valeur, total, evolution }], ecrire, somme, convertir, plafonner, legende }) remplace le contenu.
//   evolution : par tranche du serveur, quantités (somme) ou moyennes ; convertir(v, ms) en donne la valeur affichée.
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
    const quand = intervalle(e, k);
    const gauche = `${(milieu(e, k) / d.duree_ms) * 100}%`;
    for (const { trait, sortie, valeurs } of actives) {
      trait.style.left = gauche;
      sortie.textContent = `${quand} : ${m.ecrire(valeurs[k])}`;
    }
  }
  function dessiner() {
    const e = elargir(d, groupe);
    const convertir = m.convertir ?? ((v) => v);
    const lignes = m.lignes.map((l) => ({ ...l, valeurs: regrouper(d, l.evolution, groupe, m.somme)?.map((v, k) => { const [a, b] = bornes(e, k); return convertir(v, b - a); }) }));
    const maxTemps = plafond(lignes.reduce((x, l) => (l.valeurs ?? []).reduce((y, v) => Math.max(y, v), x), 0));
    const maxTotal = m.memeEchelle ? Math.max(maxTemps, plafond(Math.max(...lignes.map((l) => l.valeur)))) : Math.max(...lignes.map((l) => l.valeur), 0) || 1;
    legende.textContent = m.legende(e.pas_ms / 1000, maxTemps);
    actives = [];
    liste.replaceChildren(...lignes.map(({ i, valeur, total, valeurs }) => {
      const j = d.joueurs[i];
      const barre = el("span", { class: "barre" }, el("span"));
      barre.firstChild.style.width = `${Math.min(valeur / maxTotal, 1) * 100}%`;
      const sortie = el("span", { class: "mesure-instant" });
      let trace = el("p", { class: "discret mesure-temps" }, "Évolution non disponible");
      if (valeurs) {
        const haut = valeurs.reduce((h, v, k) => (v > valeurs[h] ? k : h), 0);
        const trait = el("span", { class: "trait" });
        trace = el("div", { class: "mesure-temps histogramme", role: "img",
          "aria-label": `${nommer(j)}, évolution : ${m.ecrire(valeur)} sur le combat, au plus ${m.ecrire(valeurs[haut])} de ${intervalle(e, haut).replace("–", " à ")}` },
          dessinHistogramme(e, valeurs, maxTemps), trait);
        const lire = (x) => {
          const r = trace.getBoundingClientRect();
          return Math.min(Math.max((x.clientX - r.left) / r.width, 0), 1) * d.duree_ms;
        };
        trace.addEventListener("pointermove", (x) => (x.buttons ? horloge.choisir(lire(x)) : horloge.survoler(lire(x))));
        trace.addEventListener("pointerdown", (x) => horloge.choisir(lire(x)));
        trace.addEventListener("pointerleave", () => horloge.survoler(null));
        actives.push({ trait, sortie, valeurs });
      }
      return el("li", null,
        el("div", { class: "mesure-joueur" }, ...identite(j, i, reperes), el("span", { class: "discret" }, [j.specialisation, j.compte].filter(Boolean).join(" · "))),
        el("div", { class: "mesure-total" }, el("strong", null, m.ecrire(valeur)), total && el("span", { class: "discret" }, ` ${total}`), barre),
        sortie, trace);
    }));
    derniere = -1;
    marquer();
  }
  const taille = new ResizeObserver(() => {
    const l = element.getBoundingClientRect().width;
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
let prochain = 0;
function choisirCibles(d, cle, ecrire, changer) {
  const { cibles } = d;
  const coches = new Set(cibles.flatMap((c, i) => (c.principal ? [i] : [])));
  if (!coches.size) cibles.forEach((_, i) => coches.add(i));
  const nom = (c) => (c.autres ? "Autres ennemis" : c.nombre > 1 ? `${c.nom} (${c.nombre})` : c.nom);
  const resume = el("span", { class: "nom" });
  const id = `cibles-${++prochain}`;
  const bouton = el("button", { type: "button", "aria-expanded": "false", "aria-controls": id, onclick: () => ouvrir(panneau.hidden) }, resume, el("span", { class: "fleche", "aria-hidden": "true" }));
  const cases = cibles.map((c, i) => el("input", { type: "checkbox", onchange: (e) => { if (e.target.checked) coches.add(i); else coches.delete(i); signaler(); } }));
  const raccourci = (texte, garder) => el("button", { type: "button", onclick: () => { coches.clear(); cibles.forEach((c, i) => garder(c) && coches.add(i)); signaler(); } }, texte);
  const panneau = el("div", { class: "cibles-panneau", id, role: "group", "aria-label": "Cibles à compter", hidden: true },
    el("div", { class: "cibles-raccourcis" }, cibles.some((c) => c.principal) ? raccourci("Boss seul", (c) => c.principal) : null, raccourci("Toutes", () => true)),
    ...cibles.map((c, i) => el("label", null, cases[i], el("span", null, nom(c), c.principal ? el("span", { class: "discret" }, " · boss") : null),
      el("span", { class: "discret" }, ecrire(d.joueurs.reduce((s, j) => s + (j[cle][i]?.total ?? 0), 0))))),
    cibles.some((c) => c.autres) ? el("p", { class: "discret" }, "« Autres ennemis » : ce que le log compte dans le total sans nommer la cible.") : null);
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
    bouton.setAttribute("aria-label", `Cibles : ${resume.textContent}`);
    changer(coches);
  }
  signaler();
  return { zone, arreter: () => ouvrir(false) };
}

// Dégâts et défiance : mêmes lignes, triées, pour les cibles cochées.
function rendreQuantites(d, horloge, reperes, { cle, unites, ecrire, valeur, detail, convertir, legende }) {
  const mesures = creerMesures(d, horloge, reperes);
  const n = Math.ceil(d.duree_ms / d.pas_ms);
  const cibles = choisirCibles(d, cle, ecrireCourt, (coches) => {
    const lignes = d.joueurs.map((j, i) => {
      const q = sommer(j[cle], coches, n);
      return { i, valeur: valeur(q.total), total: detail(q.total), evolution: q.evolution };
    }).sort((a, b) => b.valeur - a.valeur || a.i - b.i);
    const equipe = ecrire(lignes.reduce((s, l) => s + l.valeur, 0));
    mesures.montrer({ lignes, ecrire, somme: true, convertir,
      legende: (pas, max) => (coches.size ? `Équipe : ${equipe} ${unites}. Histogrammes : ${legende} par tranche de ${pas} s, de 0 à ${ecrire(max)}.` : "Aucune cible choisie.") });
  });
  return { contenu: [cibles.zone, mesures.element], arreter() { cibles.arreter(); mesures.arreter(); } };
}

// Tableau des totaux, un boon par ligne ; le boon choisi est détaillé dessous.
function rendreBoons(d, horloge, reperes, { lire, explication, portees }) {
  const boons = rangerBoons(d.boons);
  if (!boons.length) return { contenu: [el("p", null, "Ce combat n'a pas de données de boons.")], arreter() {} };
  const mesures = creerMesures(d, horloge, reperes);
  // Le nom est toujours écrit à côté de l'icône.
  const nommerBoon = (b) => [reperes.boons[b.id] ? el("img", { src: reperes.boons[b.id], alt: "", width: 24, height: 24 }) : null, b.nom];
  const titre = el("h3", { class: "titre-boon" });
  const tableau = el("div", { class: "tableau tableau-boons", tabindex: "0", role: "region", "aria-label": "Totaux par boon et par joueur" });
  let choisi = boons[0].id, portee = portees?.[0][0];
  const valeurs = (b) => d.joueurs.map((_, i) => lire(b, i, portee));

  function montrer() {
    tableau.replaceChildren(el("table", null,
      el("thead", null, el("tr", null, el("th", { scope: "col" }, "Boon"),
        ...d.joueurs.map((j, i) => el("th", { scope: "col" }, el("span", { class: "colonne" }, ...identite(j, i, reperes)))))),
      el("tbody", null, ...boons.map((b) => el("tr", { class: b.id === choisi && "choisi" },
        el("th", { scope: "row" }, el("button", { type: "button", title: b.nom, "data-boon": b.id, "aria-pressed": String(b.id === choisi), onclick: () => choisir(b.id) }, ...nommerBoon(b).filter(Boolean))),
        ...valeurs(b).map((m) => el("td", { class: !m?.valeur && "rien" }, m?.valeur ? ecrireBoon(m.valeur, b.cumulable) : "0")))))));
    const b = boons.find((x) => x.id === choisi);
    titre.replaceChildren(...nommerBoon(b).filter(Boolean));
    const zero = Array(Math.ceil(d.duree_ms / d.pas_ms)).fill(0);
    mesures.montrer({
      lignes: valeurs(b).map((m, i) => ({ i, valeur: m?.valeur ?? 0, evolution: m ? m.evolution : zero,
        total: b.cumulable ? `cumuls${m?.presence ? ` · présent ${ecrireBoon(m.presence)}` : ""}` : "du temps" })),
      ecrire: (v) => ecrireBoon(v, b.cumulable), memeEchelle: true,
      legende: (pas, max) => `Histogrammes : tranches de ${pas} s, de 0 à ${max.toLocaleString("fr-FR")} ${b.cumulable ? (max > 1 ? "cumuls" : "cumul") : "%"}.`,
    });
  }
  function choisir(id) {
    choisi = id;
    montrer();
    tableau.querySelector(`[data-boon="${id}"]`).focus({ preventScroll: true });
  }
  montrer();
  return { arreter: mesures.arreter, contenu: [el("p", { class: "discret" }, explication),
    portees && choix("Donnés", portees, (v) => { portee = v; montrer(); }), tableau, titre, mesures.element] };
}

const ETATS = { debout: "", a_terre: "à terre", mort: "mort", absent: "absent" };
// Pictogrammes dessinés pour ce site, reconnaissables à leur forme : crâne cornu, tête de bête, panneau d'alerte.
const PICTOS = {
  boss: () => [svg("path", { class: "corps", d: "M-9 -7C-15 -8 -18 -13 -15 -18C-13 -13 -9 -12 -5 -12C-2 -13 2 -13 5 -12C9 -12 13 -13 15 -18C18 -13 15 -8 9 -7C12 -3 12 3 8 6L7 13H-7L-8 6C-12 3 -12 -3 -9 -7Z" }),
    svg("path", { class: "creux", d: "M-8 -3L-2 0L-3 4H-7ZM8 -3L2 0L3 4H7ZM-1.5 7L0 4L1.5 7ZM-4 9.500V13M0 9.500V13M4 9.500V13" })],
  ennemi: () => [svg("path", { class: "corps", d: "M-10 -10L-4 -6H4L10 -10L9 1L4 8L2 6H-2L-4 8L-9 1Z" }), svg("path", { class: "creux", d: "M-7 -2L-2 1L-5 2ZM7 -2L2 1L5 2Z" })],
  mecanique: () => [svg("path", { class: "corps", d: "M0 -10L11 9H-11Z" }), svg("path", { class: "creux", d: "M-1.500 -4H1.500L1 3H-1ZM-1.200 5H1.200V7H-1.200Z" })],
};
const picto = (nom) => svg("g", { class: `picto ${nom}` }, ...PICTOS[nom]());
const enLigne = (...enfants) => svg("svg", { class: "repere-ligne", viewBox: "-19 -19 38 38", "aria-hidden": "true" }, ...enfants);

function rendrePositions(d, horloge, reperes) {
  const r = d.replay;
  if (!r) return { contenu: [el("p", null, "Ce combat n'a pas de données de position.")], arreter() {}, ouvrir() {} };
  const u = r.pixels_par_unite;
  const entiere = carteEntiere(r);
  const calme = matchMedia("(prefers-reduced-motion: reduce)");
  let auto = cadrerAuto(r, d.duree_ms, calme.matches);
  const tracer = (p) => p.reduce((s, v, i) => s + (i ? (i % 2 ? " " : "L") : "M") + v, "");
  const joueurs = r.acteurs.filter((a) => a.joueur !== null).sort((a, b) => a.joueur - b.joueur);
  const boss = r.acteurs.filter((a) => a.principal);
  const trajet = svg("path", { class: "trajet" });
  const grille = svg("path", { class: "grille" });
  const couche = svg("g");
  const plan = svg("svg", { class: "plan", tabindex: 0, role: "application",
    "aria-label": "Carte vue de dessus. Flèches : déplacer. Plus et moins : zoomer. 0 : toute la carte. A : zoom automatique. La liste des joueurs, plus bas, donne leur état." },
    grille, svg("path", { class: "passages", d: joueurs.map((a) => tracer(a.positions)).join("") }), trajet, couche);
  // Ennemis dessous, puis boss, puis joueurs.
  const marques = [...r.acteurs.filter((a) => a.joueur === null && !a.principal), ...boss, ...joueurs].map((a) => {
    const g = svg("g", { class: `acteur ${a.joueur !== null ? "joueur" : a.principal ? "boss" : "ennemi"}` }, svg("title", null, a.nom));
    if (a.joueur !== null) g.append(svg("circle", { class: "anneau", r: 19 }), dessinRepere(d.joueurs[a.joueur], a.joueur, reperes));
    else g.append(picto(a.principal ? "boss" : "ennemi"), a.principal ? svg("path", { class: "croix", d: "M-14 -14L14 14M14 -14L-14 14" }) : "");
    couche.append(g);
    return { a, g };
  });

  // Mécaniques : un signe au-dessus de l'acteur touché, avec leur nom, pendant 2 s de lecture au moins.
  const evenements = r.mecaniques.flatMap((m) => m.evenements.map(([t, i]) => ({ t, a: r.acteurs[i], m }))).sort((p, q) => p.t - q.t);
  const signes = svg("g");
  couche.append(signes);
  const annonce = el("p", { class: "discret mecaniques" });
  let montrees = "";
  function signaler(ms) {
    const actives = evenements.filter(({ t }) => t <= ms && ms < t + 2000 * Math.max(1, horloge.vitesse / 2));
    const cle = actives.map(({ t, a, m }) => `${t} ${a.nom} ${m.nom}`).join();
    if (cle !== montrees) {
      montrees = cle;
      const noms = new Map();
      for (const { m, a } of actives) noms.set(m, (noms.get(m) ?? new Set()).add(a.joueur === null ? a.nom : nommer(d.joueurs[a.joueur])));
      annonce.textContent = [...noms].map(([m, l]) => `${m.nom} : ${[...l].join(", ")}`).join(" · ");
      const nommees = new Set(), parActeur = new Map();
      signes.replaceChildren(...actives.filter(({ m, a }) => { const l = parActeur.get(a) ?? new Set(); const neuf = !l.has(m); parActeur.set(a, l.add(m)); return neuf; }).map(({ a, m }) => {
        // Le nom n'est écrit qu'une fois quand plusieurs joueurs sont touchés.
        const rang = [...parActeur.get(a)].indexOf(m);
        const g = svg("g", { class: "signe" }, svg("g", { transform: `translate(0 ${-27 - rang * 20})` }, picto("mecanique"), nommees.has(m) ? "" : svg("text", { y: 5 }, m.nom)));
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
    const bouton = el("button", { type: "button", "aria-pressed": "false", onclick: () => suivre(a) }, ...identite(d.joueurs[a.joueur], a.joueur, reperes), texte);
    return { a, bouton, texte, repere: bouton.querySelector(".repere-ligne") };
  });
  const vies = boss.map((a) => ({ a, texte: el("strong") }));

  // Vue : [x, y, côté] en pixels du plan d'Elite Insights.
  let vue = entiere, automatique = true, taille = 0, echelle = 1, ecrit = -1, ouvert = true, pasGrille = 0, transition = 0;
  const poser = (g, a, ms) => {
    const [px, py] = positionA(a, ms, r.pas_ms);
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
      const vie = valeurA(a.vie, ms);
      texte.textContent = vie === null ? "" : `${Math.round(vie)} % de vie`;
    }
    const cibles = boss.filter((a) => visibleA(a, ms)).map((a) => positionA(a, ms, r.pas_ms));
    for (const { a, texte, repere } of etats) {
      repere.dataset.etat = etatA(a, ms);
      const [px, py] = positionA(a, ms, r.pas_ms);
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
  const changerCalme = () => { auto = cadrerAuto(r, d.duree_ms, calme.matches); actualiser(); };
  calme.addEventListener("change", changerCalme);
  boutonAuto.setAttribute("aria-pressed", "true");
  let dernier = -1;
  horloge.abonner((vu, instant) => { if (instant !== dernier) { dernier = instant; actualiser(); } });

  const chutes = joueurs.flatMap((a) => [["à terre", a.a_terre], ["mort", a.mort]].flatMap(([quoi, l]) => l.map(([t]) => ({ a, quoi, t })))).sort((p, q) => p.t - q.t);
  const exemple = joueurs[0].joueur;
  return {
    arreter() { cancelAnimationFrame(transition); mesurer.disconnect(); calme.removeEventListener("change", changerCalme); },
    // Repliée, la carte n'est plus dessinée ; rouverte, elle rattrape l'instant courant.
    ouvrir(oui) { ouvert = oui; ecrit = -1; actualiser(); },
    contenu: [
      vies.length ? el("p", { class: "vies" }, ...vies.flatMap(({ a, texte }, i) => [i ? " · " : "", `${a.nom} : `, texte])) : null,
      el("div", { class: "zoom" }, boutonAuto, boutonEntier, curseurZoom, largeurVue),
      plan,
      annonce,
      el("ul", { class: "plan-legende" },
        ...[["debout", "debout"], ["a_terre", "à terre"], ["mort", "mort"]].map(([etat, texte]) => el("li", null, repereSeul(d.joueurs[exemple], exemple, reperes, etat), `Joueur ${texte}`)),
        el("li", null, enLigne(picto("boss")), "Boss"), el("li", null, enLigne(picto("ennemi")), "Trash et autres ennemis"),
        evenements.length ? el("li", null, enLigne(picto("mecanique")), "Mécanique, sur qui la subit") : null),
      el("p", { class: "discret" }, "Distances en unités du jeu. En fond, tous les passages du groupe. Zoom\u00a0: curseur, Ctrl et molette, ou deux doigts\u00a0; glisser déplace la carte."),
      el("h3", null, "Joueurs"),
      el("p", { class: "discret" }, "Choisir un joueur montre son trajet."),
      el("ul", { class: "suivis" }, ...etats.map((e) => el("li", null, e.bouton))),
      el("h3", null, "Joueurs tombés"),
      chutes.length ? el("ul", { class: "suivis" }, ...chutes.map(({ a, quoi, t }) => el("li", null,
        el("button", { type: "button", onclick: () => horloge.choisir(t) }, temps(t), ...identite(d.joueurs[a.joueur], a.joueur, reperes), el("span", { class: "discret" }, quoi)))))
        : el("p", null, "Personne n'est tombé."),
    ],
  };
}

const SECTIONS = "historique-sections"; // sections repliées, gardées dans ce navigateur

// Remplit « zone » avec le détail d'un combat. « reperes » : voir marques.js ; « magasin » : voir compte.js.
// Rend la fonction qui arrête tout.
export function rendreCombat(zone, d, reperes, magasin) {
  const horloge = creerHorloge(d.duree_ms);
  const groupes = new Set(d.joueurs.map((j) => j.groupe)).size > 1;
  const secondes = d.duree_ms / 1000;
  const parties = [
    ["degats", "Dégâts par joueur", rendreQuantites(d, horloge, reperes, { cle: "degats", unites: "DPS", ecrire: ecrireNombre, legende: "DPS",
      valeur: (total) => total / secondes, detail: (total) => `DPS · ${ecrireCourt(total)} dégâts`, convertir: (v, ms) => (v * 1000) / ms })],
    ["defiance", "Brisure de défiance", d.defiance ? rendreQuantites(d, horloge, reperes, { cle: "defiance", unites: "de défiance brisée", ecrire: ecrireNombre, legende: "défiance brisée",
      valeur: (total) => total, detail: () => "de défiance" }) : { contenu: [el("p", null, "Ce combat n'a pas de données de défiance.")], arreter() {} }],
    ["boons-recus", "Boons reçus", rendreBoons(d, horloge, reperes, {
      lire: (b, i) => b.recus[i],
      explication: "Part du combat avec le boon ; pour Pouvoir et Stabilité, nombre moyen de cumuls. Choisir un boon montre son évolution.",
    })],
    ["boons-donnes", "Boons donnés", rendreBoons(d, horloge, reperes, {
      lire: (b, i, portee) => b.donnes[i][portee],
      explication: "Ce que chaque joueur apporte, en moyenne, à un joueur qui reçoit : part du combat, ou cumuls pour Pouvoir et Stabilité.",
      portees: [["escouade", groupes ? "Aux autres joueurs de l'escouade" : "Aux autres joueurs"], ...(groupes ? [["groupe", "Aux autres joueurs de son groupe"]] : []), ["soi", "À lui-même"]],
    })],
    ["positions", "Carte", rendrePositions(d, horloge, reperes)],
  ];
  const barre = creerBarre(horloge);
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
  return () => { barre.arreter(); lacher(); for (const [, , p] of parties) p.arreter(); };
}
