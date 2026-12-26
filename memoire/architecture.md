# Architecture du portail

## Demandé

- Trois fonctions principales : guides PVE (en cours), Activity mentor (à venir), historique et statistiques de raid (en cours).
- Chacune s'appelle de manière autonome, par sa route et avec des paramètres.
- Ajouter une fonction principale doit être facile.
- Le pod K3S existant ne sert que du statique. **Il devra être adapté pour exécuter aussi le code côté serveur** (serveur d'historique, voir [historique.md](historique.md)).
- Le site s'intègre facilement en iframe, probablement sur `https://vote-guilde.uberjoe01.workers.dev`. Apparence et réglages : [THEME-GUILDE.md](../THEME-GUILDE.md).

## Faits vérifiés (25 décembre 2026)

- Le site hôte envoie `frame-ancestors 'self'` sans `frame-src` : cela limite qui peut l'afficher, lui, et ne l'empêche pas d'afficher notre iframe.
- Hébergement prévu : cluster K3S du responsable du projet, donc en-têtes libres. **Le serveur web ou l'ingress devra envoyer**, sans `X-Frame-Options` :
  `Content-Security-Policy: frame-ancestors 'self' https://vote-guilde.uberjoe01.workers.dev`

## Recommandations (non validées)

- Une fonction = un dossier et une route (`/guides/`, `/mentor/`, `/historique/`), déclarés dans un seul registre (nom, route, icône, paramètres acceptés, état). Le menu et l'accueil se construisent depuis ce registre.
- Aucune fonction n'en importe une autre : le commun (thème, clé API, recherche, iframe) va dans un socle partagé.
- Paramètres documentés et validés, une valeur inconnue étant ignorée. Une adresse publiée ne change plus.
- Navigation complète quand le site est ouvert seul ; en iframe, ni en-tête, ni menu, ni pied de page (règle du thème). Garder alors les crédits et la licence en fin de contenu.
- Tester chaque route seule et en iframe, de 320 à 880 px.

## En place

Astro 7, site statique. Commandes :

| Commande | Effet |
|---|---|
| `npm run guides` | récupère ou met à jour `source/` |
| `npm run dev` | prévisualisation, `http://localhost:4321` |
| `GUIDES_DIR=../gw2_guides npm run dev` | prévisualisation d'une copie locale des guides |
| `npm run verifier-succes` | compare les succès des `donnees.json` à l'API officielle, hors génération |
| `npm run maitrises` | met à jour `src/data/maitrises.json` depuis l'API, hors génération |
| `npm test` | teste les modules de compte, de session, de chiffrement et de rendu des combats |
| `PUBLIC_API=https://… npm run build` | génère le site avec la fonction Historique et les comptes ouverts ; sans la variable, elle reste « à venir » |
| `npm run build` | génère `dist/`, puis contrôle liens et ancres (`scripts/verifier.mjs`) |

- **Ajouter une fonction** : une entrée dans `src/fonctions.js` (accueil et menu en dépendent), ses pages dans `src/pages/<id>/`, ses textes dans `src/pages/recherche.json.js`.
- **Recherche** : champ présent sur chaque page (`src/components/Recherche.astro`), résultats en surimpression, pas de page dédiée. `?q=…` sur n'importe quelle page lance la recherche. En iframe, une page courte s'agrandit tant que le panneau est ouvert.
- **Compte du joueur** : clé API et succès, dans le socle commun (`src/lib/compte.js`, `src/components/Compte.astro`), voir [compte-api.md](compte-api.md). `#cle=…` est accepté sur n'importe quelle page. La page `/compte/` fait partie du socle, pas du registre des fonctions ; `#lien=…` (mail) n'agit que là, mais il est retiré de l'adresse partout.
- **Panneaux en surimpression** : passer par `src/lib/panneaux.js`, qui agrandit une page courte en iframe.
- **Illustrations** : `src/lib/illustrations.js` choisit les images d'après leur nom (`banniere-*`, `vignette-<boss>*`, puis `portrait-*`, `capture-*`) et `sharp` les réduit en WebP sous `/illustrations/`. Sans image, la page garde un titre simple et la carte affiche l'initiale du boss.
- **Iframe** : hôtes autorisés dans `src/config.js`, à garder identiques à l'en-tête du serveur. En iframe, l'en-tête du site est masqué ; restent le fil d'Ariane et les crédits.
- **Styles** : `theme.css` reprend `THEME-GUILDE.md`, `site.css` le complète, `impression.css` sert au papier et au PDF.
- **Barre visible en iframe** : `position: sticky` n'y suit pas le défilement de l'hôte ; passer par `src/lib/barre-visible.js`.
- **Hauteur d'iframe** : le code fourni à l'hôte plafonne à 10 000 px, trop peu. Le relever à 30 000 chez lui (maximum mesuré : environ 21 600 px à 320 px de large, 15 500 px à 880 px).
