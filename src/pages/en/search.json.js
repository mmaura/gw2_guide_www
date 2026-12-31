// English search index, same fields as recherche.json.js. Only English pages: the features
// whose page is written in English. The guides are French only, with a single English page.
import { availableFeaturesFor } from "../../features.js";
import { t } from "../../i18n/index.js";
import { accountSearchEntry } from "../../lib/account-search.js";

const lang = "en";

export const GET = () =>
  Response.json([
    ...availableFeaturesFor(lang).filter((f) => f.route === f.section).map((f) => ({
      f: f.id,
      t: f.name,
      u: f.route,
      s: [f.description, ...(f.id === "guides" ? [t(lang, "guides.unavailable")] : [])].map((x) => ({ t: "", a: "", x })),
    })),
    accountSearchEntry(lang),
  ]);
