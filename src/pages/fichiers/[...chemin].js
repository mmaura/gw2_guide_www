// Images, icons and licences used by the guides: only these are published.
import { readFileSync } from "node:fs";
import { filePath, files } from "../../lib/guides.js";

const TYPES = { png: "image/png", jpg: "image/jpeg", json: "application/json", txt: "text/plain; charset=utf-8" };

export const getStaticPaths = () => files.map((path) => ({ params: { chemin: path } }));

export const GET = ({ params }) =>
  new Response(readFileSync(filePath(params.chemin)), {
    headers: { "Content-Type": TYPES[params.chemin.split(".").pop()] || "application/octet-stream" },
  });
