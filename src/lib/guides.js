// Lit les guides (GUIDES_DIR, « source » par défaut), les convertit et contrôle leurs liens.
// Toute anomalie fait échouer la génération, avec la liste complète des erreurs.
import { execFileSync } from "node:child_process";
import { existsSync, readdirSync, readFileSync, statSync } from "node:fs";
import path from "node:path";
import { unified } from "unified";
import remarkParse from "remark-parse";
import remarkGfm from "remark-gfm";
import remarkRehype from "remark-rehype";
import rehypeRaw from "rehype-raw";
import rehypeStringify from "rehype-stringify";
import GithubSlugger from "github-slugger";
import { dimensions } from "./dimensions.js";
import maitrises from "../data/maitrises.json" with { type: "json" };
import { marques } from "./marques.js";
import { controlerTableaux, lireDonnees, relierSucces } from "./donnees.js";
import { extractSources, markDate, removeTrackingLine, placeTextBeside } from "./page-layout.js";
import { illustration, images } from "./illustrations.js";

export const RACINE = path.resolve(process.env.GUIDES_DIR || "source");
const processeur = unified()
  .use(remarkParse)
  .use(remarkGfm)
  .use(remarkRehype, { allowDangerousHtml: true })
  .use(rehypeRaw)
  .use(rehypeStringify);

const PUBLIABLE = /^(icones\/|LICENSES\/|fiches\/(.+\/)?images\/)/;
const TITRE = /^h[1-6]$/;
const BLOC = /^(p|div|li|td|th|tr|br|h[1-6]|blockquote)$/;

const texte = (n) =>
  n.type === "text" ? n.value : (n.children || []).map(texte).join("") + (BLOC.test(n.tagName) ? " " : "");
const propre = (s) => s.replace(/\s+/g, " ").trim();
const el = (tagName, properties, children) => ({ type: "element", tagName, properties, children });

function visiter(n, f, parent = null) {
  f(n, parent);
  for (const e of [...(n.children || [])]) visiter(e, f, n);
}

function lister(dossier) {
  return readdirSync(path.join(RACINE, dossier), { withFileTypes: true }).flatMap((e) => {
    const p = `${dossier}/${e.name}`;
    if (e.name.startsWith(".") || e.name === "schemas-source") return [];
    if (e.isDirectory()) return lister(p);
    return e.name.endsWith(".md") && e.name !== "statut.md" ? [p] : [];
  });
}

// fiches/raids/aile1/x/x.md et fiches/raids/aile1/x/index.md donnent /guides/raids/aile1/x/
function routeDe(source) {
  if (source === "COPYRIGHT.md") return "/credits/";
  const s = source.slice("fiches/".length, -3).split("/");
  const nom = s.at(-1);
  if (nom === "index" || nom === s.at(-2)) s.pop();
  return `/guides/${s.join("/")}/`;
}

