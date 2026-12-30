# Correspondance des noms, français → anglais

Écrit au lot 16a, le 26 décembre 2026. **Aucun nom n'est encore changé.** Seule source des noms pour les lots 16c à 16r ([a-faire.md](a-faire.md)).

## Choix validés par le responsable (26 décembre 2026)

| Choix | Décision |
|---|---|
| **Combat** : `fight` ou `encounter` | `fight` (`/api/fights`, table `fights`) : court, employé par arcdps, et déjà choisi pour `/en/history/?fight=`. |
| **« À classer »**, le choix de la guilde d'un log | `assignment` (`/api/assignments`) : « classer » donnerait `class` ou `ranking`, trompeurs. |
| **Associer un PC** | `pairing` (`/api/pairings`, adresse locale `/pair`) : mot habituel pour relier un appareil par un code. |
| **Lien reçu par mail** | Une seule route `/api/email-links` et une table `email_links`, car le même lien sert à créer le compte et à changer le mot de passe. |
| **Nom de compte GW2** : `account` ou `account_name` | `account_name` : le champ contient un nom, et `account` est déjà un champ d'Elite Insights lu dans les mêmes fichiers. |
| **Réglages déjà sur le PC** (`etat.json`, `jeton`, `--discret`) | Accepter les anciens noms en lecture, réécrire en anglais. Sinon l'association est perdue et les logs repartent. |
| **Reprise de `gw2-surveillance`** (premier nom du programme) | La retirer (`reprendre_ancien`, `demarrage_auto_ancien`, `auto_ancien`, `X-Gw2-Surveillance`) : seul le responsable l'a utilisé. À faire au lot 16o, 16p et 16q, son PC passant au nouveau programme (essai réel prévu le 27 décembre 2026 au soir). Si `memoire/a-faire.md` signale un échec de cet essai : la garder. |

## Format

- Lu par `scripts/check-names.mjs`. Une ligne `<!-- names: genre -->` ouvre un tableau contrôlé, jusqu'à sa dernière ligne. Les tableaux sans cette ligne sont pour le lecteur.
- Colonnes : ancien nom, nouveau nom, lot, fichiers où chercher (vide : partout ; `*` ou `/` final : tout ce qui commence ainsi), note. Un nom par ligne, entre accents graves.
- Genres : `file`, `error-code`, `route`, `field` (JSON et paramètres), `value`, `sql` (table ou colonne), `constraint` (et index), `storage`, `option`, `css`, `identifier` (nom interne exact), `word` (mot français dans un nom interne), `keep` (nom gardé), `exception` (nom, fichiers, lots, raison ; `*` : tous).
- Un fichier est retrouvé sous son ancien ou son nouveau nom. Toujours écrire l'ancien ici.
- Contrôle : `node scripts/check-names.mjs 16c` ; `all` pour tous les lots, `--full` pour la liste entière. Code de sortie 1 s'il reste un nom.
- **Limites du contrôle** : un champ JSON d'un seul mot (`jeton`, `nom`, `etat`) n'est pas reconnu dans le JavaScript et le Rust ordinaires, où il ressemble à une variable ; il l'est dans les étiquettes Go, le JSON écrit en texte et le serveur simulé. Dans une requête construite par morceaux, un nom de colonne court peut échapper. Relire ces cas. Un nom répété dans un même bloc de texte (requête SQL, feuille de style) n'est signalé qu'une fois : relancer après correction.
- **Nom interne absent** : traduire mot à mot avec « Mots des noms internes », ajouter le mot au besoin. **Nom du contrat absent** : s'arrêter.

## Glossaire

Un concept, un seul nom, dans la base, l'API, le site et le programme du PC.

| Concept | Anglais | Précision |
|---|---|---|
| compte | `account` | `account_id` : numéro chez nous ; `account_name` : nom GW2 ; `gw2_id` : identifiant d'ArenaNet |
| combat | `fight` | jamais `combat`, mot d'Elite Insights (`combatReplayData`) |
| log | `log` | le fichier d'arcdps ; pour le journal du programme : `logger` |
| envoi | `upload` | table `uploads` : qui a envoyé quel log |
| jeton | `token` | `secret_hash` : son empreinte |
| portée d'un jeton | `scope` | à ne pas confondre avec `logs.portees` |
| guilde portée (représentée) | `represented_guilds` | colonne `logs.portees` |
| appareil | `device` | `device_name` pour son nom |
| associer | `pair`, `pairing` | `pairing_codes` : codes à usage unique |
| guilde | `guild` | `guild_id`, `guild_ids` |
| appartenance | `membership` | |
| coffre | `vault` | clé API chiffrée par le navigateur |
| preuve de mot de passe | `password_proof` | envoyée ; gardée en base : `password_hash` |
| preuve de compte GW2 | `account proof` | déjà `accountProof` dans le code |
| lien reçu par mail | `email_link` | un lien ordinaire : `link` |
| défi | `challenge` | |
| sous-clé | `subtoken` | mot de l'API GW2 |
| clé API | `api_key` | `key` seul s'il n'y a pas de doute |
| classer, à classer | `assign`, `unassigned` | |
| état d'un log | `status` | `state` pour un état interne ou d'affichage |
| cible, joueur, personnage | `target`, `player`, `character` | |
| escouade, sous-groupe | `squad`, `subgroup` | `group` est réservé en SQL |
| tranche, pas de temps | `step` | |
| essai, bail | `attempt`, `lease` | |
| connexion, déconnexion | `sign in`, `sign out` | |
| mail, courriel | `email` | `mail` pour ce qui l'envoie |
| succès, maîtrise | `achievement`, `mastery` | mots de l'API GW2 |
| repère, marque | `marker`, `mark` | icône sur le plan ; symbole dans un guide |

## Collisions et pièges

