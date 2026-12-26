# Portail Guild Wars 2 : consignes de travail

## But

Un site web en français, évolutif et intégrable en iframe, avec trois fonctions principales :

1. **Guides PVE** (en cours) : pages statiques des guides de boss (raids, strikes, fractales CM).
2. **Activity mentor** (à venir).
3. **Historique et statistiques de raid** (en cours) : liste et rendu des combats.

S'y ajoutent un moteur de recherche, un espace joueur par clé API et l'export PDF.

**Ce dépôt ne contient que le site, son serveur d'historique** (`serveur/`) **et le programme du PC qui lui envoie les logs** (`gw2_arcdps_loader/`) : générateur, gabarits, styles, déploiement. Les guides viennent de <https://github.com/mmaura/gw2_guides> (branche `main`), seule source du contenu.

## À lire selon la tâche

Ne lire que le fichier utile, sans l'importer ici.

| Tâche | Fichier |
|---|---|
| Récupérer, convertir ou publier les guides | [memoire/guides.md](memoire/guides.md) |
| Routes, paramètres, nouvelle fonction, iframe | [memoire/architecture.md](memoire/architecture.md) |
| Compte utilisateur, mot de passe, chiffrement, droits de lecture et d'envoi | [memoire/compte-utilisateur.md](memoire/compte-utilisateur.md) |
| Clé API, succès, tableau de bord | [memoire/compte-api.md](memoire/compte-api.md) |
| Historique des combats, serveur de logs, gw2_arcdps_loader (programme du PC), Elite Insights | [memoire/historique.md](memoire/historique.md) |
| Identifiants attendus dans les fiches (`donnees.json`) | [memoire/donnees-fiches.md](memoire/donnees-fiches.md) |
| Recherche, PDF, impression, licence, droits | [memoire/recherche-pdf-licence.md](memoire/recherche-pdf-licence.md) |
| Couleurs, composants, réglages de l'iframe | [THEME-GUILDE.md](THEME-GUILDE.md) |

## Méthode de travail

- La session principale coordonne : elle échange avec le responsable du projet et délègue les actions à des sous-agents, sans les faire elle-même, contrôles et captures compris.
- Écrire un script quand il économise du contexte. Sa sortie est courte : totaux et anomalies, pas de listes complètes.
- Garder ce fichier court : les détails vont dans `memoire/`, une information à un seul endroit.
- Distinguer dans `memoire/` ce qui est demandé, vérifié et recommandé.

## Règles

- Écrire en français l'interface du site et la documentation.
- Ne jamais modifier `source/` ni copier les guides dans ce dépôt.
- Ne pas coder en dur la liste des boss. Un lien interne ou une image introuvable fait échouer la génération, et rien n'est alors publié.
- Site non commercial : attribution, licence et mention ArenaNet affichées.
- Une clé API de joueur ne va ni dans le dépôt, ni dans un journal, ni ailleurs qu'à `api.guildwars2.com`. Clé de test : `.env.local`, jamais affichée. Deux exceptions, vers notre serveur seulement : une sous-clé temporaire (**à valider**, `memoire/historique.md`), et la clé chiffrée dans le navigateur, si le joueur le choisit (`memoire/compte-utilisateur.md`).
- Ce dépôt est public : aucune donnée personnelle, aucun mot de passe, aucun chemin propre à un ordinateur.
- Ne pas faire de commit ni de push sans demande du responsable du projet.
- Un log de combat contient les noms de compte de tout le groupe : ni log, ni extrait, ni base dans le dépôt.
- Variables d'environnement : globales au projet, sans préfixe par fonction (`GUILDES`, `SITE`, `SMTP_HOTE`…).
- Noter ici ou dans `memoire/` les décisions durables et les commandes du projet dès qu'elles existent.

## Décidé (25 et 26 décembre 2026)

- Historique : hébergé par nous avec Elite Insights, sans `dps.report`, base PostgreSQL. Programme du PC : `gw2_arcdps_loader`, en Rust, avec icône de notification et ses propres fenêtres. Liste et rendu des combats en place, à valider ; bilan par boss et déploiement à faire. Voir `memoire/historique.md`.
- Comptes utilisateur : lecture avec la seule clé API, envoi de logs avec un compte vérifié (mail et mot de passe). Un log appartient à la guilde représentée en jeu par son expéditeur. Voir `memoire/compte-utilisateur.md`.
- Clé API : succès et points de maîtrise affichés dans les guides. Tableau de bord à faire.
- Killproofs : non inclus, sans intérêt pour ce projet. Ne pas les reproposer.
- Les pages `statut.md` ne sont pas publiées et leurs liens sont retirés.
- Règles de la clé API, licence (`LICENSE` et `NOTICE.md`) : voir `memoire/compte-api.md` et `memoire/recherche-pdf-licence.md`.
- **Générateur** : Astro (libre, licence MIT), choix délégué par le responsable du projet.
- **Hébergement** : plus tard, sur le cluster K3S du responsable du projet. Voir `memoire/architecture.md`.

## À décider avec le responsable du projet

- Contenu de la signature des PDF.
- Relance de la génération sur K3S : le workflow GitHub Actions prévu dans `memoire/guides.md` est à revoir.
