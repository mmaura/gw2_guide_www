import { listeVariantes, produire } from "../../lib/illustrations.js";
import { RACINE } from "../../lib/guides.js";

export const getStaticPaths = () => listeVariantes().map(([chemin, variante]) => ({ params: { chemin }, props: { variante } }));

export const GET = async ({ props }) => new Response(await produire(props.variante, RACINE), { headers: { "Content-Type": "image/webp" } });
