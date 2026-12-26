# Compte utilisateur : contrat entre le site et le serveur

Clé API dans le navigateur et preuve par sous-clé : [compte-api.md](compte-api.md), [historique.md](historique.md).

## Demandé (25 décembre 2026)

- Le site s'utilise sans créer de compte. La clé API donne alors le nom de compte, gardé tel quel en base ; il n'est pas l'identifiant unique de l'utilisateur.
- Un membre lit les comptes rendus PVE de ses guildes (plusieurs possibles), et d'elles seules.
- Envoyer des logs demande un **compte vérifié** : adresse mail associée, puis confirmée, puis mot de passe créé.
- Un compte vérifié peut garder sa clé API sur le serveur, chiffrée. Ni l'administrateur de la base ni celui du site ne doivent pouvoir la déchiffrer.
- Le profil propose de garder la clé dans le navigateur ou sur le serveur.
- Un bouton de déconnexion efface toutes les données locales du navigateur.
- Textes pour des joueurs non informaticiens : protections en place ; ce que le site permet avec et sans clé ; notice de l'import automatique des logs, côté site et côté PC (Windows, Mac, Linux). Ils apprennent à se servir des outils, sans détail technique.
- « Mes appareils » va dans la gestion du compte.

Le 26 décembre 2026 :

