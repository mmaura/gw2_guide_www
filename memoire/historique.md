# Historique des combats

Commandes, API et réglages du serveur : [serveur/LISEZMOI.md](../serveur/LISEZMOI.md). Programme du PC : [gw2_arcdps_loader/LISEZMOI.md](../gw2_arcdps_loader/LISEZMOI.md).

## État (26 décembre 2026)

Le serveur, les comptes utilisateur, la page `/compte/` et `gw2_arcdps_loader` fonctionnent en local. Rien n'est déployé ; la base locale est une base de test, sans sauvegarde nécessaire. À faire :

1. Faire valider la page de rendu d'un combat, en place et corrigée deux fois à la demande du responsable, et les autres points des listes « à valider ».
2. Sessions et bilan par boss (tries avant le down, meilleur temps, meilleur try) : proposés, ni validés ni commencés.
3. Installation sur K3S, avec un vrai serveur de mails (`SMTP_*`).

## Demandé

- Récupérer automatiquement chaque log arcdps dès qu'il est fini, dans le dossier indiqué par le joueur, et le garder sur notre serveur comme **down** (boss vaincu) ou **try** (échec).
- Ne dépendre d'aucun navigateur : la surveillance est donc faite par un programme sur le PC, pas par une page.
- Héberger nous-mêmes la conversion, avec Elite Insights au lieu de `dps.report`.
- Base **PostgreSQL**, à cause du volume de données attendu.
- Jetons créés en ligne de commande, et aussi **par le site** : la clé API GW2 du joueur donne son compte. L'identifiant unique est interne : [compte-utilisateur.md](compte-utilisateur.md).
- Le programme du PC reçoit du site, par le navigateur, l'adresse du serveur et de quoi obtenir son jeton, sur un port ouvert sur `localhost`.
- Programme du PC : **`gw2_arcdps_loader`, en Rust**, dans la zone de notification, avec ses propres fenêtres plutôt que le navigateur.
- Page de rendu d'un combat, première demande (26 décembre 2026), chaque mesure en total et en histogramme : DPS de chacun, boons reçus par chacun, boons donnés par les joueurs, positions selon le temps comme sur `dps.report`.
- Page de rendu, deuxième demande (26 décembre 2026) : trait rouge au milieu de la tranche, devant les histogrammes ; lisible pour un combat de 10 minutes ; pas de valeurs en tableau ; joueurs montrés par l'icône de leur métier avec leur numéro (pleine, vide à terre, barrée à la mort) ; liste de cases à cocher pour les cibles, ennemis réunis par nom ; Alacrité et Célérité en premier, icônes officielles des boons ; section sur la défiance brisée.
- Page de rendu, troisième demande (26 décembre 2026) : titre « <Boss> - <Instance> » ; une seule barre d'avancement et de commandes, toujours visible au défilement ; sections DPS, défiance, boons reçus, boons donnés et carte repliables ; zoom de la carte de 600 unités à toute la carte, manuel ou automatique selon les joueurs et l'apparition des monstres ; icônes distinctes pour le boss, les mécaniques et les trash.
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
- Pas de rapport HTML produit : il charge des scripts externes, et le site a sa propre page de rendu. Le log d'origine, conservé, permettra de le produire.
- `instanceIP` est retiré du JSON gardé. Il reste dans le log d'origine, que l'API ne donne pas.
- Vie restante d'un try : moyenne des cibles principales (`targetPriorities` = `MAIN` dans la première phase), avec le détail par cible. Un down vaut toujours 0.
- Guilde d'un combat, droits de lecture et d'envoi : [compte-utilisateur.md](compte-utilisateur.md).
- Même combat envoyé par deux joueurs : même `triggerID`, mêmes comptes, débuts à 10 s près. Le log le plus complet le décrit (down avant try, puis le plus long).

Page de rendu, choix annoncés au responsable, sans réponse à ce jour (`src/lib/combats.js`, `src/lib/rendu-combat.js`, `serveur/details.go`) :

- Adresses : `/historique/?combat=<id>`, et `?page=` et `?resultat=` pour la liste. Une valeur inconnue est ignorée.
- Le serveur tire un détail léger du JSON gardé, à chaque lecture et sans cache. Il découpe le combat en 300 tranches au plus : 1 s jusqu'à 5 minutes, 2 s jusqu'à 10, 3 s au-delà. Le site les regroupe pour garder 2,5 px par barre : 6 s pour 10 minutes à 320 px.
- Une ligne par joueur plutôt qu'un graphique à dix couleurs : total, barre, histogramme, tous à la même échelle. L'instant est commun à toute la page.
- Repères des joueurs (`src/lib/marques.js`) : dessinés à la génération depuis `icones/specialisations` et `icones/professions` des guides, contour compris. Métier inconnu : disque numéroté.
- Cibles : boss coché par défaut, choix séparé pour les dégâts et la défiance. Elite Insights ajoute une place et un rang aux ennemis de même nom (« Anomalie de flux NW 1 ») : ils sont retirés. Les noms restent dans la langue du log.
- « Autres ennemis » : total moins cibles nommées. Absent si la différence est négative à un moment.
- Boons donnés : moyenne par joueur qui reçoit, comme Elite Insights. Noms des boons en français, relevés dans l'API officielle.
- Positions sur un fond neutre, avec une grille en unités du jeu. Le plan d'arène d'Elite Insights est une image d'`i.imgur.com` : le navigateur ne la charge pas. L'afficher demanderait de l'héberger nous-mêmes, droits à vérifier.
- Instance : dernier niveau du fil d'Ariane du guide trouvé par `triggerID` (`rencontre`, dans `guides.js`). Une mission d'attaque a sa page pour instance. Boss sans guide : nom du log, sans instance.
- Barre en `position: sticky`. Dans une iframe agrandie à la hauteur de son contenu, elle ne suivrait pas le défilement de l'hôte : `src/lib/barre-visible.js` la déplace d'après la partie visible que donne `IntersectionObserver`, même chez un autre site. L'hôte n'a rien à changer.
- Sections ouvertes au départ ; celles que l'on replie sont gardées dans le navigateur (`historique-sections`). Repliée, la carte n'est plus dessinée.
- Zoom automatique : cadre les joueurs vivants, tout ennemi pendant les 5 s qui suivent son apparition, puis seulement ceux à moins de 1 500 unités d'un joueur vivant. Un mort ou un ennemi resté loin ne l'élargit donc pas. Cadre lissé sur 2 s avant et après ; par paliers de 10 s si le système demande moins de mouvement.
- Zoom manuel : curseur, Ctrl et molette, deux doigts, glisser à la souris, clavier (flèches, +, −, 0, A). La molette seule et un seul doigt font défiler la page.
- Icônes de la carte dessinées pour le site, les guides n'en ayant pas de génériques. Boss : cible `MAIN` d'Elite Insights. « Trash et autres ennemis » : toutes les autres cibles. Mécaniques : celles propres au combat, sans les communes (`id >> 24 = 1` : à terre, repoussé…), pendant 2 s au-dessus de l'acteur touché, avec leur nom en anglais.

