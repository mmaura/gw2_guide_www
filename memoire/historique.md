# Historique des combats

Commandes, API et réglages du serveur : [serveur/LISEZMOI.md](../serveur/LISEZMOI.md). Programme du PC : [gw2_arcdps_loader/LISEZMOI.md](../gw2_arcdps_loader/LISEZMOI.md).

## État (26 décembre 2026)

Le serveur, les comptes utilisateur, la page `/compte/` et `gw2_arcdps_loader` fonctionnent en local. Rien n'est déployé ; la base locale est une base de test, sans sauvegarde nécessaire. À faire :

1. Page Historique, **proposition non encore validée** : sessions ; bilan par boss (tries avant le down, meilleur temps, meilleur try) ; détail d'un combat avec lien vers le guide.
2. Valider les points de la liste « À valider ».
3. Installation sur K3S, avec un vrai serveur de mails (`SMTP_*`).

## Demandé

- Récupérer automatiquement chaque log arcdps dès qu'il est fini, dans le dossier indiqué par le joueur, et le garder sur notre serveur comme **down** (boss vaincu) ou **try** (échec).
- Ne dépendre d'aucun navigateur : la surveillance est donc faite par un programme sur le PC, pas par une page.
- Héberger nous-mêmes la conversion, avec Elite Insights au lieu de `dps.report`.
- Base **PostgreSQL**, à cause du volume de données attendu.
- Jetons créés en ligne de commande, et aussi **par le site** : la clé API GW2 du joueur donne son compte. L'identifiant unique est interne : [compte-utilisateur.md](compte-utilisateur.md).
- Le programme du PC reçoit du site, par le navigateur, l'adresse du serveur et de quoi obtenir son jeton, sur un port ouvert sur `localhost`.
- Programme du PC : **`gw2_arcdps_loader`, en Rust**, dans la zone de notification, avec ses propres fenêtres plutôt que le navigateur.
- Joueurs sous Windows et sous Linux. Pour le moment, seulement des logs de fractales.
- Adapter le pod K3S existant : voir [architecture.md](architecture.md).

## Choisi par nous

Annoncé au responsable du projet avant de commencer :

- Un jeton personnel par joueur et par appareil ; historique visible seulement par la guilde, donc jeton exigé aussi en lecture.

À valider :

- Go pour le serveur. Le contrôle des logs y est écrit une fois (`serveur/evtc`), et une autre dans le programme du PC (`src/archive.rs`) : garder les mêmes règles.
- Logs d'origine et JSON sur disque, la base ne garde que les résumés et des chemins relatifs. Une conversion à la fois par exemplaire du serveur.
- Plusieurs exemplaires possibles s'ils partagent la base **et** le dossier de données (volume partagé sur K3S). Un log est pris avec un bail d'une minute, renouvelé pendant la conversion : après un arrêt brutal, il est repris une minute plus tard au plus.
- Accès par le site réservé à une liste de guildes. Session du site : 30 jours. Appareil : 30 jours, prolongés à chaque connexion par clé ou preuve d'appartenance sur le site (une connexion par mot de passe seule ne prouve rien). Expiré, il n'est pas prolongé : il faut associer le PC de nouveau.
- Un joueur dont la connexion montre qu'il a quitté la guilde perd ses accès, appareils compris, sauf la gestion de son compte vérifié. S'il ne se reconnecte pas, ils durent jusqu'à leur fin.
- Une troisième portée, `gestion`, en plus d'envoi et lecture : seule la session par mot de passe l'a.
- Port du programme : 28787.
- Le log est envoyé tel quel dans le corps de la requête, sans nom de fichier ; son type se déduit du contenu.
- Programme du PC : la fenêtre est un second processus du même exécutable, lancé à la demande et relié par un tube privé. Elle s'ouvre ainsi toujours devant, et rien de graphique ne reste en mémoire une fois fermée. Bibliothèques : egui, ksni (icône Linux), tray-icon (icône Windows).
- Parcours du dossier toutes les 3 secondes plutôt que les notifications du système, peu sûres sous Wine. Anciens logs envoyés seulement sur demande. Démarrage automatique désactivé par défaut.
- Changer de serveur ne renvoie pas les logs déjà envoyés à l'ancien.
- Pas de rapport HTML produit : il charge des scripts externes et rien ne l'affiche encore. Le log d'origine, conservé, permettra de le produire.
- `instanceIP` est retiré du JSON gardé. Il reste dans le log d'origine, que l'API ne donne pas.
- Vie restante d'un try : moyenne des cibles principales (`targetPriorities` = `MAIN` dans la première phase), avec le détail par cible. Un down vaut toujours 0.
- Guilde d'un combat, droits de lecture et d'envoi : [compte-utilisateur.md](compte-utilisateur.md).
- Même combat envoyé par deux joueurs : même `triggerID`, mêmes comptes, débuts à 10 s près. Le log le plus complet le décrit (down avant try, puis le plus long).

