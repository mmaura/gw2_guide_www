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
| **Développer : lots prêts à confier, points à trancher** | [memoire/a-faire.md](memoire/a-faire.md) |
| Récupérer, convertir ou publier les guides | [memoire/guides.md](memoire/guides.md) |
| Routes, paramètres, nouvelle fonction, iframe | [memoire/architecture.md](memoire/architecture.md) |
| Compte utilisateur, mot de passe, chiffrement, droit d'envoi, conservation des historiques | [memoire/compte-utilisateur.md](memoire/compte-utilisateur.md) |
| Clé API, succès, tableau de bord | [memoire/compte-api.md](memoire/compte-api.md) |
| Historique : serveur de logs, Elite Insights, preuve du compte GW2 par la clé | [memoire/historique.md](memoire/historique.md) |
| gw2_arcdps_loader (programme du PC), association d'un PC | [memoire/programme-pc.md](memoire/programme-pc.md) |
| Liste et rendu des combats | [memoire/rendu-combats.md](memoire/rendu-combats.md) |
| Rencontres PVE (combats regroupés), killproof.me, webhook | [memoire/rencontres.md](memoire/rencontres.md) |
| Identifiants attendus dans les fiches (`donnees.json`) | [memoire/donnees-fiches.md](memoire/donnees-fiches.md) |
| Recherche, PDF, impression, licence, droits | [memoire/recherche-pdf-licence.md](memoire/recherche-pdf-licence.md) |
| Écrire du code : langue des noms, variables d'environnement, textes traduisibles | [memoire/conventions.md](memoire/conventions.md) |
| Ancien nom français → nom anglais (lot 16) | [memoire/correspondances.md](memoire/correspondances.md) |
| Mettre en ligne : images, variables, proxy, sauvegardes | [DEPLOIEMENT.md](DEPLOIEMENT.md) |
| Couleurs, composants, réglages de l'iframe | [THEME-GUILDE.md](THEME-GUILDE.md) |

## Méthode de travail

- La session principale coordonne : elle échange avec le responsable du projet et délègue les actions à des sous-agents, sans les faire elle-même, contrôles et captures compris.
- Après un retour du responsable, lancer un agent neuf avec une note courte (état, fichiers, reste à faire) ; ne pas réveiller l'ancien.
- Découper les tâches en lots d'environ 25 appels d'outils (repère choisi par nous, pas mesuré). Au bout du lot, ou vers 150 000 tokens de contexte, l'agent s'arrête et rend une note de relais ; un agent neuf continue.
- Lire les passages utiles (`grep`, `sed -n`), pas les fichiers entiers ; ne pas relire ce fichier, déjà chargé. Filtrer les sorties de build et de tests : échecs et totaux.
- Modifier un fichier existant avec Edit, sans le réécrire en entier.
- Avant une fonction coûteuse, faire valider son utilité et les choix techniques (langage, dépendances) par le responsable.
- Captures et contrôles d'affichage : `scripts/captures.mjs`, ne pas réécrire de script de navigateur.
- Écrire un script quand il économise du contexte. Sa sortie est courte : totaux et anomalies, pas de listes complètes.
- Garder ce fichier court : les détails vont dans `memoire/`, une information à un seul endroit.
- Distinguer dans `memoire/` ce qui est demandé, vérifié et recommandé.

## Règles

