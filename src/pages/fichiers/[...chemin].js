// Images, icônes et licences appelées par les guides : seules celles-ci sont publiées.
import { readFileSync } from "node:fs";
import { filePath, files } from "../../lib/guides.js";

const TYPES = { png: "image/png", jpg: "image/jpeg", json: "application/json", txt: "text/plain; charset=utf-8" };

export const getStaticPaths = () => files.map((chemin) => ({ params: { chemin } }));

export const GET = ({ params }) =>
  new Response(readFileSync(filePath(params.chemin)), {
    headers: { "Content-Type": TYPES[params.chemin.split(".").pop()] || "application/octet-stream" },
  });
