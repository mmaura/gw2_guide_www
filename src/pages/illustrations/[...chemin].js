import { listeVariantes, produire } from "../../lib/illustrations.js";
import { cheminFichier, RACINE } from "../../lib/guides.js";
import { produireMarque } from "../../lib/marques.js";

export const getStaticPaths = () => listeVariantes().map(([chemin, variante]) => ({ params: { chemin }, props: { variante } }));

export const GET = async ({ props: { variante: v } }) =>
  new Response(await (["marque", "contour"].includes(v.format) ? produireMarque(cheminFichier(v.source), v.largeur, v.format === "contour") : produire(v, RACINE)), { headers: { "Content-Type": "image/webp" } });