## Connexion par le site

Ce qui suit est la connexion par clé, en lecture seule. Connexion par mot de passe, profil et droits : [compte-utilisateur.md](compte-utilisateur.md). La page Historique ne montre que l'état de connexion ; le reste est dans `/compte/`.

**À valider : exception à la règle de la clé API.** La clé enregistrée ne va toujours qu'à `api.guildwars2.com`. Notre serveur reçoit une **sous-clé temporaire**, qui permet seulement de lire les informations générales du compte (`/v2/account` : nom, guildes, monde, date de création, temps de jeu…). Le serveur n'en garde que l'identifiant, le nom et les guildes admises.

1. `POST /api/defis` : le serveur donne un défi aléatoire, valable 5 minutes et une seule fois.
2. Le navigateur demande la sous-clé à `/v2/createsubtoken`, avec la permission `account`, la fin fixée par le serveur et trois adresses permises : `/v2/tokeninfo`, `/v2/account` et `/v2/account/historique-<défi>`. La dernière n'existe pas : elle lie la sous-clé au défi.
3. `POST /api/connexions` : le serveur consomme le défi, contrôle la sous-clé avec `tokeninfo`, puis lit `account`. Il ne la garde pas et ne la journalise pas. Une clé principale est refusée sans être transmise.
4. Le compte est retrouvé par son `id` permanent ; son nom est mis à jour s'il change.

Le défi empêche de réutiliser une sous-clé interceptée ou fabriquée pour un autre site. Il **ne protège pas** d'un site malveillant à qui le joueur donne sa clé principale : ce site peut demander lui-même un défi et se connecter à sa place. Une sous-clé reste aussi lisible chez ArenaNet (nom, guildes) jusqu'à sa fin, 5 minutes au plus.

## Associer un PC : contrat du programme

Depuis « Mes appareils », dans `/compte/`, avec une session par mot de passe (compte vérifié), le site ouvre dans un nouvel onglet :

`http://127.0.0.1:28787/associer?serveur=<adresse de l'API, sans /api>&code=<code>`

Le code vaut 2 minutes et une seule fois ; il ne vaut plus rien si la session du site est fermée. Le jeton lui-même ne passe jamais par le navigateur.

1. Le programme lit `serveur` et `code`, les garde en mémoire et redirige (303) vers une page sans paramètre, qui dit de continuer dans sa fenêtre.
2. Il appelle `POST {serveur}/api/associations/apercu` avec `{"code": "…"}` : réponse `{compte, expire_le}`, sans consommer le code.
3. Il ouvre **sa fenêtre** au premier plan, avec le **serveur**, le **compte** et un bouton de confirmation. Rien n'est changé avant.
4. Après confirmation, `POST {serveur}/api/associations/echange` avec `{"code": "…", "appareil": "<nom du PC>"}` (1 à 60 caractères) : réponse 201 `{jeton, id, compte, portees: ["envoi"], expire_le}`.
5. Il range le jeton dans un fichier lisible par le seul utilisateur, puis envoie les logs avec `POST /api/logs`. Sur 401, il arrête ses envois et demande une nouvelle association. Un log en doublon n'est pas à suivre.

Protections du programme, en place et testées :

- Écouter sur `127.0.0.1` seulement ; refuser tout `Host` autre que `127.0.0.1:28787`, contre le détournement DNS.
- N'accepter `/associer` qu'en navigation (`Sec-Fetch-Dest: document`, si présent) et par `GET`. Aucun en-tête CORS.
- Le port local ne confirme ni ne change rien : tout passe par la fenêtre.
- Une demande à la fois : tant qu'elle attend, les autres sont refusées sans ouvrir de fenêtre. 5 secondes au moins entre deux demandes.
- Pages avec `Content-Security-Policy` fermée et `Cache-Control: no-store`, sans rien reprendre de l'adresse reçue.
- Exiger `https` pour le serveur, sauf `127.0.0.1` et `localhost`. Ne suivre aucune redirection.
- Demander une confirmation renforcée si le serveur ou le compte diffère de ceux déjà associés : un lien piégé peut mener à un faux serveur, ou envoyer les logs du joueur vers le compte d'un autre.
- Ne jamais écrire le code ni le jeton dans un journal.