- **Homonymes français** : `portees` (jeton : `scopes` ; log : `represented_guilds`), `compte` (nom GW2 : `account_name` ; « compter » : `count`), `preuve` (JSON : `password_proof` ; colonne : `password_hash`), `echec` (état : `failed` ; fonction d'`api.go` : `fail`), `pas` (`step` ou négation), `file` (**`queue`**, pas « fichier »), `suite` (`next`), `but` (`purpose`), `classes` (`assigned`), `change` (`changed`), `or` (`gold`), `journal` (`logger`).
- **Champs d'Elite Insights voisins des nôtres** : `account`, `targets`, `players`, `group`, `profession`, `name`, `down`, `dead`, `positions`, `mechanics`, `damage`, `presence`, `durationMS`, `fightName`. De l'API GW2 : `expires_at`, `issued_at`, `guilds`, `permissions`, `urls`. Ils ne changent pas ; les nôtres peuvent maintenant porter le même nom, dans une autre structure.
- **SQL** : `group`, `user`, `order`, `from`, `to`, `end` et `references` sont réservés, donc aucune colonne ne les porte. `status`, `name`, `path`, `error`, `result` et `purpose` sont permis.
- **Go** : `type`, `range`, `map`, `func` réservés ; ne pas masquer `new`, `close`, `copy`, `clear`, `len`, `min`, `max`, ni les paquets `url`, `path`, `errors`. Dans `package main`, une fonction et un type partagent la même portée : le type `compte` devient `accountRow`.
- **Rust** : `type`, `move`, `loop`, `match`, `ref`, `box`, `self`, `try` réservés. Le journal devient `logger` et `log_line!`, pour ne pas toucher au type `Log` ni au paquet `log`.
- **JavaScript** : `new`, `delete`, `class`, `default`, `export` réservés ; `history`, `name`, `status`, `event`, `location`, `open`, `close` existent dans la page. Le client du serveur s'appelle `historyClient`.
- `self`, champ JSON des boons, est permis partout ; en Rust il n'est pas lu.

## Contrat

### Codes d'erreur

Toute erreur de l'API : `{"code", "message"}`, message en anglais, pour le diagnostic. Le champ `erreur` d'une réponse d'erreur devient `message`.

Les réponses 404 et 405 du routeur de Go (adresse inconnue) restent en texte simple, hors de la liste : le site les prend déjà pour un serveur absent.

<!-- names: error-code -->

| Ancien | Nouveau | Lot | Fichiers | Note |
|---|---|---|---|---|
| `jeton` | `invalid_token` | 16c |  | 401 |
| `portee` | `insufficient_scope` | 16c |  | 403 |
| `appartenance` | `membership_expired` | 16c |  | 403 |
| `non_verifie` | `account_not_verified` | 16c |  | 403 |
| `classement` | `not_assignable` | 16c |  | 409 |
| `requete` | `bad_request` | 16c |  | 400 |
| `sous_cle` | `invalid_subtoken` | 16c |  | 403 |
| `defi` | `invalid_challenge` | 16c |  | 403 |
| `gw2` | `gw2_unavailable` | 16c |  | 502 |
| `inconnu` | `device_not_found` | 16c |  | 404 |
| `code` | `invalid_code` | 16c |  | 403 |
| `appareil` | `invalid_device_name` | 16c |  | 400 |
| `debit` | `rate_limited` | 16c |  | 429 ; aussi dans `MESSAGES` de `compte.js`, texte différent |
| `combat` | `fight_not_found` | 16c |  | 404 |
| `details` | `details_unavailable` | 16c |  | 404 |
| `identifiants` | `invalid_credentials` | 16c |  | 403 |
| `lien` | `invalid_link` | 16c |  | 403 |
| `deja_verifie` | `already_verified` | 16c |  | 409 |
| `autre_compte` | `different_account` | 16c |  | 409 |
| `courriel_pris` | `email_taken` | 16c |  | 409 |
| `coffre_vide` | `vault_empty` | 16c |  | 404 |
| `courriel_ferme` | `email_disabled` | 16c |  | 503 |
| `courriel` | `invalid_email` | 16c |  | 400 |
| `absent` | `server_unreachable` | 16c |  | site seulement |
| `mot_de_passe` | `password_too_short` | 16c |  | site seulement |
| `chiffrement` | `encryption_unavailable` | 16c |  | site seulement |
| `format` | `invalid_key_format` | 16c |  | site seulement |
| `invalide` | `key_rejected` | 16c |  | site seulement |
| `permission` | `missing_permission` | 16c |  | site seulement |
| `api` | `gw2_api_unreachable` | 16c |  | site seulement ; pas `gw2_unavailable`, qui a un autre texte |
| `horsligne` | `offline` | 16c |  | site seulement |
| `coffre_illisible` | `vault_unreadable` | 16c |  | site seulement |

Codes créés au lot 16c, pour les réponses de `serveur/api.go` qui n'avaient qu'un texte :

| Ancien texte | Code | Statut |
|---|---|---|
| erreur interne | `internal_error` | 500 |
| base indisponible | `database_unavailable` | 503 |
| log trop gros | `log_too_large` | 413 |
| envoi interrompu | `upload_interrupted` | 400 |
| log refusé par `evtc.Verifier` | `invalid_log` | 422 |
| log inconnu | `log_not_found` | 404 |
| paramètre invalide, trop de boss (`filtres`) | `invalid_parameter` | 400 |

Codes créés au lot 27a, sans ancien nom : `account_blocked` (403), `device_limit_reached` (409), `upload_quota_exceeded` et `account_queue_full` (429), `queue_full` et `storage_full` (503).

Le programme du PC (`envoi.rs`) : au 403, seul `insufficient_scope` fait perdre l'association.

### Routes

Méthodes inchangées. `/api/logs`, `/api/logs/{id}` et `/api/sessions` gardent leur nom.

<!-- names: route -->

| Ancien | Nouveau | Lot | Fichiers | Note |
|---|---|---|---|---|
| `/api/sante` | `/api/health` | 16d |  |  |
| `/api/defis` | `/api/challenges` | 16d |  |  |
| `/api/jetons` | `/api/tokens` | 16d |  |  |
| `/api/jetons/{id}` | `/api/tokens/{id}` | 16d |  |  |
| `/api/associations` | `/api/pairings` | 16d |  |  |
| `/api/associations/apercu` | `/api/pairings/preview` | 16d |  |  |
| `/api/associations/echange` | `/api/pairings/exchange` | 16d |  |  |
| `/api/appartenance` | `/api/membership` | 16d |  |  |
| `/api/compte` | `/api/account` | 16d |  |  |
| `/api/compte/suppression` | `/api/account/deletion` | 16d |  |  |
| `/api/courriels` | `/api/email-links` | 16d |  |  |
| `/api/courriels/apercu` | `/api/email-links/preview` | 16d |  |  |
| `/api/courriels/confirmer` | `/api/email-links/confirm` | 16d |  |  |
| `/api/oublis` | `/api/password-resets` | 16d |  |  |
| `/api/mot-de-passe` | `/api/password` | 16d |  |  |
| `/api/coffre` | `/api/vault` | 16d |  |  |
| `/api/combats` | `/api/fights` | 16e |  |  |
| `/api/combats/{id}` | `/api/fights/{id}` | 16e |  |  |
| `/api/combats/{id}/details` | `/api/fights/{id}/details` | 16e |  |  |
| `/api/classements` | `/api/assignments` | 16e |  |  |
| `/associer` | `/pair` | 16d |  | port local du programme ; site et `porte.rs` à la fois |
| `/suite` | `/next` | 16d |  | port local |

### Champs JSON : erreurs, comptes, sessions, appareils

Adresse locale : `/pair?server=&code=`.

<!-- names: field -->

| Ancien | Nouveau | Lot | Fichiers | Note |
|---|---|---|---|---|
| `erreur` | `message` | 16c | `serveur/comptes_test.go` `serveur/profil_test.go` `tests/serveur-simule.mjs` | réponse d'erreur seulement |
| `etat` | `status` | 16d | `serveur/serveur_test.go` |  |
| `defi` | `challenge` | 16d | `serveur/comptes.go` `serveur/profil.go` `serveur/comptes_test.go` `serveur/profil_test.go` `tests/serveur-simule.mjs` |  |
| `sous_cle` | `subtoken` | 16d | `serveur/comptes.go` `serveur/profil.go` `serveur/comptes_test.go` `serveur/profil_test.go` `tests/serveur-simule.mjs` |  |
| `expire_le` | `expires_at` | 16d | `serveur/comptes.go` `serveur/profil.go` `serveur/comptes_test.go` `serveur/profil_test.go` `tests/serveur-simule.mjs` |  |
| `jeton` | `token` | 16d | `serveur/comptes.go` `serveur/profil.go` `serveur/comptes_test.go` `serveur/profil_test.go` `tests/serveur-simule.mjs` | session, association, lien reçu par mail |
| `jetons` | `tokens` | 16d | `serveur/comptes.go` `serveur/profil.go` `serveur/comptes_test.go` `serveur/profil_test.go` `tests/serveur-simule.mjs` |  |
| `compte` | `account_name` | 16d | `serveur/comptes.go` `serveur/profil.go` `serveur/comptes_test.go` `serveur/profil_test.go` `tests/serveur-simule.mjs` |  |
| `compte_id` | `account_id` | 16d | `serveur/comptes.go` `serveur/profil.go` `serveur/comptes_test.go` `serveur/profil_test.go` `tests/serveur-simule.mjs` | chaîne |
| `verifie` | `verified` | 16d | `serveur/comptes.go` `serveur/profil.go` `serveur/comptes_test.go` `serveur/profil_test.go` `tests/serveur-simule.mjs` |  |
| `portees` | `scopes` | 16d | `serveur/comptes.go` `serveur/profil.go` `serveur/comptes_test.go` `serveur/profil_test.go` `tests/serveur-simule.mjs` |  |
| `courriel` | `email` | 16d | `serveur/comptes.go` `serveur/profil.go` `serveur/comptes_test.go` `serveur/profil_test.go` `tests/serveur-simule.mjs` |  |
| `coffre` | `vault` | 16d | `serveur/comptes.go` `serveur/profil.go` `serveur/comptes_test.go` `serveur/profil_test.go` `tests/serveur-simule.mjs` | booléen dans le profil, texte ailleurs |
| `connexion` | `login_method` | 16d | `serveur/comptes.go` `serveur/profil.go` `serveur/comptes_test.go` `serveur/profil_test.go` `tests/serveur-simule.mjs` |  |
| `guildes` | `guild_count` | 16d | `serveur/comptes.go` `serveur/profil.go` `serveur/comptes_test.go` `serveur/profil_test.go` `tests/serveur-simule.mjs` | profil : un nombre |
| `appartenance_expire_le` | `membership_expires_at` | 16d | `serveur/comptes.go` `serveur/profil.go` `serveur/comptes_test.go` `serveur/profil_test.go` `tests/serveur-simule.mjs` |  |
| `but` | `purpose` | 16d | `serveur/comptes.go` `serveur/profil.go` `serveur/comptes_test.go` `serveur/profil_test.go` `tests/serveur-simule.mjs` |  |
| `preuve` | `password_proof` | 16d | `serveur/comptes.go` `serveur/profil.go` `serveur/comptes_test.go` `serveur/profil_test.go` `tests/serveur-simule.mjs` |  |
| `nouvelle_preuve` | `new_password_proof` | 16d | `serveur/comptes.go` `serveur/profil.go` `serveur/comptes_test.go` `serveur/profil_test.go` `tests/serveur-simule.mjs` |  |
| `genre` | `kind` | 16d | `serveur/comptes.go` `serveur/profil.go` `serveur/comptes_test.go` `serveur/profil_test.go` `tests/serveur-simule.mjs` |  |
| `nom` | `name` | 16d | `serveur/comptes.go` `serveur/profil.go` `serveur/comptes_test.go` `serveur/profil_test.go` `tests/serveur-simule.mjs` |  |
| `cree_le` | `created_at` | 16d | `serveur/comptes.go` `serveur/profil.go` `serveur/comptes_test.go` `serveur/profil_test.go` `tests/serveur-simule.mjs` |  |
| `vu_le` | `last_seen_at` | 16d | `serveur/comptes.go` `serveur/profil.go` `serveur/comptes_test.go` `serveur/profil_test.go` `tests/serveur-simule.mjs` |  |
| `actuel` | `current` | 16d | `serveur/comptes.go` `serveur/profil.go` `serveur/comptes_test.go` `serveur/profil_test.go` `tests/serveur-simule.mjs` |  |
| `appareil` | `device_name` | 16d | `serveur/comptes.go` `serveur/profil.go` `serveur/comptes_test.go` `serveur/profil_test.go` `tests/serveur-simule.mjs` |  |
| `demande` | `requested` | 16d | `serveur/comptes.go` `serveur/profil.go` `serveur/comptes_test.go` `serveur/profil_test.go` `tests/serveur-simule.mjs` |  |
| `change` | `changed` | 16d | `serveur/comptes.go` `serveur/profil.go` `serveur/comptes_test.go` `serveur/profil_test.go` `tests/serveur-simule.mjs` | mot français, pas le verbe anglais |
| `supprime` | `deleted` | 16d | `serveur/comptes.go` `serveur/profil.go` `serveur/comptes_test.go` `serveur/profil_test.go` `tests/serveur-simule.mjs` |  |
| `garde` | `stored` | 16d | `serveur/comptes.go` `serveur/profil.go` `serveur/comptes_test.go` `serveur/profil_test.go` `tests/serveur-simule.mjs` |  |
| `revoque` | `revoked` | 16d | `serveur/comptes.go` `serveur/profil.go` `serveur/comptes_test.go` `serveur/profil_test.go` `tests/serveur-simule.mjs` |  |
| `serveur` | `server` | 16d | `gw2_arcdps_loader/src/porte.rs` | paramètre de l'adresse locale |

### Champs JSON et paramètres : logs, combats, détails

<!-- names: field -->

| Ancien | Nouveau | Lot | Fichiers | Note |
|---|---|---|---|---|
| `etat` | `status` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `recu_le` | `received_at` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `essais` | `attempts` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `erreur` | `error` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` | texte libre, voir « Valeurs » |
| `combat_id` | `fight_id` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `doublon` | `duplicate` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `par_page` | `per_page` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` | réponse et paramètre |
| `resultat` | `result` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` | valeurs `down` et `try` gardées |
| `du` | `from` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` | paramètre ; date incluse |
| `au` | `to` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` | paramètre ; date exclue |
| `combats` | `fights` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `boss_nom` | `boss_name` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `cm_legendaire` | `legendary_cm` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `echelle` | `fractal_scale` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `debut` | `started_at` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `duree_ms` | `duration_ms` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `vie_restante` | `health_left` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` | % |
| `cibles` | `targets` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `nb_logs` | `log_count` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `joueurs` | `players` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `guildes` | `guild_ids` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `guilde` | `guild_id` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `classes` | `assigned` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `nom` | `name` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `compte` | `account_name` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `personnage` | `character_name` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `specialisation` | `specialization` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `groupe` | `subgroup` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` | joueur, et moyenne du sous-groupe pour un boon |
| `pas_ms` | `step_ms` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `nombre` | `count` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `principal` | `main` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `autres` | `other` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `degats` | `damage` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `evolution` | `timeline` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `valeur` | `value` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `soi` | `self` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `escouade` | `squad` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `cumulable` | `stackable` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `recus` | `received` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `donnes` | `given` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `largeur` | `width` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `hauteur` | `height` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `pixels_par_unite` | `pixels_per_unit` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `acteurs` | `actors` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `mecaniques` | `mechanics` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `evenements` | `events` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `joueur` | `player` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `debut_ms` | `start_ms` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `fin_ms` | `end_ms` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `a_terre` | `downed` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` | pas `down`, qui est un résultat |
| `mort` | `dead` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |
| `vie` | `health` | 16e | `serveur/api.go` `serveur/combats.go` `serveur/details.go` `serveur/resume.go` `serveur/classement.go` `serveur/details_test.go` `tests/combats.test.mjs` |  |

### Valeurs échangées ou stockées

Migrations : 16d pour `jetons.genre`, `jetons.portees` et `liens.but` ; 16e pour `logs.etat` et `combats.cibles`. Chaque fois : retirer la contrainte, convertir toutes les lignes, remettre la contrainte.

<!-- names: value -->

| Ancien | Nouveau | Lot | Fichiers | Note |
|---|---|---|---|---|
| `envoi` | `upload` | 16d | `serveur/jetons.go` `serveur/comptes.go` `serveur/comptes_test.go` `serveur/initial_account_test.go` `src/` `tests/` | `jetons.portees`, élément de tableau |
| `gestion` | `manage` | 16d | `serveur/jetons.go` `serveur/comptes.go` `serveur/comptes_test.go` `serveur/initial_account_test.go` `src/` `tests/` | `jetons.portees` |
| `cle` | `api_key` | 16d | `serveur/` | `jetons.genre`, anciennes lignes révoquées ; elles restent, convertir aussi |
| `mot_de_passe` | `password` | 16d | `serveur/comptes.go` `serveur/profil.go` `serveur/jetons.go` `serveur/acces.go` `serveur/comptes_test.go` `serveur/profil_test.go` `serveur/initial_account_test.go` `serveur/serveur_test.go` `src/` `tests/` | `jetons.genre` et champ `connexion` |
| `appareil` | `device` | 16d | `serveur/comptes.go` `serveur/profil.go` `serveur/jetons.go` `serveur/acces.go` `serveur/comptes_test.go` `serveur/profil_test.go` `serveur/initial_account_test.go` `serveur/serveur_test.go` `src/` `tests/` | `jetons.genre` |
| `creation` | `signup` | 16d | `serveur/comptes.go` `serveur/profil.go` `serveur/jetons.go` `serveur/acces.go` `serveur/comptes_test.go` `serveur/profil_test.go` `serveur/initial_account_test.go` `serveur/serveur_test.go` `src/` `tests/` | `liens.but` |
| `reinitialisation` | `password_reset` | 16d | `serveur/comptes.go` `serveur/profil.go` `serveur/jetons.go` `serveur/acces.go` `serveur/comptes_test.go` `serveur/profil_test.go` `serveur/initial_account_test.go` `serveur/serveur_test.go` `src/` `tests/` | `liens.but` |
| `en_attente` | `pending` | 16e | `serveur/` `gw2_arcdps_loader/src/` `tests/serveur-simule.mjs` | `logs.etat`, valeur par défaut comprise ; `suivi` du PC |
| `en_cours` | `processing` | 16e | `serveur/` `gw2_arcdps_loader/src/` `tests/serveur-simule.mjs` | même colonne |
| `termine` | `done` | 16e | `serveur/` `gw2_arcdps_loader/src/` `tests/serveur-simule.mjs` | même colonne |
| `echec` | `failed` | 16e | `serveur/` `gw2_arcdps_loader/src/` `tests/serveur-simule.mjs` | même colonne |
| `doublon` | `duplicate` | 16e | `serveur/` `gw2_arcdps_loader/src/` `tests/serveur-simule.mjs` | `suivi` du PC seulement |
| `inconnu` | `unknown` | 16e | `serveur/` `gw2_arcdps_loader/src/` `tests/serveur-simule.mjs` | `suivi` du PC seulement |

`GET /api/jetons` rend `site` pour tout jeton qui n'est pas un appareil : valeur gardée, calculée par la requête, absente de la base.

| Donnée gardée | Convertie ? |
|---|---|
| `jetons.genre` : `admin` | non, même mot en anglais ; lignes révoquées gardées pour `logs.jeton_id` |
| `combats.resultat` : `down`, `try` | non |
| `combats.cibles`, JSON `[{id, nom, vie_restante}]` | **oui**, 16e : `[{id, name, health_left}]`, même ordre, `[]` reste `[]` |
| `logs.represented_guilds` (avant 16f : `logs.portees`), JSON `{compte: guilde}` | non : les clés sont des noms de compte |
| `logs.erreur`, texte libre en français | non : anciennes phrases gardées. Les nouvelles seront en anglais à partir de 16i |
| `jetons.nom` (« Site, avec le mot de passe », nom du PC) | non : texte affiché ou choisi par le joueur. À traiter au lot 17 |
| `logs.chemin`, `logs.chemin_json` | non : dossiers `logs/` et `json/` gardés |
| JSON d'Elite Insights sur disque | non : format d'Elite Insights |
| `comptes.coffre`, `comptes.preuve` | **jamais** : chiffré et empreinte |
| Jetons `gw2h_…` | non : préfixe gardé, sinon les accès sont perdus |

## Base de données

### Tables

`logs` et `migrations` gardent leur nom. `log_guildes` n'existe que dans une ancienne migration.

<!-- names: sql -->

| Ancien | Nouveau | Lot | Fichiers | Note |
|---|---|---|---|---|
| `comptes` | `accounts` | 16f |  |  |
| `jetons` | `tokens` | 16f |  |  |
| `defis` | `challenges` | 16f |  |  |
| `codes` | `pairing_codes` | 16f |  |  |
| `combats` | `fights` | 16f |  |  |
| `joueurs` | `players` | 16f |  |  |
| `compte_guildes` | `account_guilds` | 16f |  |  |
| `liens` | `email_links` | 16f |  |  |
| `envois` | `uploads` | 16f |  |  |

### Colonnes

La note donne les tables. Un nom absent d'ici reste : voir « Noms gardés ».

<!-- names: sql -->

| Ancien | Nouveau | Lot | Fichiers | Note |
|---|---|---|---|---|
| `nom` | `name` | 16f |  | `comptes`, `jetons` |
| `verifie_le` | `membership_verified_at` | 16f |  | `comptes` |
| `courriel` | `email` | 16f |  | `comptes`, `liens` |
| `preuve` | `password_hash` | 16f |  | `comptes` |
| `coffre` | `vault` | 16f |  | `comptes` |
| `genre` | `kind` | 16f |  | `jetons` |
| `compte_id` | `account_id` | 16f |  | `jetons`, `compte_guildes`, `liens`, `envois` |
| `portees` | `scopes` | 16f |  | `jetons` |
| `empreinte` | `secret_hash` | 16f |  | `jetons`, `defis`, `codes`, `liens` |
| `cree_le` | `created_at` | 16f |  | `jetons`, `defis` |
| `expire_le` | `expires_at` | 16f |  | `jetons`, `defis`, `codes`, `liens` |
| `vu_le` | `last_seen_at` | 16f |  | `jetons` |
| `revoque_le` | `revoked_at` | 16f |  | `jetons` |
| `jeton_id` | `token_id` | 16f |  | `codes`, `logs` |
| `boss_nom` | `boss_name` | 16f |  | `combats` |
| `resultat` | `result` | 16f |  | `combats` |
| `cm_legendaire` | `legendary_cm` | 16f |  | `combats` |
| `echelle` | `fractal_scale` | 16f |  | `combats` |
| `debut` | `started_at` | 16f |  | `combats` |
| `duree_ms` | `duration_ms` | 16f |  | `combats` |
| `vie_restante` | `health_left` | 16f |  | `combats` |
| `cibles` | `targets` | 16f |  | `combats` |
| `comptes` | `account_names` | 16f |  | `combats` |
| `combat_id` | `fight_id` | 16f |  | `joueurs`, `logs` |
| `compte` | `account_name` | 16f |  | `joueurs` |
| `personnage` | `character_name` | 16f |  | `joueurs` |
| `specialisation` | `specialization` | 16f |  | `joueurs` |
| `groupe` | `subgroup` | 16f |  | `joueurs` |
| `chemin` | `path` | 16f |  | `logs` |
| `chemin_json` | `json_path` | 16f |  | `logs` |
| `taille` | `size_bytes` | 16f |  | `logs` |
| `recu_le` | `received_at` | 16f |  | `logs` |
| `etat` | `status` | 16f |  | `logs` |
| `essais` | `attempts` | 16f |  | `logs` |
| `prochain_essai` | `next_attempt_at` | 16f |  | `logs` |
| `bail` | `lease` | 16f |  | `logs` |
| `bail_fin` | `lease_expires_at` | 16f |  | `logs` |
| `erreur` | `error` | 16f |  | `logs` |
| `version_ei` | `ei_version` | 16f |  | `logs` |
| `portees` | `represented_guilds` | 16f |  | `logs` |
| `guilde_id` | `guild_id` | 16f |  | `compte_guildes`, `envois` |
| `but` | `purpose` | 16f |  | `liens` |
| `nom` | `account_name` | 16f |  | `envois` |
| `guildes` | `guild_ids` | 16f |  | `envois` |
| `faite_le` | `applied_at` | 16f |  | `migrations` ; dans `migrer`, base neuve ou ancienne |

### Contraintes, index et séquences

Renommés par la migration 9 (`serveur/base.go`). Noms vérifiés sur PostgreSQL 18, base neuve et base migrée (`TestMigrationFromV8`).

- Les conditions des `CHECK` et des index partiels suivent seules les colonnes renommées.
- PostgreSQL 18 nomme aussi les `NOT NULL` (`accounts_gw2_id_not_null`) : même règle, table puis colonne, par une boucle sur `pg_constraint`.
- Un index garde sa propre copie du nom de ses colonnes, qui ne suit pas la table : une boucle sur `pg_index` les renomme aussi.
- `migrations` est créée par `migrer` avant toute migration, avec `applied_at` ; la migration 9 ne renomme `faite_le` que s'il existe.

<!-- names: constraint -->

| Ancien | Nouveau | Lot | Fichiers | Note |
|---|---|---|---|---|
| `comptes_pkey` | `accounts_pkey` | 16f |  |  |
| `jetons_pkey` | `tokens_pkey` | 16f |  |  |
| `defis_pkey` | `challenges_pkey` | 16f |  |  |
| `codes_pkey` | `pairing_codes_pkey` | 16f |  |  |
| `combats_pkey` | `fights_pkey` | 16f |  |  |
| `joueurs_pkey` | `players_pkey` | 16f |  |  |
| `compte_guildes_pkey` | `account_guilds_pkey` | 16f |  |  |
| `liens_pkey` | `email_links_pkey` | 16f |  |  |
| `envois_pkey` | `uploads_pkey` | 16f |  |  |
| `comptes_gw2_id_key` | `accounts_gw2_id_key` | 16f |  |  |
| `comptes_nom_key` | `accounts_name_key` | 16f |  |  |
| `comptes_courriel_key` | `accounts_email_key` | 16f |  |  |
| `jetons_empreinte_key` | `tokens_secret_hash_key` | 16f |  |  |
| `liens_empreinte_key` | `email_links_secret_hash_key` | 16f |  |  |
| `jetons_compte_id_fkey` | `tokens_account_id_fkey` | 16f |  |  |
| `codes_jeton_id_fkey` | `pairing_codes_token_id_fkey` | 16f |  |  |
| `joueurs_combat_id_fkey` | `players_fight_id_fkey` | 16f |  |  |
| `logs_jeton_id_fkey` | `logs_token_id_fkey` | 16f |  |  |
| `logs_combat_id_fkey` | `logs_fight_id_fkey` | 16f |  |  |
| `compte_guildes_compte_id_fkey` | `account_guilds_account_id_fkey` | 16f |  |  |
| `liens_compte_id_fkey` | `email_links_account_id_fkey` | 16f |  |  |
| `envois_log_id_fkey` | `uploads_log_id_fkey` | 16f |  |  |
| `envois_compte_id_fkey` | `uploads_account_id_fkey` | 16f |  |  |
| `comptes_check` | `accounts_email_password_check` | 16f |  | `courriel` et `preuve` ensemble |
| `comptes_check1` | `accounts_vault_check` | 16f |  | pas de coffre sans adresse |
| `comptes_check2` | `accounts_initial_password_check` | 16f |  | mot de passe initial |
| `jetons_check` | `tokens_account_check` | 16f |  | compte et échéance, sauf `admin` |
| `combats_resultat_check` | `fights_result_check` | 16f |  |  |
| `jetons_compte` | `tokens_account` | 16f |  | index |
| `combats_debut` | `fights_started_at` | 16f |  | index |
| `combats_boss` | `fights_boss` | 16f |  | index |
| `joueurs_combat` | `players_fight` | 16f |  | index |
| `logs_combat` | `logs_fight` | 16f |  | index |
| `envois_sans_guilde` | `uploads_unassigned` | 16f |  | index |
| `comptes_id_seq` | `accounts_id_seq` | 16f |  | séquence d'identité |
| `jetons_id_seq` | `tokens_id_seq` | 16f |  | séquence d'identité |
| `combats_id_seq` | `fights_id_seq` | 16f |  | séquence d'identité |
| `joueurs_id_seq` | `players_id_seq` | 16f |  | séquence d'identité |
| `jetons_genre_check` | `tokens_kind_check` | 16f |  |  |
| `liens_but_check` | `email_links_purpose_check` | 16f |  |  |
| `logs_etat_check` | `logs_status_check` | 16f |  |  |
| `logs_file` | `logs_queue` | 16f |  | index |

## Fichiers

### Fichiers de chaque lot

Nouveau nom vide : le fichier garde son nom, mais son contenu est traité par ce lot. Les fichiers de `src/pages/` font les adresses et gardent leur nom.

<!-- names: file -->

| Ancien | Nouveau | Lot | Fichiers | Note |
|---|---|---|---|---|
| `serveur/main.go` |  | 16g |  |  |
| `serveur/config.go` |  | 16g |  |  |
| `serveur/base.go` | `serveur/database.go` | 16g |  |  |
| `serveur/api.go` |  | 16g |  |  |
| `serveur/error_codes_test.go` |  | 16g |  | cite `refus`, `erreurCode`, `echec` et `repondre` : à renommer avec eux |
| `serveur/jetons.go` | `serveur/tokens.go` | 16g |  |  |
| `serveur/acces.go` | `serveur/access.go` | 16g |  |  |
| `serveur/debit.go` | `serveur/rate_limit.go` | 16g |  |  |
| `serveur/gw2.go` |  | 16g |  |  |
| `serveur/comptes.go` | `serveur/accounts.go` | 16h |  |  |
| `serveur/profil.go` | `serveur/profile.go` | 16h |  |  |
| `serveur/preuve.go` | `serveur/proof.go` | 16h |  |  |
| `serveur/courriel.go` | `serveur/mail.go` | 16h |  |  |
| `serveur/initial_account.go` |  | 16h |  |  |
| `serveur/combats.go` | `serveur/fights.go` | 16i |  |  |
| `serveur/details.go` |  | 16i |  |  |
| `serveur/resume.go` | `serveur/summary.go` | 16i |  |  |
| `serveur/classement.go` | `serveur/assignments.go` | 16i |  |  |
| `serveur/file.go` | `serveur/queue.go` | 16i |  |  |
| `serveur/evtc/evtc.go` |  | 16i |  |  |
| `serveur/comptes_test.go` | `serveur/accounts_test.go` | 16j |  |  |
| `serveur/profil_test.go` | `serveur/profile_test.go` | 16j |  |  |
| `serveur/serveur_test.go` | `serveur/server_test.go` | 16j |  |  |
| `serveur/details_test.go` |  | 16j |  |  |
| `serveur/initial_account_test.go` |  | 16j |  |  |
| `src/lib/historique.js` | `src/lib/history.js` | 16k |  |  |
| `src/lib/compte.js` | `src/lib/account.js` | 16k |  |  |
| `src/lib/compte-navigateur.js` | `src/lib/browser-account.js` | 16k |  |  |
| `src/lib/chiffrement.js` | `src/lib/encryption.js` | 16k |  |  |
| `src/lib/guildes.js` | `src/lib/guilds.js` | 16k |  |  |
| `src/lib/barre-visible.js` | `src/lib/visible-bar.js` | 16k |  |  |
| `src/lib/mise-en-page.js` | `src/lib/page-layout.js` | 16k |  |  |
| `src/lib/panneaux.js` | `src/lib/panels.js` | 16k |  |  |
| `src/config.js` |  | 16k |  |  |
| `src/fonctions.js` | `src/features.js` | 16k |  |  |
| `tests/chiffrement.test.mjs` | `tests/encryption.test.mjs` | 16k |  |  |
| `tests/compte.test.mjs` | `tests/account.test.mjs` | 16k |  |  |
| `tests/guildes.test.mjs` | `tests/guilds.test.mjs` | 16k |  |  |
| `tests/historique.test.mjs` | `tests/history.test.mjs` | 16k |  |  |
| `tests/session.test.mjs` |  | 16k |  |  |
| `tests/serveur-simule.mjs` | `tests/fake-server.mjs` | 16k |  |  |
| `src/lib/combats.js` | `src/lib/fights.js` | 16l |  |  |
| `src/lib/rendu-combat.js` | `src/lib/fight-view.js` | 16l |  |  |
| `src/lib/dimensions.js` |  | 16l |  |  |
| `src/lib/marques.js` | `src/lib/marks.js` | 16l |  |  |
| `src/lib/guides.js` |  | 16l |  |  |
| `src/lib/donnees.js` | `src/lib/guide-data.js` | 16l |  |  |
| `src/lib/illustrations.js` |  | 16l |  |  |
| `src/lib/recherche.js` | `src/lib/search.js` | 16l |  |  |
| `src/data/maitrises.json` | `src/data/masteries.json` | 16l |  |  |
| `scripts/maitrises.mjs` |  | 16l |  |  |
| `tests/combats.test.mjs` | `tests/fights.test.mjs` | 16l |  |  |
| `src/styles/combats.css` | `src/styles/fights.css` | 16m |  |  |
| `src/styles/impression.css` | `src/styles/print.css` | 16m |  |  |
| `src/styles/site.css` |  | 16m |  |  |
| `src/styles/theme.css` |  | 16m |  |  |
| `src/components/Avancement.astro` | `src/components/Progress.astro` | 16n |  |  |
| `src/components/ChampMotDePasse.astro` | `src/components/PasswordField.astro` | 16n |  |  |
| `src/components/Compte.astro` | `src/components/Account.astro` | 16n |  |  |
| `src/components/Deconnexion.astro` | `src/components/SignOut.astro` | 16n |  |  |
| `src/components/Droits.astro` | `src/components/Copyright.astro` | 16n |  |  |
| `src/components/Illustration.astro` |  | 16n |  |  |
| `src/components/Recherche.astro` | `src/components/Search.astro` | 16n |  |  |
| `src/components/ResumeSucces.astro` | `src/components/AchievementSummary.astro` | 16n |  |  |
| `src/layouts/Base.astro` |  | 16n |  |  |
| `src/pages/index.astro` |  | 16n |  |  |
| `src/pages/404.astro` |  | 16n |  |  |
| `src/pages/credits.astro` |  | 16n |  |  |
| `src/pages/recherche.json.js` |  | 16n |  |  |
| `src/pages/compte/index.astro` |  | 16n |  |  |
| `src/pages/historique/index.astro` |  | 16n |  |  |
| `src/pages/guides/index.astro` |  | 16n |  |  |
| `src/pages/guides/[...chemin].astro` |  | 16n |  |  |
| `src/pages/fichiers/[...chemin].js` |  | 16n |  |  |
| `src/pages/illustrations/[...chemin].js` |  | 16n |  |  |
| `astro.config.mjs` |  | 16n |  |  |
| `gw2_arcdps_loader/src/archive.rs` |  | 16o |  |  |
| `gw2_arcdps_loader/src/client.rs` |  | 16o |  |  |
| `gw2_arcdps_loader/src/envoi.rs` | `gw2_arcdps_loader/src/upload.rs` | 16o |  |  |
| `gw2_arcdps_loader/src/etat.rs` | `gw2_arcdps_loader/src/state.rs` | 16o |  |  |
| `gw2_arcdps_loader/src/journal.rs` | `gw2_arcdps_loader/src/logger.rs` | 16o |  |  |
| `gw2_arcdps_loader/src/veille.rs` | `gw2_arcdps_loader/src/watcher.rs` | 16o |  |  |
| `gw2_arcdps_loader/src/tests.rs` |  | 16o |  |  |
| `gw2_arcdps_loader/src/main.rs` |  | 16p |  |  |
| `gw2_arcdps_loader/src/association.rs` | `gw2_arcdps_loader/src/pairing.rs` | 16p |  |  |
| `gw2_arcdps_loader/src/porte.rs` | `gw2_arcdps_loader/src/local_port.rs` | 16p |  |  |
| `gw2_arcdps_loader/src/tube.rs` | `gw2_arcdps_loader/src/pipe.rs` | 16p |  |  |
| `gw2_arcdps_loader/src/fenetre.rs` | `gw2_arcdps_loader/src/window.rs` | 16q |  |  |
| `gw2_arcdps_loader/src/dessin.rs` | `gw2_arcdps_loader/src/drawing.rs` | 16q |  |  |
| `gw2_arcdps_loader/src/icone/mod.rs` | `gw2_arcdps_loader/src/tray/mod.rs` | 16q |  |  |
| `gw2_arcdps_loader/src/icone/linux.rs` | `gw2_arcdps_loader/src/tray/linux.rs` | 16q |  |  |
| `gw2_arcdps_loader/src/icone/windows.rs` | `gw2_arcdps_loader/src/tray/windows.rs` | 16q |  |  |
| `gw2_arcdps_loader/src/systeme/mod.rs` | `gw2_arcdps_loader/src/system/mod.rs` | 16q |  |  |
| `gw2_arcdps_loader/src/systeme/linux.rs` | `gw2_arcdps_loader/src/system/linux.rs` | 16q |  |  |
| `gw2_arcdps_loader/src/systeme/windows.rs` | `gw2_arcdps_loader/src/system/windows.rs` | 16q |  |  |
| `gw2_arcdps_loader/build.rs` |  | 16q |  |  |
| `serveur/` | `server/` | 16r |  | dossier entier ; `serveur/donnees/` contient de vrais logs |
| `serveur/bout-en-bout.sh` | `serveur/end-to-end.sh` | 16r |  |  |
| `serveur/local.sh` |  | 16r |  |  |
| `serveur/Containerfile` |  | 16r |  |  |
| `gw2_arcdps_loader/construire.sh` | `gw2_arcdps_loader/build.sh` | 16r |  |  |
| `gw2_arcdps_loader/Containerfile` |  | 16r |  |  |
| `gw2_arcdps_loader/deny.toml` |  | 16r |  |  |
| `scripts/captures.mjs` | `scripts/screenshots.mjs` | 16r |  |  |
| `scripts/recuperer-guides.sh` | `scripts/fetch-guides.sh` | 16r |  |  |
| `scripts/verifier.mjs` | `scripts/check-site.mjs` | 16r |  |  |
| `scripts/verifier-succes.mjs` | `scripts/check-achievements.mjs` | 16r |  |  |

`scripts/maitrises.mjs` devient `scripts/masteries.mjs` au lot 16r seulement : les commandes ne changent pas avant.

## Commandes, options et réglages gardés sur un ordinateur

### Commandes et options

<!-- names: option -->

| Ancien | Nouveau | Lot | Fichiers | Note |
|---|---|---|---|---|
| `servir` | `serve` | 16g | `serveur/` | `Containerfile`, `CMD` |
| `jeton lister` | `token list` | 16g | `serveur/` |  |
| `jeton revoquer` | `token revoke` | 16g | `serveur/` |  |
| `log relancer-echecs` | `log retry-failed` | 16g | `serveur/` |  |
| `compte detacher` | `account detach` | 16g | `serveur/` |  |
| `compte bloquer` | `account block` | 16g | `serveur/` |  |
| `compte debloquer` | `account unblock` | 16g | `serveur/` |  |
| `compte bloques` | `account blocks` | 16g | `serveur/` |  |
| `--discret` | `--background` | 16p | `gw2_arcdps_loader/src/` | ancienne option encore acceptée |
| `--fenetre` | `--window` | 16p | `gw2_arcdps_loader/src/` | entre deux processus du même programme |
| `--largeurs` | `--widths` | 16r | `scripts/captures.mjs` |  |
| `--hauteur` | `--height` | 16r | `scripts/captures.mjs` |  |
| `--avant` | `--before` | 16r | `scripts/captures.mjs` |  |
| `--evaluer` | `--eval` | 16r | `scripts/captures.mjs` |  |
| `--sans-image` | `--no-image` | 16r | `scripts/captures.mjs` |  |

Au lot 16g, `serveur/local.sh` transmet `token | log | account` au lieu de `jeton | log | compte`. Au lot 16r, ses verbes : `construire` → `build`, `tester` → `test`, `lancer` → `start`, `arreter` → `stop`, `journal` → `logs` ; `psql` reste. Ceux de `construire.sh` : `tester` → `test`, `auditer` → `audit`. Dans `package.json` : `captures` → `screenshots`, `maitrises` → `masteries`, `verifier-succes` → `check-achievements`.

### Stockage du navigateur et fichiers du PC

L'ancienne valeur est lue une fois, réécrite sous le nouveau nom, puis effacée.

<!-- names: storage -->

| Ancien | Nouveau | Lot | Fichiers | Note |
|---|---|---|---|---|
| `gw2-compte` | `gw2-account` | 16k | `src/` | clé API ; champs ci-dessous |
| `gw2-succes` | `gw2-achievements` | 16k | `src/` |  |
| `gw2-historique` | `gw2-history` | 16k | `src/` | session |
| `historique-sections` | `history-sections` | 16k | `src/` |  |
| `hote-iframe` | `iframe-host` | 16k | `src/` | `sessionStorage`, dans `Base.astro` ; aucune reprise |
| `etat.json` | `state.json` | 16o | `gw2_arcdps_loader/src/` |  |
| `etat.abime.json` | `state.corrupt.json` | 16o | `gw2_arcdps_loader/src/` |  |
| `journal.txt` | `log.txt` | 16o | `gw2_arcdps_loader/src/` | aucune reprise : l'ancien est effacé |

Aussi au lot 16o, sans contrôle automatique : fichier `jeton` → `token` (contenu identique, protégé par Windows) et fichier signal `ouvrir` → `open` (sans reprise).

| Où | Ancien → nouveau |
|---|---|
| `gw2-compte` | `cle` → `key`, `nom` → `accountName`, `coffre` → `vault`, `echec` → `failedAt`, `code` reste |
| `gw2-succes` | `date` reste, `nom` → `accountName`, `faits` → `done`, `encours` → `inProgress` |
| `gw2-historique` | champs de la session, renommés **dès 16d** avec le contrat ; `api` et `id` restent |
| `historique-sections` | liste des sections repliées, qui sont aussi leurs ancres : `degats` → `damage`, `boons-recus` → `boons-received`, `boons-donnes` → `boons-given` ; `defiance` et `positions` restent |
| `etat.json` | `serveur` → `server`, `compte` → `account_name`, `expire` → `expires_at`, `dossier` → `folder`, `pause` → `paused`, `fermeture_expliquee` → `close_explained`, `logs` reste |
| `etat.json`, créés au lot 27b en anglais | `server_wait` (`until`, `code`) et `blocked` restent |
| `etat.json`, chaque log | `taille` → `size`, `modif` → `modified_at`, `etat` → `step`, `suivi` → `status`, `erreur` → `error`, `essais` → `attempts`, `reprise` → `retry_at`, `maj` → `updated_at` ; `sha256` et `id` restent |
| `etat.json`, valeurs d'`etat` | `ignore` → `ignored`, `attente` → `waiting`, `envoye` → `sent`, `refuse` → `rejected` |
| `etat.json`, valeurs de `suivi` | voir « Valeurs » ; nouvelles valeurs dès 16e, anciennes relues |

Lecture des anciens noms : `#[serde(alias = "…")]` sur chaque champ et chaque valeur. **Piège** : l'ancien champ `etat` et le nouveau `status` ne désignent pas la même chose ; `step` prend l'alias `etat`, `status` prend l'alias `suivi`.

Tube entre les deux processus du programme (`tube.rs`, lot 16p) : même version des deux côtés, donc renommage libre, sans reprise.

## Site

### Classes et variables CSS

Contrôle limité à `src/`. Les classes venues des guides (`niveau1`…) sont posées par notre code, pas par `gw2_guides`.

<!-- names: css -->

| Ancien | Nouveau | Lot | Fichiers | Note |
|---|---|---|---|---|
| `acteur` | `actor` | 16m |  |  |
| `actif` | `active` | 16m |  |  |
| `a-droite` | `align-right` | 16m |  |  |
| `affiche` | `poster` | 16m |  |  |
| `affiche-texte` | `poster-text` | 16m |  |  |
| `aile` | `wing` | 16m |  |  |
| `ailes` | `wings` | 16m |  |  |
| `alerte` | `alert` | 16m |  |  |
| `anneau` | `ring` | 16m |  |  |
| `annexe` | `appendix` | 16m |  |  |
| `appareils` | `devices` | 16m |  |  |
| `ariane` | `breadcrumb` | 16m |  |  |
| `avancement` | `progress` | 16m |  |  |
| `a-venir` | `upcoming` | 16m |  |  |
| `avertissement` | `warning` | 16m |  |  |
| `barre` | `bar` | 16m |  |  |
| `bouton` | `button` | 16m |  |  |
| `bouton-icone` | `icon-button` | 16m |  |  |
| `champ` | `field` | 16m |  |  |
| `choisi` | `selected` | 16m |  |  |
| `choix` | `choices` | 16m |  |  |
| `cibles` | `targets` | 16m |  |  |
| `cibles-panneau` | `targets-panel` | 16m |  |  |
| `cibles-raccourcis` | `targets-shortcuts` | 16m |  |  |
| `cibles-titre` | `targets-title` | 16m |  |  |
| `colonne` | `column` | 16m |  |  |
| `combat-carte` | `fight-card` | 16m |  |  |
| `combat-contenu` | `fight-content` | 16m |  |  |
| `combat-liens` | `fight-links` | 16m |  |  |
| `combats` | `fights` | 16m |  |  |
| `commandes` | `controls` | 16m |  |  |
| `compte` | `account` | 16m |  |  |
| `compte-boutons` | `account-buttons` | 16m |  |  |
| `compte-lien` | `account-link` | 16m |  |  |
| `compte-message` | `account-message` | 16m |  |  |
| `compte-panneau` | `account-panel` | 16m |  |  |
| `compte-saisie` | `account-form` | 16m |  |  |
| `contenu` | `content` | 16m |  |  |
| `corps` | `body` | 16m |  |  |
| `couverture` | `cover` | 16m |  |  |
| `couverture-fond` | `cover-background` | 16m |  |  |
| `couverture-texte` | `cover-text` | 16m |  |  |
| `creux` | `hollow` | 16m |  |  |
| `croix` | `cross` | 16m |  |  |
| `croix-bord` | `cross-outline` | 16m |  |  |
| `date-maj` | `updated-on` | 16m |  |  |
| `deconnexion` | `sign-out` | 16m |  |  |
| `discret` | `muted` | 16m |  |  |
| `encours` | `in-progress` | 16m |  |  |
| `ennemi` | `enemy` | 16m |  |  |
| `erreur` | `error` | 16m |  |  |
| `etat-succes` | `achievement-state` | 16m |  |  |
| `etiquettes` | `tags` | 16m |  |  |
| `fait` | `done` | 16m |  |  |
| `fiche` | `guide` | 16m |  |  |
| `filtre` | `filter` | 16m |  |  |
| `fleche` | `arrow` | 16m |  |  |
| `fusion` | `merged` | 16m |  |  |
| `grande` | `large` | 16m |  |  |
| `grille` | `grid` | 16m |  |  |
| `histogramme` | `histogram` | 16m |  |  |
| `icone-succes` | `achievement-icon` | 16m |  |  |
| `image-et-texte` | `image-and-text` | 16m |  |  |
| `instant-temps` | `instant-time` | 16m |  |  |
| `inverse` | `reversed` | 16m |  |  |
| `invisible` | `visually-hidden` | 16m |  |  |
| `jalons` | `milestones` | 16m |  |  |
| `joueur` | `player` | 16m |  | classe sans style, sur un acteur du plan |
| `jour` | `day` | 16m |  |  |
| `large` | `wide` | 16m |  |  |
| `lire` | `play` | 16m |  |  |
| `loupe` | `magnifier` | 16m |  |  |
| `mecanique` | `mechanic` | 16m |  |  |
| `mecaniques` | `mechanics` | 16m |  |  |
| `mesure-instant` | `metric-instant` | 16m |  |  |
| `mesure-joueur` | `metric-player` | 16m |  |  |
| `mesures` | `metrics` | 16m |  |  |
| `mesures-legende` | `metrics-caption` | 16m |  |  |
| `mesure-temps` | `metric-time` | 16m |  |  |
| `mesure-total` | `metric-total` | 16m |  |  |
| `mot` | `word` | 16m |  |  |
| `niveau1` | `level1` | 16m |  |  |
| `niveau2` | `level2` | 16m |  |  |
| `nom` | `name` | 16m |  |  |
| `nom-anglais` | `english-name` | 16m |  |  |
| `non` | `no` | 16m |  |  |
| `nue` | `bare` | 16m |  |  |
| `outils` | `tools` | 16m |  |  |
| `paires` | `pairs` | 16m |  |  |
| `photo-et-tableau` | `photo-and-table` | 16m |  |  |
| `picto` | `icon` | 16m |  |  |
| `plan` | `map` | 16m |  |  |
| `plan-legende` | `map-legend` | 16m |  |  |
| `plein` | `solid` | 16m |  |  |
| `possibilites` | `features` | 16m |  |  |
| `recherche` | `search` | 16m |  |  |
| `recherche-etat` | `search-status` | 16m |  |  |
| `recherche-image` | `search-image` | 16m |  |  |
| `recherche-page` | `search-page` | 16m |  |  |
| `recherche-panneau` | `search-panel` | 16m |  |  |
| `recherche-section` | `search-section` | 16m |  |  |
| `recherche-sous` | `search-subtitle` | 16m |  |  |
| `recherche-titre` | `search-title` | 16m |  |  |
| `repere-joueur` | `player-marker` | 16m |  |  |
| `repere-ligne` | `marker-line` | 16m |  |  |
| `resultat` | `result` | 16m |  |  |
| `resume-succes` | `achievement-summary` | 16m |  |  |
| `rien` | `none` | 16m |  |  |
| `sans-image` | `no-image` | 16m |  |  |
| `seul` | `single` | 16m |  |  |
| `signe` | `sign` | 16m |  |  |
| `site-entete` | `site-header` | 16m |  |  |
| `site-nom` | `site-name` | 16m |  |  |
| `sommaire` | `toc` | 16m |  |  |
| `suivi` | `tracked` | 16m |  |  |
| `suivis` | `tracked-list` | 16m |  |  |
| `tableau` | `table` | 16m |  |  |
| `tableau-boons` | `boon-table` | 16m |  |  |
| `titre-boon` | `boon-title` | 16m |  |  |
| `trait` | `stroke` | 16m |  |  |
| `trajet` | `path` | 16m |  |  |
| `vide` | `empty` | 16m |  |  |
| `vies` | `health-bars` | 16m |  |  |
| `--barre` | `--bar` | 16m |  |  |
| `--rouge` | `--red` | 16m |  |  |

### Identifiants HTML et attributs

Ancres publiques gardées : `#cle-api`, `#profil`, `#appareils`, `#import`, `#possibilites`, `#protection`, `#a-classer`, `#connexion`, `#oubli`, et les ancres des guides.

<!-- names: css -->

| Ancien | Nouveau | Lot | Fichiers | Note |
|---|---|---|---|---|
| `carte-lien` | `link-card` | 16m |  |  |
| `classer-listes` | `assign-lists` | 16m |  |  |
| `classer-reste` | `assign-remaining` | 16m |  |  |
| `coffre-mdp` | `vault-password` | 16m |  |  |
| `connexion-courriel` | `sign-in-email` | 16m |  |  |
| `connexion-mdp` | `sign-in-password` | 16m |  |  |
| `h-classer` | `h-assign` | 16m |  |  |
| `h-compte` | `h-account` | 16m |  |  |
| `h-connecte` | `h-signed-in` | 16m |  |  |
| `h-contenu` | `h-content` | 16m |  |  |
| `h-deconnecte` | `h-signed-out` | 16m |  |  |
| `h-fin` | `h-end` | 16m |  |  |
| `h-titre` | `h-title` | 16m |  |  |
| `historique` | `history` | 16m |  |  |
| `lien-detail` | `link-detail` | 16m |  |  |
| `lien-mdp` | `link-password` | 16m |  |  |
| `lien-mdp2` | `link-password2` | 16m |  |  |
| `lien-perte` | `link-loss` | 16m |  |  |
| `lien-programme` | `program-link` | 16m |  |  |
| `lien-titre` | `link-title` | 16m |  |  |
| `liste-appareils` | `device-list` | 16m |  |  |
| `mdp-ancien` | `old-password` | 16m |  |  |
| `mdp-nouveau` | `new-password` | 16m |  |  |
| `mdp-nouveau2` | `new-password2` | 16m |  |  |
| `oubli-aide` | `forgotten-help` | 16m |  |  |
| `oubli-courriel` | `forgotten-email` | 16m |  |  |
| `page-cle` | `page-key` | 16m |  |  |
| `page-cle-aide` | `page-key-help` | 16m |  |  |
| `page-compte` | `page-account` | 16m |  |  |
| `mdp-nouveau-aide` | `new-password-help` | 16m |  | composé : `identifiant-help` |
| `coffre-mdp-aide` | `vault-password-help` | 16m |  | composé : `identifiant-help` |
| `lien-mdp-aide` | `link-password-help` | 16m |  | composé : `identifiant-help` |
| `profil-courriel` | `profile-email` | 16m |  |  |
| `profil-courriel-aide` | `profile-email-help` | 16m |  |  |
| `site-adresse` | `site-address` | 16m |  |  |
| `site-cle` | `site-key` | 16m |  |  |
| `site-cle-aide` | `site-key-help` | 16m |  |  |
| `site-compte` | `site-account` | 16m |  |  |
| `site-compte-choix` | `site-account-choices` | 16m |  |  |
| `site-compte-connecte` | `site-account-signed-in` | 16m |  |  |
| `site-compte-date` | `site-account-date` | 16m |  |  |
| `site-compte-form` | `site-account-form` | 16m |  |  |
| `site-compte-message` | `site-account-message` | 16m |  |  |
| `site-compte-panneau` | `site-account-panel` | 16m |  |  |
| `site-compte-session` | `site-account-session` | 16m |  |  |
| `site-etat` | `site-status` | 16m |  |  |
| `site-imprimer` | `site-print` | 16m |  |  |
| `site-liste` | `site-list` | 16m |  |  |
| `site-panneau` | `site-panel` | 16m |  |  |
| `site-resume` | `site-summary` | 16m |  |  |
| `suppression-mdp` | `deletion-password` | 16m |  |  |
| `data-avancement` | `data-progress` | 16m |  |  |
| `data-deconnexion` | `data-sign-out` | 16m |  |  |
| `data-etat` | `data-state` | 16m |  |  |
| `data-icone` | `data-icon` | 16m |  |  |
| `data-lecture` | `data-playing` | 16m |  |  |
| `data-lien` | `data-link` | 16m |  |  |
| `data-liste` | `data-list` | 16m |  |  |
| `data-montrer` | `data-reveal` | 16m |  |  |
| `data-nom` | `data-name` | 16m |  |  |
| `data-reperes` | `data-markers` | 16m |  |  |
| `data-si` | `data-if` | 16m |  |  |
| `data-succes` | `data-achievements` | 16m |  |  |
| `data-texte` | `data-text` | 16m |  |  |

`dataset.x` suit l'attribut. Valeurs de ces attributs, au lot 16n, avec les tables `textes`, `etats`, `formulaires` et `actions` de la page du compte :

- `data-if` : `cle` → `key`, `changer` → `changing`, `coffre` → `vault`, `lien-autre` → `other-link`, `mdp` → `password`, `a-classer` → `unassigned`, `profil` → `profile`, `ranger` → `store`, `retirer` → `remove`, `saisie` → `entry` ; `already-verified` reste.
- `data-action` : `actualiser` → `refresh`, `associer` → `pair`, `changer` → `change`, `garder` → `keep`, `oubli` → `forgotten`, `remplacer` → `replace`, `cocher` → `check`, `revoquer` → `revoke`.
- `data-form` : `cle` → `key`, `connexion` → `sign-in`, `courriel` → `email`, `lien` → `link`, `lieu` → `place`, `mdp` → `password`, `oubli` → `forgotten`, `suppression` → `deletion`, `classer` → `assign`.
- `data-text`, `data-link` : `compte` → `account`, `courriel` → `email`, `fin` → `end`, `guildes` → `guilds`, `lieu` → `place`, `nom` → `name`. `data-sign-out` : `annuler` → `cancel`, `confirmer` → `confirm`, `demander` → `ask`. `name="…"` des champs : `cle` → `key`, `courriel` → `email`, `lieu` → `place`.
- Évènements de la page (16n) : `cle-recue` → `key-received`, `lien-recu` → `link-received`, dans `Base.astro`, `Compte.astro` et `compte/index.astro`. `#cle=` et `#lien=` restent.
- Ajouts du 16n : état de succès `inconnu` → `unknown` (valeur et classe, `src/lib/account.js`) ; valeurs du choix « Où la garder ? » `navigateur` → `browser`, `serveur` → `server` ; `propose` → `proposed`, `actuel` → `current` (`data-name` du panneau) ; `guilde` → `guild` (champ de formulaire) ; identifiants composés `classer-guilde-N` → `assign-guild-N`, `site-choix-N` → `site-choice-N` ; emplacement Astro `ariane` → `breadcrumb` ; propriétés `nouveau` → `isNew` (`new` est réservé), `reutilisation` → `reuse`, `mot` → `word`, `succes` → `achievements`.
- `/recherche.json` (16n) : clés d'une lettre `f t u e p i s a x`, gardées ; valeurs de `f`, noms des fonctions du site : gardées, ce sont des segments d'adresse.

## Noms internes

### Principaux noms

Noms dont la traduction mot à mot tromperait ou se heurterait à une autre. Les autres suivent « Mots des noms internes ».

<!-- names: identifier -->

| Ancien | Nouveau | Lot | Fichiers | Note |
|---|---|---|---|---|
| `Base` | `Database` | 16g |  |  |
| `ouvrirBase` | `openDatabase` | 16g |  |  |
| `migrer` | `migrate` | 16g |  |  |
| `enAttente` | `statusPending` | 16g |  |  |
| `enCours` | `statusProcessing` | 16g |  |  |
| `termine` | `statusDone` | 16g |  |  |
| `echec` | `fail` | 16g |  |  |
| `empreinte` | `hashSecret` | 16g |  |  |
| `secret` | `newSecret` | 16g |  |  |
| `dateOuNul` | `formatDateOrNil` | 16g |  |  |
| `ranger` | `moveIntoPlace` | 16g |  |  |
| `absolu` | `absolutePath` | 16g |  |  |
| `nouvelleAPI` | `newAPI` | 16g |  |  |
| `repondre` | `writeJSON` | 16g |  |  |
| `erreur` | `writeError` | 16g |  |  |
| `erreurCode` | `writeErrorCode` | 16g |  |  |
| `refus` | `refusal` | 16g |  |  |
| `errJeton` | `errInvalidToken` | 16g |  |  |
| `interne` | `internalError` | 16g |  |  |
| `reponse` | `statusRecorder` | 16g |  |  |
| `commun` | `withCommonHeaders` | 16g |  |  |
| `cleJeton` | `tokenContextKey` | 16g |  |  |
| `jetonDe` | `tokenFrom` | 16g |  |  |
| `protege` | `requireScope` | 16g |  |  |
| `sante` | `health` | 16g |  |  |
| `envoyer` | `receiveLog` | 16g |  |  |
| `dejaRecu` | `alreadyReceived` | 16g |  |  |
| `identifiant` | `pathID` | 16g |  |  |
| `lister` | `queryAll` | 16g |  |  |
| `filtres` | `parseFilters` | 16g |  |  |
| `Jeton` | `Token` | 16g |  |  |
| `duSite` | `isSiteSession` | 16g |  |  |
| `permet` | `allows` | 16g |  |  |
| `executeur` | `queryRower` | 16g |  |  |
| `creerJeton` | `createToken` | 16g |  |  |
| `jetonActif` | `activeToken` | 16g |  |  |
| `verifierJeton` | `checkToken` | 16g |  |  |
| `revoquerJeton` | `revokeToken` | 16g |  |  |
| `envoi` | `scopeUpload` | 16g |  |  |
| `gestion` | `scopeManage` | 16g |  |  |
| `guildeDuLog` | `guildOfLog` | 16g |  |  |
| `etiqueter` | `assignGuilds` | 16g |  |  |
| `noterEnvoi` | `recordUpload` | 16g |  |  |
| `guildesDe` | `guildsOf` | 16g |  |  |
| `guildesLisibles` | `readableGuilds` | 16g |  |  |
| `peutEnvoyer` | `mayUpload` | 16g |  |  |
| `enregistrerGuildes` | `saveGuilds` | 16g |  |  |
| `limites` | `rateLimiter` | 16g |  |  |
| `prendre` | `take` | 16g |  |  |
| `permis` | `allowRate` | 16g |  |  |
| `limite` | `rateLimited` | 16g |  |  |
| `adresseClient` | `clientAddress` | 16g |  |  |
| `clientGW2` | `gw2Client` | 16g |  |  |
| `compteGW2` | `gw2Account` | 16g |  |  |
| `executer` | `run` | 16g |  |  |
| `servir` | `serve` | 16g |  |  |
| `aide` | `usage` | 16g |  |  |
| `compte` | `accountRow` | 16h |  |  |
| `verrouiller` | `lockAccount` | 16h |  |  |
| `avecCompte` | `withAccount` | 16h |  |  |
| `sessionOuverte` | `sessionResponse` | 16h |  |  |
| `fermerSessions` | `closeSessions` | 16h |  |  |
| `detacher` | `detachAccount` | 16h |  |  |
| `detacherNom` | `detachByName` | 16h |  |  |
| `demanderCompte` | `requestAccount` | 16h |  |  |
| `oublier` | `requestPasswordReset` | 16h |  |  |
| `lien` | `emailLinkURL` | 16h |  |  |
| `creerLien` | `createEmailLink` | 16h |  |  |
| `expedier` | `sendInBackground` | 16h |  |  |
| `apercuLien` | `previewEmailLink` | 16h |  |  |
| `confirmer` | `confirmEmailLink` | 16h |  |  |
| `entrer` | `signIn` | 16h |  |  |
| `apresPreuve` | `afterPasswordProof` | 16h |  |  |
| `prouver` | `proveAccount` | 16h |  |  |
| `jetonAffiche` | `tokenView` | 16h |  |  |
| `associer` | `createPairingCode` | 16h |  |  |
| `apercu` | `previewPairing` | 16h |  |  |
| `echanger` | `exchangePairingCode` | 16h |  |  |
| `lirePreuve` | `decodeProof` | 16h |  |  |
| `exigerPreuve` | `requireProof` | 16h |  |  |
| `preuves` | `proofHasher` | 16h |  |  |
| `empreindre` | `hashProof` | 16h |  |  |
| `facteur` | `mailer` | 16h |  |  |
| `confier` | `enqueue` | 16h |  |  |
| `remettre` | `deliver` | 16h |  |  |
| `composer` | `compose` | 16h |  |  |
| `message` | `mailMessage` | 16h |  |  |
| `errIdentifiants` | `errInvalidCredentials` | 16h |  |  |
| `errLien` | `errInvalidLink` | 16h |  |  |
| `errDejaVerifie` | `errAlreadyVerified` | 16h |  |  |
| `errAutreCompte` | `errDifferentAccount` | 16h |  |  |
| `errCourrielPris` | `errEmailTaken` | 16h |  |  |
| `errCoffreVide` | `errVaultEmpty` | 16h |  |  |
| `errFerme` | `errEmailDisabled` | 16h |  |  |
| `creation` | `signupPurpose` | 16h |  |  |
| `reinitialisation` | `passwordResetPurpose` | 16h |  |  |
| `dureeCreation` | `signupDuration` | 16h |  |  |
| `dureeReinit` | `passwordResetDuration` | 16h |  |  |
| `dureeDefi` | `challengeDuration` | 16h |  |  |
| `dureeCode` | `pairingCodeDuration` | 16h |  |  |
| `formatCourriel` | `emailFormat` | 16h |  |  |
| `formatCoffre` | `vaultFormat` | 16h |  |  |
| `lireCourriel` | `readEmail` | 16h |  |  |
| `messageCreation` | `signupMessage` | 16h |  |  |
| `messagePris` | `emailTakenMessage` | 16h |  |  |
| `messageOubli` | `passwordResetMessage` | 16h |  |  |
| `nomAffiche` | `displayName` | 16h |  |  |
| `codeRefuse` | `refuseCode` | 16h |  |  |
| `changerCoffre` | `changeVault` | 16h |  |  |
| `ouvert` | `enabled` | 16h |  |  |
| `envois` | `sending` | 16h |  |  |
| `attente` | `running` | 16h |  |  |
| `clair` | `plain` | 16h |  |  |
| `calculsSimultanes` | `concurrentHashes` | 16h |  |  |
| `mailsSimultanes` | `maxConcurrentSends` | 16h |  |  |
| `mailsEnAttente` | `maxPendingMails` | 16h |  |  |
| `Convertisseur` | `Converter` | 16i |  |  |
| `travail` | `job` | 16i |  |  |
| `errBailPerdu` | `errLeaseLost` | 16i |  |  |
| `Reveiller` | `Wake` | 16i |  |  |
| `Nettoyer` | `CleanUp` | 16i |  |  |
| `Tourner` | `Run` | 16i |  |  |
| `tenir` | `keepLease` | 16i |  |  |
| `traiter` | `process` | 16i |  |  |
| `convertir` | `convert` | 16i |  |  |
| `lancerEI` | `runEI` | 16i |  |  |
| `erreurDefinitive` | `permanentError` | 16i |  |  |
| `tampon` | `cappedBuffer` | 16i |  |  |
| `Resume` | `Summary` | 16i |  |  |
| `resumer` | `summarize` | 16i |  |  |
| `rattacher` | `attachToFight` | 16i |  |  |
| `aClasser` | `unassignedLog` | 16i |  |  |
| `classer` | `assign` | 16i |  |  |
| `classerSeules` | `assignSingleGuild` | 16i |  |  |
| `faiseur` | `execer` | 16i |  |  |
| `ligne` | `row` | 16i |  |  |
| `detailler` | `buildDetails` | 16i |  |  |
| `Dons` | `Given` | 16i |  |  |
| `Mesure` | `Metric` | 16i |  |  |
| `Quantite` | `Quantity` | 16i |  |  |
| `parTranche` | `perStep` | 16i |  |  |
| `pasDeTranche` | `stepFor` | 16i |  |  |
| `repartir` | `distribute` | 16i |  |  |
| `creerHistorique` | `createHistoryClient` | 16k |  |  |
| `historique` | `historyClient` | 16k |  |  |
| `creerCompte` | `createAccount` | 16k |  |  |
| `magasin` | `storage` | 16k |  |  |
| `Echec` | `Failure` | 16k |  |  |
| `expliquer` | `explain` | 16k |  |  |
| `MESSAGES_HISTORIQUE` | `HISTORY_MESSAGES` | 16k |  |  |
| `ouvrir` | `openStorage` | 16k |  |  |
| `appel` | `callApi` | 16k |  |  |
| `enBase64` | `toBase64url` | 16k |  |  |
| `deBase64` | `fromBase64url` | 16k |  |  |
| `deriver` | `deriveKeys` | 16k |  |  |
| `fermerCoffre` | `sealVault` | 16k |  |  |
| `ouvrirCoffre` | `openVault` | 16k |  |  |
| `PORT_PROGRAMME` | `PROGRAM_PORT` | 16k |  |  |
| `HISTORIQUE_API` | `HISTORY_API` | 16k |  |  |
| `HOTES_IFRAME` | `IFRAME_HOSTS` | 16k |  |  |
| `garderVisible` | `keepVisible` | 16k |  |  |
| `el` | `createNode` | 16k |  |  |
| `associerCourriel` | `requestSignup` | 16k | `src/lib/` | demande le mail qui crée le compte |
| `oublier` | `requestPasswordReset` | 16k | `src/lib/` | méthode du client ; la fonction interne devient `forgetSession` |
| `apercuLien` | `previewLink` | 16k | `src/lib/` |  |
| `autreCompte` | `isOtherAccount` | 16k | `src/lib/` |  |
| `cleGardee` | `keyKept` | 16k | `src/lib/` |  |
| `marquerCoffre` | `markVault` | 16k | `src/lib/` |  |
| `sousCle` | `subtoken` | 16k | `src/lib/` |  |
| `reprendre` | `resume` | 16k | `src/lib/` |  |
| `signaler` | `notifyChange` | 16k | `src/lib/` |  |
| `etatSucces` | `achievementState` | 16k | `src/lib/` |  |
| `adresse` | `url` | 16k | `src/lib/` | seulement dans le résultat de `pair()` |
| `degager` | `reveal` | 16k | `src/lib/` |  |
| `attente` | `timer` | 16k | `src/lib/` | `visible-bar.js` |
| `repere` | `anchor` | 16k | `src/lib/` | `visible-bar.js` |
| `stockage` | `backend` | 16k | `src/lib/` | le magasin devient `storage` |
| `deSession` | `sessionBackend` | 16k | `src/lib/` |  |
| `REPOS` | `COOLDOWN` | 16k | `src/lib/` |  |
| `rendreCombat` | `renderFight` | 16l |  |  |
| `lireAdresse` | `readUrl` | 16l |  |  |
| `ecrireAdresse` | `writeUrl` | 16l |  |  |
| `dedans` | `isWithin` | 16l |  |  |
| `etatA` | `stateAt` | 16l |  |  |
| `positionA` | `positionAt` | 16l |  |  |
| `visibleA` | `visibleAt` | 16l |  |  |
| `valeurA` | `valueAt` | 16l |  |  |
| `cadrerAuto` | `autoFrame` | 16l |  |  |
| `mini` | `thumbnail` | 16l |  |  |
| `droits` | `copyright` | 16l |  |  |
| `marques` | `marks` | 16l |  |  |
| `ecrireCourt` | `formatShort` | 16l |  |  |
| `ecrireNombre` | `formatNumber` | 16l |  |  |
| `rangerBoons` | `sortBoons` | 16l |  |  |
| `temps` | `formatTime` | 16l |  |  |
| `tranche` | `stepIndex` | 16l |  |  |
| `bornes` | `stepBounds` | 16l |  |  |
| `milieu` | `stepMiddle` | 16l |  |  |
| `vignette` | `cardImage` | 16l |  |  |
| `vignetteDe` | `cardImageOf` | 16l |  |  |
| `plan` | `mapView` | 16l |  |  |
| `lieu` | `place` | 16l |  |  |
| `Etape` | `Step` | 16o |  |  |
| `Etat` | `Settings` | 16o |  |  |
| `Interne` | `Shared` | 16o |  |  |
| `Ordre` | `Command` | 16o |  |  |
| `Statut` | `Health` | 16o |  |  |
| `verrou` | `lock` | 16o |  |  |
| `garder_jeton` | `save_token` | 16o |  |  |
| `oublier_jeton` | `forget_token` | 16o |  |  |
| `reprendre_ancien` | `import_legacy` | 16o |  | retirée au 16o, avec la reprise de `gw2-surveillance` |
| `Choix` | `FolderChoice` | 16o |  |  |
| `Candidat` | `Candidate` | 16o |  |  |
| `Erreur` | `Error` | 16o |  |  |
| `liaison` | `connection_error` | 16o |  |  |
| `suivre_un` | `track_one` | 16o |  |  |
| `envoyer_un` | `upload_one` | 16o |  |  |
| `lire_serveur` | `parse_server` | 16o |  |  |
| `journal` | `log_line` | 16o |  |  |
| `dire_erreur` | `describe_error` | 16o |  |  |
| `parcourir` | `scan` | 16o |  |  |
| `empreinte` | `hash_file` | 16o |  |  |
| `nom_de` | `file_name` | 16o |  |  |
| `lire` | `get` | 16o |  |  |
| `poster_json` | `post_json` | 16o |  |  |
| `envoyer_fichier` | `send_file` | 16o |  |  |
| `envoyer_en_boucle` | `upload_loop` | 16o |  |  |
| `Fichier` | `FileInfo` | 16o |  |  |
| `proposer_dossier` | `suggest_folder` | 16o |  |  |
| `actif` | `is_active` | 16o |  |  |
| `en_conversion` | `is_converting` | 16o |  |  |
| `lecture` | `read_error` | 16o |  |  |
| `refus_a_dire` | `unreported_rejections` | 16o |  |  |
| `a_notifier` | `pending_notices` | 16o |  |  |
| `derniere_demande` | `last_request` | 16o |  |  |
| `icone_visible` | `tray_visible` | 16o |  |  |
| `reveiller` | `wake` | 16o |  |  |
| `DUREE_SUIVI` | `TRACKING_DURATION` | 16o |  |  |
| `Demande` | `PairingRequest` | 16p |  |  |
| `Avancement` | `Progress` | 16p |  |  |
| `Voyant` | `Indicator` | 16p |  |  |
| `Ligne` | `LogRow` | 16p |  |  |
| `Vue` | `View` | 16p |  |  |
| `VueChoix` | `FolderChoiceView` | 16p |  |  |
| `VueDemande` | `PairingView` | 16p |  |  |
| `Occupant` | `PortOwner` | 16p |  |  |
| `MARQUE` | `HEADER` | 16p |  |  |
| `MARQUE_ANCIEN` | `LEGACY_HEADER` | 16p |  |  |
| `mener` | `run_loop` | 16p |  |  |
| `rythmer` | `tick` | 16p |  |  |
| `repondre` | `respond` | 16p |  |  |
| `agir` | `apply` | 16p |  |  |
| `decrire` | `describe` | 16p |  |  |
| `DUREE_CODE` | `CODE_DURATION` | 16p |  |  |
| `REPIT` | `GRACE` | 16p |  |  |
| `recevoir_demande` | `receive_request` | 16p |  |  |
| `demander_association` | `request_pairing` | 16p |  |  |
| `apercevoir` | `preview_account` | 16p |  |  |
| `confirmer_association` | `confirm_pairing` | 16p |  |  |
| `annuler_association` | `cancel_pairing` | 16p |  |  |
| `dissocier` | `unpair` | 16p |  |  |
| `change_association` | `changes_pairing` | 16p |  |  |
| `oublier_suivis` | `forget_tracked` | 16p |  |  |
| `nom_appareil` | `device_name` | 16p |  |  |
| `qui_occupe` | `port_owner` | 16p |  |  |
| `NousMemes` | `Ourselves` | 16p |  |  |
| `regler_pause` | `set_pause` | 16p |  |  |
| `auto_ancien` | `auto_legacy` | 16p |  |  |
| `Fenetre` | `Window` | 16q |  |  |
| `Dessin` | `Drawing` | 16q |  |  |
| `Onglet` | `Tab` | 16q |  |  |
| `Dialogue` | `Dialog` | 16q |  |  |
| `Icone` | `Tray` | 16q |  |  |
| `poser` | `install` | 16q |  |  |
| `avertir` | `show_error` | 16q |  |  |
| `notifier` | `notify` | 16q |  |  |
| `preparer` | `prepare` | 16q |  |  |
| `proteger` | `protect` | 16q |  |  |
| `devoiler` | `unprotect` | 16q |  |  |
| `chercher` | `search_folders` | 16q |  |  |
| `OR` | `GOLD` | 16q |  |  |
| `OR2` | `GOLD2` | 16q |  |  |

Choisis au lot 16g, hors contrôle :

| Ancien | Nouveau | Précision |
|---|---|---|
| `base` | `db` | champ `API.db`, de type `Database` |
| `reserve` | `bucket` | réserve de demandes de `rate_limit.go` |
| `vue` | `seen` | dernière demande d'une réserve |
| `BD` | `DatabaseURL` |  |
| `nouveauFacteur` | `newMailer` |  |
| `nouvellesPreuves` | `newProofHasher` |  |
| `Attendre` | `Wait` |  |
| `jetons` | `listTokens` | gestionnaire de `GET /api/tokens` |
| `supprimer` | `deleteAccount` | gestionnaire |
| `combatLisible` | `readableFight` |  |
| `ErrInvalide` | `ErrInvalid` | paquet `evtc` |
| `Compte` | `Account` | dans `Token` ; `AccountName` dans `Player` |
| `portees` | `scopes` | `kindScopes` pour la table des portées ; `represented` pour les guildes portées |

Choisis au lot 16i, hors contrôle :

| Ancien | Nouveau | Précision |
|---|---|---|
| `Combat`, `Cible` | `Fight`, `Target` | types Go |
| `Comptes` | `AccountNames` | méthode de `Summary` |
| `GroupeCibles`, `JoueurDetails` | `TargetGroup`, `PlayerDetails` |  |
| `copier` | `copyFile` | `copy` est pris par Go |
| `abandonner` | `giveUp` |  |
| `attente` | `wait` | le délai avant le prochain essai |
| `rendu` | `refunded` | essais rendus au log |
| `nouveau` | `isNew` | `new` est pris par Go |
| `entree` | `logCopy` | la copie du log donnée à Elite Insights |
| `errLancement` | `errLaunch` |  |
| `principale`, `tour` | `isMain`, `mainPass` |  |
| `arrondi` | `roundTo` |  |
| `possibles`, `seule` | `eligible`, `single` | alias SQL d'`assignments.go` |
| `travail-`, `sortie` | `job-`, `output` | dossiers temporaires de la conversion |

### Mots des noms internes

Un nom interne se traduit mot à mot, dans l'ordre anglais : `nouveauFacteur` → `newMailer`, `limiteConnexions` → `signInLimit`. Une fonction commence par un verbe. Un homonyme se choisit d'après le code (« Collisions et pièges »). `signin` et `signout` s'écrivent `signIn` et `signOut` en Go et JavaScript, `sign_in` et `sign_out` en Rust.

<!-- names: word -->

| Mot | Anglais |
|---|---|
| `abandon` | `giveup` |
| `abandonne` | `abandoned` |
| `abandonner` | `abandon` |
| `abime` | `corrupt` |
| `abimes` | `corrupt` |
| `abonner` | `subscribe` |
| `abonnes` | `subscribers` |
| `absente` | `absent` |
| `absents` | `absent` |
| `absolu` | `absolute` |
| `accueils` | `homes` |
| `acteur` | `actor` |
| `acteurs` | `actors` |
| `actif` | `active` |
| `activer` | `enable` |
| `actives` | `enabled` |
| `activite` | `activity` |
| `actualiser` | `refresh` |
| `actuel` | `current` |
| `actuelle` | `current` |
| `admis` | `allowed` |
| `admises` | `allowed` |
| `adopter` | `adopt` |
| `adresse` | `address` |
| `adresses` | `addresses` |
| `affiche` | `shown` |
| `afficher` | `show` |
| `agir` | `act` |
| `aide` | `help` |
| `ailleurs` | `elsewhere` |
| `ajouter` | `add` |
| `ajuster` | `adjust` |
| `alea` | `random` |
| `alerte` | `alert` |
| `alleger` | `lighten` |
| `ancien` | `old` |
| `ancienne` | `old` |
| `anciens` | `old` |
| `ancre` | `anchor` |
| `ancres` | `anchors` |
| `anglais` | `english` |
| `annonce` | `announcement` |
| `annuler` | `cancel` |
| `apercevoir` | `preview` |
| `apercu` | `preview` |
| `apparence` | `appearance` |
| `appareil` | `device` |
| `appareils` | `devices` |
| `apparition` | `appearance` |
| `appartenance` | `membership` |
| `appartenir` | `belong` |
| `apparu` | `appeared` |
| `appel` | `call` |
| `appeler` | `call` |
| `appels` | `calls` |
| `apres` | `after` |
| `arborescence` | `tree` |
| `arbre` | `tree` |
| `ariane` | `breadcrumb` |
| `arrete` | `stopped` |
| `arreter` | `stop` |
| `arrondi` | `rounded` |
| `assembler` | `assemble` |
| `associe` | `paired` |
| `associer` | `pair` |
| `atteindre` | `reach` |
| `atteint` | `reached` |
| `attendre` | `wait` |
| `attendu` | `expected` |
| `attendus` | `expected` |
| `attente` | `waiting` |
| `attribut` | `attribute` |
| `attributs` | `attributes` |
| `autre` | `other` |
| `autres` | `others` |
| `avancement` | `progress` |
| `avancer` | `advance` |
| `avant` | `before` |
| `avec` | `with` |
| `avertir` | `warn` |
| `avertissements` | `warnings` |
| `bail` | `lease` |
| `banniere` | `banner` |
| `barre` | `bar` |
| `biblio` | `library` |
| `biblios` | `libraries` |
| `bibliotheques` | `libraries` |
| `binaire` | `binary` |
| `bloque` | `blocked` |
| `bombe` | `bomb` |
| `bon` | `good` |
| `bonne` | `good` |
| `bord` | `edge` |
| `borner` | `clamp` |
| `bornes` | `bounds` |
| `boucle` | `loop` |
| `bouton` | `button` |
| `branche` | `branch` |
| `brut` | `raw` |
| `brute` | `raw` |
| `bruts` | `raw` |
| `bulle` | `tooltip` |
| `cacher` | `hide` |
| `cadre` | `frame` |
| `cadrer` | `frame` |
| `cadres` | `frames` |
| `calculer` | `compute` |
| `calculs` | `computations` |
| `calme` | `quiet` |
| `calques` | `layers` |
| `candidat` | `candidate` |
| `candidats` | `candidates` |
| `capturer` | `capture` |
| `carreau` | `tile` |
| `carreaux` | `tiles` |
| `carte` | `card` |
| `cartes` | `cards` |
| `celerite` | `quickness` |
| `centre` | `center` |
| `certificat` | `certificate` |
| `certificats` | `certificates` |
| `champ` | `field` |
| `champs` | `fields` |
| `changer` | `change` |
| `charge` | `loaded` |
| `chargee` | `loaded` |
| `charger` | `load` |
| `chemin` | `path` |
| `chemins` | `paths` |
| `chercher` | `search` |
| `chiffre` | `encrypted` |
| `chiffrement` | `encryption` |
| `chiffrer` | `encrypt` |
| `choisi` | `chosen` |
| `choisir` | `choose` |
| `choix` | `choice` |
| `chutes` | `falls` |
| `cible` | `target` |
| `cibles` | `targets` |
| `clair` | `clear` |
| `classe` | `assigned` |
| `classement` | `assignment` |
| `classements` | `assignments` |
| `classer` | `assign` |
| `cle` | `key` |
| `cles` | `keys` |
| `cocher` | `check` |
| `coches` | `checked` |
| `coffre` | `vault` |
| `colonnes` | `columns` |
| `combat` | `fight` |
| `combats` | `fights` |
| `commande` | `command` |
| `commandes` | `commands` |
| `commun` | `common` |
| `commune` | `common` |
| `communes` | `common` |
| `communs` | `common` |
| `complet` | `full` |
| `composer` | `compose` |
| `compris` | `understood` |
| `compte` | `account` |
| `compter` | `count` |
| `comptes` | `accounts` |
| `conclure` | `conclude` |
| `confier` | `entrust` |
| `confirmer` | `confirm` |
| `connecte` | `signed` |
| `connecter` | `signin` |
| `connexion` | `signin` |
| `connexions` | `signins` |
| `connu` | `known` |
| `connue` | `known` |
| `connus` | `known` |
| `contenu` | `content` |
| `contenus` | `contents` |
| `controle` | `check` |
| `controler` | `check` |
| `convertir` | `convert` |
| `convertisseur` | `converter` |
| `copier` | `copy` |
| `corps` | `body` |
| `cote` | `side` |
| `couche` | `layer` |
| `couleur` | `color` |
| `couleurs` | `colors` |
| `coupe` | `cut` |
| `couper` | `cut` |
| `couples` | `pairs` |
| `courriel` | `email` |
| `courriels` | `emails` |
| `courrier` | `mail` |
| `cours` | `progress` |
| `court` | `short` |
| `croissants` | `increasing` |
| `creer` | `create` |
| `cree` | `created` |
| `cumul` | `stacks` |
| `cumulable` | `stackable` |
| `curseur` | `cursor` |
| `dangereux` | `dangerous` |
| `dans` | `in` |
| `debit` | `rate` |
| `debordement` | `overflow` |
| `debout` | `standing` |
| `debut` | `start` |
| `decalage` | `offset` |
| `dechiffrer` | `decrypt` |
| `decimales` | `decimals` |
| `deconnecter` | `signout` |
| `deconnexion` | `signout` |
| `decoupe` | `slice` |
| `decrire` | `describe` |
| `dedans` | `inside` |
| `defaut` | `default` |
| `defi` | `challenge` |
| `defis` | `challenges` |
| `defiler` | `scroll` |
| `definitive` | `permanent` |
| `degager` | `clear` |
| `degats` | `damage` |
| `dehors` | `outside` |
| `deja` | `already` |
| `delai` | `delay` |
| `delais` | `delays` |
| `demande` | `request` |
| `demander` | `request` |
| `demandes` | `requests` |
| `demarrage` | `startup` |
| `depart` | `start` |
| `departs` | `departures` |
| `deplacer` | `move` |
| `depuis` | `since` |
| `dernier` | `last` |
| `derniere` | `last` |
| `deriver` | `derive` |
| `dessin` | `drawing` |
| `dessiner` | `draw` |
| `destinataire` | `recipient` |
| `detacher` | `detach` |
| `detailler` | `detail` |
| `deux` | `two` |
| `devoiler` | `unprotect` |
| `dire` | `say` |
| `discret` | `background` |
| `disparu` | `gone` |
| `disponible` | `available` |
| `disponibles` | `available` |
| `disque` | `disk` |
| `dissocier` | `unpair` |
| `doigts` | `fingers` |
| `domaine` | `domain` |
| `donnee` | `data` |
| `donnees` | `data` |
| `dons` | `given` |
| `dormait` | `slept` |
| `dossier` | `folder` |
| `dossiers` | `folders` |
| `doublon` | `duplicate` |
| `doublons` | `duplicates` |
| `doux` | `soft` |
| `droite` | `right` |
| `droits` | `rights` |
| `duree` | `duration` |
| `ecart` | `gap` |
| `ecarts` | `gaps` |
| `echange` | `exchange` |
| `echanger` | `exchange` |
| `echec` | `failure` |
| `echecs` | `failures` |
| `echelle` | `scale` |
| `echoue` | `failed` |
| `ecoute` | `listen` |
| `ecouteurs` | `listeners` |
| `ecrire` | `write` |
| `ecrit` | `written` |
| `ecriture` | `writing` |
| `effacer` | `erase` |
| `effets` | `effects` |
| `elan` | `momentum` |
| `elargir` | `widen` |
| `emise` | `issued` |
| `empreindre` | `hash` |
| `empreinte` | `hash` |
| `encours` | `progress` |
| `enfants` | `children` |
| `ennemi` | `enemy` |
| `ennemis` | `enemies` |
| `enregistree` | `saved` |
| `enregistrer` | `save` |
| `entete` | `header` |
| `entetes` | `headers` |
| `entier` | `integer` |
| `entiere` | `whole` |
| `entre` | `between` |
| `entree` | `entry` |
| `entrees` | `entries` |
| `entrer` | `enter` |
| `envoi` | `upload` |
| `envois` | `uploads` |
| `envoye` | `sent` |
| `envoyer` | `send` |
| `envoyes` | `sent` |
| `epoque` | `epoch` |
| `equipe` | `team` |
| `erreur` | `error` |
| `erreurs` | `errors` |
| `escouade` | `squad` |
| `essai` | `attempt` |
| `essais` | `attempts` |
| `essayer` | `try` |
| `etape` | `step` |
| `etapes` | `steps` |
| `etat` | `state` |
| `etats` | `states` |
| `etiqueter` | `label` |
| `etiquette` | `label` |
| `etiquettes` | `labels` |
| `etranger` | `foreign` |
| `evaluer` | `evaluate` |
| `evenements` | `events` |
| `examiner` | `examine` |
| `exces` | `excess` |
| `executer` | `run` |
| `executeur` | `runner` |
| `exemplaires` | `instances` |
| `exemple` | `example` |
| `exiger` | `require` |
| `expedier` | `dispatch` |
| `expediteur` | `sender` |
| `expliquee` | `explained` |
| `expliquer` | `explain` |
| `extraire` | `extract` |
| `extraits` | `excerpts` |
| `extremes` | `extremes` |
| `facteur` | `mailer` |
| `factice` | `fake` |
| `faire` | `make` |
| `faiseur` | `execer` |
| `fait` | `done` |
| `faits` | `done` |
| `fausse` | `wrong` |
| `fautifs` | `faulty` |
| `faux` | `false` |
| `fenetre` | `window` |
| `ferme` | `closed` |
| `fermee` | `closed` |
| `fermees` | `closed` |
| `fermer` | `close` |
| `fermeture` | `closing` |
| `fichier` | `file` |
| `fichiers` | `files` |
| `fictifs` | `fake` |
| `fille` | `daughter` |
| `fils` | `thread` |
| `filtre` | `filter` |
| `filtres` | `filters` |
| `fini` | `finished` |
| `finir` | `finish` |
| `finesse` | `oversampling` |
| `fixe` | `fixed` |
| `flouter` | `blur` |
| `fonctions` | `features` |
| `fond` | `background` |
| `forcer` | `force` |
| `formes` | `shapes` |
| `formulaire` | `form` |
| `formulaires` | `forms` |
| `foyer` | `focus` |
| `fraicheur` | `freshness` |
| `garde` | `guard` |
| `gardee` | `kept` |
| `garder` | `keep` |
| `gauche` | `left` |
| `genre` | `kind` |
| `gestion` | `manage` |
| `glisser` | `drag` |
| `gras` | `bold` |
| `grille` | `grid` |
| `gros` | `big` |
| `groupe` | `group` |
| `groupes` | `groups` |
| `guetteur` | `observer` |
| `guilde` | `guild` |
| `guildes` | `guilds` |
| `habiller` | `style` |
| `haut` | `top` |
| `hauteur` | `height` |
| `heure` | `time` |
| `histogramme` | `histogram` |
| `historique` | `history` |
| `horloge` | `clock` |
| `horsligne` | `offline` |
| `hote` | `host` |
| `hotes` | `hosts` |
| `icone` | `icon` |
| `identifiant` | `id` |
| `identifiants` | `ids` |
| `identifier` | `identify` |
| `identite` | `identity` |
| `illisible` | `unreadable` |
| `incomplet` | `incomplete` |
| `inconnu` | `unknown` |
| `infos` | `info` |
| `insecable` | `nonbreaking` |
| `interdit` | `forbidden` |
| `interne` | `shared` |
| `intervalle` | `interval` |
| `intervalles` | `intervals` |
| `intituler` | `title` |
| `invalide` | `invalid` |
| `jalons` | `ticks` |
| `jeton` | `token` |
| `jetons` | `tokens` |
| `jeux` | `games` |
| `joindre` | `join` |
| `joueur` | `player` |
| `joueurs` | `players` |
| `jour` | `day` |
| `jours` | `days` |
| `journal` | `logger` |
| `juger` | `judge` |
| `justifie` | `justified` |
| `lacher` | `release` |
| `laisser` | `let` |
| `lancement` | `launch` |
| `lancer` | `launch` |
| `largeur` | `width` |
| `largeurs` | `widths` |
| `lecteur` | `reader` |
| `lecture` | `reading` |
| `lectures` | `readings` |
| `legendaire` | `legendary` |
| `legende` | `caption` |
| `leger` | `light` |
| `liaison` | `connection` |
| `liaisons` | `connections` |
| `libelle` | `label` |
| `liberer` | `release` |
| `libre` | `free` |
| `lien` | `link` |
| `liens` | `links` |
| `lieu` | `place` |
| `ligne` | `line` |
| `lignes` | `lines` |
| `limite` | `limit` |
| `limites` | `limits` |
| `lire` | `read` |
| `lisible` | `readable` |
| `lisibles` | `readable` |
| `liste` | `list` |
| `lister` | `list` |
| `longueur` | `length` |
| `loin` | `far` |
| `lu` | `read` |
| `lue` | `read` |
| `lues` | `read` |
| `lus` | `read` |
| `magasin` | `storage` |
| `maintenant` | `now` |
| `maison` | `home` |
| `maitrise` | `mastery` |
| `maitrises` | `masteries` |
| `maj` | `updated` |
| `marque` | `mark` |
| `marquer` | `mark` |
| `marques` | `marks` |
| `masquer` | `hide` |
| `mauvais` | `bad` |
| `mdp` | `password` |
| `mecanique` | `mechanic` |
| `mecaniques` | `mechanics` |
| `membre` | `member` |
| `meme` | `same` |
| `memes` | `same` |
| `memoire` | `memory` |
| `mener` | `lead` |
| `mesure` | `metric` |
| `mesurer` | `measure` |
| `mesures` | `metrics` |
| `methode` | `method` |
| `methodes` | `methods` |
| `migrer` | `migrate` |
| `milieu` | `middle` |
| `modele` | `model` |
| `modif` | `modified` |
| `moi` | `me` |
| `mon` | `my` |
| `monter` | `mount` |
| `montrees` | `shown` |
| `montrer` | `show` |
| `morceaux` | `pieces` |
| `mort` | `dead` |
| `mot` | `word` |
| `motif` | `pattern` |
| `mots` | `words` |
| `moyenne` | `average` |
| `moyennes` | `averages` |
| `muet` | `silent` |
| `navigateur` | `browser` |
| `nettoyer` | `clean` |
| `neuf` | `new` |
| `neutre` | `neutral` |
| `niveau` | `level` |
| `noeud` | `node` |
| `noeuds` | `nodes` |
| `nom` | `name` |
| `nombre` | `number` |
| `nommees` | `named` |
| `nommer` | `name` |
| `noms` | `names` |
| `noter` | `record` |
| `notifier` | `notify` |
| `nous` | `we` |
| `nouveau` | `new` |
| `nouvelle` | `new` |
| `nouvelles` | `new` |
| `numero` | `number` |
| `objet` | `object` |
| `obtenu` | `obtained` |
| `occupe` | `busy` |
| `octets` | `bytes` |
| `oeil` | `eye` |
| `onglet` | `tab` |
| `operateur` | `operator` |
| `ordre` | `order` |
| `ordres` | `commands` |
| `origine` | `origin` |
| `origines` | `origins` |
| `ou` | `or` |
| `oubli` | `reset` |
| `oublier` | `forget` |
| `oublis` | `resets` |
| `oui` | `yes` |
| `ouvert` | `open` |
| `ouverte` | `open` |
| `ouverts` | `open` |
| `ouvrir` | `open` |
| `paires` | `pairs` |
| `paliers` | `steps` |
| `panneau` | `panel` |
| `panneaux` | `panels` |
| `pannes` | `outages` |
| `paragraphe` | `paragraph` |
| `parametres` | `params` |
| `parcourir` | `browse` |
| `parcours` | `walk` |
| `partie` | `part` |
| `parties` | `parts` |
| `pas` | `step` |
| `passe` | `past` |
| `passer` | `pass` |
| `pastille` | `badge` |
| `perdre` | `lose` |
| `perdu` | `lost` |
| `perimee` | `stale` |
| `periode` | `period` |
| `permet` | `allows` |
| `permis` | `allowed` |
| `permise` | `allowed` |
| `personnage` | `character` |
| `peut` | `can` |
| `phrase` | `sentence` |
| `pire` | `worst` |
| `placer` | `place` |
| `plafond` | `ceiling` |
| `planche` | `sheet` |
| `plein` | `full` |
| `poids` | `weight` |
| `porte` | `port` |
| `portee` | `scope` |
| `portees` | `scopes` |
| `poser` | `place` |
| `possibilites` | `features` |
| `possibles` | `possible` |
| `pouvoir` | `can` |
| `premier` | `first` |
| `premiere` | `first` |
| `prendre` | `take` |
| `preparer` | `prepare` |
| `pressee` | `pressed` |
| `pret` | `ready` |
| `prete` | `ready` |
| `prets` | `ready` |
| `preuve` | `proof` |
| `preuves` | `proofs` |
| `prevenir` | `notify` |
| `principal` | `main` |
| `principale` | `main` |
| `principales` | `main` |
| `prioritaire` | `priority` |
| `priorites` | `priorities` |
| `pris` | `taken` |
| `prise` | `taken` |
| `probleme` | `problem` |
| `processeur` | `processor` |
| `processus` | `process` |
| `prochain` | `next` |
| `proche` | `near` |
| `produire` | `produce` |
| `profil` | `profile` |
| `programme` | `program` |
| `propre` | `clean` |
| `propres` | `clean` |
| `proposer` | `suggest` |
| `protege` | `protected` |
| `proteger` | `protect` |
| `prouvees` | `proven` |
| `prouver` | `prove` |
| `provisoire` | `temporary` |
| `publiques` | `public` |
| `quand` | `when` |
| `quantite` | `quantity` |
| `quantites` | `quantities` |
| `quatre` | `four` |
| `quitter` | `quit` |
| `quoi` | `what` |
| `raccourci` | `shortcut` |
| `racine` | `root` |
| `racines` | `roots` |
| `raison` | `reason` |
| `rang` | `rank` |
| `ranger` | `store` |
| `rappeler` | `remind` |
| `rattacher` | `attach` |
| `reassocier` | `repair` |
| `recevoir` | `receive` |
| `recherche` | `search` |
| `recu` | `received` |
| `recus` | `received` |
| `reel` | `real` |
| `reels` | `real` |
| `reessai` | `retry` |
| `reessayer` | `retry` |
| `referme` | `closed` |
| `refus` | `refusal` |
| `refuser` | `reject` |
| `refuses` | `rejected` |
| `regle` | `rule` |
| `regler` | `set` |
| `reglages` | `settings` |
| `regroupement` | `grouping` |
| `regrouper` | `group` |
| `rejouable` | `replayable` |
| `relier` | `link` |
| `remettre` | `deliver` |
| `rempli` | `filled` |
| `remplir` | `fill` |
| `rencontre` | `encounter` |
| `rendre` | `render` |
| `rendu` | `rendered` |
| `renouvele` | `renewed` |
| `repartir` | `distribute` |
| `repere` | `marker` |
| `reperes` | `markers` |
| `repit` | `grace` |
| `repli` | `fallback` |
| `repondre` | `respond` |
| `reponse` | `response` |
| `repos` | `cooldown` |
| `reprendre` | `resume` |
| `repris` | `resumed` |
| `reprise` | `retry` |
| `requete` | `request` |
| `requetes` | `requests` |
| `reseau` | `network` |
| `resoudre` | `resolve` |
| `reste` | `rest` |
| `restante` | `left` |
| `resultat` | `result` |
| `resultats` | `results` |
| `resumer` | `summarize` |
| `retirer` | `remove` |
| `retour` | `return` |
| `reunir` | `gather` |
| `reveil` | `wake` |
| `reveiller` | `wake` |
| `revoque` | `revoked` |
| `revoquer` | `revoke` |
| `rogne` | `cropped` |
| `rythmer` | `pace` |
| `saisie` | `input` |
| `sans` | `without` |
| `sante` | `health` |
| `sauf` | `except` |
| `saut` | `jump` |
| `sauter` | `skip` |
| `sbire` | `minion` |
| `secondes` | `seconds` |
| `sel` | `salt` |
| `selecteur` | `selector` |
| `serrer` | `tighten` |
| `serveur` | `server` |
| `servir` | `serve` |
| `seul` | `single` |
| `seule` | `single` |
| `seules` | `single` |
| `si` | `if` |
| `signe` | `sign` |
| `signes` | `signs` |
| `simplifier` | `simplify` |
| `simule` | `simulated` |
| `simultanes` | `concurrent` |
| `soi` | `self` |
| `sommaire` | `toc` |
| `somme` | `sum` |
| `sommer` | `sum` |
| `sortie` | `output` |
| `sous` | `sub` |
| `specialisation` | `specialization` |
| `statut` | `status` |
| `statuts` | `statuses` |
| `stockage` | `storage` |
| `succes` | `achievements` |
| `suite` | `next` |
| `suivant` | `next` |
| `suivi` | `tracking` |
| `suivis` | `tracked` |
| `suivre` | `track` |
| `sujet` | `subject` |
| `supprimer` | `delete` |
| `suppression` | `deletion` |
| `surligner` | `highlight` |
| `surveillance` | `watch` |
| `surveiller` | `watch` |
| `survol` | `hover` |
| `survoler` | `hover` |
| `systeme` | `system` |
| `tableau` | `table` |
| `tableaux` | `tables` |
| `tache` | `task` |
| `taille` | `size` |
| `tailles` | `sizes` |
| `tampon` | `buffer` |
| `teinte` | `tint` |
| `temps` | `time` |
| `tenir` | `hold` |
| `termine` | `done` |
| `terminer` | `finish` |
| `terre` | `ground` |
| `tete` | `head` |
| `texte` | `text` |
| `textes` | `texts` |
| `tiers` | `third` |
| `titre` | `title` |
| `titulaire` | `owner` |
| `touches` | `keys` |
| `tour` | `turn` |
| `tourner` | `run` |
| `tours` | `rounds` |
| `tous` | `all` |
| `tout` | `all` |
| `tracer` | `draw` |
| `trait` | `line` |
| `traiter` | `process` |
| `trajet` | `trail` |
| `tranche` | `step` |
| `tranches` | `steps` |
| `transmis` | `forwarded` |
| `travail` | `job` |
| `trois` | `three` |
| `trop` | `too` |
| `trouve` | `found` |
| `trouver` | `find` |
| `trouves` | `found` |
| `tube` | `pipe` |
| `tuer` | `kill` |
| `uniques` | `distinct` |
| `unite` | `unit` |
| `unites` | `units` |
| `utilisateur` | `user` |
| `valeur` | `value` |
| `valeurs` | `values` |
| `valide` | `valid` |
| `valides` | `valid` |
| `variante` | `variant` |
| `variantes` | `variants` |
| `veille` | `watcher` |
| `verifie` | `verified` |
| `verifiee` | `verified` |
| `verifier` | `check` |
| `verrou` | `lock` |
| `verrouiller` | `lock` |
| `vers` | `to` |
| `vide` | `empty` |
| `vider` | `empty` |
| `vie` | `health` |
| `vies` | `health` |
| `vieux` | `old` |
| `vignette` | `thumbnail` |
| `visiter` | `visit` |
| `vitesse` | `speed` |
| `vivants` | `alive` |
| `voir` | `see` |
| `voulu` | `wanted` |
| `voulues` | `wanted` |
| `voyant` | `indicator` |
| `vu` | `seen` |
| `vue` | `view` |
| `vues` | `views` |
| `vus` | `seen` |
| `zoomer` | `zoom` |

Choisis au lot 16j, hors contrôle (tests du serveur) :

| Ancien | Nouveau | Précision |
|---|---|---|
| `banc`, `bancComptes` | `bench`, `accountBench` | bancs de test |
| `monter`, `monterComptes` | `mount`, `mountAccounts` |  |
| `appel`, `attendu`, `poster` | `call`, `expect`, `post` |  |
| `demander` | `callStatus` | méthode ; les fonctions locales : `newCode`, `requestLink` |
| `envoyer`, `envoi` | `send`, `checkUpload` | `upload` est déjà pris dans `safeguards_test.go` |
| `vider`, `etat`, `interne` | `drain`, `logState`, `internalAPI` |  |
| `journal` | `logOutput` | tampon des journaux du test |
| `sousCle`, `joueur`, `membre` | `subtoken`, `player`, `member` |  |
| `dernier`, `nombre`, `aClasser` | `lastMail`, `mailCount`, `unassigned` |  |
| `fauxEI`, `fausseGW2`, `fauxSMTP` | `fakeEI`, `fakeGW2`, `fakeSMTP` |  |
| `baseVide`, `combatEI`, `jour` | `emptyDatabase`, `fightEI`, `dayFight` |  |
| `guilde`, `guildeC`, `ailleurs`, `zero` | `guildA`, `guildC`, `elsewhere`, `zeroGuild` |  |
| `preuveDe`, `coffreA` | `proofOf`, `vaultA` |  |

Les mots qui choisissent la panne du faux Elite Insights (`REFUS`, `PANNE`, `MUET`, `LENT`) et les données de test françaises sont des valeurs, gardées.

## Noms gardés

Champs, colonnes et codes déjà anglais, noms d'Elite Insights et de l'API GW2, et ce qui ne doit jamais changer. Constantes de chiffrement, volumes, secrets et utilisateur PostgreSQL `historique` : règle « Ne jamais renommer » de [a-faire.md](a-faire.md).

<!-- names: keep -->

| Nom | Origine |
|---|---|
| `id` | notre contrat, déjà anglais |
| `boss` | notre contrat, déjà anglais |
| `boss_id` | notre contrat, déjà anglais |
| `cm` | notre contrat, déjà anglais |
| `page` | notre contrat, déjà anglais |
| `total` | notre contrat, déjà anglais |
| `code` | notre contrat, déjà anglais |
| `message` | notre contrat, déjà anglais |
| `boons` | notre contrat, déjà anglais |
| `replay` | notre contrat, déjà anglais |
| `defiance` | notre contrat, déjà anglais |
| `presence` | notre contrat, déjà anglais |
| `description` | notre contrat, déjà anglais |
| `positions` | notre contrat, déjà anglais |
| `absent` | notre contrat, déjà anglais |
| `permissions` | notre contrat, déjà anglais |
| `urls` | notre contrat, déjà anglais |
| `logs` | notre contrat, déjà anglais |
| `log_id` | notre contrat, déjà anglais |
| `sha256` | notre contrat, déjà anglais |
| `version` | notre contrat, déjà anglais |
| `gw2_id` | notre contrat, déjà anglais |
| `initial_password` | notre contrat, déjà anglais |
| `phases` | notre contrat, déjà anglais |
| `/api/logs` | notre contrat, déjà anglais |
| `/api/logs/{id}` | notre contrat, déjà anglais |
| `/api/sessions` | notre contrat, déjà anglais |
| `combatReplayData` | Elite Insights |
| `combatReplayMetaData` | Elite Insights |
| `CombatReplayData` | Elite Insights |
| `buffData` | Elite Insights |
| `buffMap` | Elite Insights |
| `buffUptimes` | Elite Insights |
| `breakbarDamage` | Elite Insights |
| `breakbarDamage1S` | Elite Insights |
| `targetBreakbarDamage1S` | Elite Insights |
| `targetDamage1S` | Elite Insights |
| `account` | Elite Insights |
| `actor` | Elite Insights |
| `classification` | Elite Insights |
| `damage` | Elite Insights |
| `damage1S` | Elite Insights |
| `dc` | Elite Insights |
| `dead` | Elite Insights |
| `down` | Elite Insights |
| `dpsAll` | Elite Insights |
| `dpsTargets` | Elite Insights |
| `durationMS` | Elite Insights |
| `eliteInsightsVersion` | Elite Insights |
| `end` | Elite Insights |
| `fightName` | Elite Insights |
| `fractalScale` | Elite Insights |
| `friendlyNPC` | Elite Insights |
| `fullName` | Elite Insights |
| `generation` | Elite Insights |
| `group` | Elite Insights |
| `groupBuffs` | Elite Insights |
| `guildID` | Elite Insights |
| `healthPercentBurned` | Elite Insights |
| `healthPercents` | Elite Insights |
| `inchToPixel` | Elite Insights |
| `isCM` | Elite Insights |
| `isFake` | Elite Insights |
| `isLegendaryCM` | Elite Insights |
| `mechanics` | Elite Insights |
| `mechanicsData` | Elite Insights |
| `name` | Elite Insights |
| `parsed` | Elite Insights |
| `players` | Elite Insights |
| `pollingRate` | Elite Insights |
| `profession` | Elite Insights |
| `reason` | Elite Insights |
| `selfBuffs` | Elite Insights |
| `sizes` | Elite Insights |
| `squadBuffs` | Elite Insights |
| `stacking` | Elite Insights |
| `start` | Elite Insights |
| `states` | Elite Insights |
| `statesPerSource` | Elite Insights |
| `success` | Elite Insights |
| `targetPriorities` | Elite Insights |
| `targets` | Elite Insights |
| `time` | Elite Insights |
| `timeStartStd` | Elite Insights |
| `triggerID` | Elite Insights |
| `uptime` | Elite Insights |
| `expires_at` | API GW2 |
| `issued_at` | API GW2 |
| `guilds` | API GW2 |
| `type` | API GW2 |
| `admin` | valeurs gardées |
| `site` | valeurs gardées |
| `try` | valeurs gardées |
| `X-Gw2-Arcdps-Loader` | en-tête du programme du PC |

## Exceptions du contrôle

Lots séparés par des espaces.

<!-- names: exception -->

| Nom | Fichiers | Lots | Raison |
|---|---|---|---|
| `etat.json` | `gw2_arcdps_loader/src/etat.rs` `gw2_arcdps_loader/src/main.rs` `gw2_arcdps_loader/src/tests.rs` | 16o | anciens fichiers relus puis effacés |
| `etat.abime.json` | `gw2_arcdps_loader/src/etat.rs` `gw2_arcdps_loader/src/main.rs` `gw2_arcdps_loader/src/tests.rs` | 16o | anciens fichiers relus puis effacés |
| `journal.txt` | `gw2_arcdps_loader/src/etat.rs` `gw2_arcdps_loader/src/main.rs` `gw2_arcdps_loader/src/tests.rs` | 16o | anciens fichiers relus puis effacés |
| `gw2-compte` | `src/lib/compte.js` `src/lib/compte-navigateur.js` `src/lib/historique.js` `src/lib/rendu-combat.js` | 16k | ancienne clé relue puis effacée |
| `gw2-succes` | `src/lib/compte.js` `src/lib/compte-navigateur.js` `src/lib/historique.js` `src/lib/rendu-combat.js` | 16k | ancienne clé relue puis effacée |
| `gw2-historique` | `src/lib/compte.js` `src/lib/compte-navigateur.js` `src/lib/historique.js` `src/lib/rendu-combat.js` | 16k | ancienne clé relue puis effacée |
| `historique-sections` | `src/lib/compte.js` `src/lib/compte-navigateur.js` `src/lib/historique.js` `src/lib/rendu-combat.js` | 16k | ancienne clé relue puis effacée |
| `en_attente` | `gw2_arcdps_loader/src/etat.rs` `gw2_arcdps_loader/src/tests.rs` | 16e | ancien `suivi` relu ; test de cette reprise |
| `en_cours` | `gw2_arcdps_loader/src/etat.rs` `gw2_arcdps_loader/src/tests.rs` | 16e | ancien `suivi` relu ; test de cette reprise |
| `termine` | `gw2_arcdps_loader/src/etat.rs` `gw2_arcdps_loader/src/tests.rs` | 16e | ancien `suivi` relu ; test de cette reprise |
| `echec` | `gw2_arcdps_loader/src/etat.rs` `gw2_arcdps_loader/src/tests.rs` | 16e | ancien `suivi` relu ; test de cette reprise |
| `doublon` | `gw2_arcdps_loader/src/etat.rs` `gw2_arcdps_loader/src/tests.rs` | 16e | ancien `suivi` relu ; test de cette reprise |
| `inconnu` | `gw2_arcdps_loader/src/etat.rs` `gw2_arcdps_loader/src/tests.rs` | 16e | ancien `suivi` relu ; test de cette reprise |
| `guilde` | `src/pages/compte/index.astro` | 16c | nom d'un champ de formulaire, pas un code |
| `debit` | `tests/compte.test.mjs` | 16c | ancien code gardé par le navigateur, relu par ce test |
| `--discret` | `gw2_arcdps_loader/src/main.rs` `gw2_arcdps_loader/src/tests.rs` | 16p | ancien démarrage automatique encore accepté |
| `*` | `tests/chiffrement.test.mjs` | 16c 16d | vecteurs fixes de chiffrement |
| `mot_de_passe` | `src/lib/compte.js` `tests/session.test.mjs` | 16d | ancienne session du navigateur, relue puis réécrite ; test de cette reprise |
| `resultat` | `tests/combats.test.mjs` | 16e | paramètre de l'adresse `/historique/`, qui reste en français |
| `duree_ms` | `serveur/file.go` | 16f | champ d'une ligne de journal, pas une colonne ; traduit avec les journaux (16i) |
| `Sel` | `serveur/error_codes_test.go` | 16g | champ de `go/ast`, pas « sel » |
| `*` | `serveur/profil_test.go#TestMigrationFromV1` `serveur/profil_test.go#TestMigrationFromV2` `serveur/profil_test.go#TestMigrationFromV4` `serveur/profil_test.go#TestMigrationFromV6` `serveur/profil_test.go#TestMigrationFromV7` `serveur/profil_test.go#TestMigrationFromV8` | 16c 16d 16e 16f | bases anciennes écrites avec les anciens noms ; ce que ces tests lisent **après** migration change, et seul le contrôle S le voit |
| `*` | `gw2_arcdps_loader/src/tests.rs#old_settings_folder` | 16o 16p 16q | test de reprise d'un ancien dossier de réglages : noms français voulus |
| `jeton` | `gw2_arcdps_loader/src/state.rs` | 16o | ancien fichier relu puis renommé |
| `PlatformVerifier` | `gw2_arcdps_loader/src/client.rs` | 16o | type de la bibliothèque `ureq` |
| `systeme` | `gw2_arcdps_loader/src/state.rs` | 16o | défini dans un fichier du lot 16q, renommé avec lui |
| `proteger` | `gw2_arcdps_loader/src/state.rs` | 16o | défini dans un fichier du lot 16q, renommé avec lui |
| `devoiler` | `gw2_arcdps_loader/src/state.rs` | 16o | défini dans un fichier du lot 16q, renommé avec lui |
| `systeme` | `gw2_arcdps_loader/src/tests.rs` | 16o | défini dans un fichier du lot 16q, renommé avec lui |
| `proteger` | `gw2_arcdps_loader/src/tests.rs` | 16o | défini dans un fichier du lot 16q, renommé avec lui |
| `dessin` | `gw2_arcdps_loader/src/main.rs` | 16p | défini dans un fichier du lot 16q, renommé avec lui |
| `fenetre` | `gw2_arcdps_loader/src/main.rs` | 16p | défini dans un fichier du lot 16q, renommé avec lui |
| `icone` | `gw2_arcdps_loader/src/main.rs` | 16p | défini dans un fichier du lot 16q, renommé avec lui |
| `systeme` | `gw2_arcdps_loader/src/main.rs` | 16p | défini dans un fichier du lot 16q, renommé avec lui |
| `lancer` | `gw2_arcdps_loader/src/main.rs` | 16p | défini dans un fichier du lot 16q, renommé avec lui |
| `avertir` | `gw2_arcdps_loader/src/main.rs` | 16p | défini dans un fichier du lot 16q, renommé avec lui |
| `dossier_config` | `gw2_arcdps_loader/src/main.rs` | 16p | défini dans un fichier du lot 16q, renommé avec lui |
| `preparer` | `gw2_arcdps_loader/src/main.rs` | 16p | défini dans un fichier du lot 16q, renommé avec lui |
| `Icone` | `gw2_arcdps_loader/src/main.rs` | 16p | défini dans un fichier du lot 16q, renommé avec lui |
| `poser` | `gw2_arcdps_loader/src/main.rs` | 16p | défini dans un fichier du lot 16q, renommé avec lui |
| `actualiser` | `gw2_arcdps_loader/src/main.rs` | 16p | défini dans un fichier du lot 16q, renommé avec lui |
| `notifier` | `gw2_arcdps_loader/src/main.rs` | 16p | défini dans un fichier du lot 16q, renommé avec lui |
| `systeme` | `gw2_arcdps_loader/src/pipe.rs` | 16p | défini dans un fichier du lot 16q, renommé avec lui |
| `demarrage_auto` | `gw2_arcdps_loader/src/pipe.rs` | 16p | défini dans un fichier du lot 16q, renommé avec lui |
| `demarrage_auto_ancien` | `gw2_arcdps_loader/src/pipe.rs` | 16p | défini dans un fichier du lot 16q, renommé avec lui |
| `regler_demarrage_auto` | `gw2_arcdps_loader/src/pipe.rs` | 16p | défini dans un fichier du lot 16q, renommé avec lui |
| `laisser_passer_devant` | `gw2_arcdps_loader/src/pipe.rs` | 16p | défini dans un fichier du lot 16q, renommé avec lui |
| `nom_du_pc` | `gw2_arcdps_loader/src/pipe.rs` | 16p | défini dans un fichier du lot 16q, renommé avec lui |
| `dossiers_possibles` | `gw2_arcdps_loader/src/pipe.rs` | 16p | défini dans un fichier du lot 16q, renommé avec lui |
| `notifier` | `gw2_arcdps_loader/src/pipe.rs` | 16p | défini dans un fichier du lot 16q, renommé avec lui |
| `cle` | `src/lib/compte.js` `tests/compte.test.mjs` | 16k | ancien champ ou ancienne section du stockage du navigateur, relu puis réécrit ; test de cette reprise |
| `nom` | `src/lib/compte.js` `tests/compte.test.mjs` | 16k | ancien champ ou ancienne section du stockage du navigateur, relu puis réécrit ; test de cette reprise |
| `coffre` | `src/lib/compte.js` `tests/compte.test.mjs` | 16k | ancien champ ou ancienne section du stockage du navigateur, relu puis réécrit ; test de cette reprise |
| `echec` | `src/lib/compte.js` `tests/compte.test.mjs` | 16k | ancien champ ou ancienne section du stockage du navigateur, relu puis réécrit ; test de cette reprise |
| `faits` | `src/lib/compte.js` `tests/compte.test.mjs` | 16k | ancien champ ou ancienne section du stockage du navigateur, relu puis réécrit ; test de cette reprise |
| `encours` | `src/lib/compte.js` `tests/compte.test.mjs` | 16k | ancien champ ou ancienne section du stockage du navigateur, relu puis réécrit ; test de cette reprise |
| `degats` | `src/lib/compte.js` `tests/compte.test.mjs` | 16k | ancien champ ou ancienne section du stockage du navigateur, relu puis réécrit ; test de cette reprise |
| `connexion` | `src/lib/compte.js` `tests/session.test.mjs` | 16k | champ de l'ancienne session du navigateur, relu puis réécrit ; test de cette reprise |
| `jeton` | `src/lib/compte.js` `tests/session.test.mjs` | 16k | champ de l'ancienne session du navigateur, relu puis réécrit ; test de cette reprise |
| `compte` | `src/lib/compte.js` `tests/session.test.mjs` | 16k | champ de l'ancienne session du navigateur, relu puis réécrit ; test de cette reprise |
| `compte_id` | `src/lib/compte.js` `tests/session.test.mjs` | 16k | champ de l'ancienne session du navigateur, relu puis réécrit ; test de cette reprise |
| `nom` | `src/lib/guide-data.js` `src/lib/guides.js` | 16l | champ des succès de `donnees.json` (`gw2_guides`) ; les lignes de tableau ont la même forme |
| `nom_en` | `src/lib/guide-data.js` `src/lib/guides.js` | 16l | champ de `donnees.json` (`gw2_guides`) |
| `succes` | `src/lib/guide-data.js` `scripts/maitrises.mjs` | 16l | champ de `donnees.json` (`gw2_guides`) |
| `verifie_le` | `src/lib/guide-data.js` | 16l | champ de `donnees.json` (`gw2_guides`) |
| `appareils` | `src/pages/compte/index.astro` | 16m | ancre publique `#appareils`, gardée |
| `possibilites` | `src/pages/compte/index.astro` | 16m | ancre publique `#possibilites`, gardée |
| `large` | `src/pages/index.astro` | 16m | nouveau nom de `grande`, pas l'ancien `large` |
| `historique` | `src/features.js` | 16m | identifiant interne d'une fonction du site, comparé dans `recherche.json.js`, pas un identifiant HTML |
| `touches` | `src/lib/fight-view.js` | 16l | événements tactiles du navigateur (`TouchEvent.touches`) |
| `combat` | `tests/combats.test.mjs` | 16l | paramètre de l'adresse `/historique/`, qui reste en français |
| `Montrer` | `src/components/ChampMotDePasse.astro` | 16n | texte affiché du bouton, pris pour du code |
| `serveur` | `src/pages/compte/index.astro` | 16n | texte affiché autour de `{GUILDS_RECORDED}`, pris pour du code |
| `compte` | `src/pages/compte/index.astro` | 16n | texte affiché autour de `{GUILDS_RECORDED}`, pris pour du code |
| `pas` | `src/pages/compte/index.astro` | 16n | texte affiché autour de `{GUILDS_RECORDED}`, pris pour du code |
| `permet` | `src/pages/compte/index.astro` | 16n | texte affiché autour de `{GUILDS_RECORDED}`, pris pour du code |
| `lire` | `src/pages/compte/index.astro` | 16n | texte affiché autour de `{GUILDS_RECORDED}`, pris pour du code |
| `garde` | `src/pages/compte/index.astro` | 16n | texte affiché autour de `{GUILDS_RECORDED}`, pris pour du code |
| `identifiant` | `src/pages/compte/index.astro` | 16n | texte affiché autour de `{GUILDS_RECORDED}`, pris pour du code |
| `nom` | `src/pages/compte/index.astro` | 16n | texte affiché autour de `{GUILDS_RECORDED}`, pris pour du code |
| `guildes` | `src/pages/compte/index.astro` | 16n | texte affiché autour de `{GUILDS_RECORDED}`, pris pour du code |
| `chemin` | `src/pages/fichiers/[...chemin].js` `src/pages/guides/[...chemin].astro` `src/pages/illustrations/[...chemin].js` | 16n | paramètre de route d'Astro, tiré du nom du fichier, gardé |
| `nom_en` | `src/pages/guides/[...chemin].astro` `src/pages/recherche.json.js` | 16n | champ de `donnees.json` (`gw2_guides`) |
| `verifie_le` | `src/pages/guides/[...chemin].astro` | 16n | champ de `donnees.json` (`gw2_guides`) |

`fichier#fonction`, avec le nom `*`, cache au contrôle une fonction de test entière, pour tous les lots.

Les anciens noms des tests de migration sont à ajouter ici par le lot qui écrit ces tests, avec leur raison. La liste des migrations (`var migrations`) est ignorée d'office.
