# Portail Guild Wars 2

Site web en français, intégrable en iframe, qui affiche des guides de boss de Guild Wars 2 : raids, strikes et fractales CM. Avec une clé API, le joueur voit ses succès et ses points de maîtrise sur chaque fiche.

Les guides viennent du dépôt [gw2_guides](https://github.com/mmaura/gw2_guides). Ce dépôt ne contient que le site, généré avec [Astro](https://astro.build).

## Commandes

```bash
npm ci            # installe les dépendances
npm run guides    # récupère ou met à jour les guides
npm run dev       # prévisualise sur http://localhost:4321
npm run build     # génère le site dans dist/ et contrôle les liens
npm test          # lance les tests
```

## Clé API

La clé reste dans le navigateur du joueur et n'est envoyée qu'à l'API officielle, `api.guildwars2.com`.

## Licences

- **Code** : [AGPL-3.0](LICENSE), avec attribution obligatoire ([NOTICE.md](NOTICE.md)).
- **Textes des guides et dessins des schémas** : © mmaura, [CC BY-NC-SA 4.0](https://creativecommons.org/licenses/by-nc-sa/4.0/deed.fr).
- **Images, icônes et noms du jeu** : © ArenaNet, LLC, non couverts par ces licences.

Projet de fans, ni affilié à ArenaNet ou à NCSOFT, ni approuvé par eux.
