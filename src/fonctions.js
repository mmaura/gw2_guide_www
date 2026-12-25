import { HISTORIQUE_API } from "./config.js";

// Registre des fonctions principales. L'accueil, le menu et la recherche en dépendent :
// pour ajouter une fonction, ajouter une entrée ici et ses pages dans src/pages/<id>/.
export const fonctions = [
  {
    id: "guides",
    nom: "Guides PVE",
    route: "/guides/",
    description: "Les guides de boss : raids, strikes et fractales en mode défi.",
    disponible: true,
  },
  {
    id: "mentor",
    nom: "Activity mentor",
    route: "/mentor/",
    description: "",
    disponible: false,
  },
  {
    id: "historique",
    nom: "Historique et statistiques de raid",
    route: "/historique/",
    description: "Les combats de la guilde, à partir des logs arcdps.",
    disponible: !!HISTORIQUE_API,
  },
];

export const fonctionsDisponibles = fonctions.filter((f) => f.disponible);
