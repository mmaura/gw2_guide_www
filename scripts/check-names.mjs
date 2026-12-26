// Reports the French names that a lot was meant to replace and that are still in the code.
// Usage: node scripts/check-names.mjs <lot…|all> [--full]     e.g. 16c, or 16g 16h
// The names, their lot and the exceptions come from memoire/correspondances.md, which documents its format.
// Exit code: 0 nothing left, 1 names left, 2 wrong usage or unreadable table.
import { existsSync, readFileSync } from "node:fs";
import { execFileSync } from "node:child_process";
import { fileURLToPath, pathToFileURL } from "node:url";

const ROOT = fileURLToPath(new URL("..", import.meta.url));
const TABLE = "memoire/correspondances.md";
const KINDS = ["file", "error-code", "route", "field", "value", "sql", "constraint", "storage", "option", "css", "identifier", "word", "keep", "exception"];
const FIRST_FULL_LOT = "16g"; // from here on, comments and internal names are checked too
const SHOWN = 25;

const escape = (s) => s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
const whole = (name) => new RegExp(`(?<![\\w-])${escape(name)}(?![\\w-])`, "g");

export function readTable(text) {
  const rows = [];
  let kind, started;
  text.split("\n").forEach((line, i) => {
    const mark = line.match(/^<!-- names: ([a-z-]+) -->$/);
    if (mark) {
      [kind, started] = [mark[1], false];
      if (!KINDS.includes(kind)) throw new Error(`${TABLE}:${i + 1}: unknown kind ${kind}`);
      return;
    }
    if (line.startsWith("|")) started = true;
    else if (started) kind = undefined; // the table ends with its last row
    if (!kind || !line.startsWith("| `")) return;
    const cells = line.split("|").slice(1, -1).map((c) => c.trim());
    const names = (c = "") => [...c.matchAll(/`([^`]+)`/g)].map((m) => m[1]);
    const [old] = names(cells[0]);
    if (kind === "keep") return void rows.push({ kind, old, line: i + 1 });
    if (kind === "exception") return void rows.push({ kind, old, files: names(cells[1]), lots: cells[2].split(/[ ,]+/), reason: cells[3], line: i + 1 });
    const [next] = names(cells[1]);
    // A word has no lot: it applies to the files of whichever lot is checked.
    if (kind === "word") return void rows.push({ kind, old, next, line: i + 1 });
    if (!/^16[a-t]$/.test(cells[2]) || !(next || kind === "file")) throw new Error(`${TABLE}:${i + 1}: new name or lot missing`);
    rows.push({ kind, old, next: next ?? old, lot: cells[2], files: names(cells[3]), line: i + 1 });
  });
  return rows;
}

// Splits a source into { type: code | string | comment | markup, text, line }.
export function split(path, source) {
  const out = [];
  const lineAt = (i) => { let n = 1; for (let k = source.indexOf("\n"); k >= 0 && k < i; k = source.indexOf("\n", k + 1)) n++; return n; };
  const push = (type, from, to) => { if (to > from) out.push({ type, text: source.slice(from, to), line: lineAt(from) }); };
  function scan(language, from, end) {
    let start = from, i = from, last = "";
    const cut = (type, to, inner = [i, to]) => { push("code", start, i); push(type, ...inner); i = start = to; last = '"'; };
    const until = (s, k) => { const n = source.indexOf(s, k); return n < 0 || n > end ? end : n; };
    while (i < end) {
      const c = source[i], two = source.slice(i, i + 2);
      if (language === "sh" ? c === "#" && /^$|\s/.test(source[i - 1] ?? "") : two === "//" && language !== "css") cut("comment", until("\n", i));
      else if (two === "/*" && language !== "sh") cut("comment", Math.min(end, until("*/", i + 2) + 2));
      else if (language === "rs" && /^r#*"/.test(source.slice(i, i + 5)) && !/\w/.test(source[i - 1])) {
        const open = source.slice(i).match(/^r(#*)"/);
        const stop = until(`"${open[1]}`, i + open[0].length);
        cut("string", Math.min(end, stop + 1 + open[1].length), [i + open[0].length, stop]);
      } else if (c === "'" && (language === "rs" || language === "go")) {
        const char = source.slice(i, i + 12).match(/^'(\\[^']*'|[^\\']+'|\\'')/);
        if (char && (language === "go" || [...char[0]].length === 3 || char[0][1] === "\\")) cut("string", i + char[0].length);
        else i++;
      } else if (c === '"' || c === "'" || (c === "`" && language !== "sh" && language !== "css")) {
        let k = i + 1, from2 = k;
        push("code", start, i);
        while (k < end && source[k] !== c) {
          if (source[k] === "\\" && !(c === "`" && language === "go") && !(c === "'" && language === "sh")) k += 2;
          else if (c === "`" && language === "js" && source.startsWith("${", k)) {
            push("string", from2, k);
            let depth = 1, e = k + 2;
            for (; e < end && depth; e++) depth += source[e] === "{" ? 1 : source[e] === "}" ? -1 : 0;
            scan(language, k + 2, e - 1);
            k = from2 = e;
          } else k++;
        }
        push("string", from2, Math.min(k, end));
        i = start = Math.min(k + 1, end);
        last = '"';
      } else if (c === "/" && language === "js" && (/^$|[(,=:[!&|?{};>]/.test(last) || /\breturn\s*$/.test(source.slice(Math.max(from, i - 10), i)))) {
        const regex = source.slice(i, end).match(/^\/(?:\\.|\[(?:\\.|[^\]\\\n])*\]|[^/\\\n[])+\/[a-z]*/);
        if (regex) cut("string", i + regex[0].length); else i++;
      } else {
        if (/\S/.test(c)) last = c;
        i++;
      }
    }
    push("code", start, end);
  }
  const ext = path.slice(path.lastIndexOf(".") + 1);
  if (ext === "astro") {
    const parts = /^---\n([\s\S]*?)\n---|<!--[\s\S]*?-->|<(script|style)\b[^>]*>([\s\S]*?)<\/\2>/g;
    let from = 0;
    for (const m of source.matchAll(parts)) {
      push("markup", from, m.index);
      const body = m[1] ?? m[3];
      if (body === undefined) push("comment", m.index, m.index + m[0].length);
      else { const at = m.index + m[0].indexOf(body, m[2] ? m[0].indexOf(">") : 0); push("markup", m.index, at); scan(m[2] === "style" ? "css" : "js", at, at + body.length); }
      from = m.index + m[0].length;
    }
    push("markup", from, source.length);
  } else scan({ go: "go", rs: "rs", js: "js", mjs: "js", css: "css" }[ext] ?? "sh", 0, source.length);
  return out;
}

