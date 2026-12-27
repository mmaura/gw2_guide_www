# Guides PVE : source et format

À lire avant de toucher à la récupération, à la conversion ou à la publication des guides.

## Source des guides

| | |
|---|---|
| Dépôt GitHub (public) | <https://github.com/mmaura/gw2_guides> |
| Branche à utiliser | `main` |
| Clonage sans compte | `https://github.com/mmaura/gw2_guides.git` |
| Lire un seul fichier | `https://raw.githubusercontent.com/mmaura/gw2_guides/main/<chemin>` |

Le site publié est toujours généré depuis ce dépôt GitHub. `npm run guides` les récupère ou les met à jour dans `source/`, ignoré par git.

### Prévisualiser une copie locale

Pour voir une fiche avant de la pousser sur GitHub, la génération accepte un autre dossier de guides, donné par la variable d'environnement `GUIDES_DIR` (`source` par défaut) :

```bash
GUIDES_DIR=../gw2_guides npm run dev
```

- Réservé à la prévisualisation sur son ordinateur : la publication n'utilise jamais `GUIDES_DIR`.
- Lire ce dossier sans rien y écrire : c'est une copie de travail, avec des modifications en cours.
- Ne pas écrire de chemin local dans le code ou la configuration.

### Mise à jour du site publié

Décision du 25 décembre 2026 : un push dans `gw2_guides` ne relance pas la génération. La génération du site se lance donc en construisant l'image du site ([DEPLOIEMENT.md](../DEPLOIEMENT.md)). Lancement automatique prévu, pas encore écrit : workflow GitHub Actions, ou tâche de celui qui déploie :

- **chaque nuit** (`schedule`) ;
- **à la main** (`workflow_dispatch`) ;
- à chaque push sur la branche principale de ce dépôt.

Il récupère la dernière version de `main`, génère, puis publie. Si la génération échoue, ne rien publier : l'ancienne version reste en ligne. Dans un dépôt public, GitHub désactive les lancements programmés après 60 jours sans activité : les réactiver alors dans l'onglet Actions.

### Règles sur la source

- Ne jamais modifier `source/`, ni copier les guides dans ce dépôt. Une erreur de contenu se corrige dans `gw2_guides` : la signaler au responsable du projet.
- Ne pas coder en dur la liste des boss : la déduire des dossiers, car des fiches s'ajoutent régulièrement.
- Faire échouer la génération si un lien interne ou une image est introuvable.

## Organisation de la source

| Chemin dans `gw2_guides` | Contenu | Pour le site |
|---|---|---|
| `fiches/raids/index.md` | accueil des raids, strikes et convergences | page |
| `fiches/raids/aileN/index.md` | présentation d'une aile (1 à 8) | page |
| `fiches/raids/aileN/<boss>/<boss>.md` | fiche d'un boss de raid | page |
| `fiches/strikes/<extension>/<strike>/<strike>.md` | fiche d'un strike ; pas encore d'`index.md` dans `strikes/` | page |
| `fiches/fractales/index.md`, `instabilites.md` | accueil des fractales CM, liste des instabilités | pages |
| `fiches/fractales/<fractale>/index.md` | présentation d'une fractale | page |
| `fiches/fractales/<fractale>/<boss>/<boss>.md` | fiche d'un boss de fractale CM | page |
| `fiches/raids/index.json`, `fiches/fractales/index.json` | nom, icône, bannière, description et `meta-tags` de la section ; des champs peuvent être vides | métadonnées |
| `**/statut.md` | suivi interne d'une fiche : points à vérifier, traductions non officielles | non publié |
| `**/images/` | images propres à une page | à copier |
| `**/schemas-source/` | scripts et fonds des schémas | ne pas publier |
| `icones/` | icônes partagées par toutes les fiches | à copier |
| `COPYRIGHT.md`, `LICENSES/` | droits, licences et crédits | à reprendre sur le site |
| `memoire/`, `outils/`, `AGENTS.md` | documentation et outils de rédaction | ne pas publier |

Pour comprendre la structure d'une fiche, lire `memoire/fiches-boss-de-raid.md` et la fiche de référence, `fiches/raids/aile1/gardien-de-la-vallee/gardien-de-la-vallee.md`. L'`AGENTS.md` de `gw2_guides` décrit la rédaction des fiches : ses consignes ne s'appliquent pas ici.

## Format du Markdown

Constaté le 25 décembre 2026 :

- Markdown de GitHub (tableaux compris), **sans en-tête YAML** : le titre de la page est le premier titre `#`.
- Une fiche a **plusieurs titres `#`** : d'abord le nom du boss, puis les grandes parties (Présentation, Trash / préliminaires, Boss, Annexes).
- Il y a du **HTML dans le Markdown**, y compris dans les tableaux : `<img … width="24">`, `<br>`, `<a href>`. Le moteur doit l'accepter et garder les largeurs : certaines icônes font 128 px et s'affichent à 24 px.
- **Liens et images sont relatifs**, dans le Markdown comme dans les attributs `src` et `href`. Les icônes sont appelées par `../../../../icones/…` : garder l'arborescence ou réécrire les chemins.
- Les liens entre pages finissent par `.md`, parfois avec une ancre : à convertir vers les adresses du site.
- **Les ancres suivent la règle de GitHub** : minuscules, accents gardés, ponctuation retirée, un tiret par espace (`#récompenses-et-succès`, `#trash--préliminaires`). Le moteur doit produire les mêmes.
- Les fiches renvoient à leur `statut.md`, et un astérisque `\*` y marque une traduction non officielle.

## Conversion en place

Tout est dans `src/lib/guides.js` (unified, sans le moteur Markdown d'Astro) :

- `fiches/…/x/x.md` et `fiches/…/x/index.md` donnent `/guides/…/x/` ; `COPYRIGHT.md` donne `/credits/`.
- Les images et fichiers **appelés par une page** sont publiés sous `/fichiers/…`, les autres non.
- `statut.md` n'est pas publié : ses liens sont retirés, leur texte reste dans les phrases rédigées.
- Un lien, une ancre ou une image introuvable, une image externe ou un lien vers un fichier non publié arrête la génération, avec la liste complète des erreurs.
- L'ordre des boss suit celui des liens de la page parente. Un dossier sans `index.md` prend son nom dans `NOMS`, sinon d'après le dossier.
- La version imprimée dans la signature est celle du dernier commit des guides.
- Fiche rapide d'un boss : la ou les photos placées juste avant le premier tableau (2 colonnes) s'affichent à côté de lui, l'une sous l'autre si la carte fait moins de 540 px. La vignette d'en-tête est alors retirée. Une fiche de structure différente garde sa mise en page et la génération la signale.
- Mise en page de toutes les fiches, d'après leur structure (`src/lib/mise-en-page.js`) :
  - trash : le texte passe à côté d'une image de 360 px ou moins ; image plus large ou groupée : en dessous ;
  - la partie « Sources » finale et les droits du site forment un seul bloc en petit texte, imprimé aussi ;
  - seule la date « à jour au … » de l'introduction est en `--gold2` (or foncé au papier) ; la date de vérification garde le style de son étiquette ;
  - la phrase « Suivi de la fiche : page de statut » est retirée.
- La génération signale une fiche de boss sans date d'introduction ou sans partie « Sources ».