## Connexion par le site

Ce qui suit est la connexion par clé, en lecture seule. Connexion par mot de passe, profil et droits : [compte-utilisateur.md](compte-utilisateur.md). La page Historique montre l'état de connexion et les combats ; la gestion du compte est dans `/compte/`.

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

Rendu d'un combat, le 26 décembre 2026, sur les deux logs de Skorvald :

- Le réglage actuel d'EI (`ParseCombatReplay=true`) suffit : rien à reconvertir.
- `damage1S` et `targetDamage1S` : cumul à chaque seconde, puis à la fin du combat ; l'indice 0 contient déjà les premiers coups. `states` et `statesPerSource` (par nom de personnage) : `[instant, valeur]`, valeur tenue jusqu'au suivant.
- `uptime` et `generation` : cumuls moyens si `stacking`, sinon % du temps. `groupBuffs` et `squadBuffs` ne comptent pas le joueur lui-même. `offGroupBuffs` manque dans un groupe de 5.
- Positions en pixels du plan (`sizes`), y vers le bas, tous les `pollingRate` (300 ms), aux multiples de ce pas ; `inchToPixel` donne l'échelle. Superposées à l'image d'arène : elles suivent les plateformes.
- `targets`, `dpsTargets` et `targetDamage1S` ne couvrent pas tout : 0,1 à 3 % des dégâts des joueurs vont à des ennemis que le JSON ne nomme pas. À chaque seconde, le total dépasse ou égale la somme des cibles : la différence est exacte.
- `breakbarDamage`, `breakbarDamage1S` et `targetBreakbarDamage1S` suivent la même forme et donnent les mêmes totaux. Affichés sans facteur ; l'échelle par rapport à la barre du jeu n'est pas établie.
- Les tranches redonnent les totaux d'EI : 0,009 au plus sur 342 mesures de boons, dégâts et défiance à l'unité, par cible et au total.
- Détail d'un combat de 3 minutes : 149 Ko, 19 Ko compressé, 40 ms. Raid fictif de 10 minutes à 10 joueurs : 555 Ko, 174 Ko compressé, 50 ms.
- Page essayée dans Brave sans fenêtre, à 1000, 880 et 320 px et dans une iframe de 880 px, avec ce raid fictif (2 groupes, 17 ennemis, morts et joueurs à terre) : 60 images par seconde en lecture 16 ×.
- Mécaniques : `mechanicsData` donne l'instant et l'acteur, jamais un lieu. Zones au sol, orbes et projectiles, ainsi que les ennemis hors de `targets`, n'ont aucune position dans le JSON : ils ne sont pas montrés.
- Barre unique, dans Brave : en haut de l'écran à toute position, à 320, 880 et 1000 px ; de même dans une iframe d'un autre site, à 1000 et 360 px, où elle se recale une image après le défilement. Au clavier, aucun élément ne reste dessous.

## À vérifier

- Barre dans la vraie page hôte : un en-tête fixe de l'hôte la couvrirait. Iframe non essayée dans Firefox et Safari.
- Rendu d'un vrai raid : 10 joueurs, plusieurs boss, durée de lecture et mémoire du serveur.
- Rendu dans Firefox et Safari, sur un vrai téléphone et avec un lecteur d'écran.
- `gw2_arcdps_loader` sous un vrai Windows : clics et menu de l'icône, notifications, passage au premier plan, avertissement SmartScreen (exécutable non signé), antivirus, dossier Documents dans OneDrive.
- Le programme pendant une vraie partie, avec arcdps qui écrit.
- Une association avec le client Rust depuis un vrai navigateur.
- Le passage d'un site en `https` vers `http://127.0.0.1:28787`, dans Firefox, Chrome et Safari : essayé seulement depuis `http://localhost`.
- La règle du même combat, avec deux logs du même combat venant de deux joueurs.
- Un vrai try (un log tronqué a servi d'essai), un CM, un combat à plusieurs boss, un raid.

## Reste à faire

- Mise à disposition du programme (téléchargement, licences des bibliothèques jointes, signature Windows, mises à jour). Le programme ne peut pas révoquer lui-même son jeton : le joueur le fait sur le site.
- Installation sur K3S avec PostgreSQL, un volume persistant et des sauvegardes de la base et des fichiers.
