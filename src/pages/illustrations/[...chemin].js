import { listVariants, produce } from "../../lib/illustrations.js";
import { filePath, ROOT } from "../../lib/guides.js";
import { produceMark } from "../../lib/marks.js";

export const getStaticPaths = () => listVariants().map(([path, variant]) => ({ params: { chemin: path }, props: { variant } }));

export const GET = async ({ props: { variant: v } }) =>
  new Response(await (["marque", "contour"].includes(v.format) ? produceMark(filePath(v.source), v.width, v.format === "contour") : produce(v, ROOT)), { headers: { "Content-Type": "image/webp" } });
