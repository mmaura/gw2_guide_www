# Architecture du portail

## Demandé

- Trois fonctions principales : guides PVE (en cours), Activity mentor (à venir), historique et statistiques de raid (en cours).
- Chacune s'appelle de manière autonome, par sa route et avec des paramètres.
- Ajouter une fonction principale doit être facile.
- **Déploiement** (27 décembre 2026) : l'adresse du site vient d'une variable d'environnement. Les manifestes K3S ne sont pas à notre charge : nous donnons les images et toutes les informations utiles, dans [DEPLOIEMENT.md](../DEPLOIEMENT.md).
- Une version de test avec l'historique, pour quelques amis, avant la version complète.
- Le site s'intègre facilement en iframe, probablement sur `https://vote-guilde.uberjoe01.workers.dev`. Apparence et réglages : [THEME-GUILDE.md](../THEME-GUILDE.md).

## Faits vérifiés (25 décembre 2026)

- Le site hôte envoie `frame-ancestors 'self'` sans `frame-src` : cela limite qui peut l'afficher, lui, et ne l'empêche pas d'afficher notre iframe.
- Hébergement prévu : cluster K3S du responsable du projet. L'image du site envoie, sans `X-Frame-Options` (hôtes réglables par `IFRAME_HOSTS`) :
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
| `npm run maitrises` | met à jour `src/data/masteries.json` depuis l'API, hors génération |
| `npm test` | teste les modules de compte, de session, de chiffrement et de rendu des combats |
| `PUBLIC_API=/ npm run build` | génère le site avec l'historique et les comptes ouverts, API à la même adresse que la page ; `https://…` : API ailleurs ; sans la variable, historique « à venir » |
| `podman build -t gw2-site .` | image du site, guides compris, avec `PUBLIC_API=/` |
| `npm run build` | génère `dist/`, puis contrôle liens et ancres (`scripts/verifier.mjs`) |

- **Une seule adresse publique** (choisi par nous, à valider) : `/api/` va au serveur d'historique, le reste au site. L'image du site ne contient donc aucune adresse ; le navigateur déduit celle de l'API de la page (`absoluteApi`, `src/lib/history.js`), absolue pour le programme du PC. Côté serveur, `SITE_URL` suffit : `ALLOWED_ORIGINS` vide prend son origine.
- **Image du site** : `Containerfile`, `deploy/` (nginx) et `.containerignore`, liste de ce qui est admis : un nouveau dossier utile à la génération doit y être ajouté. `tests/deploy.test.mjs` contrôle que les hôtes d'iframe sont les mêmes que dans `src/config.js`.
- **Ajouter une fonction** : une entrée dans `src/features.js` (accueil et menu en dépendent), ses textes dans `src/i18n/`, ses adresses dans `src/routes.js`, ses pages dans le dossier de `src/pages/` qui porte son adresse, ses textes dans `src/pages/recherche.json.js` (l'index anglais, `src/pages/en/search.json.js`, la prend seul).
- **Recherche** : champ présent sur chaque page (`src/components/Search.astro`), résultats en surimpression, pas de page dédiée. `?q=…` sur n'importe quelle page lance la recherche. En iframe, une page courte s'agrandit tant que le panneau est ouvert.
- **Compte du joueur** : clé API et succès, dans le socle commun (`src/lib/account.js`, `src/components/Account.astro`), voir [compte-api.md](compte-api.md). `#cle=…` est accepté sur n'importe quelle page. La page `/compte/` fait partie du socle, pas du registre des fonctions ; `#lien=…` (mail) n'agit que là, mais il est retiré de l'adresse partout.
- **Panneaux en surimpression** : passer par `src/lib/panels.js`, qui agrandit une page courte en iframe.
- **Illustrations** : `src/lib/illustrations.js` choisit les images d'après leur nom (`banniere-*`, `vignette-<boss>*`, puis `portrait-*`, `capture-*`) et `sharp` les réduit en WebP sous `/illustrations/`. Sans image, la page garde un titre simple et la carte affiche l'initiale du boss.
- **Iframe** : hôtes autorisés dans `src/config.js`, à garder identiques à `IFRAME_HOSTS` de l'image du site. En iframe, l'en-tête du site est masqué ; restent le fil d'Ariane et les crédits.
- **Styles** : `theme.css` reprend `THEME-GUILDE.md`, `site.css` le complète, `print.css` sert au papier et au PDF.
- **Barre visible en iframe** : `position: sticky` n'y suit pas le défilement de l'hôte ; passer par `src/lib/visible-bar.js`.
- **Hauteur d'iframe** : le code fourni à l'hôte plafonne à 10 000 px, trop peu. Le relever à 30 000 chez lui (maximum mesuré : environ 21 600 px à 320 px de large, 15 500 px à 880 px).
