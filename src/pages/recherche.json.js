// Index de recherche. Une nouvelle fonction y ajoute ses pages :
// t titre, e nom anglais, p rubrique, i image, u adresse, s extraits.
import { HISTORY_API } from "../config.js";
import { availableFeatures } from "../features.js";
import { breadcrumb, pages, thumbnail } from "../lib/guides.js";

export const GET = () =>
  Response.json([
    ...availableFeatures.filter((f) => f.id === "historique").map((f) => ({
      f: f.id, t: f.name, u: f.route, s: [{ t: "", a: "", x: f.description }],
    })),
    // Les ancres sont celles de src/pages/compte/index.astro.
    {
      f: "compte", t: "Mon compte", u: "/compte/", s: [
        { t: "", a: "", x: "Connexion, clé API Guild Wars 2, déconnexion." },
        { t: "Ma clé API", a: "cle-api", x: "Enregistrer, changer ou effacer sa clé API." },
        ...(HISTORY_API ? [
          { t: "Mon profil", a: "profil", x: "Créer un compte vérifié, adresse mail, mot de passe, suppression du compte." },
          { t: "Mes appareils", a: "appareils", x: "Associer un PC, révoquer un accès." },
          { t: "Envoyer ses combats automatiquement", a: "import", x: "Notice de gw2_arcdps_loader : logs arcdps, Windows, Linux, Mac." },
        ] : []),
        { t: "Ce que le site permet", a: "possibilites", x: "Avec et sans clé API." },
        { t: "Comment vos données sont protégées", a: "protection", x: "Sécurité, chiffrement, mot de passe, données personnelles." },
      ],
    },
    ...pages.map((p) => ({
      f: "guides",
      t: p.shortTitle,
      e: p.data.nom_en && !p.shortTitle.includes(p.data.nom_en) ? p.data.nom_en : undefined,
      p: breadcrumb(p).map((a) => a.title).join(" › ") || undefined,
      i: thumbnail(p)?.src,
      u: p.route,
      s: p.excerpts.map((e, i) => ({ t: i ? e.title : "", a: i ? e.id : "", x: e.text })),
    })),
  ]);
