import { HISTORY_API } from "./config.js";
import { t } from "./i18n/index.js";
import { path, published } from "./routes.js";

// Registry of the main features. The home page, the menu and the search depend on it:
// to add a feature, add an entry here, its texts in src/i18n/, its addresses in
// src/routes.js (under "route") and its pages in src/pages/<folder of the address>/.
const registry = [
  {
    id: "guides",
    route: "guides",
    nameKey: "features.guides.name",
    descriptionKey: "features.guides.description",
    available: true,
  },
  {
    id: "mentor",
    route: "mentor",
    nameKey: "features.mentor.name",
    available: false,
  },
  {
    id: "historique",
    route: "history",
    nameKey: "features.history.name",
    descriptionKey: "features.history.description",
    available: !!HISTORY_API,
  },
];

// Every feature with its name, description and address in one language.
export const featuresFor = (lang) => registry.map(({ id, route, nameKey, descriptionKey, available }) => ({
  id,
  name: t(lang, nameKey),
  route: published(path(route, lang)),
  // Where the feature lives, even if its page is not written in this language yet.
  section: path(route, lang),
  description: descriptionKey ? t(lang, descriptionKey) : "",
  available,
}));

export const availableFeaturesFor = (lang) => featuresFor(lang).filter((f) => f.available);
