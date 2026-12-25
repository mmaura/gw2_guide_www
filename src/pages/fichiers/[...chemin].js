// Images, icônes et licences appelées par les guides : seules celles-ci sont publiées.
import { readFileSync } from "node:fs";
import { cheminFichier, fichiers } from "../../lib/guides.js";

const TYPES = { png: "image/png", jpg: "image/jpeg", json: "application/json", txt: "text/plain; charset=utf-8" };

export const getStaticPaths = () => fichiers.map((chemin) => ({ params: { chemin } }));

export const GET = ({ params }) =>
  new Response(readFileSync(cheminFichier(params.chemin)), {
    headers: { "Content-Type": TYPES[params.chemin.split(".").pop()] || "application/octet-stream" },
  });
