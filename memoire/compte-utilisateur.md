# Compte utilisateur : contrat entre le site et le serveur

**Ce fichier décrit la cible.** Comptes vérifiés, coffre et appareils sont en place, avec inscription et envoi ouverts à tout compte vérifié ; mais la page Historique demande encore une connexion, et le code n'archive et ne masque rien. Lots 3, 4 et 7 à 11 de [a-faire.md](a-faire.md).

Clé API dans le navigateur et preuve par sous-clé : [compte-api.md](compte-api.md), [historique.md](historique.md).

## Demandé (25 décembre 2026)

- Le site s'utilise sans créer de compte. Le nom de compte GW2 est gardé tel quel en base ; il n'est pas l'identifiant unique de l'utilisateur.
- Envoyer des logs demande un **compte vérifié** : adresse mail associée, puis confirmée, puis mot de passe créé.
- Un compte vérifié peut garder sa clé API sur le serveur, chiffrée. Ni qui gère la base ni qui gère le site ne doit pouvoir la déchiffrer.
- Le profil propose de garder la clé dans le navigateur ou sur le serveur.
- Un bouton de déconnexion efface toutes les données locales du navigateur.
- Textes pour des joueurs non informaticiens : protections en place ; ce que le site permet avec et sans clé ; notice de l'import automatique des logs, côté site et côté PC (Windows, Mac, Linux). Ils apprennent à se servir des outils, sans détail technique.
- « Mes appareils » va dans la gestion du compte.

Le 26 décembre 2026 :

- **Étiquette de guilde d'un log** : la guilde que son expéditeur représente en jeu pendant le combat (`guildID` d'Elite Insights), s'il en était membre prouvé à l'envoi. Facultative : « Ouverture à tous les joueurs ».
- S'il n'en représentait aucune des siennes, il peut choisir sur le site parmi les guildes dont il est membre. S'il n'y en a qu'une, elle est prise d'office.
- L'accès d'un PC dure 30 jours, prolongés à chaque envoi accepté : « Garde-fous contre les abus ».
- **Une seule connexion : adresse mail et mot de passe.** La clé API ne connecte pas. Elle affiche des informations (succès…) et prouve un compte GW2 et ses guildes : à la création du compte, puis pour rester actif.
- **Pas d'administration** : ni rôle, ni jeton, ni envoi à part. Le responsable du projet est un utilisateur comme les autres ; les tâches du serveur se font en ligne de commande.
- Le serveur de mails se règle par variables d'environnement : [serveur/LISEZMOI.md](../serveur/LISEZMOI.md).

## Ouverture à tous les joueurs (décidé et codé le 26 décembre 2026, lot 26)

- **La limitation de guilde est levée.** Tout joueur ayant un compte vérifié (mail confirmé et compte GW2 prouvé par la clé) peut s'inscrire, associer un PC et envoyer des logs, quelle que soit sa guilde, ou sans guilde. La preuve du compte GW2 reste obligatoire.
- La guilde est une **étiquette facultative** du combat (classement, filtre futur), jamais une condition d'accès ni de visibilité. Un combat sans guilde est visible comme les autres ; ne pas le classer n'est pas une anomalie.
- La liste des guildes admises (`GUILDS`) a disparu, sans remplaçant.
- **Exigé avant la mise en ligne** : garde-fous contre les abus, codés (lot 27). **Recommandé** : que le remplacement par « anon » soit prêt aussi (lots 10 et 11).
- **Vérifié par les tests** : un joueur sans guilde, ou d'une guilde quelconque, crée son compte, associe un PC et envoie ; ses combats sont visibles de tous. Aucune migration. Les envois d'avant le lot 26 ne connaissent que les guildes admises à l'époque.
- **Validé par le responsable** (26 décembre 2026) : toutes les guildes du compte GW2 sont enregistrées, puisqu'il n'y a plus de liste pour les filtrer. La page du compte le dit au joueur. Pour en changer : `recordedGuilds` (`serveur/acces.go`) et les textes de `src/pages/compte/index.astro` (`GUILDS_RECORDED`, « Nous voyons »).

### Garde-fous contre les abus (décidé le 27 décembre 2026, codé)

