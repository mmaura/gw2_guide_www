// Contrôle d'affichage : ouvre des pages du site aux largeurs voulues, relève les anomalies et assemble une planche. Voir --aide.
import { spawn } from "node:child_process";
import { accessSync, constants, existsSync, mkdtempSync, readFileSync, rmSync, statSync } from "node:fs";
import { createServer } from "node:http";
import { tmpdir } from "node:os";
import path from "node:path";
import { setTimeout as pause } from "node:timers/promises";
import { fileURLToPath, pathToFileURL } from "node:url";
import { parseArgs } from "node:util";

const AIDE = `Usage : npm run -s captures -- [routes…] [options]      (route par défaut : /)
  --largeurs 320,880,1000  largeurs en pixels
  --hauteur N              hauteur visible (par défaut : selon la place sur la planche)
  --url URL                viser un site déjà servi, au lieu de dist/
  --iframe                 afficher la page dans une iframe, sur une imitation du site hôte
  --avant JS               exécuté avant les scripts de la page (localStorage…)
  --js JS                  exécuté après le chargement, avant la capture (clic, saisie, défilement ; await permis)
  --evaluer EXPR           affiche le résultat d'une expression, tronqué à 300 caractères
  --ascenseurs             garder les barres de défilement, masquées par défaut
  --sans-image             contrôles seuls
Exemples :
  npm run -s captures -- / /guides/ --sans-image
  npm run -s captures -- /guides/ --iframe --largeurs 320 --js 'document.querySelector("summary").click()'
  npm run -s captures -- / --url http://127.0.0.1:4321 --evaluer 'document.title'
La capture part de la position de défilement : --js 'document.querySelector("#id").scrollIntoView()' cadre une section.
Navigateur : Chromium, Chrome ou Brave du PATH, ou variable BROWSER_PATH. Code de sortie : 1 anomalie, 2 essai impossible.`;