- **Un log appartient à la guilde que son expéditeur représente en jeu pendant le combat** (`guildID` d'Elite Insights), si elle est admise et s'il en était membre prouvé à l'envoi.
- S'il en représentait une autre, il choisit sur le site parmi les guildes admises dont il est membre. S'il n'y en a qu'une, elle est prise d'office.
- L'accès d'un PC dure 30 jours, prolongés à chaque preuve d'appartenance sur le site.
- Les guildes autorisées et le serveur de mails se règlent par variables d'environnement : [serveur/LISEZMOI.md](../serveur/LISEZMOI.md).

## Choisi par nous, à valider

- Même choix pour un expéditeur qui ne représentait aucune guilde, ou absent du log (nom de compte changé depuis, par exemple).
- Guildes possibles : admises, dont il était membre à l'envoi **et** l'est encore. En attendant son choix, le log est « à classer » et n'est lisible par aucune guilde. S'il ne reste qu'une guilde possible, elle est prise d'office ; s'il n'en reste aucune, rien n'est demandé.
- Le choix est définitif, et propre à chaque expéditeur d'un même fichier.
- Nom de compte et guildes de l'expéditeur sont figés à l'envoi. S'il part ensuite ou supprime son compte, sa guilde garde le combat. Un log pas encore converti n'a pas de guilde.
- Un combat appartient aux guildes de tous ses logs. Un fichier déjà connu, envoyé par un autre joueur, suit la même règle avec la guilde de ce joueur. Renvoyé par le même joueur, il n'est réexaminé que s'il n'avait pas de guilde.
- La guilde représentée par chaque joueur du log est gardée en base telle quelle : la règle peut changer sans reconvertir.
- Un jeton d'administration n'a pas de compte : son log n'appartient à aucune guilde et reste invisible sur le site, sauf si un membre envoie aussi ce fichier ou un autre log du même combat.
- Un joueur parti sans repasser par le site peut encore envoyer à son ancienne guilde, s'il la représente encore ou s'il n'avait qu'elle, jusqu'à la fin de l'accès de son PC (30 jours).
- L'appartenance aux guildes vaut 30 jours, puis doit être prouvée de nouveau avec la clé. Le site le fait seul si la clé est dans le navigateur.
- Une session ouverte avec la seule clé ne fait que lire, même si le compte est vérifié : une clé volée ne donne ni les appareils, ni le profil.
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

**Limites, à dire simplement au joueur** : un mot de passe faible peut être deviné par qui possède la base ; un site modifié par un administrateur malveillant pourrait lire ce qui y est tapé. Aucun site web ne peut l'exclure : ne jamais écrire « impossible ».

## Identité et sessions

`comptes.id` est l'identifiant unique. `gw2_id` et `nom` sont des attributs. Trois genres de jeton :

| Session | Portées |
|---|---|
| clé (`POST /api/connexions`) | `lecture` |
| mot de passe (compte vérifié) | `lecture`, `envoi`, `gestion` |
| appareil | `envoi`, seulement si son compte est vérifié |

Un joueur sorti de toutes les guildes admises perd ses sessions par clé, ses appareils et la lecture. Sa session par mot de passe garde la gestion du profil ; lire, envoyer et associer un appareil y répondent 403 `guilde`.

## API

Erreurs : `{"erreur", "code"}`. Une session est rendue ainsi : `{jeton, id, compte, compte_id, verifie, portees, expire_le}`. `compte_id` est une chaîne.

| Appel | Session | Corps → réponse |
|---|---|---|
| `POST /api/defis` | aucune | inchangé |
| `POST /api/connexions` | aucune | inchangé → 201 session |
| `POST /api/appartenance` | gestion | `{defi, sous_cle}` → 200 profil ; 409 `autre_compte` si la clé est celle d'un autre compte GW2 |
| `GET /api/compte` | site | → profil : `{compte_id, compte, verifie, courriel, coffre, connexion, guildes, appartenance_expire_le}` |
| `POST /api/courriels` | par clé, compte non vérifié | `{courriel}` → 202 ; 409 `deja_verifie` |
| `POST /api/courriels/apercu` | aucune | `{jeton}` → 200 `{courriel, compte, but}`, `but` : `creation` ou `reinitialisation`, sans consommer |
| `POST /api/courriels/confirmer` | aucune | `{jeton, preuve}` → 201 session par mot de passe |
| `POST /api/sessions` | aucune | `{courriel, preuve}` → 201 session ; 403 `identifiants` |
| `POST /api/oublis` | aucune | `{courriel}` → 202 |
| `PUT /api/mot-de-passe` | gestion | `{preuve, nouvelle_preuve, coffre}` → 200 ; 403 `identifiants` |
| `GET`, `PUT`, `DELETE /api/coffre` | gestion | `{coffre}` ; 404 `coffre_vide` |
| `POST /api/compte/suppression` | gestion | `{preuve}` → 200 |
| `GET /api/jetons`, `DELETE /api/jetons/{id}` | site | inchangé ; une session par clé ne voit et ne ferme qu'elle-même |
| `POST /api/associations` | gestion | inchangé |
| `GET /api/combats`, `/api/combats/{id}` | lecture | seulement les combats des guildes du joueur ; 403 `appartenance` si la preuve a plus de 30 jours, 403 `guilde` sans guilde admise |
| `GET /api/classements` | gestion | → `{total, combats: [{log_id, boss_id, boss_nom, resultat, debut, duree_ms, guildes}]}`, les 100 plus récents ; `guildes` : identifiants possibles, au moins deux ; 403 `appartenance` ou `guilde` |
| `POST /api/classements` | gestion | `{logs: [log_id…], guilde}`, 100 au plus → 200 `{classes}` ; 409 `classement` si un seul ne peut pas l'être, et rien n'est alors classé ; 403 `appartenance` ou `guilde` |
| `GET /api/logs/{id}` | appareil, site | un appareil : ses logs ; le site : ceux de son compte et des combats qu'il peut lire |

Dans le profil : `coffre` est un booléen, `connexion` vaut `cle` ou `mot_de_passe`, `guildes` est le nombre de guildes admises du joueur, `courriel` est nul dans une session par clé.

Autres codes : `courriel` (400, adresse invalide), `lien` (403, lien inconnu, expiré ou déjà utilisé), `courriel_ferme` (503, envoi de mails non réglé), `non_verifie` (403), `courriel_pris` (409, à la confirmation), et ceux déjà en place.

Règles :

- `/api/courriels` et `/api/oublis` répondent pareil, et aussi vite, que l'adresse soit connue ou non. Une adresse déjà prise reçoit un mail qui le dit. Une connexion avec une adresse inconnue coûte le même calcul.
- Lien du mail : `<SITE>/compte/#lien=<jeton>`, 24 heures à la création, 1 heure à la réinitialisation, une seule fois. Il est dans le fragment, retiré dès sa lecture, et n'agit pas sans action du joueur. La page affiche le compte GW2 concerné : on peut avoir saisi l'adresse d'un autre.
- Une nouvelle demande annule le lien précédent du même compte, même si l'adresse demandée est déjà prise : sinon, l'ancien lien le révélerait.
- Seules les guildes admises du joueur sont enregistrées, pas les autres. Envoyer des logs ne demande pas une preuve de moins de 30 jours.
- Réinitialiser efface le coffre et ferme toutes les sessions du site. Changer de mot de passe remplace le coffre dans la même transaction (`coffre` nul : effacé) et ferme les autres sessions.
- Supprimer le compte efface adresse, empreinte, coffre et guildes, et ferme tous les accès. Les combats restent. La ligne `comptes` redevient un compte non vérifié.
- Débit limité par IP, et par adresse mail pour les connexions et les mails.
- Ni adresse mail, ni preuve, ni coffre, ni lien dans un journal.

## Risques connus

- Une clé API volée à un joueur **sans** compte vérifié permet de créer ce compte avec une autre adresse, donc d'envoyer des logs. Remède : supprimer la clé chez ArenaNet, puis `compte detacher` sur le serveur.
- Qui connaît l'adresse d'un joueur peut gêner sa connexion en épuisant la limite d'essais. Ces limites sont propres à chaque exemplaire du serveur et repartent à zéro à son redémarrage.
- Coffre modifié par un autre appareil pendant un changement de mot de passe : l'ancien contenu l'emporte.
- Un mail en échec n'est pas renvoyé : le joueur refait sa demande.

## À vérifier

- Parcours entier avec la vraie API et un vrai fournisseur de mails (réception, indésirables, port 465), dans Firefox et Safari, et en iframe.
- Classement avec un vrai joueur membre de deux guildes admises, et noms de guildes lus chez ArenaNet.
- Vitesse de la liste avec beaucoup de combats.