function charger() {
  if (!existsSync(path.join(RACINE, "fiches")))
    throw new Error(`Guides introuvables dans « ${process.env.GUIDES_DIR || "source"} ». Lancer d'abord : npm run guides`);

  const erreurs = [];
  const avertissements = [];
  const fichiers = new Set(["icones/sources.json"]);
  const pages = new Map();
  const routes = new Map();

  // 1. Lecture : titres et ancres
  for (const source of [...lister("fiches"), "COPYRIGHT.md"].sort()) {
    const arbre = processeur.runSync(processeur.parse(readFileSync(path.join(RACINE, source), "utf8")));
    const slugger = new GithubSlugger();
    const ancres = new Set();
    let titre = "";
    visiter(arbre, (n) => {
      if (n.properties?.id) ancres.add(n.properties.id);
      if (!TITRE.test(n.tagName)) return;
      const t = propre(texte(n));
      if (!titre && n.tagName === "h1") titre = t;
      n.properties.id = slugger.slug(t);
      ancres.add(n.properties.id);
    });
    if (!titre) erreurs.push(`${source} : aucun titre #`);
    const route = routeDe(source);
    if (routes.has(route)) erreurs.push(`${source} : même adresse que ${routes.get(route)}`);
    routes.set(route, source);
    pages.set(source, { source, route, titre, titreCourt: titre.replace(/\s*\([^)]*\)/g, "").trim(), arbre, ancres, liens: [] });
  }

  // Une page est une fiche de boss si son fichier porte le nom de son dossier.
  for (const page of pages.values()) {
    const dossier = path.posix.dirname(page.source);
    const nom = path.posix.basename(page.source, ".md");
    page.boss = nom === path.posix.basename(dossier);
    page.dossier = dossier;
    if (!page.boss && nom !== "index") { page.donnees = {}; page.succes = []; page.tableau = []; continue; }
    const gras = [];
    const tableau = [];
    page.lignesSucces = [];
    visiter(page.arbre, (n) => {
      if (n.tagName === "strong") gras.push(propre(texte(n)));
      if (n.tagName !== "table") return;
      const lignes = [];
      visiter(n, (x) => x.tagName === "tr" && lignes.push(x.children.filter((c) => c.tagName)));
      const col = lignes[0]?.findIndex((c) => propre(texte(c)) === "Succès") ?? -1;
      // Colonnes « Succès, Condition, Points » : écarte les tableaux qui citent un succès.
      if (col < 0 || !lignes[0].some((c) => propre(texte(c)) === "Points")) return;
      for (const l of lignes.slice(1)) {
        let t = "";
        visiter(l[col], (x) => { if (!t && x.tagName === "strong") t = propre(texte(x)); });
        if (t) { tableau.push(t); page.lignesSucces.push({ nom: t, noeud: l[col] }); }
      }
    });
    const chemin = `${dossier}/donnees.json`;
    const absolu = path.join(RACINE, chemin);
    const brut = existsSync(absolu) ? readFileSync(absolu, "utf8") : null;
    page.donnees = lireDonnees({ brut, chemin, boss: page.boss, gras, tableau }, erreurs, avertissements);
    page.tableau = tableau;
  }
  controlerTableaux([...pages.values()], erreurs);
  relierSucces([...pages.values()].filter((p) => p.donnees), maitrises, avertissements);

  // 2. Liens et images
  const resoudre = (page, brut) => {
    const [avant, ancre = ""] = brut.split("#");
    let cible, ancreLue;
    try {
      cible = avant ? path.posix.normalize(path.posix.join(path.posix.dirname(page.source), decodeURIComponent(avant))) : page.source;
      ancreLue = decodeURIComponent(ancre);
    } catch {
      erreurs.push(`${page.source} : adresse illisible ${brut}`);
      return null;
    }
    const absolu = path.join(RACINE, cible);
    if (cible.startsWith("..") || !existsSync(absolu) || !statSync(absolu).isFile()) {
      erreurs.push(`${page.source} : introuvable ${brut}`);
      return null;
    }
    if (path.posix.basename(cible) === "statut.md") return { retirer: true };
    const p = pages.get(cible);
    if (p) {
      if (ancreLue && !p.ancres.has(ancreLue)) erreurs.push(`${page.source} : ancre introuvable ${brut}`);
      page.liens.push(cible);
      return { url: (avant ? p.route : "") + (ancre ? `#${ancreLue}` : "") || p.route };
    }
    if (!PUBLIABLE.test(cible) || cible.includes("schemas-source")) {
      erreurs.push(`${page.source} : lien vers un fichier non publié ${brut}`);
      return null;
    }
    fichiers.add(cible);
    return { url: `/fichiers/${cible.split("/").map(encodeURIComponent).join("/")}`, absolu };
  };

  for (const page of pages.values()) {
    visiter(page.arbre, (n, parent) => {
      const a = n.properties;
      if (n.tagName === "a" && a.href) {
        if (/^[a-z][a-z0-9+.-]*:|^\/\//i.test(a.href)) {
          a.target = "_blank";
          a.rel = "noopener";
          return;
        }
        const r = resoudre(page, a.href);
        if (r?.retirer && !removeTrackingLine(parent, n)) parent.children.splice(parent.children.indexOf(n), 1, ...n.children);
        else if (r?.url) a.href = r.url;
      }
      if (n.tagName === "img") {
        if (!a.src) return void erreurs.push(`${page.source} : image sans adresse`);
        if (/^[a-z][a-z0-9+.-]*:|^\/\//i.test(a.src)) return void erreurs.push(`${page.source} : image externe ${a.src}`);
        const r = resoudre(page, a.src);
        if (!r?.absolu) return;
        a.src = r.url;
        a.loading = "lazy";
        const d = dimensions(r.absolu);
        if (d) {
          const l = Number(a.width) || d[0];
          a.width = l;
          a.height = Math.round((l * d[1]) / d[0]);
        }
      }
      if (n.tagName === "table") {
        const lignes = [];
        visiter(n, (x) => x.tagName === "tr" && lignes.push(x));
        const colonnes = lignes[0]?.children.filter((c) => c.tagName).length || 0;
        const entete = n.children.find((c) => c.tagName === "thead");
        if (entete && !propre(texte(entete))) n.children.splice(n.children.indexOf(entete), 1);
        const large = colonnes > 2 ? ["tableau", "large"] : ["tableau"];
        parent.children.splice(parent.children.indexOf(n), 1, el("div", { className: large, tabIndex: 0 }, [n]));
      }
    });
  }

  if (erreurs.length) throw new Error(`Guides : ${erreurs.length} erreur(s)\n- ${erreurs.join("\n- ")}`);

  if (avertissements.length) console.warn(`donnees.json : ${avertissements.length} avertissement(s)\n- ${avertissements.join("\n- ")}`);

  // Le titre et la bannière de la page passent dans son en-tête illustré.
  for (const page of pages.values()) {
    const e = page.arbre.children;
    const h1 = e.findIndex((n) => n.tagName === "h1");
    if (h1 < 0 || page.source === "COPYRIGHT.md") continue;
    page.ancreTitre = e[h1].properties.id;
    page.titreSorti = true;
    const suivant = e.findIndex((n, i) => i > h1 && n.tagName);
    const seule = e[suivant]?.tagName === "p" && e[suivant].children.length === 1 && e[suivant].children[0];
    if (seule?.tagName === "img" && /\/banniere-[^/]+$/.test(seule.properties.src)) {
      page.altBanniere = seule.properties.alt || "";
      e.splice(suivant, 1);
    }
    e.splice(h1, 1);
  }

  // Fiche rapide : la ou les photos suivies du tableau à deux colonnes passent à côté de lui.
  const sansDuo = [];
  for (const page of pages.values()) {
    if (!page.boss) continue;
    const e = page.arbre.children;
    const i = e.findIndex((n) => n.tagName === "div" && n.properties.className?.[0] === "tableau");
    let j = i - 1;
    while (j >= 0 && !e[j].tagName && !propre(texte(e[j]))) j--;
    const bloc = e[j]?.tagName === "p" ? e[j].children : [e[j]];
    const photos = bloc.filter((n) => n && (n.tagName || propre(texte(n))));
    const valides = photos.length && photos.every((n) => n.tagName === "img" && n.properties.width >= 100);
    if (i < 0 || !valides || e[i].properties.className.includes("large")) {
      sansDuo.push(page.source);
      continue;
    }
    page.photoVisible = true;
    e.splice(j, i - j + 1, el("div", { className: ["photo-et-tableau"] }, [el("div", { className: ["photo"] }, photos), e[i]]));
  }
  if (sansDuo.length) console.warn(`Photo et tableau non mis côte à côte : ${sansDuo.join(", ")}`);

  // 3. HTML : une carte par grande partie (#), sommaire et textes pour la recherche
  const sansDate = [];
  const sansSources = [];
  for (const page of pages.values()) {
    const cartes = [];
    page.sommaire = [];
    page.extraits = page.titreSorti ? [{ niveau: 1, id: page.ancreTitre, titre: page.titre, texte: "" }] : [];
    const noeuds = [...page.arbre.children];
    if (page.boss) placeTextBeside(page.arbre);
    if (!markDate(page.arbre) && page.boss) sansDate.push(page.source);
    const sources = extractSources(page.arbre);
    page.sourcesHtml = sources && processeur.stringify({ type: "root", children: sources });
    if (page.boss && !sources) sansSources.push(page.source);
    for (const n of page.arbre.children) {
      if (n.tagName === "h1" || !cartes.length) cartes.push(el("section", { className: ["card"] }, []));
      cartes.at(-1).children.push(n);
    }
    for (const n of noeuds) {
      if (TITRE.test(n.tagName)) {
        const e = { niveau: Number(n.tagName[1]), id: n.properties.id, titre: propre(texte(n)), texte: "" };
        page.extraits.push(e);
        if (e.niveau < 3 && page.extraits.length > 1) page.sommaire.push(e);
      } else if (page.extraits.length) page.extraits.at(-1).texte += texte(n) + " ";
    }
    page.extraits = page.extraits
      .filter((e) => !/^sources/i.test(e.titre))
      .map((e) => ({ ...e, texte: propre(e.texte) }));
    page.html = cartes.map((c) => processeur.stringify({ type: "root", children: [c] })).join("\n");
    delete page.arbre;
  }

  if (sansDate.length) console.warn(`Date de mise à jour introuvable dans l'introduction : ${sansDate.join(", ")}`);
  if (sansSources.length) console.warn(`Pas de partie « Sources » à la fin : ${sansSources.join(", ")}`);

  // 4. Illustrations : celles de la page, sinon celles de ses pages filles ou de sa page parente.
  const liste = [...pages.values()].filter((p) => p.source !== "COPYRIGHT.md");
  for (const p of liste) p.images = images(RACINE, p.dossier);
  const accueils = new Map(liste.filter((p) => !p.boss && p.source.endsWith("/index.md")).map((p) => [p.dossier, p]));
  for (const p of liste) {
    const parent = accueils.get(path.posix.dirname(p.dossier));
    const fille = () => p.source.endsWith("/index.md") && liste.find((f) => f.dossier.startsWith(`${p.dossier}/`) && f.images.banniere);
    p.banniere = p.images.banniere || (p.boss ? parent?.images.banniere : fille()?.images?.banniere) || p.images.lieu || null;
    p.vignette = p.boss ? parent?.images.vignetteDe(path.posix.basename(p.dossier)) || p.images.portrait : null;
  }

  return { pages: [...pages.values()], parSource: pages, fichiers: [...fichiers].sort() };
}