Code : `serveur/safeguards.go`. Réaction du programme du PC : [programme-pc.md](programme-pc.md), « Refus du serveur ». Site : `account_blocked` ferme la session du navigateur, comme `invalid_token` ; la clé API y reste. Variables, codes d'erreur et commandes : [serveur/LISEZMOI.md](../serveur/LISEZMOI.md).

- **Quota par compte**, tous PC confondus : 300 envois et 2 Go par 24 h glissantes. Supprimer puis recréer le compte ne le remet pas à zéro.
- **5 PC associés** au plus par compte.
- **File Elite Insights** : 300 logs par compte, 2 000 au total ; tour de rôle entre comptes.
- **Disque** : sous 20 Go libres, envois refusés avant lecture du corps ; la lecture du site ne change pas.
- **Blocage** d'un compte en ligne de commande : accès fermés ; inscription, connexion et envoi refusés, même après suppression ou anonymat. Seule trace : une empreinte HMAC de l'identifiant GW2, avec un secret du serveur, sans nom.
- **Prolongation d'un PC** : 30 jours de plus à chaque envoi accepté de ce PC, si le compte est vérifié et non bloqué. La preuve du compte GW2 ne prolonge plus rien.

Choisi par nous, à valider :

- Un fichier déjà reçu est toujours accepté (200), ne compte pas dans le quota et prolonge le PC. En contrepartie, le corps est lu avant le refus pour quota ou file pleine.
- La limite de 60 envois par minute vaut par compte, et non plus par jeton.
- Un log en cours de conversion compte dans la file ; ceux d'un compte bloqué sont convertis quand même.
- Un compte bloqué garde adresse et mot de passe, rendus au déblocage. Son mot de passe est contrôlé avant de dire qu'il est bloqué ; « mot de passe oublié » n'envoie rien.
- Secret changé ou perdu alors que des comptes sont bloqués : le serveur refuse de démarrer.

### À trancher

Propositions, rien n'est décidé :

- **Conservation** : prévue par guilde active. Recommandé : par compte actif, celui de l'un des expéditeurs du combat ; définir alors ce qui rend un compte actif (preuve par la clé, connexion ou envoi).
- **Rencontres** : revendication et rôle de la guilde, [rencontres.md](rencontres.md), « À trancher ».

## Lecture publique (décidé le 26 décembre 2026)

Codé dans le serveur (lot 2). Restent la limite de requêtes et le cache (lot 3), puis les pages du site (lot 4).

- Tout le monde voit les historiques, sans clé API ni compte. Remplace la lecture réservée aux membres de la guilde et la perte d'accès au départ.
- **Noms** : personnages affichés à tous. Noms de compte visibles seulement des visiteurs connectés à un compte de notre serveur ; un appareil ne les voit pas.
- Le masquage se fait dans la réponse du serveur, pas à l'affichage. Un cache distingue les deux versions.
- **Téléchargement du log d'origine bloqué pour tout le monde**, connecté ou non.
- Tous les combats sont publics, avec ou sans guilde, « à classer » compris.
- Pages de combat non indexées par les moteurs de recherche. Liste et combat sont la même page `/historique/` : la liste ne l'est donc pas non plus.
- Limite de requêtes par visiteur et cache des combats acceptés ; valeurs à régler pendant le développement.

## Masquage d'un joueur (décidé le 26 décembre 2026, à faire)

Demande d'anonymat et suppression de compte sont **deux démarches distinctes** : l'une n'entraîne ni ne propose l'autre.

