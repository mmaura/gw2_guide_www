# Serveur d'historique

Reçoit les logs arcdps, les convertit avec [Elite Insights](https://github.com/baaron4/GW2-Elite-Insights-Parser) (licence MIT) et donne l'historique des combats en JSON. Écrit en Go, avec une base PostgreSQL. Il faut seulement `podman`.

```bash
sh serveur/local.sh construire             # teste le code et construit l'image
sh serveur/local.sh tester                 # tests Go, avec un PostgreSQL jetable
sh serveur/local.sh lancer                 # http://127.0.0.1:8787, avec son PostgreSQL
sh serveur/local.sh token list
sh serveur/local.sh token revoke <id>
sh serveur/local.sh log retry-failed       # après une mise à jour d'Elite Insights
sh serveur/local.sh account detach <Nom.1234> # joueur sans adresse ni mot de passe : compte non vérifié, accès fermés
sh serveur/local.sh account block <Nom.1234>  # ferme ses accès ; inscription, connexion et envoi refusés ; donne un numéro
sh serveur/local.sh account blocks              # numéro, date, nom s'il est encore connu
sh serveur/local.sh account unblock <Nom.1234 ou numéro>
sh serveur/local.sh psql                   # console PostgreSQL
sh serveur/local.sh journal
sh serveur/local.sh arreter
sh serveur/bout-en-bout.sh <log.zevtc>...  # contrôle l'image avec de vrais logs (curl, jq)
```

Contrôler le détail des combats sur de vraies conversions : `TestRealDetails` compare les tranches aux totaux d'Elite Insights, si `DETAILS_JSON` désigne des fichiers `.json.gz`.

Les logs et les JSON sont dans `serveur/donnees/`, la base dans le volume podman `gw2-historique-bd`. PostgreSQL n'a aucun port ouvert ; son mot de passe, tiré au hasard au premier lancement, est dans les secrets de podman.

**Mise à jour** : la base migre au démarrage. La version 2 ferme les sessions du site et les appareils. La version 3 reconvertit tous les logs, pour lire la guilde représentée en jeu ; les combats retrouvent leur guilde au fur et à mesure. La version 4 révoque les anciens jetons créés en ligne de commande ; leurs logs restent en base, sans guilde, tant qu'un membre ne les envoie pas aussi. La version 10 ajoute les blocages et le tour de rôle, sans toucher aux données ; `ACCOUNT_HASH_SECRET_FILE` devient obligatoire (`local.sh` le crée).

**Comptes bloqués** : la base ne garde qu'une empreinte HMAC de l'identifiant GW2, sans nom, calculée avec `ACCOUNT_HASH_SECRET`. Le blocage survit à la suppression du compte. Débloqué, le joueur retrouve son compte s'il existe encore, mais associe ses PC de nouveau. Les logs déjà en file sont convertis quand même.

- Le secret est tiré une fois et ne change plus : `od -An -N32 -tx1 /dev/urandom | tr -d ' \n'`. En local, `local.sh` le garde dans le secret podman `gw2-historique-account-hash`. **Le sauvegarder à part de la base.**
- Absent ou trop court, le serveur refuse de démarrer. Changé ou perdu, les blocages ne sont plus reconnus : le serveur refuse aussi de démarrer s'il en reste. Remettre l'ancien, ou retirer ces blocages (`account unblock <numéro>` dans un conteneur ponctuel ; en local, `sh serveur/local.sh psql -c 'DELETE FROM account_blocks WHERE id = <numéro>'`), puis bloquer de nouveau par le nom.

**Compte initial** : si `.env.local`, à la racine du dépôt, contient `GW2_API_KEY` (permission `account`) et `FIRST_MAIL`, `lancer` crée ce compte, sans mail.

```bash
sh serveur/local.sh lancer
sh serveur/local.sh journal | grep 'initial account'   # password=…
```

Se connecter sur le site avec cette adresse et ce mot de passe, puis en choisir un autre. D'ici là, chaque démarrage en affiche un nouveau et annule l'ancien ; ensuite, plus rien n'est tiré ni affiché. C'est la seule exception à la règle « aucun secret dans un journal » : dans ce cas, le journal est supprimé avec le conteneur au lieu d'aller dans celui du système. La clé ne va qu'à `api.guildwars2.com`. Si l'API est en panne, le serveur démarre quand même : relancer plus tard. Détails : [memoire/compte-utilisateur.md](../memoire/compte-utilisateur.md).

**Essayer les mails** : `MAIL_MODE=test sh serveur/local.sh lancer` ajoute [Mailpit](https://mailpit.axllent.org), un faux serveur de mails. Rien ne sort du PC, les mails se lisent sur <http://127.0.0.1:8025>.

Pour voir la page du site avec ce serveur : `npm run dev`, puis <http://localhost:4321/historique/>.

## Langue des mails

Les mails partent dans la langue du compte (`fr` par défaut, ou `en`), prise de la page où il est créé et modifiable dans le profil. Textes : catalogues [i18n/fr.json](i18n/fr.json) et [i18n/en.json](i18n/en.json), intégrés au programme à la compilation.

## Langue de la ligne de commande

Aide, résultats et erreurs des commandes suivent la locale : première variable non vide parmi `LC_ALL`, `LC_MESSAGES` et `LANG` ; `en…` donne l'anglais, tout le reste le français. `local.sh` transmet celle du PC au conteneur. Sans `local.sh`, l'écrire dans la commande : `env LANG=en_US.UTF-8 historique token list`. Les erreurs de `serve` vont au journal, en anglais.

## API

Jeton dans `Authorization: Bearer <jeton>`, avec la portée indiquée. Portée « facultative » : lecture ouverte à tous ; un jeton absent, inconnu, périmé ou révoqué vaut « visiteur » et ne donne jamais 401. Erreur : `{"code", "message"}`, code fixe et message en anglais, pour le diagnostic.

| Route | Portée | Effet |
|---|---|---|
| `POST /api/logs` | `upload` | le log (`.zevtc` ou `.evtc`) tel quel dans le corps ; 202 `{id, status, duplicate}`, ou 200 si ce fichier est déjà connu |
| `GET /api/logs/{id}` | `upload` | `status` : `pending`, `processing`, `done` ou `failed` ; `fight_id` une fois terminé ; un appareil ne voit que ses logs, une session du site ceux de son compte |
| `GET /api/fights` | facultative | tous les combats, avec ou sans guilde, du plus récent au plus ancien ; `boss` (répétable), `result` (`down` ou `try`), `from` (inclus), `to` (exclu), `page`, `per_page` (25, 100 au plus) |
| `GET /api/fights/{id}` | facultative | avec les joueurs et les numéros des logs rattachés ; `account_name` des joueurs seulement avec une session du site, sinon le champ est absent |
| `GET /api/fights/{id}/details` | facultative | dégâts et défiance par cible, boons, positions et mécaniques, tirés du JSON d'Elite Insights (format : `Details` dans `details.go`) ; `account_name` comme à la route précédente ; 404 `details_unavailable` si le JSON manque |
| `GET /api/health` | aucune | état du serveur et de la base |
| `POST /api/challenges` | aucune | défi pour fabriquer une sous-clé |
| `POST /api/email-links` | aucune | `{email, language, challenge, subtoken}` ; prouve le compte GW2 et envoie le mail de création ; 202 |
| `PUT /api/account/language` | `manage` | `{language}`, `fr` ou `en` : langue des mails envoyés au compte |
| `GET /api/tokens` | `manage` | accès en cours du compte |
| `DELETE /api/tokens/{id}` | `manage` | révoque un de ses accès |
| `POST /api/pairings` | `manage` | code à usage unique pour un appareil |
| `POST /api/pairings/preview` | aucune | `{code}` ; compte lié, sans consommer le code |
| `POST /api/pairings/exchange` | aucune | `{code, device_name}` ; 201 avec le jeton de l'appareil |

Preuve du compte GW2 : [memoire/historique.md](../memoire/historique.md). Association : [memoire/programme-pc.md](../memoire/programme-pc.md). Comptes vérifiés, sessions, coffre, combats à classer, droits de lecture et d'envoi, avec leurs routes : [memoire/compte-utilisateur.md](../memoire/compte-utilisateur.md). Tout jeton est lié à un compte et vient du site : la ligne de commande sait seulement les lister et les révoquer.

Refus d'un envoi :

| Statut | Code | `Retry-After` | Sens |
|---|---|---|---|
| 401 | `invalid_token` | | jeton inconnu, périmé ou révoqué |
| 403 | `account_not_verified` | | compte non vérifié |
| 403 | `account_blocked` | | compte bloqué, définitif ; aussi pour toute route à jeton, l'inscription et la connexion |
| 413 | `log_too_large` | | trop gros |
| 422 | `invalid_log` | | pas un log arcdps complet |
| 429 | `rate_limited` | oui | trop d'envois par minute |
| 429 | `upload_quota_exceeded` | jusqu'à la place nécessaire, 24 h au plus | quota du compte atteint |
| 429 | `account_queue_full` | 300 | trop de logs de ce compte en attente |
| 503 | `queue_full` | 300 | file du serveur pleine |
| 503 | `storage_full` | 1800 | disque presque plein, corps non lu |

Un fichier déjà reçu répond 200 même si le quota ou une file est plein, et ne compte pas dans le quota. Pour le savoir, le serveur lit d'abord le corps ; un log refusé n'est pas gardé. Seuls les logs acceptés comptent, pour le compte qui les a envoyés le premier.

`POST /api/pairings` et `POST /api/pairings/exchange` : 409 `device_limit_reached` si le compte a déjà `MAX_DEVICES` PC ; le code reste valable le temps d'en révoquer un.

```bash
curl -H "Authorization: Bearer $JETON" --data-binary @combat.zevtc http://127.0.0.1:8787/api/logs
```

## Réglages

| Variable | Défaut | Rôle |
|---|---|---|
| `LISTEN_ADDR` | `127.0.0.1:8787` (`0.0.0.0:8787` dans l'image) | adresse d'écoute |
| `DATABASE_URL_FILE` | | fichier contenant l'adresse PostgreSQL (`postgres://…`) : à préférer |
| `DATABASE_URL` | | la même adresse, en clair dans l'environnement |
| `DATA_DIR` | `donnees` (`/donnees` dans l'image) | logs et JSON |
| `INITIAL_ACCOUNT_FILE` | | serveur local seulement, écrit par `local.sh` : adresse mail, puis sous-clé, une par ligne ; refusé si une des `ALLOWED_ORIGINS` n'est pas ce PC |
| `SITE_TOKEN_DAYS` | 30 | durée d'une session du site |
| `DEVICE_TOKEN_DAYS` | 30 | durée d'un appareil, repoussée à chaque envoi accepté de cet appareil, fichier déjà connu compris |
| `MAX_DEVICES` | 5 | PC associés (accès actifs) par compte |
| `ACCOUNT_HASH_SECRET_FILE` | | **obligatoire** : fichier contenant le secret des empreintes de comptes bloqués, 32 caractères au moins ; ne jamais le changer, voir « Comptes bloqués » |
| `ACCOUNT_HASH_SECRET` | | le même, en clair dans l'environnement |
| `REQUESTS_PER_MINUTE` | 20 | demandes par minute et par adresse IP, pour les routes sans jeton et les codes d'association |
| `TRUSTED_PROXIES` | aucun | réseaux des proxys dont `X-Forwarded-For` est cru, comme `10.42.0.0/16` |
| `GW2_API_URL` | `https://api.guildwars2.com` | remplaçable pour les tests |
| `ALLOWED_ORIGINS` | origine de `SITE_URL` | sites autorisés à appeler l'API (CORS), séparés par des virgules |
| `SITE_URL` | | adresse `https` du site (`http` pour ce PC seulement), pour les liens des mails et, sans `ALLOWED_ORIGINS`, le site autorisé |
| `SMTP_HOST` | | serveur de mails ; vide, les comptes vérifiés ne peuvent pas être créés, le reste fonctionne |
| `SMTP_PORT` | 587 | 465 : TLS direct ; sinon STARTTLS, obligatoire |
| `SMTP_FROM` | | `Nom <adresse>` ou adresse |
| `SMTP_USER` | | si le serveur de mails en demande un |
| `SMTP_PASSWORD_FILE` | | fichier contenant son mot de passe : à préférer à `SMTP_PASSWORD` |
| `SMTP_DISABLE_TLS` | | `true` : essais seulement, sans mot de passe et vers une adresse locale |
| `EI_COMMAND` | `dotnet /opt/ei/GuildWars2EliteInsights-CLI.dll` | commande de conversion |
| `EI_TIMEOUT_SECONDS` | 300 | durée maximale d'une conversion |
| `EI_MAX_ATTEMPTS` | 3 | essais par log |
| `EI_RETRY_SECONDS` | 30 | attente avant un nouvel essai, multipliée par leur nombre |
| `LOG_MAX_SIZE_MB` | 64 | taille d'un envoi |
| `LOG_MAX_RAW_SIZE_MB` | 512 | taille décompressée |
| `LOG_UPLOADS_PER_MINUTE` | 60 | envois par minute et par compte |
| `UPLOAD_QUOTA_COUNT` | 300 | logs acceptés par compte, tous PC confondus, sur la période |
| `UPLOAD_QUOTA_SIZE_MB` | 2048 | volume accepté par compte sur la période ; au moins `LOG_MAX_SIZE_MB` |
| `UPLOAD_QUOTA_HOURS` | 24 | période glissante du quota |
| `QUEUE_MAX_PER_ACCOUNT` | 300 | logs d'un compte en attente ou en conversion |
| `QUEUE_MAX_TOTAL` | 2000 | logs de tous les comptes en attente ou en conversion |
| `MIN_FREE_SPACE_GB` | 20 | espace libre du disque de `DATA_DIR` sous lequel les envois sont refusés ; lecture et conversions continuent |
| `FIGHT_TOLERANCE_SECONDS` | 10 | écart de début accepté entre deux logs du même combat |

`local.sh` lit `ALLOWED_ORIGINS` (défaut `http://localhost:4321`), et pour le PC seulement `SERVER_PORT` (8787), `HOST_DATA_DIR` (dossier des logs et des JSON), `CONTAINER_NAME` (nom), `SERVER_IMAGE`, `MAIL_MODE`, `MAIL_PORT` et `ENV_FILE` (autre fichier que `.env.local`, pour les essais ; `GW2_API_URL` n'est lu qu'avec lui). Il transmet `SITE_URL` (défaut : la première origine) les `SMTP_*`, les quotas et les seuils (`UPLOAD_QUOTA_*`, `MAX_DEVICES`, `QUEUE_MAX_*`, `MIN_FREE_SPACE_GB`) ; le mot de passe passe par un secret de podman.

Exemple complet, avec des valeurs fictives. Le fichier du mot de passe reste hors du dépôt :

```bash
export ALLOWED_ORIGINS=https://guilde.example SITE_URL=https://guilde.example
export SMTP_HOST=smtp.guilde.example SMTP_PORT=587
export SMTP_FROM='Portail de guilde <portail@guilde.example>'
export SMTP_USER=portail@guilde.example
export SMTP_PASSWORD_FILE=$HOME/.config/gw2/smtp-mdp
sh serveur/local.sh lancer
```
