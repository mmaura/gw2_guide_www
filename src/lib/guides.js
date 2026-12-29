// Reads the guides (GUIDES_DIR, "source" by default), converts them and checks their links.
// Any anomaly makes the build fail, with the full list of errors.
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
import masteries from "../data/masteries.json" with { type: "json" };
import { marks } from "./marks.js";
import { checkTables, readGuideData, linkAchievements } from "./guide-data.js";
import { extractSources, markDate, removeTrackingLine, placeTextBeside } from "./page-layout.js";
import { illustration, images } from "./illustrations.js";

export const ROOT = path.resolve(process.env.GUIDES_DIR || "source");
const processor = unified()
  .use(remarkParse)
  .use(remarkGfm)
  .use(remarkRehype, { allowDangerousHtml: true })
  .use(rehypeRaw)
  .use(rehypeStringify);

const PUBLISHABLE = /^(icones\/|LICENSES\/|fiches\/(.+\/)?images\/)/;
const HEADING = /^h[1-6]$/;
const BLOCK = /^(p|div|li|td|th|tr|br|h[1-6]|blockquote)$/;

const textOf = (n) =>
  n.type === "text" ? n.value : (n.children || []).map(textOf).join("") + (BLOCK.test(n.tagName) ? " " : "");
const clean = (s) => s.replace(/\s+/g, " ").trim();
const el = (tagName, properties, children) => ({ type: "element", tagName, properties, children });

function visit(n, f, parent = null) {
  f(n, parent);
  for (const e of [...(n.children || [])]) visit(e, f, n);
}

function listSources(folder) {
  return readdirSync(path.join(ROOT, folder), { withFileTypes: true }).flatMap((e) => {
    const p = `${folder}/${e.name}`;
    if (e.name.startsWith(".") || e.name === "schemas-source") return [];
    if (e.isDirectory()) return listSources(p);
    return e.name.endsWith(".md") && e.name !== "statut.md" ? [p] : [];
  });
}

// fiches/raids/aile1/x/x.md and fiches/raids/aile1/x/index.md give /guides/raids/aile1/x/
function routeOf(source) {
  if (source === "COPYRIGHT.md") return "/credits/";
  const s = source.slice("fiches/".length, -3).split("/");
  const name = s.at(-1);
  if (name === "index" || name === s.at(-2)) s.pop();
  return `/guides/${s.join("/")}/`;
}