- **Réservé à un joueur sans compte vérifié sur notre serveur.** S'il en a un, la demande est refusée, et on lui explique qu'il doit d'abord supprimer son compte, puis faire la demande.
- Demande directe, sans approbation : une clé API du même compte GW2 fait preuve.
- Nom de compte et personnage remplacés par « anon », pour tous les visiteurs, connectés ou non. **Aucun combat ni aucune rencontre n'est supprimé.**
- **Nom et description des rencontres** : son nom de compte et ses noms de personnages exacts y sont remplacés automatiquement. Il est prévenu que les surnoms peuvent rester.
- **Portée** : combats passés et futurs. **Définitif pour les combats passés**, sans annulation ; le joueur en est prévenu avant de confirmer.
- **Aucune trace** du pseudo ni du nom de compte, logs d'origine et données dérivées compris. Killproofs et premier down de l'aile effacés.
- **Seule trace gardée** : l'empreinte HMAC du nom de compte, calculée avec un secret du serveur gardé hors de la base. Elle fait reconnaître le joueur dans les combats futurs. Ni adresse IP de la demande, ni empreinte de la clé.
- **Logs d'origine (choisi par nous, annoncé au responsable)** : les fichiers où il apparaît sont supprimés, quel que soit leur expéditeur. Le combat reste, avec son JSON anonymisé, mais ne peut plus être recalculé. Même traitement pour les logs futurs.
- **Compte créé plus tard** : possible. Le joueur redevient visible dans les nouveaux combats seulement ; les anciens restent « anon ». Il en est prévenu avant de créer le compte. Déduit : l'empreinte HMAC est alors retirée.
- Déduit : la ligne `accounts` laissée par un compte supprimé garde le nom ; la demande d'anonymat l'efface aussi.
- Les sauvegardes gardent les noms jusqu'à leur échéance : le préciser au joueur.

## Suppression du compte (décidé le 26 décembre 2026)

- Preuve : le mot de passe.
- Combats, envois et rencontres sont gardés, dans la limite de « Conservation des historiques ». Le joueur n'est **pas** anonyme pour autant.
- Ses jetons de webhook sont révoqués (à faire, lot 24).
- Ses rencontres, vides comprises, n'ont plus de propriétaire : un joueur de la même guilde peut les revendiquer (à revoir avec la levée de la limitation). Conditions, et ce qui est validé ou interprété : [rencontres.md](rencontres.md), « Rencontre sans propriétaire ».

## Conservation des historiques (décidé le 26 décembre 2026, à faire)

**À revoir avant de coder** : règles écrites avant la levée de la limitation de guilde. Par guilde ou par compte : « À trancher », plus haut.

- **Compte actif pour une guilde** : compte vérifié dont l'appartenance à cette guilde a été prouvée depuis 30 jours au plus.
- **Sans aucun compte actif pour la guilde** : archivage 90 jours, puis suppression définitive. Personne ne lit les archives. Tout est restauré dès qu'un membre actif revient pendant ces 90 jours.
- **Départ, suppression ou détachement du dernier compte actif** : les historiques restent visibles encore 30 jours à partir de ce jour, puis sont archivés. **À confirmer** : sans départ, les 30 jours partent de la dernière preuve et ne s'ajoutent pas une seconde fois.
- **Avertissement** et invitation à créer un compte, à la consultation, pendant les 15 derniers jours des 30, dans tous les cas. Ensuite, le lien d'un combat archivé affiche « combat archivé », avec la même invitation.
- La suppression efface aussi les logs d'origine. Les sauvegardes disparaissent à leur propre échéance.
- Exception : le premier down de l'aile de chaque compte est gardé sans limite, sauf pour un joueur anon ([rencontres.md](rencontres.md)).
- Combat lié à plusieurs guildes : conservé tant que l'une d'elles a un compte actif.
- Log sans guilde : même règle, appliquée au compte de son expéditeur.

## Choisi par nous, à valider

- Même choix pour un expéditeur qui ne représentait aucune guilde, ou absent du log (nom de compte changé depuis, par exemple).
- Guildes possibles : celles dont il était membre à l'envoi **et** l'est encore. En attendant son choix, facultatif, le log est « à classer ». S'il ne reste qu'une guilde possible, elle est prise d'office ; s'il n'en reste aucune, rien n'est demandé.
- Le choix est définitif, et propre à chaque expéditeur d'un même fichier.
- Nom de compte et guildes de l'expéditeur sont figés à l'envoi. S'il part ensuite ou supprime son compte, le combat garde son étiquette, dans la limite de « Conservation des historiques ». Un log pas encore converti n'a pas de guilde.
- Un combat porte les guildes de tous ses logs. Un fichier déjà connu, envoyé par un autre joueur, suit la même règle avec la guilde de ce joueur. Renvoyé par le même joueur, il n'est réexaminé que s'il n'avait pas de guilde.
- La guilde représentée par chaque joueur du log est gardée en base telle quelle : la règle peut changer sans reconvertir.
- Un joueur parti sans repasser par le site peut encore donner l'étiquette de son ancienne guilde à ses combats, s'il la représente encore ou s'il n'avait qu'elle, jusqu'à sa prochaine preuve.
- L'appartenance aux guildes vaut 30 jours, puis doit être prouvée de nouveau avec la clé. Elle ne sert plus qu'au classement et, selon « À trancher », à la conservation et aux rencontres. Le site le fait seul si le joueur est connecté et si la clé est dans le navigateur.
- L'adresse mail est gardée en clair : il faut pouvoir y écrire. Le dire au joueur.
- Clé sur le serveur : une copie de travail reste dans le navigateur jusqu'à la déconnexion.
- Mot de passe oublié : la clé chiffrée est perdue et effacée, le joueur la saisit de nouveau.
- Changement d'adresse mail non proposé ; il faut supprimer le compte et le recréer.

