# Recherche, PDF, impression, licence et droits

## Demandé

- Un moteur de recherche.
- Les guides s'exportent en PDF et s'impriment, avec une signature, dans des couleurs lisibles et adaptées au papier.
- Une licence qui oblige à citer l'auteur en cas de réutilisation.

## Décidé (25 décembre 2026)

- Code de ce dépôt : AGPL-3.0, avec une clause d'attribution (article 7b) qui impose de garder la mention visible de l'auteur. Fichiers : `LICENSE` et `NOTICE.md`.
- Textes et dessins : CC BY-NC-SA 4.0, inchangé.

## Droits

- Textes et dessins des schémas : © mmaura, CC BY-NC-SA 4.0. Site **non commercial**, avec attribution et licence indiquées.
- Images, icônes et noms du jeu : © ArenaNet, LLC. Reprendre sur le site la mention complète de `COPYRIGHT.md`, et dire que c'est un projet de fans non affilié.
- Garder les sources et crédits placés à la fin de chaque fiche.

## Faits

- `COPYRIGHT.md` de `gw2_guides` impose déjà l'attribution pour les textes et schémas (CC BY-NC-SA 4.0), avec cette citation : « mmaura, [gw2_guides](https://github.com/mmaura/gw2_guides), CC BY-NC-SA 4.0 ». Les scripts Python y sont sous MIT.
- Aucune licence du projet ne peut couvrir les contenus d'ArenaNet.

## Recommandations (non validées)

- **Recherche** : index construit à la génération et lu dans le navigateur, sans serveur. Ignorer les accents et la casse, chercher aussi les noms anglais s'ils figurent dans la fiche.
- **PDF** : une feuille `@media print` claire (fond blanc, texte noir, or foncé pour les titres), qui sert à l'impression et au PDF. Le thème sombre reste réservé à l'écran.
- **Signature** : auteur, adresse de la fiche, date de version, licence et mention ArenaNet, sur chaque PDF.