function load() {
  if (!existsSync(path.join(ROOT, "fiches")))
    throw new Error(`Guides introuvables dans « ${process.env.GUIDES_DIR || "source"} ». Lancer d'abord : npm run guides`);

  const errors = [];
  const warnings = [];
  const files = new Set(["icones/sources.json"]);
  const pages = new Map();
  const routes = new Map();

  // 1. Reading: titles and anchors
  for (const source of [...listSources("fiches"), "COPYRIGHT.md"].sort()) {
    const ast = processor.runSync(processor.parse(readFileSync(path.join(ROOT, source), "utf8")));
    const slugger = new GithubSlugger();
    const anchors = new Set();
    let title = "";
    visit(ast, (n) => {
      if (n.properties?.id) anchors.add(n.properties.id);
      if (!HEADING.test(n.tagName)) return;
      const t = clean(textOf(n));
      if (!title && n.tagName === "h1") title = t;
      n.properties.id = slugger.slug(t);
      anchors.add(n.properties.id);
    });
    if (!title) errors.push(`${source} : aucun titre #`);
    const route = routeOf(source);
    if (routes.has(route)) errors.push(`${source} : même adresse que ${routes.get(route)}`);
    routes.set(route, source);
    pages.set(source, { source, route, title, shortTitle: title.replace(/\s*\([^)]*\)/g, "").trim(), ast, anchors, links: [] });
  }

  // A page is a boss guide if its file bears the name of its folder.
  for (const page of pages.values()) {
    const folder = path.posix.dirname(page.source);
    const name = path.posix.basename(page.source, ".md");
    page.boss = name === path.posix.basename(folder);
    page.folder = folder;
    if (!page.boss && name !== "index") { page.data = {}; page.achievements = []; page.tableNames = []; continue; }
    const bold = [];
    const tableNames = [];
    page.achievementRows = [];
    visit(page.ast, (n) => {
      if (n.tagName === "strong") bold.push(clean(textOf(n)));
      if (n.tagName !== "table") return;
      const rows = [];
      visit(n, (x) => x.tagName === "tr" && rows.push(x.children.filter((c) => c.tagName)));
      const col = rows[0]?.findIndex((c) => clean(textOf(c)) === "Succès") ?? -1;
      // Columns of achievement, condition and points: leaves out the tables that only quote an achievement.
      if (col < 0 || !rows[0].some((c) => clean(textOf(c)) === "Points")) return;
      for (const l of rows.slice(1)) {
        let t = "";
        visit(l[col], (x) => { if (!t && x.tagName === "strong") t = clean(textOf(x)); });
        if (t) { tableNames.push(t); page.achievementRows.push({ nom: t, node: l[col] }); }
      }
    });
    const file = `${folder}/donnees.json`;
    const absolute = path.join(ROOT, file);
    const raw = existsSync(absolute) ? readFileSync(absolute, "utf8") : null;
    page.data = readGuideData({ raw, file, boss: page.boss, bold, tableNames }, errors, warnings);
    page.tableNames = tableNames;
  }
  checkTables([...pages.values()], errors);
  linkAchievements([...pages.values()].filter((p) => p.data), masteries, warnings);

  // 2. Links and images
  const resolve = (page, raw) => {
    const [before, anchor = ""] = raw.split("#");
    let target, readAnchor;
    try {
      target = before ? path.posix.normalize(path.posix.join(path.posix.dirname(page.source), decodeURIComponent(before))) : page.source;
      readAnchor = decodeURIComponent(anchor);
    } catch {
      errors.push(`${page.source} : adresse illisible ${raw}`);
      return null;
    }
    const absolute = path.join(ROOT, target);
    if (target.startsWith("..") || !existsSync(absolute) || !statSync(absolute).isFile()) {
      errors.push(`${page.source} : introuvable ${raw}`);
      return null;
    }
    if (path.posix.basename(target) === "statut.md") return { remove: true };
    const p = pages.get(target);
    if (p) {
      if (readAnchor && !p.anchors.has(readAnchor)) errors.push(`${page.source} : ancre introuvable ${raw}`);
      page.links.push(target);
      return { url: (before ? p.route : "") + (anchor ? `#${readAnchor}` : "") || p.route };
    }
    if (!PUBLISHABLE.test(target) || target.includes("schemas-source")) {
      errors.push(`${page.source} : lien vers un fichier non publié ${raw}`);
      return null;
    }
    files.add(target);
    return { url: `/fichiers/${target.split("/").map(encodeURIComponent).join("/")}`, absolute };
  };

  for (const page of pages.values()) {
    visit(page.ast, (n, parent) => {
      const a = n.properties;
      if (n.tagName === "a" && a.href) {
        if (/^[a-z][a-z0-9+.-]*:|^\/\//i.test(a.href)) {
          a.target = "_blank";
          a.rel = "noopener";
          return;
        }
        const r = resolve(page, a.href);
        if (r?.remove && !removeTrackingLine(parent, n)) parent.children.splice(parent.children.indexOf(n), 1, ...n.children);
        else if (r?.url) a.href = r.url;
      }
      if (n.tagName === "img") {
        if (!a.src) return void errors.push(`${page.source} : image sans adresse`);
        if (/^[a-z][a-z0-9+.-]*:|^\/\//i.test(a.src)) return void errors.push(`${page.source} : image externe ${a.src}`);
        const r = resolve(page, a.src);
        if (!r?.absolute) return;
        a.src = r.url;
        a.loading = "lazy";
        const d = dimensions(r.absolute);
        if (d) {
          const l = Number(a.width) || d[0];
          a.width = l;
          a.height = Math.round((l * d[1]) / d[0]);
        }
      }
      if (n.tagName === "table") {
        const rows = [];
        visit(n, (x) => x.tagName === "tr" && rows.push(x));
        const columns = rows[0]?.children.filter((c) => c.tagName).length || 0;
        const header = n.children.find((c) => c.tagName === "thead");
        if (header && !clean(textOf(header))) n.children.splice(n.children.indexOf(header), 1);
        const large = columns > 2 ? ["tableau", "large"] : ["tableau"];
        parent.children.splice(parent.children.indexOf(n), 1, el("div", { className: large, tabIndex: 0 }, [n]));
      }
    });
  }

  if (errors.length) throw new Error(`Guides : ${errors.length} erreur(s)\n- ${errors.join("\n- ")}`);

  if (warnings.length) console.warn(`donnees.json : ${warnings.length} avertissement(s)\n- ${warnings.join("\n- ")}`);

  // The title and the banner of the page move into its illustrated header.
  for (const page of pages.values()) {
    const e = page.ast.children;
    const h1 = e.findIndex((n) => n.tagName === "h1");
    if (h1 < 0 || page.source === "COPYRIGHT.md") continue;
    page.titleAnchor = e[h1].properties.id;
    page.titleLifted = true;
    const next = e.findIndex((n, i) => i > h1 && n.tagName);
    const only = e[next]?.tagName === "p" && e[next].children.length === 1 && e[next].children[0];
    if (only?.tagName === "img" && /\/banniere-[^/]+$/.test(only.properties.src)) {
      page.bannerAlt = only.properties.alt || "";
      e.splice(next, 1);
    }
    e.splice(h1, 1);
  }

  // Quick sheet: the photo or photos followed by the two-column table go next to it.
  const unpaired = [];
  for (const page of pages.values()) {
    if (!page.boss) continue;
    const e = page.ast.children;
    const i = e.findIndex((n) => n.tagName === "div" && n.properties.className?.[0] === "tableau");
    let j = i - 1;
    while (j >= 0 && !e[j].tagName && !clean(textOf(e[j]))) j--;
    const block = e[j]?.tagName === "p" ? e[j].children : [e[j]];
    const photos = block.filter((n) => n && (n.tagName || clean(textOf(n))));
    const valid = photos.length && photos.every((n) => n.tagName === "img" && n.properties.width >= 100);
    if (i < 0 || !valid || e[i].properties.className.includes("large")) {
      unpaired.push(page.source);
      continue;
    }
    page.photoVisible = true;
    e.splice(j, i - j + 1, el("div", { className: ["photo-et-tableau"] }, [el("div", { className: ["photo"] }, photos), e[i]]));
  }
  if (unpaired.length) console.warn(`Photo et tableau non mis côte à côte : ${unpaired.join(", ")}`);

  // 3. HTML: one card per main part (#), table of contents and texts for the search
  const undated = [];
  const unsourced = [];
  for (const page of pages.values()) {
    const cards = [];
    page.toc = [];
    page.excerpts = page.titleLifted ? [{ level: 1, id: page.titleAnchor, title: page.title, text: "" }] : [];
    const nodes = [...page.ast.children];
    if (page.boss) placeTextBeside(page.ast);
    if (!markDate(page.ast) && page.boss) undated.push(page.source);
    const sources = extractSources(page.ast);
    page.sourcesHtml = sources && processor.stringify({ type: "root", children: sources });
    if (page.boss && !sources) unsourced.push(page.source);
    for (const n of page.ast.children) {
      if (n.tagName === "h1" || !cards.length) cards.push(el("section", { className: ["card"] }, []));
      cards.at(-1).children.push(n);
    }
    for (const n of nodes) {
      if (HEADING.test(n.tagName)) {
        const e = { level: Number(n.tagName[1]), id: n.properties.id, title: clean(textOf(n)), text: "" };
        page.excerpts.push(e);
        if (e.level < 3 && page.excerpts.length > 1) page.toc.push(e);
      } else if (page.excerpts.length) page.excerpts.at(-1).text += textOf(n) + " ";
    }
    page.excerpts = page.excerpts
      .filter((e) => !/^sources/i.test(e.title))
      .map((e) => ({ ...e, text: clean(e.text) }));
    page.html = cards.map((c) => processor.stringify({ type: "root", children: [c] })).join("\n");
    delete page.ast;
  }

  if (undated.length) console.warn(`Date de mise à jour introuvable dans l'introduction : ${undated.join(", ")}`);
  if (unsourced.length) console.warn(`Pas de partie « Sources » à la fin : ${unsourced.join(", ")}`);

  // 4. Illustrations: those of the page, otherwise those of its child pages or of its parent page.
  const published = [...pages.values()].filter((p) => p.source !== "COPYRIGHT.md");
  for (const p of published) p.images = images(ROOT, p.folder);
  const homes = new Map(published.filter((p) => !p.boss && p.source.endsWith("/index.md")).map((p) => [p.folder, p]));
  for (const p of published) {
    const parent = homes.get(path.posix.dirname(p.folder));
    const child = () => p.source.endsWith("/index.md") && published.find((f) => f.folder.startsWith(`${p.folder}/`) && f.images.banner);
    p.banner = p.images.banner || (p.boss ? parent?.images.banner : child()?.images?.banner) || p.images.place || null;
    p.cardImage = p.boss ? parent?.images.cardImageOf(path.posix.basename(p.folder)) || p.images.portrait : null;
  }

  return { pages: [...pages.values()], bySource: pages, files: [...files].sort() };
}

