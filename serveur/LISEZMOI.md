# Serveur d'historique

Reçoit les logs arcdps, les convertit avec [Elite Insights](https://github.com/baaron4/GW2-Elite-Insights-Parser) (licence MIT) et donne l'historique des combats en JSON. Écrit en Go, avec une base PostgreSQL. Il faut seulement `podman`.

```bash
sh serveur/local.sh construire             # teste le code et construit l'image
sh serveur/local.sh tester                 # tests Go, avec un PostgreSQL jetable
GUILDES=<id> sh serveur/local.sh lancer    # http://127.0.0.1:8787, avec son PostgreSQL
sh serveur/local.sh jeton creer <joueur>   # affiche le jeton une seule fois
sh serveur/local.sh jeton lister
sh serveur/local.sh jeton revoquer <id>
sh serveur/local.sh log relancer-echecs    # après une mise à jour d'Elite Insights
sh serveur/local.sh psql                   # console PostgreSQL
sh serveur/local.sh journal
sh serveur/local.sh arreter
sh serveur/bout-en-bout.sh <log.zevtc>...  # contrôle l'image avec de vrais logs (curl, jq)
```

Les logs et les JSON sont dans `serveur/donnees/`, la base dans le volume podman `gw2-historique-bd`. PostgreSQL n'a aucun port ouvert ; son mot de passe, tiré au hasard au premier lancement, est dans les secrets de podman. Sans `GUILDES`, la connexion par le site est fermée.

Pour voir la page du site avec ce serveur : `npm run dev`, puis <http://localhost:4321/historique/>.

## API

Jeton dans `Authorization: Bearer <jeton>`, avec la portée indiquée. Erreur : `{"erreur": "…"}`, parfois avec un `code` fixe.

| Route | Portée | Effet |
|---|---|---|
| `POST /api/logs` | envoi | le log (`.zevtc` ou `.evtc`) tel quel dans le corps ; 202 `{id, etat, doublon}`, ou 200 si ce fichier est déjà connu |
| `GET /api/logs/{id}` | envoi | `etat` : `en_attente`, `en_cours`, `termine` ou `echec` ; `combat_id` une fois terminé ; sans `lecture`, seulement les logs envoyés par ce jeton |
| `GET /api/combats` | lecture | du plus récent au plus ancien ; `boss` (répétable), `resultat` (`down` ou `try`), `du` (inclus), `au` (exclu), `page`, `par_page` (25, 100 au plus) |
| `GET /api/combats/{id}` | lecture | avec les joueurs et les logs rattachés |
| `GET /api/sante` | aucune | état du serveur et de la base |
| `POST /api/defis` | aucune | défi pour fabriquer une sous-clé |
| `POST /api/connexions` | aucune | `{defi, sous_cle}` ; 201 avec le jeton du site |
| `GET /api/jetons` | gestion | accès en cours du compte |
| `DELETE /api/jetons/{id}` | gestion | révoque un de ses accès |
| `POST /api/associations` | gestion | code à usage unique pour un appareil |
| `POST /api/associations/apercu` | aucune | `{code}` ; compte lié, sans consommer le code |
| `POST /api/associations/echange` | aucune | `{code, appareil}` ; 201 avec le jeton de l'appareil |

Connexion et association : [memoire/historique.md](../memoire/historique.md).

Refus d'un envoi : 401 jeton, 413 trop gros, 422 pas un log arcdps complet, 429 trop d'envois (`Retry-After`).

```bash
curl -H "Authorization: Bearer $JETON" --data-binary @combat.zevtc http://127.0.0.1:8787/api/logs
```

## Réglages

| Variable | Défaut | Rôle |
|---|---|---|
| `HISTORIQUE_ECOUTE` | `127.0.0.1:8787` (`0.0.0.0:8787` dans l'image) | adresse d'écoute |
| `HISTORIQUE_BD_FICHIER` | | fichier contenant l'adresse PostgreSQL (`postgres://…`) : à préférer |
| `HISTORIQUE_BD` | | la même adresse, en clair dans l'environnement |
| `HISTORIQUE_DONNEES` | `donnees` (`/donnees` dans l'image) | logs et JSON |
| `HISTORIQUE_GUILDES` | aucune | identifiants des guildes admises, séparés par des virgules ; vide, la connexion par le site est refusée |
| `HISTORIQUE_JETON_SITE_JOURS` | 30 | durée d'une session du site |
| `HISTORIQUE_JETON_APPAREIL_JOURS` | 180 | durée d'un appareil, prolongée à chaque connexion du joueur par le site |
| `HISTORIQUE_DEMANDES_PAR_MIN` | 20 | demandes par minute et par adresse IP, pour les routes sans jeton et les codes d'association |
| `HISTORIQUE_PROXYS` | aucun | réseaux des proxys dont `X-Forwarded-For` est cru, comme `10.42.0.0/16` |
| `HISTORIQUE_API_GW2` | `https://api.guildwars2.com` | remplaçable pour les tests |
| `HISTORIQUE_ORIGINES` | aucune | sites autorisés à appeler l'API (CORS), séparés par des virgules |
| `HISTORIQUE_EI` | `dotnet /opt/ei/GuildWars2EliteInsights-CLI.dll` | commande de conversion |
| `HISTORIQUE_EI_DELAI_S` | 300 | durée maximale d'une conversion |
| `HISTORIQUE_ESSAIS_MAX` | 3 | essais par log |
| `HISTORIQUE_REESSAI_S` | 30 | attente avant un nouvel essai, multipliée par leur nombre |
| `HISTORIQUE_TAILLE_MAX_MO` | 64 | taille d'un envoi |
| `HISTORIQUE_TAILLE_BRUTE_MAX_MO` | 512 | taille décompressée |
| `HISTORIQUE_ENVOIS_PAR_MIN` | 60 | envois par minute et par jeton |
| `HISTORIQUE_TOLERANCE_S` | 10 | écart de début accepté entre deux logs du même combat |

`local.sh` lit `GUILDES`, `ORIGINES` (défaut `http://localhost:4321`), `PORT`, `DONNEES` et `NOM`.

L'identifiant d'une guilde se trouve avec `https://api.guildwars2.com/v2/guild/search?name=<nom>`.
