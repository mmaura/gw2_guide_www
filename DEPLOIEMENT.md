# Déploiement

Pour la personne qui installe le portail. Ce dépôt fournit les images et les informations, **pas les manifestes** (Kubernetes, Helm, ingress).

Essayé le 27 décembre 2026 avec podman : les deux images et PostgreSQL 18 derrière un proxy nginx, en http et en https, racine en lecture seule. Aucun essai sur un cluster. Ce qui n'a pas été essayé est marqué « non vérifié ».

Dans les exemples, l'adresse publique est `https://gw2.example.org`.

## Vue d'ensemble

| Composant | Image | Port | Garde des données |
|---|---|---|---|
| Site statique | `Containerfile`, à la racine | 8080 | non |
| Serveur d'historique | `serveur/Containerfile` | 8787 | oui, volume `/donnees` |
| Base | PostgreSQL 18, non fournie | 5432 | oui |

Une seule adresse publique, à la racine d'un domaine (pas dans un sous-dossier) :

| Chemin | Destination |
|---|---|
| `/api/` | serveur d'historique, **chemin transmis sans modification** (`/api/fights` reste `/api/fights`) |
| tout le reste | site |

L'adresse n'est pas dans l'image du site : les pages appellent `/api/` à l'adresse où elles sont ouvertes. Elle se règle à un seul endroit, `SITE_URL` du serveur.

## Construire les images

Depuis la racine du dépôt :

```bash
podman build -t gw2-site .
podman build -t gw2-historique serveur
```

Les tests du serveur ne sont pas dans la construction : `sh serveur/local.sh tester` les lance avant.