- Documentation en français. Interface en français par défaut, mais **traduisible** : site, serveur et programme du PC doivent pouvoir servir en plusieurs langues, donc aucun nouveau texte affiché en dur dans la logique.
- Code selon le standard international, nouveaux identifiants en anglais. Voir `memoire/conventions.md`.
- Ne jamais modifier `source/` ni copier les guides dans ce dépôt.
- Ne pas coder en dur la liste des boss. Un lien interne ou une image introuvable fait échouer la génération, et rien n'est alors publié.
- Site non commercial : attribution, licence et mention ArenaNet affichées.
- Une clé API de joueur ne va ni dans le dépôt, ni dans un journal, ni ailleurs qu'à `api.guildwars2.com`. Clé de test : `.env.local`, jamais affichée. Deux exceptions, vers notre serveur seulement : une sous-clé temporaire (**à valider**, `memoire/historique.md`), et la clé chiffrée dans le navigateur, si le joueur le choisit (`memoire/compte-utilisateur.md`).
- Ce dépôt est public : aucune donnée personnelle, aucun mot de passe, aucun chemin propre à un ordinateur.
- Ne pas faire de commit ni de push sans demande du responsable du projet. Exception : les tâches cloud des lots 16 et 17, sur les seules branches `lot-16-anglais` et `lot-17-traduction` (`memoire/a-faire.md`).
- Un log de combat contient les noms de compte de tout le groupe : ni log, ni extrait, ni base dans le dépôt.
- Variables d'environnement : **toutes en anglais**, globales au projet, sans préfixe par fonction (`SITE_URL`, `SMTP_HOST`, `DATA_DIR`…).
- Noter ici ou dans `memoire/` les décisions durables et les commandes du projet dès qu'elles existent.

## Décidé (25 et 26 décembre 2026)

- Historique : hébergé par nous avec Elite Insights, sans `dps.report`, base PostgreSQL. Programme du PC : `gw2_arcdps_loader`, en Rust, avec icône de notification et ses propres fenêtres. Liste et rendu des combats en place, à valider. Voir `memoire/historique.md`, `programme-pc.md` et `rendu-combats.md`.
- **Historiques visibles par tout le monde, sans clé API ni compte** (codé dans le serveur, pas encore dans les pages du site ; « anon » et conservation à faire). Noms de compte visibles seulement des visiteurs connectés à un compte de notre serveur. Aucun téléchargement du log d'origine. Un joueur sans compte peut se faire remplacer par « anon », définitivement pour les combats passés ; s'il a un compte, il doit d'abord le supprimer. Conservation limitée sans compte actif. Voir `memoire/compte-utilisateur.md`.
- Une seule connexion, par mail et mot de passe. La clé API ne connecte pas : elle affiche des informations (succès, points de maîtrise) et prouve un compte GW2.
- Pas d'administration : ni rôle, ni jeton, ni envoi à part. Tâches du serveur en ligne de commande.
- Envoi de logs : compte vérifié obligatoire, **sans condition de guilde** (codé, lot 26). La guilde n'est qu'une étiquette facultative du combat. Garde-fous contre les abus décidés le 27 décembre 2026 : codés dans le serveur, le programme du PC et le site (lot 27). Voir `memoire/compte-utilisateur.md`.
- Killproofs : exclusion levée le 26 décembre 2026. Compteurs killproof.me intégrés aux rencontres PVE (pas encore codé), voir `memoire/rencontres.md`.
- Les pages `statut.md` ne sont pas publiées et leurs liens sont retirés.
- Règles de la clé API, licence (`LICENSE` et `NOTICE.md`) : voir `memoire/compte-api.md` et `memoire/recherche-pdf-licence.md`.
- **Générateur** : Astro (libre, licence MIT), choix délégué par le responsable du projet.
- **Hébergement** : cluster K3S du responsable du projet, **qui écrit les manifestes**. Nous fournissons les images et [DEPLOIEMENT.md](DEPLOIEMENT.md), jamais de manifeste. Adresse du site : variable d'environnement (`SITE_URL`), jamais dans le code ni dans l'image (27 décembre 2026).
- **Version de test** avec l'historique, pour quelques amis, avant les lots restants (27 décembre 2026) : limites dans `DEPLOIEMENT.md`.

## À décider avec le responsable du projet

- Ouverture à toutes les guildes (conservation) : « À trancher » dans `memoire/compte-utilisateur.md`.
- Rencontres PVE : « À trancher » dans `memoire/rencontres.md`.
- Contenu de la signature des PDF.
- Relance de la génération des guides : qui reconstruit l'image du site, et quand (`memoire/guides.md`).
