// Search index. A new feature adds its pages here:
// t title, e English name, p section, i image, u address, s excerpts.
import { availableFeaturesFor } from "../features.js";
import { accountSearchEntry } from "../lib/account-search.js";
import { breadcrumb, pages, thumbnail } from "../lib/guides.js";

export const GET = () =>
  Response.json([
    ...availableFeaturesFor("fr").filter((f) => f.id === "historique").map((f) => ({
      f: f.id, t: f.name, u: f.route, s: [{ t: "", a: "", x: f.description }],
    })),
    accountSearchEntry("fr"),
    ...pages.map((p) => ({
      f: "guides",
      t: p.shortTitle,
      e: p.data.nom_en && !p.shortTitle.includes(p.data.nom_en) ? p.data.nom_en : undefined,
      p: breadcrumb(p).map((a) => a.title).join(" › ") || undefined,
      i: thumbnail(p)?.src,
      u: p.route,
      s: p.excerpts.map((e, i) => ({ t: i ? e.title : "", a: i ? e.id : "", x: e.text })),
    })),
  ]);