const SQL = /\b(SELECT|INSERT|UPDATE|DELETE|FROM|WHERE|JOIN|ORDER BY|RETURNING|IS NULL|= ANY|BETWEEN)\b|count\(|\$%?d?\d* *$/;
const ERROR_CONTEXT = /(refus|refusal)\{[^{}]*$|(erreurCode|writeErrorCode|writeError|Echec|Failure)\([^()]*$|\b\d{3}, *"?$|\b(code|erreur|error|nom|name|echec|failure)\b *(===?|!==?|:|=|\|\||\?\?|,) *"?$|(\|\||\?\?|\? [\w.]+ :) *"?$/;
const FRENCH = /[àâçéèêëîïôùûüœ«»]|\b(le|la|les|des|du|une|est|sont|dans|pour|avec|sans|sur|qui|que|pas|aux|ou|et|par|ce|cette|ses|son|sa|leur|ne|il|elle|même)\b.*\b(le|la|les|de|des|du|un|une|est|sont|dans|pour|avec|sans|sur|qui|que|pas|aux|ou|et|par|ce|cette|ses|son|sa|leur|ne|il|elle)\b/i;

export const words = (identifier) => identifier.replace(/([a-zà-ÿ])([A-Z])/g, "$1 $2").replace(/([A-Z]+)([A-Z][a-z])/g, "$1 $2").toLowerCase().split(/[^a-zà-ÿ]+/).filter(Boolean);

// One test per kind, given a segment, its neighbours and the text of the line.
const contexts = {
  "error-code": ({ s, before, after, path }, name) =>
    s.type === "string" ? (s.text === name && !/^"?\s*:/.test(after) && ERROR_CONTEXT.test(before)) || new RegExp(`^\\d{3} ?${name}$`).test(s.text)
      : s.type === "code" && /src\/lib\/|serveur-simule|fake-server/.test(path) && new RegExp(`^ +${name}: *(MESSAGES|$)`, "m").test(s.text),
  route: ({ s, before }, name) => {
    if (s.type === "comment") return false;
    const short = name.replace(/^\/api\//, "");
    return new RegExp(`${escape(name)}(?![\\w-])`).test(s.text) || (short !== name && s.type === "string" && /\b\w+\($|"(GET|POST|PUT|DELETE)", *$|"[A-Z]+", *$/.test(before) && new RegExp(`^${escape(short)}(?![\\w-])`).test(s.text) && (short.includes("/") || /"(GET|POST|PUT|DELETE)"/.test(before)));
  },
  field: ({ s, before, after, path }, name) => {
    if (s.type === "comment") return false;
    if (s.type === "string") {
      if (new RegExp(`json:"${name}[",]|\\\\?"${name}\\\\?" *:|[?&]${name}=`).test(s.text)) return true;
      if (path.endsWith(".sh")) return new RegExp(`(^|[^\\w/])\\.${name}(?!\\w)`).test(s.text);
      if (s.text !== name) return false;
      return /^\s*:/.test(after) || /(\.Get|\.Has|nombre|number)\($|q\[$/.test(before);
    }
    if (/\.(mjs|js|astro|rs)$/.test(path) && name.includes("_")) return whole(name).test(s.text);
    return /serveur-simule|fake-server/.test(path) && new RegExp(`(^|[{,]) *${name}(?=[:, }])`, "m").test(s.text);
  },
  value: ({ s, after }, name) => s.type === "string" && (s.text === name ? !/^\s*:(?!:)/.test(after) || name.includes("_") : new RegExp(`'${name}'`).test(s.text)),
  sql: ({ s }, name) => s.type === "string" && (name.includes("_") || SQL.test(s.text)) && new RegExp(`(?<![\\w'$/-])${name}(?![\\w'/-])`).test(s.text) && !new RegExp(`json:"${name}|"${name}"`).test(s.text),
  constraint: ({ s }, name) => s.type !== "comment" && whole(name).test(s.text),
  storage: ({ s }, name) => s.type !== "comment" && whole(name).test(s.text),
  option: ({ s }, name) => s.type !== "comment" && whole(name).test(s.text),
  css: ({ s, before, path }, name) => {
    if (s.type === "comment") return false;
    if (/^(--|data-)|-/.test(name)) return whole(name).test(s.text);
    if (new RegExp(`(^|[^\\w/\`-])\\.${name}(?![\\w(-])`, "m").test(path.endsWith(".css") || s.type === "string" ? s.text : "")) return true;
    if (s.type === "markup") return new RegExp(`(class|id|for)="([^"]* )?${name}( [^"]*)?"`).test(s.text);
    return s.type === "string" && /class(Name|:list)?["']?\s*[:=]\s*(\S+ \? *)?$|classList\.\w+\($|\$\($|\bid: *$/.test(before) && whole(name).test(s.text);
  },
};

export function check(lots, { root = ROOT } = {}) {
  const rows = readTable(readFileSync(`${root}/${TABLE}`, "utf8"));
  const of = (kind) => rows.filter((r) => r.kind === kind);
  const moves = of("file");
  // Folder rows end with a slash and apply to the paths below them.
  const folders = moves.filter((m) => m.old.endsWith("/") && m.next !== m.old);
  const moved = (p) => folders.reduce((q, m) => (q.startsWith(m.old) ? m.next + q.slice(m.old.length) : q), p);
  const places = (p) => { const row = moves.find((m) => m.old === p); return [p, moved(p), row && row.next, row && moved(row.next)].filter(Boolean); };
  const tracked = execFileSync("git", ["-C", root, "ls-files", "--cached", "--others", "--exclude-standard"], { encoding: "utf8", maxBuffer: 1 << 26 }).split("\n")
    .filter((p) => /\.(go|rs|m?js|astro|css|sh|toml)$|Containerfile$/.test(p) && !/check-names\.mjs$/.test(p) && existsSync(`${root}/${p}`));
  const matches = (path, patterns) => patterns.some((p) => (p.endsWith("*") || p.endsWith("/") ? [p.replace(/\*$/, ""), moved(p.replace(/\*$/, ""))].some((q) => path.startsWith(q)) : places(p).includes(path)));
  const exceptions = of("exception");
  const kept = new Set(of("keep").map((r) => r.old));
  const dictionary = new Map(of("word").map((r) => [r.old, r.next]));
  const cache = new Map();
  const segments = (path) => {
    if (!cache.has(path)) {
      let source = readFileSync(`${root}/${path}`, "utf8");
      // Published migrations never change, and the new ones have to quote the old names.
      if (path.endsWith(".go")) source = source.replace(/^var migrations = \[\]string\{[\s\S]*?^`\}/m, (m) => m.replace(/[^\n]/g, " "));
      // An exception for "path#function" hides that Go or Rust function, for instance the test of an old migration.
      for (const e of exceptions) for (const f of e.files.filter((f) => f.includes("#"))) {
        const [file, name] = f.split("#");
        if (e.old === "*" && places(file).includes(path)) source = source.replace(new RegExp(`^( *)(func|(pub )?fn) ${name}\\([\\s\\S]*?^\\1\\}`, "m"), (m) => m.replace(/[^\n]/g, " "));
      }
      const lines = source.split("\n");
      cache.set(path, split(path, source).map((s, i, all) => ({
        s, path, before: (all[i - 1]?.text ?? "").split("\n").at(-1), after: (all[i + 1]?.text ?? "").split("\n")[0], text: lines[s.line - 1],
      })));
      for (const [i, g] of cache.get(path).entries()) {
        // Keep what precedes on the line, strings included, so that a call can be recognised.
        for (let k = i - 1; k > 0 && !g.before.includes("\n") && cache.get(path)[k].s.line === g.s.line; k--) g.before = `${cache.get(path)[k - 1].s.text.split("\n").at(-1)}"${g.before}`;
      }
    }
    return cache.get(path);
  };
  const found = [];
  for (const lot of lots) {
    const allowed = (name, path) => exceptions.some((e) => (e.old === name || e.old === "*") && !e.files.some((f) => f.includes("#")) && (e.lots.includes(lot) || e.lots.includes("*")) && matches(path, e.files));
    const report = (kind, name, next, path, line) => { if (!allowed(name, path)) found.push({ lot, kind, name, next, path, line }); };
    for (const row of rows.filter((r) => r.lot === lot)) {
      if (row.kind === "file") {
        if (row.next !== row.old && places(row.old).some((p) => p !== row.next && p !== moved(row.next) && existsSync(`${root}/${p}`))) report("file", row.old, row.next, row.old, 1);
        continue;
      }
      const test = contexts[row.kind];
      if (!test) continue;
      for (const path of tracked) {
        if (row.files.length ? !matches(path, row.files) : row.kind === "sql" && !/\.(go|sh)$/.test(path)) continue;
        if (row.kind === "css" && !/^src\//.test(path)) continue;
        for (const g of segments(path)) {
          if (!g.s.text.includes(row.old.replace(/^\/api\//, "")) || !test(g, row.old)) continue;
          const offset = Math.max(0, g.s.text.search(whole(row.old.replace(/^\/api\//, ""))));
          report(row.kind, row.old, row.next, path, g.s.line + g.s.text.slice(0, offset).split("\n").length - 1);
        }
      }
    }
    if (lot < FIRST_FULL_LOT) continue;
    const exact = new Map(of("identifier").filter((r) => r.lot === lot).map((r) => [r.old, r.next]));
    // Rows of kind "file" without a new name only give the files of the lot.
    for (const path of tracked.filter((p) => moves.some((m) => m.lot === lot && !m.old.endsWith("/") && places(m.old).includes(p)))) {
      const seen = new Set();
      const css = path.endsWith(".css");
      for (const { s, before, after, text } of segments(path)) {
        const at = (index) => s.line + s.text.slice(0, index).split("\n").length - 1;
        if (s.type === "comment") {
          s.text.split("\n").forEach((l, i) => { if (FRENCH.test(l)) report("comment", "comment", l.trim().slice(0, 60), path, s.line + i); });
        } else if (s.type === "string" && /slog\.\w+\([^)]*$|journal!\([^)]*$|\blog_line!\([^)]*$/.test(before) && FRENCH.test(s.text)) report("log", "log message", s.text.slice(0, 60), path, s.line);
        else if (s.type !== "string" && !css && lot !== "16m") {
          const code = s.type === "markup" ? s.text.replace(/(^|\})[^{]*/g, (m) => m.replace(/[^\n<]/g, " ")).replace(/"[^"\n]*"|>[^<{]*</g, (m) => m.replace(/[^\n]/g, " ")) : s.text;
          for (const m of code.matchAll(/[A-Za-zÀ-ÿ_][\wÀ-ÿ]*/g)) {
            const name = m[0];
            if (seen.has(name) || kept.has(name)) continue;
            const french = words(name).filter((w) => dictionary.has(w));
            if (!exact.has(name) && !french.length) continue;
            seen.add(name);
            report("name", name, exact.get(name) ?? french.map((w) => `${w}=${dictionary.get(w)}`).join(" "), path, at(m.index));
          }
        }
      }
    }
  }
  const unique = new Map(found.map((f) => [[f.lot, f.kind, f.name, f.path, f.line].join("|"), f]));
  return { rows, found: [...unique.values()] };
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const args = process.argv.slice(2);
  const full = args.includes("--full");
  let lots = args.filter((a) => a !== "--full");
  if (lots[0] === "all") lots = [..."cdefghijklmnopqr"].map((l) => `16${l}`);
  if (!lots.length || lots.some((l) => !/^16[c-r]$/.test(l))) {
    console.error("Usage: node scripts/check-names.mjs <16c…16r|all> [--full]");
    process.exit(2);
  }
  let result;
  try { result = check(lots); } catch (e) { console.error(e.message); process.exit(2); }
  const { found } = result;
  for (const f of full ? found : found.slice(0, SHOWN)) console.log(`${f.path}:${f.line}  ${f.kind}  ${f.name} -> ${f.next}`);
  if (!full && found.length > SHOWN) console.log(`… and ${found.length - SHOWN} more (--full to list them)`);
  const totals = Object.entries(Object.groupBy(found, (f) => f.kind)).map(([k, l]) => `${k} ${l.length}`).join(", ");
  console.log(found.length ? `${lots.join(" ")}: ${found.length} left (${totals})` : `${lots.join(" ")}: nothing left`);
  process.exitCode = found.length ? 1 : 0;
}