const RACINE = fileURLToPath(new URL("..", import.meta.url));
const LARGEUR_PLANCHE = 1560;
const ETIQUETTE = 24;
const TYPES = { ".html": "text/html; charset=utf-8", ".js": "text/javascript", ".mjs": "text/javascript", ".css": "text/css", ".json": "application/json", ".svg": "image/svg+xml", ".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".webp": "image/webp", ".avif": "image/avif", ".gif": "image/gif", ".ico": "image/x-icon", ".woff2": "font/woff2", ".woff": "font/woff", ".pdf": "application/pdf", ".txt": "text/plain; charset=utf-8" };

class Impossible extends Error {}
const couper = (t, n) => (t.length > n ? `${t.slice(0, n)}…` : t);
// Une clé API ne doit jamais apparaître dans la sortie, ni les paramètres d'une adresse, qui peuvent en porter une.
const propre = (t) => String(t).replace(/[0-9A-F]{8}(-[0-9A-F]{4}){3}-[0-9A-F]{12,}(-[0-9A-F]{4}){0,3}(-[0-9A-F]{12})?/gi, "<clé>").replace(/(https?:\/\/[^\s?"']+)\?[^\s"')]*/g, "$1?…").replace(/\s+/g, " ").trim();

const aFermer = [];
let fermeture;
const fermer = () => (fermeture ??= (async () => { for (const f of aFermer.reverse()) await f(); })());
for (const s of ["SIGINT", "SIGTERM", "SIGHUP"]) process.once(s, () => fermer().finally(() => process.exit(130)));

function lireOptions() {
  let o;
  try {
    o = parseArgs({ allowPositionals: true, options: {
      largeurs: { type: "string", default: "320,880,1000" }, hauteur: { type: "string" }, url: { type: "string" },
      iframe: { type: "boolean" }, avant: { type: "string" }, js: { type: "string" }, evaluer: { type: "string" },
      "sans-image": { type: "boolean" }, ascenseurs: { type: "boolean" }, aide: { type: "boolean" },
    } });
  } catch (e) { throw new Impossible(`${e.message}\nVoir --aide.`); }
  const nombre = (t) => {
    const n = Number(t);
    if (!Number.isInteger(n) || n < 100 || n > 5000) throw new Impossible(`Dimension invalide : « ${t} » (entier de 100 à 5000)`);
    return n;
  };
  const v = o.values;
  if (v.url && !/^https?:\/\//.test(v.url)) throw new Impossible("--url attend une adresse http:// ou https://");
  return { ...v, largeurs: v.largeurs.split(",").map(nombre), hauteur: v.hauteur && nombre(v.hauteur), routes: o.positionals.length ? o.positionals : ["/"] };
}

async function servirDist() {
  const config = (await import(pathToFileURL(path.join(RACINE, "astro.config.mjs")))).default;
  const base = `/${config.base ?? ""}/`.replace(/\/+/g, "/");
  const dist = path.resolve(RACINE, config.outDir ?? "dist");
  if (!existsSync(path.join(dist, "index.html"))) throw new Impossible("dist/ manque : lancer d'abord « npm run build » (ou viser un site servi avec --url).");
  const serveur = createServer((req, res) => {
    let chemin;
    try { chemin = decodeURIComponent(req.url.split("?")[0]); } catch { chemin = ""; }
    let f = chemin.startsWith(base) ? path.join(dist, chemin.slice(base.length)) : "";
    if (f && f !== dist && !f.startsWith(dist + path.sep)) f = "";
    if (f && existsSync(f) && statSync(f).isDirectory()) {
      if (!chemin.endsWith("/")) return res.writeHead(301, { location: req.url.replace(/^[^?]*/, "$&/") }).end();
      f = path.join(f, "index.html");
    }
    const trouve = f && existsSync(f);
    if (!trouve) f = path.join(dist, "404.html");
    res.writeHead(trouve ? 200 : 404, { "content-type": TYPES[path.extname(f)] ?? "application/octet-stream" });
    res.end(existsSync(f) ? readFileSync(f) : "Page introuvable");
  });
  await new Promise((ok, ko) => serveur.once("error", ko).listen(0, "127.0.0.1", ok));
  aFermer.push(() => { serveur.closeAllConnections(); serveur.close(); });
  return `http://127.0.0.1:${serveur.address().port}${base}`;
}

function trouverNavigateur() {
  const noms = process.env.BROWSER_PATH ? [process.env.BROWSER_PATH] : ["chromium", "chromium-browser", "google-chrome-stable", "google-chrome", "brave", "brave-browser"];
  for (const nom of noms) for (const d of nom.includes(path.sep) ? [""] : (process.env.PATH ?? "").split(path.delimiter)) {
    const f = path.join(d, nom);
    try { accessSync(f, constants.X_OK); if (statSync(f).isFile()) return f; } catch { /* suivant */ }
  }
  throw new Impossible(`Navigateur introuvable (${noms.join(", ")}) : en installer un ou donner son chemin dans la variable BROWSER_PATH.`);
}

// Dialogue par tube, sans port ouvert : le navigateur s'arrête aussi de lui-même si ce script est tué.
async function lancerNavigateur(binaire, scrollbars) {
  const profil = mkdtempSync(path.join(tmpdir(), "captures-profil-"));
  const proc = spawn(binaire, ["--headless=new", "--remote-debugging-pipe", `--user-data-dir=${profil}`, "--no-first-run", "--no-default-browser-check",
    "--disable-gpu", ...(scrollbars ? [] : ["--hide-scrollbars"]), "--disable-background-networking", "--disable-component-update", "--disable-sync", "--disable-breakpad", "--lang=fr",
    // L'iframe reste dans le même processus que l'hôte, et une page https imitée peut afficher 127.0.0.1.
    "--disable-site-isolation-trials", "--disable-features=IsolateOrigins,site-per-process,LocalNetworkAccessChecks,PrivateNetworkAccessChecks", "about:blank",
  ], { detached: true, stdio: ["ignore", "ignore", "ignore", "pipe", "pipe"] });
  const attente = new Map();
  const ecouteurs = new Map();
  let numero = 0, reste = [], arrete = false;
  const fin = new Promise((ok) => {
    const terminer = () => {
      arrete = true;
      for (const { ko } of attente.values()) ko(new Impossible("Le navigateur s'est arrêté."));
      ok();
    };
    proc.once("exit", terminer).once("error", terminer);
  });
  const tuer = (signal) => { try { process.kill(-proc.pid, signal); } catch { /* déjà arrêté */ } };
  aFermer.push(async () => {
    if (proc.pid) {
      if (!arrete) tuer("SIGTERM");
      await Promise.race([fin, pause(3000, undefined, { ref: false })]);
      tuer("SIGKILL");
    }
    rmSync(profil, { recursive: true, force: true, maxRetries: 10, retryDelay: 100 });
  });
  proc.stdio[3].on("error", () => {});
  proc.stdio[4].on("error", () => {}).on("data", (bloc) => {
    let i;
    while ((i = bloc.indexOf(0)) >= 0) {
      const m = JSON.parse(Buffer.concat([...reste, bloc.subarray(0, i)]).toString());
      reste = [];
      bloc = bloc.subarray(i + 1);
      if (m.id) {
        const a = attente.get(m.id);
        if (m.error) a?.ko(new Error(m.error.message)); else a?.ok(m.result);
      } else ecouteurs.get(m.sessionId)?.(m.method, m.params);
    }
    if (bloc.length) reste.push(bloc);
  });
  const envoyer = (method, params = {}, sessionId) => new Promise((ok, ko) => {
    if (arrete) return ko(new Impossible("Le navigateur s'est arrêté."));
    const id = ++numero;
    const delai = setTimeout(() => finir(ko)(new Error(`${method} : sans réponse après 30 s`)), 30e3);
    const finir = (f) => (x) => { clearTimeout(delai); attente.delete(id); f(x); };
    attente.set(id, { ok: finir(ok), ko: finir(ko) });
    proc.stdio[3].write(`${JSON.stringify({ id, method, params, sessionId })}\0`);
  });
  await envoyer("Browser.getVersion");
  return { envoyer, ecouteurs };
}

// Exécuté dans la page : débordement horizontal, éléments fautifs, bas du contenu.
function mesurer() {
  const racine = document.documentElement, largeur = racine.clientWidth;
  const nom = (e) => e.tagName.toLowerCase() + (e.id ? `#${e.id}` : [...e.classList].slice(0, 2).map((c) => `.${c}`).join(""));
  const rogne = (e) => {
    for (let p = e.parentElement; p && p !== document.body && p !== racine; p = p.parentElement) if (getComputedStyle(p).overflowX !== "visible") return true;
    return false;
  };
  let bas = 0;
  const fautifs = [];
  for (const e of document.body.querySelectorAll("*")) {
    const r = e.getBoundingClientRect();
    if (!r.width || !r.height) continue;
    bas = Math.max(bas, r.bottom);
    if (r.right + scrollX > largeur + 1) fautifs.push({ e, droite: r.right + scrollX });
  }
  const exces = Math.max(racine.scrollWidth, document.body.scrollWidth) - largeur;
  let debordement = "";
  if (exces > 0) {
    const max = fautifs.filter((f) => !rogne(f.e)).sort((a, b) => b.droite - a.droite);
    // À bord égal, le plus profond est la cause ; ses parents ne font que le suivre.
    const pire = max.filter((f) => f.droite > max[0].droite - 1);
    const cause = pire.find((f) => !pire.some((g) => g !== f && f.e.contains(g.e)))?.e;
    const parent = cause?.parentElement;
    debordement = `déborde de ${exces} px : ${cause ? `${parent && parent !== document.body ? `${nom(parent)} > ` : ""}${nom(cause)}` : "élément non trouvé"}`;
  }
  return { debordement, bas };
}

const pageHote = (src) => `<!doctype html><html lang="fr"><meta charset="utf-8"><title>Hôte</title>
<style>html{background:#0b0e14}body{margin:0}iframe{width:100%;height:100vh;border:0;display:block}</style>
<iframe id="embed" src="${src.replaceAll("&", "&amp;").replaceAll('"', "&quot;")}"></iframe>
<script>addEventListener("message",(e)=>{const f=document.getElementById("embed");
if(e.source===f.contentWindow&&e.data?.type==="guilde-embed-height"&&Number.isFinite(e.data.height))f.style.height=Math.min(Math.max(e.data.height,100),30000)+"px"})</script>`;

async function capturer({ envoyer, ecouteurs }, adresse, largeur, hauteur, o) {
  const { browserContextId } = await envoyer("Target.createBrowserContext"); // stockage vierge à chaque capture
  const { targetId } = await envoyer("Target.createTarget", { url: "about:blank", browserContextId });
  const { sessionId } = await envoyer("Target.attachToTarget", { targetId, flatten: true });
  const cdp = (m, p) => envoyer(m, p, sessionId);
  const anomalies = new Map();
  const noter = (t) => { t = couper(propre(t), 200); anomalies.set(t, (anomalies.get(t) ?? 0) + 1); };
  const enCours = new Map(), contextes = new Map();
  let activite = Date.now(), charge;
  const chargee = new Promise((ok) => { charge = ok; });
  const texte = (d) => (d.exception?.description ?? d.exception?.value ?? d.text).toString().split("\n    at ")[0];
  const evenements = {
    "Page.loadEventFired": () => charge(),
    "Page.javascriptDialogOpening": () => cdp("Page.handleJavaScriptDialog", { accept: true }).catch(() => {}),
    "Fetch.requestPaused": (p) => cdp("Fetch.fulfillRequest", { requestId: p.requestId, responseCode: 200, responseHeaders: [{ name: "content-type", value: "text/html; charset=utf-8" }], body: Buffer.from(pageHote(adresse)).toString("base64") }).catch(() => {}),
    "Runtime.executionContextCreated": ({ context: c }) => { if (c.auxData?.isDefault) contextes.set(c.auxData.frameId, c.id); },
    "Runtime.exceptionThrown": ({ exceptionDetails: d }) => noter(`exception : ${texte(d)}`),
    "Runtime.consoleAPICalled": (p) => { if (p.type === "error" || p.type === "assert") noter(`console : ${p.args.map((a) => a.value ?? a.description ?? a.type).join(" ")}`); },
    "Log.entryAdded": ({ entry: e }) => { if (e.level === "error" && e.source !== "network") noter(`console : ${e.text}`); },
    "Network.requestWillBeSent": (p) => { activite = Date.now(); enCours.set(p.requestId, p.request.url); },
    "Network.responseReceived": (p) => { if (p.response.status >= 400) noter(`requête ${p.response.status} : ${p.response.url}`); },
    "Network.loadingFinished": (p) => { activite = Date.now(); enCours.delete(p.requestId); },
    "Network.loadingFailed": (p) => {
      activite = Date.now();
      if (!p.canceled && p.errorText !== "net::ERR_ABORTED") noter(`requête ${p.blockedReason ?? p.corsErrorStatus?.corsError ?? p.errorText} : ${enCours.get(p.requestId) ?? p.type}`);
      enCours.delete(p.requestId);
    },
  };
  ecouteurs.set(sessionId, (m, p) => evenements[m]?.(p));
  const calme = async () => {
    const limite = Date.now() + 8000;
    activite = Date.now();
    while (Date.now() < limite && (enCours.size || Date.now() - activite < 400)) await pause(50);
  };
  const evaluer = async (expression) => {
    const { frameTree } = await cdp("Page.getFrameTree");
    const cadre = o.iframe ? frameTree.childFrames?.[0]?.frame : frameTree.frame;
    if (!contextes.has(cadre?.id)) throw new Error("page de l'iframe inaccessible");
    const r = await cdp("Runtime.evaluate", { expression, contextId: contextes.get(cadre.id), awaitPromise: true, returnByValue: true, userGesture: true });
    if (r.exceptionDetails) throw new Error(texte(r.exceptionDetails));
    return r.result.value ?? r.result.description;
  };

  const resultat = { anomalies };
  try {
    for (const d of ["Page", "Runtime", "Log", "Network"]) await cdp(`${d}.enable`);
    await cdp("Emulation.setDeviceMetricsOverride", { width: largeur, height: hauteur, deviceScaleFactor: 1, mobile: false });
    if (o.avant) await cdp("Page.addScriptToEvaluateOnNewDocument", { source: `if (${o.iframe ? "self !== top" : "self === top"}) { ${o.avant}\n}` });
    if (o.iframe) await cdp("Fetch.enable", { patterns: [{ urlPattern: `${o.hote}/*` }] });
    const nav = await cdp("Page.navigate", { url: o.iframe ? `${o.hote}/` : adresse });
    if (nav.errorText) throw new Error(`page non chargée, ${nav.errorText}`);
    if (await Promise.race([chargee, pause(20e3, "tard", { ref: false })])) noter("chargement incomplet après 20 s");
    await calme();
    if (o.js) {
      // Un clic peut changer de page et détruire le contexte : ce n'est pas une erreur.
      await evaluer(`(async () => { ${o.js}\n})()`).catch((e) => { if (!/navigated|context was destroyed/i.test(e.message)) noter(`--js : ${e.message}`); });
      await calme();
    }
    if (o.evaluer) {
      try { resultat.valeur = couper(propre(JSON.stringify(await evaluer(`(async () => (${o.evaluer}\n))()`)) ?? "undefined"), 300); }
      catch (e) { noter(`--evaluer : ${e.message}`); }
    }
    const { debordement, bas } = await evaluer(`(${mesurer})()`);
    if (debordement) noter(debordement);
    if (!o["sans-image"]) {
      const defile = o.iframe ? (await cdp("Runtime.evaluate", { expression: "scrollY" })).result.value : 0;
      const h = Math.max(60, Math.min(hauteur, Math.ceil(bas - defile)));
      resultat.coupe = bas - defile > hauteur + 1;
      resultat.image = Buffer.from((await cdp("Page.captureScreenshot", { format: "png" })).data, "base64");
      resultat.hauteur = h;
    }
  } catch (e) {
    if (e instanceof Impossible) throw e;
    noter(e.message);
  }
  ecouteurs.delete(sessionId);
  await envoyer("Target.disposeBrowserContext", { browserContextId }).catch(() => {});
  return resultat;
}

async function assembler(lignes, largeurs, echelle) {
  const { default: sharp } = await import("sharp");
  const calques = [];
  let y = 0;
  for (const { route, captures } of lignes) {
    let x = 0, plusHaut = 0;
    for (const [i, c] of captures.entries()) {
      const l = Math.floor(largeurs[i] * echelle);
      const titre = couper(`${largeurs[i]}${c.anomalies.size ? " ✗" : ""}${c.coupe ? " (suite coupée)" : ""} ${route}`, Math.floor(l / 7.5)).replace(/[&<>]/g, (s) => `&#${s.charCodeAt(0)};`);
      calques.push({ left: x, top: y, input: Buffer.from(`<svg xmlns="http://www.w3.org/2000/svg" width="${l}" height="${ETIQUETTE}"><text x="3" y="17" font-family="sans-serif" font-size="13" fill="#000">${titre}</text></svg>`) });
      if (c.image) {
        const { data, info } = await sharp(c.image).extract({ left: 0, top: 0, width: largeurs[i], height: c.hauteur }).resize({ width: l }).toBuffer({ resolveWithObject: true });
        calques.push({ left: x, top: y + ETIQUETTE, input: data });
        plusHaut = Math.max(plusHaut, info.height);
      }
      x += l + 10;
    }
    y += ETIQUETTE + plusHaut + 8;
  }
  const fichier = path.join(mkdtempSync(path.join(tmpdir(), "captures-")), "planche.png");
  const width = largeurs.reduce((s, l) => s + Math.floor(l * echelle) + 10, -10);
  await sharp({ create: { width, height: y, channels: 3, background: "#ffffff" } }).composite(calques).png({ palette: true }).toFile(fichier);
  return `${fichier} (${width}×${y})`;
}

async function principal() {
  const o = lireOptions();
  if (o.aide) return console.log(AIDE);
  if (o.iframe) {
    // Lu en texte : src/config.js dépend d'Astro et ne s'importe pas ici.
    o.hote = readFileSync(path.join(RACINE, "src/config.js"), "utf8").match(/IFRAME_HOSTS\s*=\s*\[\s*"([^"]+)"/)?.[1];
    if (!o.hote) throw new Impossible("IFRAME_HOSTS introuvable dans src/config.js.");
  }
  const binaire = trouverNavigateur();
  const racine = o.url ? o.url.replace(/\/*$/, "/") : await servirDist();
  const base = new URL(racine).pathname;
  const navigateur = await lancerNavigateur(binaire, o.ascenseurs);
  const { largeurs, routes } = o;
  const echelle = Math.min(1, (LARGEUR_PLANCHE - 10 * (largeurs.length - 1)) / largeurs.reduce((a, b) => a + b));
  const hauteur = o.hauteur || Math.round(Math.max(300, Math.min(1500, LARGEUR_PLANCHE / routes.length)) / echelle);
  const lignes = [];
  let total = 0;
  for (const brute of routes) {
    const route = `/${brute.replace(/^\/+/, "")}`;
    const adresse = racine + (route.startsWith(base) ? route.slice(base.length) : route.slice(1));
    const captures = [];
    for (const l of largeurs) {
      const c = await capturer(navigateur, adresse, l, hauteur, o);
      const liste = [...c.anomalies].map(([t, n]) => (n > 1 ? `${t} (×${n})` : t));
      total += liste.length;
      console.log(`${liste.length ? "✗" : "✓"} ${propre(route)} ${l}${c.valeur === undefined ? "" : ` = ${c.valeur}`}${liste.length ? ` : ${liste.slice(0, 4).join(" | ")}${liste.length > 4 ? ` | +${liste.length - 4}` : ""}` : ""}`);
      captures.push(c);
    }
    lignes.push({ route: propre(route), captures });
  }
  const image = !o["sans-image"] && lignes.some((x) => x.captures.some((c) => c.image));
  const planche = image ? `, planche : ${await assembler(lignes, largeurs, echelle)}` : "";
  console.log(`${routes.length * largeurs.length} affichage(s)${o.iframe ? " en iframe" : ""}, ${total} anomalie(s)${planche}`);
  if (total) process.exitCode = 1;
}

try {
  await principal();
} catch (e) {
  console.error(e instanceof Impossible ? e.message : e);
  process.exitCode = 2;
} finally {
  await fermer();
}