## Vérifié (25 décembre 2026, Elite Insights 3.34.1.0)

- Sur deux logs de Skorvald (fractale 97, 5 joueurs) : 1,3 à 1,4 s par conversion, 210 à 243 Mo de mémoire, log de 0,5 Mo, JSON de 8 Mo (0,43 Mo compressé). Conteneur entier pendant le test : 232 à 332 Mo au maximum. Raids non mesurés.
- La conversion fonctionne sans réseau et donne le même JSON.
- EI rend le code 0 même en cas d'échec : lire `parsed` dans la ligne `Processed - {…}`.
- EI plante au démarrage si `~/.local/share` n'existe pas.
- `timeStart` est en UTC, le nom du fichier arcdps en heure locale. `fightName` est en anglais même avec un client français : passer par `triggerID`.
- `triggerID` correspond aux `boss_ids` des fiches (vérifié pour Skorvald ; `bossId` de dps.report vérifié pour Arkk).
- Même avec `HtmlExternalScripts`, le rapport HTML appelle encore cdnjs, jsDelivr, plot.ly, jQuery et Google Fonts.
- Dossier d'arcdps : `Documents/Guild Wars 2/addons/arcdps/arcdps.cbtlogs/<boss> (<identifiant>)/AAAAMMJJ-HHMMSS.zevtc`.
- arcdps écrit d'abord un `.evtc`, puis le compresse et le supprime (commentaire du code d'EI, non observé).
- Sous-clé réelle : `tokeninfo` rend `type`, `permissions`, `issued_at`, `expires_at` et `urls`, à condition que `/v2/tokeninfo` soit dans `urls`. Une adresse inventée est acceptée et rendue telle quelle. Une telle sous-clé ne peut ni lire autre chose, ni créer d'autres sous-clés. Expirée, elle est refusée (401).
- `account` donne `guilds` avec la seule permission `account`.
- Page Historique essayée dans Brave avec une vraie clé, seule et dans l'iframe d'un autre site, et un faux programme sur le port 28787.
- `gw2_arcdps_loader`, essayé dans un bureau virtuel isolé avec le vrai serveur : association, écriture progressive, serveur en erreur, arrêt brutal, jeton révoqué, changement de compte, liens en série, reprise des réglages de l'ancien programme. Sous X11 et Wayland (Weston), à 100 et 200 %. Au repos, fenêtre fermée : 10 à 12 Mo, processeur non mesurable ; fenêtre ouverte : 120 Mo de plus.
- Version Windows, sous Wine : fenêtre, icône, association, jeton chiffré, envoi, tests unitaires. Wine ne permet d'essayer ni les clics sur l'icône, ni les notifications.
- Essai réel sur le PC du responsable (Linux), avec sa vraie clé et sa guilde, association depuis le navigateur comprise : 2 logs envoyés et convertis en `down`. Fait avec l'ancien client Go, supprimé depuis. Le client Rust a ensuite été lancé sur ce PC, a repris les réglages, et le responsable l'a validé.

## À vérifier

- `gw2_arcdps_loader` sous un vrai Windows : clics et menu de l'icône, notifications, passage au premier plan, avertissement SmartScreen (exécutable non signé), antivirus, dossier Documents dans OneDrive.
- Le programme pendant une vraie partie, avec arcdps qui écrit.
- Une association avec le client Rust depuis un vrai navigateur.
- Le passage d'un site en `https` vers `http://127.0.0.1:28787`, dans Firefox, Chrome et Safari : essayé seulement depuis `http://localhost`.
- La règle du même combat, avec deux logs du même combat venant de deux joueurs.
- Un vrai try (un log tronqué a servi d'essai), un CM, un combat à plusieurs boss, un raid.

## Reste à faire

- Mise à disposition du programme (téléchargement, licences des bibliothèques jointes, signature Windows, mises à jour). Le programme ne peut pas révoquer lui-même son jeton : le joueur le fait sur le site.
- Affichage des combats sur la page Historique, installation sur K3S avec PostgreSQL, un volume persistant et des sauvegardes de la base et des fichiers.
