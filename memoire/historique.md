# Historique des combats

Serveur, décisions et preuve du compte GW2 par la clé. Programme du PC : [programme-pc.md](programme-pc.md). Liste et rendu des combats : [rendu-combats.md](rendu-combats.md). Commandes, API et réglages du serveur : [serveur/LISEZMOI.md](../serveur/LISEZMOI.md).

## État (26 décembre 2026)

Le serveur, les comptes utilisateur, la page `/compte/`, la liste et le rendu des combats et `gw2_arcdps_loader` fonctionnent en local. Rien n'est déployé ; la base locale est une base de test, sans sauvegarde nécessaire. Tâches et points à trancher : [a-faire.md](a-faire.md).

Lecture publique et masquage des noms de compte codés dans le serveur ; « anon » et conservation décidés, pas encore codés : [compte-utilisateur.md](compte-utilisateur.md).

## Demandé

- Récupérer automatiquement chaque log arcdps dès qu'il est fini, dans le dossier indiqué par le joueur, et le garder sur notre serveur comme **down** (boss vaincu) ou **try** (échec).
- Héberger nous-mêmes la conversion, avec Elite Insights au lieu de `dps.report`.
- Base **PostgreSQL**, à cause du volume de données attendu.
- Jetons créés **par le site** seulement, pour un compte vérifié. L'identifiant unique est interne : [compte-utilisateur.md](compte-utilisateur.md).
- Systèmes des joueurs : [programme-pc.md](programme-pc.md). Pour le moment, seulement des logs de fractales.
- Adapter le pod K3S existant : voir [architecture.md](architecture.md).

## Choisi par nous

Annoncé au responsable du projet avant de commencer :

- Un jeton personnel par joueur et par appareil, pour l'envoi.

À valider :

- Go pour le serveur. Le contrôle des logs y est écrit une fois (`serveur/evtc`), et une autre dans le programme du PC (`src/archive.rs`) : garder les mêmes règles.
- Logs d'origine et JSON sur disque, la base ne garde que les résumés et des chemins relatifs. Une conversion à la fois par exemplaire du serveur.
- Plusieurs exemplaires possibles s'ils partagent la base **et** le dossier de données (volume partagé sur K3S). Un log est pris avec un bail d'une minute, renouvelé pendant la conversion : après un arrêt brutal, il est repris une minute plus tard au plus.
- Création de compte et envoi : le code les réserve encore aux guildes de `GUILDS` ; limitation levée, à retirer (lot 26 de [a-faire.md](a-faire.md)). Session du site : 30 jours. Appareil : 30 jours, prolongés aujourd'hui à chaque preuve du compte GW2 sur le site (se connecter sans clé dans le navigateur ne prouve rien) ; règle de remplacement à trancher, [compte-utilisateur.md](compte-utilisateur.md). Expiré, il n'est pas prolongé : il faut associer le PC de nouveau.
- Le départ d'une guilde est constaté à la preuve suivante. Il n'aura plus d'effet que sur l'étiquette des combats.
- Une portée `manage`, en plus de l'envoi (`upload`) : [compte-utilisateur.md](compte-utilisateur.md).
- Le log est envoyé tel quel dans le corps de la requête, sans nom de fichier ; son type se déduit du contenu.
- Pas de rapport HTML produit : il charge des scripts externes, et le site a sa propre page de rendu. Le log d'origine, conservé, permettra de le produire.
- `instanceIP` est retiré du JSON gardé. Il reste dans le log d'origine, que l'API ne donne à personne.
- Vie restante d'un try : moyenne des cibles principales (`targetPriorities` = `MAIN` dans la première phase), avec le détail par cible. Un down vaut toujours 0.
- Guilde d'un combat, droits d'envoi : [compte-utilisateur.md](compte-utilisateur.md).
- Même combat envoyé par deux joueurs : même `triggerID`, mêmes comptes, débuts à 10 s près. Le log le plus complet le décrit (down avant try, puis le plus long).

## Preuve du compte GW2

La clé API prouve un compte GW2 et ses guildes, sans connecter le joueur : création du compte, preuve d'appartenance, demande de masquage. Connexion par mot de passe, profil et droits : [compte-utilisateur.md](compte-utilisateur.md).

**À valider : exception à la règle de la clé API.** La clé enregistrée ne va toujours qu'à `api.guildwars2.com`. Notre serveur reçoit une **sous-clé temporaire**, qui permet seulement de lire les informations générales du compte (`/v2/account` : nom, guildes, monde, date de création, temps de jeu…). Le serveur n'en garde que l'identifiant, le nom et les guildes (aujourd'hui, les seules guildes admises).

1. `POST /api/challenges` : le serveur donne un défi aléatoire, valable 5 minutes et une seule fois.
2. Le navigateur demande la sous-clé à `/v2/createsubtoken`, avec la permission `account`, la fin fixée par le serveur et trois adresses permises : `/v2/tokeninfo`, `/v2/account` et `/v2/account/historique-<défi>`. La dernière n'existe pas : elle lie la sous-clé au défi.
3. Le navigateur envoie le défi et la sous-clé avec sa demande. Le serveur consomme le défi, contrôle la sous-clé avec `tokeninfo`, puis lit `account`. Il ne la garde pas et ne la journalise pas. Une clé principale est refusée sans être transmise.
4. Le compte est retrouvé par son `id` permanent ; son nom est mis à jour s'il change.

Le défi empêche de réutiliser une sous-clé interceptée ou fabriquée pour un autre site. Il **ne protège pas** d'un site malveillant à qui le joueur donne sa clé principale : ce site peut demander lui-même un défi et faire une demande à sa place. Une sous-clé reste aussi lisible chez ArenaNet (nom, guildes) jusqu'à sa fin, 5 minutes au plus.

## Vérifié (25 décembre 2026, Elite Insights 3.34.1.0)

- Sur deux logs de Skorvald (fractale 97, 5 joueurs) : 1,3 à 1,4 s par conversion, 210 à 243 Mo de mémoire, log de 0,5 Mo, JSON de 8 Mo (0,43 Mo compressé). Conteneur entier pendant le test : 232 à 332 Mo au maximum. Raids non mesurés.
- La conversion fonctionne sans réseau et donne le même JSON.
- EI rend le code 0 même en cas d'échec : lire `parsed` dans la ligne `Processed - {…}`.
- EI plante au démarrage si `~/.local/share` n'existe pas.
- `timeStart` est en UTC, le nom du fichier arcdps en heure locale. `fightName` est en anglais même avec un client français : passer par `triggerID`.
- `triggerID` correspond aux `boss_ids` des fiches (vérifié pour Skorvald ; `bossId` de dps.report vérifié pour Arkk).
- Même avec `HtmlExternalScripts`, le rapport HTML appelle encore cdnjs, jsDelivr, plot.ly, jQuery et Google Fonts.
- Sous-clé réelle : `tokeninfo` rend `type`, `permissions`, `issued_at`, `expires_at` et `urls`, à condition que `/v2/tokeninfo` soit dans `urls`. Une adresse inventée est acceptée et rendue telle quelle. Une telle sous-clé ne peut ni lire autre chose, ni créer d'autres sous-clés. Expirée, elle est refusée (401).
- `account` donne `guilds` avec la seule permission `account`.
- Page Historique essayée dans Brave avec une vraie clé, seule et dans l'iframe d'un autre site, et un faux programme sur le port 28787.

## À vérifier

- La règle du même combat, avec deux logs du même combat venant de deux joueurs.
- Un vrai try (un log tronqué a servi d'essai), un CM, un combat à plusieurs boss, un raid.
