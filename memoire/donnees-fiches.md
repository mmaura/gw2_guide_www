# Données à joindre aux fiches (`donnees.json`)

Relient une fiche au compte du joueur, à ses killproofs et, plus tard, à ses logs `dps.report`. Elles sont écrites dans `gw2_guides`, jamais ici. État au 25 décembre 2026 : présentes sur `main` pour les 36 boss et les 15 ailes et fractales. 3 succès « Mentor de raid » sans identifiant (Dhuum, Horreur sans âme, Sabir).

## Format

Un fichier `donnees.json` à côté du Markdown, dans le dossier du boss. Pour des succès communs, il va dans le dossier de la fractale ou de l'aile, à côté d'`index.md`. JSON plutôt qu'en-tête YAML : GitHub afficherait l'en-tête en tableau en haut de la fiche, et le dépôt utilise déjà des `index.json`.

| Champ | Obligatoire | Usage |
|---|---|---|
| `nom_en` | oui | recherche, liens avec les outils anglophones ; absent de certains titres |
| `succes` : `[{id, nom}]` | oui, `[]` si aucun | état des succès du joueur ; `nom` identique à celui du tableau de la fiche |
| `boss_ids` : `[nombre]` | oui pour un boss | identifiants de combat des logs (`encounter.bossId` de dps.report, `triggerID` d'Elite Insights) ; plusieurs pour un combat à plusieurs boss |
| `modes` : `["normal", "cm"]` | oui pour un boss | modes qui existent dans le jeu, même si la fiche n'en décrit qu'un |
| `verifie_le` : `AAAA-MM-JJ` | oui | date de vérification des identifiants |
| `raid_id` | raids seulement | identifiant dans `/v2/raids`, pour l'état de la semaine |
| `killproof_items` : `[{id, nom}]` | non | objets propres au boss qui servent de killproof |

À ne pas demander, car le site le déduit :

- points de maîtrise : `rewards` de type `Mastery` dans `/v2/achievements` ;
- description, points, icône et récompenses d'un succès : même source ;
- type de contenu, aile, extension : chemin du dossier ;
- nom français : premier titre `#` ;
- Connaissances légendaires (monnaie 70) et Essences de fractale instables (monnaie 59, objet 94020) : communes à tous les boss.

## Exemples vérifiés

Gardien de la Vallée :

```json
{
  "nom_en": "Vale Guardian",
  "raid_id": "vale_guardian",
  "boss_ids": [15438],
  "modes": ["normal"],
  "succes": [
    { "id": 2654, "nom": "Dans la Vallée oh oh" },
    { "id": 2655, "nom": "Arlequin" },
    { "id": 2658, "nom": "Fuyez pauvres fous" },
    { "id": 2656, "nom": "Bruit blanc" },
    { "id": 9105, "nom": "Mentor de raid : Gardien de la Vallée" }
  ],
  "killproof_items": [{ "id": 77705, "nom": "Morceau de Gardien de la Vallée" }],
  "verifie_le": "2026-12-25"
}
```

- Col des Cimefroides : `boss_ids` 22154 ; succès 4979, 4928, 4919, 5872. « Brise-glace » existe deux fois : 4919 est le bon, 4038 appartient à la Salle des chaînes. Un nom ne suffit donc pas.
- MAMA : `boss_ids` 17021, `succes` vide. Les succès sont dans la page de la fractale (dont 3180, 3209).

## Côté site

- Contrôle à chaque génération (`src/lib/donnees.js`). **Absent ou `null` : avertissement**, pour qu'une fiche récente ou un identifiant introuvable ne bloque pas la publication. **Invalide** (champ, forme, nom de succès qui ne correspond pas à la page) : **erreur**.
- Un succès affiché peut être déclaré par une autre page de la même aile ou fractale.
- Utilisés aujourd'hui : `nom_en` (page et recherche), `modes`, `verifie_le`, `succes` (état des succès du joueur).
- Identifiants contrôlés avec l'API par `npm run verifier-succes`, à lancer à la main : 217 sur 217 corrects le 25 décembre 2026.
