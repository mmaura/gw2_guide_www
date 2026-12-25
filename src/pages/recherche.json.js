// Index de recherche. Une nouvelle fonction y ajoute ses pages :
// t titre, e nom anglais, p rubrique, i image, u adresse, s extraits.
import { ariane, mini, pages } from "../lib/guides.js";

export const GET = () =>
  Response.json(
    pages.map((p) => ({
      f: "guides",
      t: p.titreCourt,
      e: p.donnees.nom_en && !p.titreCourt.includes(p.donnees.nom_en) ? p.donnees.nom_en : undefined,
      p: ariane(p).map((a) => a.titre).join(" › ") || undefined,
      i: mini(p)?.src,
      u: p.route,
      s: p.extraits.map((e, i) => ({ t: i ? e.titre : "", a: i ? e.id : "", x: e.texte })),
    })),
  );