| Argument de l'image du site | Défaut | Rôle |
|---|---|---|
| `GUIDES_COMMIT` | vide | commit de [gw2_guides](https://github.com/mmaura/gw2_guides) à publier ; vide, le dernier de `main` |
| `PUBLIC_API` | `/` | `/` : serveur sur la même adresse. Vide (`--build-arg PUBLIC_API=`) : site sans historique ni comptes. `https://…` : serveur à une autre adresse, alors figée dans l'image |

La construction a besoin d'Internet : Docker Hub, `mcr.microsoft.com`, npm, modules Go, dépôts Debian et GitHub. Elle échoue si un lien interne ou une image des guides est introuvable. Taille : 103 Mo pour le site, 270 Mo pour le serveur. Essayé en `amd64` seulement ; `arm64` non vérifié.

## Site

| | |
|---|---|
| Utilisateur | UID et GID 101, sans privilège |
| Écriture | `/tmp` seulement ; racine en lecture seule possible |
| Sonde | `GET /` |
| Mémoire | 13 Mo mesurés au repos ; essayé avec une limite de 128 Mo |
| Exemplaires | autant que voulu |
| Accès sortants | aucun |

Une variable, facultative : `IFRAME_HOSTS`, sites autorisés à afficher le portail dans une iframe, séparés par des espaces. Défaut : `https://vote-guilde.uberjoe01.workers.dev`. Le site lui-même est toujours autorisé. Pour un autre hôte, l'ajouter aussi à `HOTES_IFRAME` dans `src/config.js` et reconstruire : sinon il affiche le portail, mais ne reçoit pas la hauteur de la page.

L'image envoie elle-même `Content-Security-Policy: frame-ancestors …`, la page 404, la compression et les règles de cache.

## Serveur d'historique

| | |
|---|---|
| Utilisateur | `app`, UID et GID 1654, sans privilège |
| Écriture | `/donnees`, `/tmp`, `/home/app/.local/share` et `/home/app/.config` ; racine en lecture seule possible si les trois derniers sont des volumes temporaires accessibles à l'UID 1654 |
| Mémoire | limite essayée : 2 Go. Pic du conteneur, cache de fichiers compris : 607 Mo, sur un seul log de 3,6 Mo converti en 2,9 s. Gros logs de raid non mesurés |
| Processeur | non mesuré ; Elite Insights utilise plusieurs cœurs, une conversion à la fois |
| Arrêt | `SIGTERM` ; laisser 45 s : les demandes ont 8 s pour finir, un mail en cours jusqu'à 30 s |

### Variables

Tableau complet : [serveur/LISEZMOI.md](serveur/LISEZMOI.md), « Réglages ».

| Variable | | |
|---|---|---|
| `DATABASE_URL_FILE` | obligatoire | fichier contenant `postgres://utilisateur:motdepasse@hote:5432/base` |
| `ACCOUNT_HASH_SECRET_FILE` | obligatoire | fichier du secret, voir plus bas |
| `SITE_URL` | obligatoire en pratique | `https://gw2.example.org` : liens des mails et origine autorisée. `https` exigé |
| `SMTP_HOST`, `SMTP_PORT`, `SMTP_FROM`, `SMTP_USER`, `SMTP_PASSWORD_FILE` | obligatoires en pratique | sans elles, le serveur démarre mais **personne ne peut créer de compte** |
| `TRUSTED_PROXIES` | obligatoire en pratique | réseau d'où viennent les demandes du proxy, comme `10.42.0.0/16` |
| `MIN_FREE_SPACE_GB` | à ajuster | 20 par défaut, voir « Volume » |
| `ALLOWED_ORIGINS` | inutile ici | seulement si un site à une autre adresse appelle l'API ; vide, l'origine de `SITE_URL` est prise. Remplie, elle remplace cette valeur : y remettre l'adresse du site |

Ne pas utiliser `INITIAL_ACCOUNT_FILE` : réservée au PC de développement, elle est refusée avec une adresse publique.

### Secrets

| Secret | Le produire | Le changer |
|---|---|---|
| Mot de passe PostgreSQL | `od -An -N24 -tx1 /dev/urandom \| tr -d ' \n'` (rien à encoder dans l'adresse) | possible, puis redémarrer |
| `ACCOUNT_HASH_SECRET` | `od -An -N32 -tx1 /dev/urandom \| tr -d ' \n'`, 32 caractères au moins | **jamais** : les comptes bloqués ne seraient plus reconnus, et le serveur refuse alors de démarrer |
| Mot de passe SMTP | donné par le fournisseur de mails | possible, puis redémarrer |

Les donner par fichiers lisibles par l'UID 1654. Le dépôt et les images n'en contiennent aucun.

**Ne doivent plus changer une fois le site ouvert** : `ACCOUNT_HASH_SECRET`, et l'adresse publique. L'adresse est enregistrée dans le programme de chaque PC associé et dans la session du navigateur : la changer oblige à se reconnecter et à associer les PC de nouveau.

### PostgreSQL

- Version 18, la seule essayée. Aucune extension.
- Il suffit d'un utilisateur ordinaire, **propriétaire** de sa base (essayé) : `CREATE ROLE portail LOGIN PASSWORD '…'; CREATE DATABASE historique OWNER portail;`
- Les tables sont créées et mises à jour au démarrage, un exemplaire à la fois. Pas de retour en arrière : une ancienne image refuse une base plus récente. Sauvegarder avant chaque mise à jour.
- Au démarrage, le serveur attend la base une minute, puis s'arrête avec une erreur.

### Volume `/donnees`

- Il contient `logs/` (logs d'origine), `json/` (conversions) et `tmp/`. Les garder dans **un seul** volume : les fichiers y sont déplacés de `tmp/` vers les deux autres.
- L'UID 1654 doit pouvoir y écrire. Les fichiers sont créés avec des droits réservés à cet utilisateur : ils contiennent des noms de compte. Un volume attribué par groupe (`fsGroup`) est non vérifié.
- Taille : rien n'est encore supprimé automatiquement. Repères : un log de fractale fait 0,5 Mo et sa conversion 0,43 Mo ; le plus gros log essayé fait 3,6 Mo. Un compte peut envoyer jusqu'à 2 Go par jour (`UPLOAD_QUOTA_SIZE_MB`).
- **`MIN_FREE_SPACE_GB`** : sous ce seuil, les envois sont refusés (503 `storage_full`) ; lecture et conversions continuent. « Libre » est la place disponible du **système de fichiers** qui porte `/donnees`, pas celle de la demande de volume : un volume qui est un simple dossier du nœud compte tout le disque du nœud. Avec un volume de 20 Go ou moins, la valeur par défaut refuse **tous** les envois : mettre par exemple 2. Nombre entier, 1 au moins.

### Sondes

`GET /api/health` : 200 `{"status":"ok"}`, ou 503 si la base ne répond pas.

- Disponibilité : cette adresse.
- Vie : plutôt une simple connexion au port 8787, pour ne pas redémarrer le serveur quand seule la base est en panne.
- Démarrage : laisser plus d'une minute, pour l'attente de la base et les migrations.

### Nombre d'exemplaires

**Un seul** pour commencer. Plusieurs sont prévus s'ils partagent la base et le volume (non vérifié en déploiement), mais les limites de débit sont comptées par exemplaire. Avec un volume attaché à un seul nœud, arrêter l'ancien avant de démarrer le nouveau.

### Accès sortants

- `https://api.guildwars2.com` : preuve du compte GW2.
- Le serveur de mails.
- PostgreSQL et le DNS.

Elite Insights convertit sans réseau. Le navigateur du visiteur appelle lui-même `api.guildwars2.com`, `fonts.googleapis.com` et `fonts.gstatic.com`.

### Mails

STARTTLS obligatoire, ou TLS direct avec le port 465 ; un serveur sans TLS est refusé. `SMTP_FROM` : `Portail <portail@example.org>`. Le nom d'utilisateur et le mot de passe vont ensemble. Le domaine d'envoi doit autoriser ce serveur de mails (SPF, DKIM), sinon les messages risquent d'arriver en indésirables. Essayé avec un faux serveur de mails seulement.

## Exigences du proxy

- **TLS obligatoire** : le navigateur refuse le chiffrement hors `https`, et le programme du PC n'accepte que `https`. Rediriger `http` vers `https`. Certificat reconnu : le programme du PC n'a pas d'option pour en accepter un autre (à vérifier avec une autorité privée).
- **Taille du corps** : 64 Mo au moins sur `/api/` (`LOG_MAX_SIZE_MB`) ; prévoir 70 Mo. Le réglage habituel de nginx, 1 Mo, refuse les logs (constaté : 413).
- **Délais** : jusqu'à 5 minutes pour recevoir un envoi lent et 6 minutes pour répondre, comme le serveur.
- **`Expect: 100-continue`** : le programme du PC l'envoie. Essayé à travers nginx avec un corps de 20 Mo, avec et sans mise en tampon : le log et les refus passent. Sans mise en tampon (`proxy_request_buffering off`), un refus arrive avant la fin de l'envoi : préférable, pas nécessaire. Autres proxys, Traefik compris : non vérifié.
- **`X-Forwarded-For`** : ajouter l'adresse du visiteur, et déclarer dans `TRUSTED_PROXIES` le réseau du proxy, rien de plus large. Sinon tous les visiteurs partagent la même limite de 20 demandes par minute, connexion comprise. Vérifier que le proxy voit la vraie adresse : la répartition de charge du cluster peut la remplacer par une adresse interne.
- **En-têtes** : ne pas ajouter `X-Frame-Options`, ne pas remplacer `Content-Security-Policy`, garder `Cache-Control`. Aucun cache sur `/api/` : la réponse dépend du visiteur.
- **Journaux** : ni le site ni le serveur n'écrivent l'adresse IP des visiteurs dans leurs demandes journalisées. Celui du proxy en garde sans doute : fixer sa durée.

## Sauvegardes

1. La base (`pg_dump`).
2. Puis `/donnees/logs` et `/donnees/json` ; `tmp/` est inutile. Dans cet ordre : un log enregistré dans la base a toujours déjà son fichier.
3. À part, une seule fois : `ACCOUNT_HASH_SECRET`.

Aucune restauration n'a été essayée.

## Mises à jour

- **Guides** : reconstruire l'image du site et la remplacer. `podman build --no-cache -t gw2-site .` prend la dernière version ; sans `--no-cache`, l'ancienne peut venir du cache. Pour une version précise : `--build-arg GUIDES_COMMIT=<commit>`. La version affichée au bas des guides permet de contrôler.
- **Serveur** : sauvegarder, remplacer l'image, contrôler. Après un changement d'Elite Insights : `historique log relancer-echecs`.
- Donner aux images une étiquette par version (commit de ce dépôt), pas `latest`.

## Contrôle après installation

```bash
S=https://gw2.example.org
curl -sS $S/api/health                                      # {"status":"ok"}
curl -sSI $S/ | grep -iE 'content-security|x-frame'         # frame-ancestors seulement
curl -sS -o /dev/null -w '%{http_code}\n' $S/nexiste-pas    # 404
curl -sSI -X GET $S/api/fights | grep -i x-robots-tag       # noindex
head -c 5000000 /dev/zero | curl -sS -H 'Authorization: Bearer x' --data-binary @- $S/api/logs   # invalid_token en JSON, pas un 413
```

Puis dans un navigateur : créer un compte (le mail arrive et son lien ouvre `/compte/`), associer un PC, envoyer un log, et voir le combat dans `/historique/`. Vérifier aussi qu'un second visiteur, d'une autre connexion, n'est pas limité quand le premier l'est.

## Administration

Pas de page d'administration. Dans le conteneur du serveur (`podman exec <conteneur> …`, ou l'équivalent du cluster) :

```bash
historique compte bloquer <Nom.1234>     # ferme ses accès, refuse inscription, connexion et envoi ; donne un numéro à garder
historique compte bloques                # liste
historique compte debloquer <Nom.1234 ou numéro>
historique compte detacher <Nom.1234>    # joueur qui a perdu son adresse et son mot de passe
historique jeton lister                  # sessions et PC ; jeton revoquer <id>
historique log relancer-echecs
```

## Version de test

Pour quelques amis, avant l'ouverture. À savoir avant de donner l'adresse :

- **Lecture publique** : qui connaît l'adresse peut lire tous les combats par l'API, sans compte. Seuls les noms de compte sont réservés aux connectés ; **les noms de personnages de tout le groupe sont visibles**.
- **Inscription ouverte** : toute personne ayant une clé API GW2 et une adresse mail peut créer un compte et envoyer des logs. Pour rester entre amis, limiter l'accès au proxy ; un mot de passe HTTP ne convient pas, il occuperait l'en-tête `Authorization` utilisé par l'API.
- Le remplacement par « anon » et la durée de conservation ne sont **pas encore codés** : rien ne s'efface seul. Prévenir les joueurs, y compris ceux du groupe qui n'envoient rien.
- La page Historique demande encore de se connecter (lot 4 de [memoire/a-faire.md](memoire/a-faire.md)) : chaque ami doit donc créer un compte, et le serveur de mails est nécessaire.
- La lecture des combats n'a pas encore de limite de débit (lot 3).
- Le programme du PC n'est pas proposé en téléchargement : construire les archives (`sh gw2_arcdps_loader/construire.sh`, dans `gw2_arcdps_loader/dist/`) et les donner à la main, avec leur somme SHA-256 par un autre moyen. Pousser d'abord le code source correspondant (licence AGPL). L'association depuis un site en `https` n'a pas encore été essayée dans un vrai navigateur.
- Les pages `/historique/` et l'API demandent aux moteurs de recherche de ne pas les indexer ; ce n'est pas une protection.