const site = load();
export const files = site.files;
export const filePath = (f) => path.join(ROOT, f);
export const credits = site.bySource.get("COPYRIGHT.md");
export const pages = site.pages.filter((p) => p !== credits);

// Notices taken from COPYRIGHT.md, not to copy them here.
const copyright = readFileSync(path.join(ROOT, "COPYRIGHT.md"), "utf8");
export const arenaNetNotice = copyright.match(/^> (© ArenaNet.+)$/m)?.[1];
export const fanNotice = copyright.match(/^Ce projet est réalisé par des fans\..+$/m)?.[0];
if (!arenaNetNotice || !fanNotice) throw new Error("COPYRIGHT.md : mention ArenaNet ou mention de projet de fans introuvable");

// Version of the guides: last commit, without writing anything in the folder.
export const version = (() => {
  const git = (...a) => execFileSync("git", ["--no-optional-locks", "-C", ROOT, ...a], { encoding: "utf8", stdio: ["ignore", "pipe", "ignore"] }).trim();
  try {
    if (path.resolve(git("rev-parse", "--show-toplevel")) !== ROOT) throw 0;
    const [date, commit] = git("log", "-1", "--format=%cs %h").split(" ");
    const day = new Date(`${date}T12:00:00Z`).toLocaleDateString("fr-FR", { dateStyle: "long", timeZone: "UTC" });
    return `${day} (${commit}${git("status", "--porcelain") ? ", avec modifications locales" : ""})`;
  } catch {
    return "copie locale, sans date";
  }
})();