const donnees = charger();
export const fichiers = donnees.fichiers;
export const cheminFichier = (f) => path.join(RACINE, f);
export const credits = donnees.parSource.get("COPYRIGHT.md");
export const pages = donnees.pages.filter((p) => p !== credits);

// Mentions reprises de COPYRIGHT.md, pour ne pas les recopier ici.
const droits = readFileSync(path.join(RACINE, "COPYRIGHT.md"), "utf8");
export const mentionArenaNet = droits.match(/^> (© ArenaNet.+)$/m)?.[1];
export const mentionFans = droits.match(/^Ce projet est réalisé par des fans\..+$/m)?.[0];
if (!mentionArenaNet || !mentionFans) throw new Error("COPYRIGHT.md : mention ArenaNet ou mention de projet de fans introuvable");

// Version des guides : dernier commit, sans rien écrire dans le dossier.
export const version = (() => {
  const git = (...a) => execFileSync("git", ["--no-optional-locks", "-C", RACINE, ...a], { encoding: "utf8", stdio: ["ignore", "pipe", "ignore"] }).trim();
  try {
    if (path.resolve(git("rev-parse", "--show-toplevel")) !== RACINE) throw 0;
    const [date, commit] = git("log", "-1", "--format=%cs %h").split(" ");
    const jour = new Date(`${date}T12:00:00Z`).toLocaleDateString("fr-FR", { dateStyle: "long", timeZone: "UTC" });
    return `${jour} (${commit}${git("status", "--porcelain") ? ", avec modifications locales" : ""})`;
  } catch {
    return "copie locale, sans date";
  }
})();