## Chiffrement

Tout se calcule dans le navigateur, avec WebCrypto (donc `https` ou `localhost`), sans bibliothèque.

1. Adresse normalisée : espaces retirés autour, minuscules, ASCII seulement, 254 caractères au plus. Mot de passe en Unicode NFC, 12 caractères au moins.
2. `base = PBKDF2-HMAC-SHA256(mot de passe, sel = SHA-256("gw2-portail-v1|" + adresse), 600 000 tours, 256 bits)`
3. `preuve = HKDF-SHA256(base, sel vide, info "gw2-portail-v1|preuve", 256 bits)`, envoyée en base64url sans `=`.
4. `cléCoffre = HKDF-SHA256(base, sel vide, info "gw2-portail-v1|coffre", 256 bits)`, **jamais envoyée** ni écrite dans le stockage.
5. Coffre : AES-256-GCM, IV aléatoire de 12 octets, donnée associée `"gw2-coffre-v1|" + id du compte`. Forme : `v1.<iv>.<chiffré et étiquette>`, en base64url.

Le mot de passe ne quitte jamais le navigateur. Le serveur ne garde de la preuve qu'une empreinte Argon2id avec un sel aléatoire.

**Limites, à dire simplement au joueur** : un mot de passe faible peut être deviné par qui possède la base ; un site modifié par une personne malveillante pourrait lire ce qui y est tapé. Aucun site web ne peut l'exclure : ne jamais écrire « impossible ».

## Identité et sessions

`accounts.id` est l'identifiant unique. `gw2_id` et `name` sont des attributs. Deux genres de jeton, toujours liés à un compte vérifié :

| Jeton | Portées |
|---|---|
| `password` (session du site) | `upload` (envoyer des logs), `manage` (gérer le compte, associer un PC) ; voit aussi les noms de compte |
| `device` | `upload` |

Prouver un compte GW2 par la clé n'ouvre pas de session et ne donne aucun jeton : [historique.md](historique.md), « Preuve du compte GW2 ».

N'avoir aucune guilde ne révoque rien et ne refuse rien.

## API

Erreurs : `{"code", "message"}`, message en anglais pour le diagnostic ([correspondances.md](correspondances.md)). Une session est rendue ainsi : `{token, id, account_name, account_id, verified, scopes, expires_at}`. `account_id` est une chaîne.