// Tree for the home of the guides and the breadcrumb.
// Names of the folders without index.md; a folder missing here is shown after its name.
const LABELS = { raids: "Raids", strikes: "Strikes", fractales: "Fractales CM", "epopee-du-givre": "L'Épopée du givre" };
const ORDER = ["raids", "strikes", "fractales"];
const byRoute = new Map(pages.map((p) => [p.route, p]));
const folderLabel = (d) => LABELS[d] || d.charAt(0).toUpperCase() + d.slice(1).replaceAll("-", " ");

export const tree = (() => {
  const root = { children: new Map(), page: null };
  for (const p of pages) {
    let n = root;
    let route = "/guides/";
    for (const s of p.route.split("/").filter(Boolean).slice(1)) {
      route += `${s}/`;
      if (!n.children.has(s)) n.children.set(s, { name: s, children: new Map(), page: byRoute.get(route) || null });
      n = n.children.get(s);
    }
  }
  const finish = (n, isTop) => {
    // Order of the encounters: that of the links of the parent page, then alphabetical.
    const rank = (e) => {
      const i = isTop ? ORDER.indexOf(e.name) : (n.page?.links.indexOf(e.page?.source) ?? -1);
      return i < 0 ? 1e6 : i;
    };
    const children = [...n.children.values()].sort((a, b) => rank(a) - rank(b) || a.name.localeCompare(b.name, "fr", { numeric: true }));
    const finished = children.map((e) => finish(e, false));
    const banner = n.page?.banner || finished.find((e) => e.banner)?.banner || null;
    // In the list, the name of the section is enough and the challenge mode suffix is not repeated.
    const title = (!isTop && LABELS[n.name]) || n.page?.shortTitle.replace(/, mode défi$/, "") || folderLabel(n.name || "");
    return { id: n.name, title, route: n.page?.route, page: n.page, banner, children: finished };
  };
  return finish(root, true).children;
})();

export function breadcrumb(page) {
  const s = page.route.split("/").filter(Boolean).slice(1, -1);
  return s.map((d, i) => {
    const p = byRoute.get(`/guides/${s.slice(0, i + 1).join("/")}/`);
    return { title: p?.shortTitle || folderLabel(d), route: p?.route };
  });
}

// What the History page shows of a boss guide. The instance is the parent page: wing or fractal.
// The guide of a strike mission bears the name of the mission, its parent page is only a grouping.
export function encounter(page) {
  const parents = breadcrumb(page);
  return {
    name: page.shortTitle.replace(/\*$/, ""), en: page.data.nom_en ?? "", route: page.route, mission: page.source.startsWith("fiches/strikes/"),
    instance: parents.length > 1 ? parents.at(-1).title.replace(/, mode défi$/, "") : "",
  };
}

// Optional metadata of the section (index.json)
export function section(page) {
  const f = path.join(ROOT, "fiches", page.route.split("/")[2] || "", "index.json");
  if (!existsSync(f)) return {};
  const j = JSON.parse(readFileSync(f, "utf8"));
  return { description: j.description || undefined, keywords: j["meta-tags"] || undefined };
}

// Addresses of the illustrations of a page or of a node of the tree.
export const banner = (x) => illustration(x.banner, "banniere");
export const cardImage = (p) => illustration(p?.cardImage, "vignette");
// Declared at load time: the list of images to produce is read before the pages are rendered.
export const achievementIcon = illustration(existsSync(path.join(ROOT, "icones/divers/ap.png")) && "icones/divers/ap.png", "icone");
export const markers = marks(ROOT);
export const thumbnail = (p) => illustration(p.cardImage || p.banner, "mini");
// Declared here so that the list of files to produce is complete before the build.
for (const p of pages) { banner(p); cardImage(p); thumbnail(p); }
for (const s of tree) for (const n of [s, ...s.children]) banner(n);