// Arborescence pour l'accueil des guides et le fil d'Ariane.
// Noms des dossiers sans index.md ; un dossier absent d'ici s'affiche d'après son nom.
const NOMS = { raids: "Raids", strikes: "Strikes", fractales: "Fractales CM", "epopee-du-givre": "L'Épopée du givre" };
const ORDRE = ["raids", "strikes", "fractales"];
const parRoute = new Map(pages.map((p) => [p.route, p]));
const nommer = (d) => NOMS[d] || d.charAt(0).toUpperCase() + d.slice(1).replaceAll("-", " ");

export const arborescence = (() => {
  const racine = { enfants: new Map(), page: null };
  for (const p of pages) {
    let n = racine;
    let route = "/guides/";
    for (const s of p.route.split("/").filter(Boolean).slice(1)) {
      route += `${s}/`;
      if (!n.enfants.has(s)) n.enfants.set(s, { nom: s, enfants: new Map(), page: parRoute.get(route) || null });
      n = n.enfants.get(s);
    }
  }
  const finir = (n, premier) => {
    // Ordre des rencontres : celui des liens de la page parente, puis alphabétique.
    const rang = (e) => {
      const i = premier ? ORDRE.indexOf(e.nom) : (n.page?.liens.indexOf(e.page?.source) ?? -1);
      return i < 0 ? 1e6 : i;
    };
    const enfants = [...n.enfants.values()].sort((a, b) => rang(a) - rang(b) || a.nom.localeCompare(b.nom, "fr", { numeric: true }));
    const finis = enfants.map((e) => finir(e, false));
    const banniere = n.page?.banniere || finis.find((e) => e.banniere)?.banniere || null;
    // Dans la liste, le nom de la section suffit et « mode défi » n'est pas répété.
    const titre = (!premier && NOMS[n.nom]) || n.page?.titreCourt.replace(/, mode défi$/, "") || nommer(n.nom || "");
    return { id: n.nom, titre, route: n.page?.route, page: n.page, banniere, enfants: finis };
  };
  return finir(racine, true).enfants;
})();

