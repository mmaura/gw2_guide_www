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

## Serveur d'historique

`serveur/` reçoit les logs de combat arcdps et en tire l'historique. Voir [serveur/LISEZMOI.md](serveur/LISEZMOI.md).

`gw2_arcdps_loader/` est le programme du PC qui envoie ces logs, pour Windows et Linux (version Mac à faire). Voir [gw2_arcdps_loader/LISEZMOI.md](gw2_arcdps_loader/LISEZMOI.md).

## Mise en ligne

Images, variables et exigences du proxy : [DEPLOIEMENT.md](DEPLOIEMENT.md).

## Clé API et compte

Le site s'utilise sans créer de compte. La clé API reste dans le navigateur du joueur et n'est envoyée qu'à l'API officielle, `api.guildwars2.com`. Le serveur d'historique reçoit une sous-clé temporaire, limitée aux informations générales du compte.

Un compte vérifié (adresse mail et mot de passe) permet d'envoyer des logs et, au choix du joueur, de garder sa clé sur le serveur. Elle est alors chiffrée dans le navigateur, avec un mot de passe que le serveur ne reçoit jamais. Voir [memoire/compte-utilisateur.md](memoire/compte-utilisateur.md).

## Licences

- **Code** : [AGPL-3.0](LICENSE), avec attribution obligatoire ([NOTICE.md](NOTICE.md)).
- **Textes des guides et dessins des schémas** : © mmaura, [CC BY-NC-SA 4.0](https://creativecommons.org/licenses/by-nc-sa/4.0/deed.fr).
- **Images, icônes et noms du jeu** : © ArenaNet, LLC, non couverts par ces licences.

Projet de fans, ni affilié à ArenaNet ou à NCSOFT, ni approuvé par eux.