| Appel | Session | Corps → réponse |
|---|---|---|
| `POST /api/challenges` | aucune | → 200 `{challenge, permissions, urls, expires_at}` |
| `POST /api/membership` | `manage` | `{challenge, subtoken}` → 200 profil ; 409 `different_account` si la clé est celle d'un autre compte GW2 |
| `GET /api/account` | `manage` | → profil : `{account_id, account_name, verified, email, vault, login_method, guild_count, membership_expires_at, language}` |
| `POST /api/email-links` | aucune | `{email, language, challenge, subtoken}` → 202 `{requested: true}` ; `language` : `fr` (si absent) ou `en`, celle de la page ; refus : « Créer un compte » |
| `PUT /api/account/language` | `manage` | `{language}` → 200 `{language}` ; 400 `bad_request` si la langue est inconnue |
| `POST /api/email-links/preview` | aucune | `{token}` → 200 `{email, account_name, purpose}`, `purpose` : `signup` ou `password_reset`, sans consommer |
| `POST /api/email-links/confirm` | aucune | `{token, password_proof}` → 201 session par mot de passe |
| `POST /api/sessions` | aucune | `{email, password_proof}` → 201 session ; 403 `invalid_credentials` |
| `POST /api/password-resets` | aucune | `{email}` → 202 |
| `PUT /api/password` | `manage` | `{password_proof, new_password_proof, vault}` → 200 `{changed: true}` ; 403 `invalid_credentials` |
| `GET`, `PUT`, `DELETE /api/vault` | `manage` | `{vault}`, ou `{stored}` en écriture ; 404 `vault_empty` |
| `POST /api/account/deletion` | `manage` | `{password_proof}` → 200 `{deleted: true}` |
| `GET /api/tokens`, `DELETE /api/tokens/{id}` | `manage` | → `{tokens: [{id, kind, name, created_at, expires_at, last_seen_at, current}]}`, accès en cours du compte, `kind` : `device` ou `site` ; en fermer un : `{revoked: true}` |
| `POST /api/pairings` | `manage` | → 201 `{code, expires_at}` |
| `GET /api/fights`, `/api/fights/{id}`, `/api/fights/{id}/details` | facultative | combats publics ; `account_name` des joueurs seulement avec une session `password` ; 410 `archive` |
| `GET /api/assignments` | `manage` | → `{total, fights: [{log_id, boss_id, boss_name, result, started_at, duration_ms, guild_ids}]}`, les 100 plus récents ; `guild_ids` : identifiants possibles, au moins deux ; liste vide sans guilde ; 403 `membership_expired` |
| `POST /api/assignments` | `manage` | `{logs: [log_id…], guild_id}`, 100 au plus → 200 `{assigned}` ; 409 `not_assignable` si un seul ne peut pas l'être, et rien n'est alors classé ; 403 `membership_expired` |
| `GET /api/logs/{id}` | `upload` | état d'un log ; un appareil : ses logs ; le site : ceux de son compte |

Dans le profil : `vault` est un booléen, `login_method` vaut `password`, `guild_count` est le nombre de guildes du joueur.

Autres codes : `invalid_email` (400, adresse invalide), `invalid_link` (403, lien inconnu, expiré ou déjà utilisé), `email_disabled` (503, envoi de mails non réglé), `account_not_verified` (403), `email_taken` (409, à la confirmation), et ceux déjà en place.

### Créer un compte

`POST /api/email-links` et `POST /api/membership` prennent la même preuve : `challenge` rendu par `POST /api/challenges`, `subtoken` fabriquée avec. Refus communs : 400 `bad_request`, 403 `invalid_challenge` (inconnu, expiré ou déjà utilisé), 403 `invalid_subtoken`, 502 `gw2_unavailable` (API officielle en panne), 429 `rate_limited` avec `Retry-After`.

`POST /api/email-links` contrôle dans cet ordre :

1. 400 `invalid_email`, 400 `bad_request` (langue inconnue), puis 503 `email_disabled` : le défi n'est pas consommé, il peut resservir.
2. La preuve. Ensuite, tout nouvel essai demande un nouveau défi et une nouvelle sous-clé.
3. 409 `already_verified` ; rien n'est modifié, un compte vérifié ne change que par sa propre session.
4. 429 `rate_limited` : 3 mails par adresse en 15 minutes, 5 demandes par compte GW2 et par heure.

Règles :

- `/api/email-links` et `/api/password-resets` répondent pareil, et aussi vite, que l'adresse soit connue ou non. Une adresse déjà prise reçoit un mail qui le dit. Une connexion avec une adresse inconnue coûte le même calcul.
- Lien du mail : `<SITE_URL>/compte/#lien=<jeton>`, 24 heures à la création, 1 heure à la réinitialisation, une seule fois. Il est dans le fragment, retiré dès sa lecture, et n'agit pas sans action du joueur. La page affiche le compte GW2 concerné : on peut avoir saisi l'adresse d'un autre.
- Une nouvelle demande annule le lien précédent du même compte, même si l'adresse demandée est déjà prise : sinon, l'ancien lien le révélerait.
- Envoyer des logs ne demande pas une preuve de moins de 30 jours.
- Réinitialiser efface le coffre et ferme toutes les sessions du site. Changer de mot de passe remplace le coffre dans la même transaction (`vault` nul : effacé) et ferme les autres sessions.
- Supprimer le compte efface adresse, empreinte, coffre et guildes, et ferme tous les accès. La ligne `accounts` redevient un compte non vérifié, qui garde le nom. Règles : « Suppression du compte ».
- Débit limité par IP, et par adresse mail pour les connexions et les mails.
- Ni adresse mail, ni preuve, ni coffre, ni lien dans un journal. Seule exception : le mot de passe d'un compte initial, ci-dessous.

