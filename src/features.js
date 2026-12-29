import { HISTORY_API } from "./config.js";

// Registry of the main features. The home page, the menu and the search depend on it:
// to add a feature, add an entry here and its pages in src/pages/<id>/.
export const features = [
  {
    id: "guides",
    name: "Guides PVE",
    route: "/guides/",
    description: "Les guides de boss : raids, strikes et fractales en mode défi.",
    available: true,
  },
  {
    id: "mentor",
    name: "Activity mentor",
    route: "/mentor/",
    description: "",
    available: false,
  },
  {
    id: "historique",
    name: "Historique et statistiques de raid",
    route: "/historique/",
    description: "Les combats des joueurs, à partir des logs arcdps.",
    available: !!HISTORY_API,
  },
];

export const availableFeatures = features.filter((f) => f.available);