export function ariane(page) {
  const s = page.route.split("/").filter(Boolean).slice(1, -1);
  return s.map((d, i) => {
    const p = parRoute.get(`/guides/${s.slice(0, i + 1).join("/")}/`);
    return { titre: p?.titreCourt || nommer(d), route: p?.route };
  });
}

// Ce que la page Historique montre d'une fiche de boss. L'instance est la page parente : aile ou fractale.
// Une fiche de mission d'attaque porte le nom de la mission, sa page parente n'est qu'un regroupement.
export function rencontre(page) {
  const parents = ariane(page);
  return {
    nom: page.titreCourt.replace(/\*$/, ""), en: page.donnees.nom_en ?? "", route: page.route, mission: page.source.startsWith("fiches/strikes/"),
    instance: parents.length > 1 ? parents.at(-1).titre.replace(/, mode défi$/, "") : "",
  };
}

// Métadonnées facultatives de la section (index.json)
export function section(page) {
  const f = path.join(RACINE, "fiches", page.route.split("/")[2] || "", "index.json");
  if (!existsSync(f)) return {};
  const j = JSON.parse(readFileSync(f, "utf8"));
  return { description: j.description || undefined, motsCles: j["meta-tags"] || undefined };
}

// Adresses des illustrations d'une page ou d'un nœud de l'arborescence.
export const banniere = (x) => illustration(x.banniere, "banniere");
export const vignette = (p) => illustration(p?.vignette, "vignette");
// Déclarée au chargement : la liste des images à produire est lue avant le rendu des pages.
export const iconeSucces = illustration(existsSync(path.join(RACINE, "icones/divers/ap.png")) && "icones/divers/ap.png", "icone");
export const reperes = marques(RACINE);
export const mini = (p) => illustration(p.vignette || p.banniere, "mini");
// Déclarées ici pour que la liste des fichiers à produire soit complète avant la génération.
for (const p of pages) { banniere(p); vignette(p); mini(p); }
for (const s of arborescence) for (const n of [s, ...s.enfants]) banniere(n);