### Compte initial du serveur local

**Demandé et décidé** (26 décembre 2026) : un compte est créé systématiquement depuis `GW2_API_KEY` et `FIRST_MAIL` de `.env.local`, avec un mot de passe aléatoire lisible dans le journal du serveur jusqu'à son changement. Serveur local seulement. Usage : [serveur/LISEZMOI.md](../serveur/LISEZMOI.md). Code : `serveur/initial_account.go`.

- `local.sh lancer` fabrique une sous-clé de 5 minutes (permission `account`, limitée à `/v2/tokeninfo` et `/v2/account`). Le serveur reçoit l'adresse et la sous-clé par un fichier (`INITIAL_ACCOUNT_FILE`), jamais la clé. Aucune route HTTP.
- Compte GW2 vérifié comme pour toute création, mais sans mail : l'adresse n'est pas confirmée.
- `accounts.initial_password` dit que le mot de passe est encore celui du journal. Il n'est pas gardé en clair : chaque démarrage en tire un autre, même sans sous-clé valable, efface le coffre et ferme les sessions du site, comme une réinitialisation. Les appareils restent.
- Changement, réinitialisation, détachement et suppression retirent l'indicateur. Changer pour le même mot de passe ne le retire pas.
- Un mot de passe choisi n'est jamais remplacé, que le compte soit trouvé par l'adresse ou par le compte GW2. Tant qu'il est initial, une nouvelle valeur de `FIRST_MAIL` corrige l'adresse.
- **Choisi par nous, à valider** : un compte supprimé par son joueur est recréé au `lancer` suivant ; pour l'éviter, retirer les variables de `.env.local`.
- Inactif sans `INITIAL_ACCOUNT_FILE`, et refusé si une des `ALLOWED_ORIGINS` n'est pas `localhost`, `127.0.0.1` ou `::1` : un serveur déployé ne l'active pas par accident.
- Le serveur calcule la preuve comme `deriveKeys` (`src/lib/encryption.js`). `serveur/testdata/password-proof.json`, calculé par le code du site, est contrôlé par les tests des deux côtés.

## Risques connus

- Une clé API volée à un joueur **sans** compte vérifié permet de créer ce compte avec une autre adresse, donc d'envoyer des logs. La levée de la limitation de guilde étend ce risque à tous les joueurs. Remède : supprimer la clé chez ArenaNet, puis `account detach` sur le serveur.
- Une clé API volée permet de demander l'anonymat d'un joueur **sans** compte, sans retour possible pour les combats passés. Elle ne permet ni de masquer un joueur qui a un compte, ni de supprimer des rencontres. L'adresse IP n'étant pas gardée, rien n'aide à en retrouver l'auteur.
- Déduit : un compte créé avec une clé volée empêche aussi le vrai joueur de demander l'anonymat, et le rend de nouveau visible s'il était anon. Même remède : `account detach`.
- Qui connaît l'adresse d'un joueur peut gêner sa connexion en épuisant la limite d'essais. Ces limites sont propres à chaque exemplaire du serveur et repartent à zéro à son redémarrage.
- Coffre modifié par un autre appareil pendant un changement de mot de passe : l'ancien contenu l'emporte.
- Un mail en échec n'est pas renvoyé : le joueur refait sa demande.

## À vérifier

- Parcours entier avec la vraie API et un vrai fournisseur de mails (réception, indésirables, port 465), dans Firefox et Safari, et en iframe.
- Classement avec un vrai joueur membre de deux guildes, et noms de guildes lus chez ArenaNet.
- Vitesse de la liste avec beaucoup de combats.
