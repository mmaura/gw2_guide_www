# À faire

Un lot = un agent neuf, environ 25 appels d'outils. Ne lire que la mémoire citée par le lot. Lot fini : le retirer d'ici, corriger la mémoire concernée. Lignes relevées le 26 décembre 2026 : les retrouver par le nom si elles ont bougé.

Ordre, un seul lot à la fois (validé par le responsable le 26 décembre 2026) :

1. Lot 15, choix de la méthode de traduction : **terminé**, résultat dans [conventions.md](conventions.md).
2. Lots 1, 5 et 6 : suppressions, pour ne pas renommer du code qui va disparaître.
3. Lots 14 puis 16 : passage à l'anglais.
4. Lots 17a à 17k : traduction.
5. Lots 2, 3, 4, puis 7 à 11, écrits directement en anglais et traduisibles. Leurs noms français de fichiers, routes et champs se lisent alors dans la table du lot 16a. Tout texte va dans les deux catalogues ; une page citée vaut pour ses deux langues, captures comprises. Le lot 10 attend une réponse, sans retenir les autres.

Les lots 12 et 13 sont indépendants, mais pas pendant les nuits du lot 16.

Contrôles communs :

- Serveur : `sh serveur/local.sh tester` (gofmt, vet, tests avec PostgreSQL).
- Site : `npm test`, puis `PUBLIC_API=http://127.0.0.1:8787 npm run build`.
- Affichage : `npm run -s captures -- /historique/ --largeurs 320,880`, seul puis avec `--iframe`.

## À trancher avec le responsable

- Table des noms du [lot 16a](#lot-16a-table-des-noms-en-local), une fois écrite.
- Avant le lot 17c : recherche anglaise, combats en anglais et textes autour des guides, « Recommandé, à valider » dans [conventions.md](conventions.md).

Masquage d'un joueur : questions en tête du [lot 10](#lot-10-masquage-dun-joueur--serveur), à poser au moment de le commencer.

Les interprétations « à confirmer » de [compte-utilisateur.md](compte-utilisateur.md) s'appliquent en attendant.

## Lot 1. Retrait de l'administration

- **But** : plus de jeton ni d'envoi sans compte. Les tâches du serveur se font en ligne de commande.
- **Lire** : [compte-utilisateur.md](compte-utilisateur.md), « Identité et sessions ».
- **À retirer** : la commande `jeton creer` (`serveur/main.go:21`, `:46`, `:66`) ; le genre `admin` (`serveur/jetons.go:28`, `:37`) ; les cas `j.Compte == nil` (`serveur/acces.go:94`, `:131`, `:149`, `serveur/api.go:335`, `:400`, `serveur/details.go:543`).
- **À garder** : `jeton lister`, `jeton revoquer`, `log relancer-echecs`, `compte detacher`.
- **Migration** (à la fin de `serveur/base.go:36`) : révoquer les jetons `admin`. Garder leurs lignes, car `logs.jeton_id` les désigne, donc aussi la contrainte de genre. Leurs logs restent sans guilde, donc invisibles.
- **Outils** : `serveur/local.sh:4` (aide) ; `serveur/bout-en-bout.sh:37` (`nouveau_jeton`, appelé en `:54` et `:97`) crée un jeton d'administration pour tout le test. Insérer plutôt par `sql` un compte vérifié, sa guilde et son jeton (empreinte : SHA-256 en hexadécimal, `serveur/base.go:254`), et régler `GUILDES`. Le contrôle « connexion fermée sans guilde » passe dans la partie `smtp`. Le compte détaché plus loin ne doit pas être celui qui envoie.
- **Tests** : `serveur/serveur_test.go:100` fabrique le jeton d'administration de tous les tests (27 emplois de `b.jeton`) : le remplacer là par un compte vérifié membre d'une guilde admise. Voir aussi `serveur_test.go:341`, `comptes_test.go:292`, `profil_test.go:475`, `:487`, `:875-889`.
- **Documentation** : `serveur/LISEZMOI.md:9`, `:24`, `:50`.
- **Fini quand** : `grep -rni admin serveur` ne montre plus que les anciennes migrations, la nouvelle et le test de celle-ci ; un ancien jeton `admin` répond 401 après migration ; contrôles du serveur et `sh serveur/bout-en-bout.sh <log>` passent (sans log disponible, le dire).

## Lot 2. Lecture publique et noms masqués : serveur

- **But** : lire les combats sans jeton, noms de compte masqués par le serveur ; envoi et gestion inchangés.
- **Dépend de** : lot 1.
- **Lire** : [compte-utilisateur.md](compte-utilisateur.md), « Lecture publique » et « Identité et sessions ».
- **Fichiers** : `serveur/api.go:56-58` (routes), `:178` (`protege`), `:313` (`log`), `:354` (`combat`), `:394` (`combats`) ; `serveur/details.go:48` et `:380` (joueurs du détail), `:535` (`combatLisible`) ; `serveur/acces.go:38` (`combatVisible`), `:130` (`guildesLisibles`, encore utilisée par `classement.go:54` et `:98`).
- **Jeton facultatif** : absent, périmé ou révoqué, il vaut « visiteur » et ne donne jamais 401 sur ces trois routes. Seule une session `mot_de_passe` voit les noms de compte ; une session par clé, retirée au lot 5, vaut « visiteur ».
- **Combats publics** : garder `combatVisible`, avec les guildes admises (`a.config.Guildes`) au lieu de celles du joueur. Les combats « à classer » restent ainsi cachés : 404 `combat`.
- **Masquage** : une seule fonction pour `/api/combats/{id}` et `/details`. Champ `compte` absent, pas vide ni remplacé.
- **Ne devient pas public** : `GET /api/logs/{id}`. Aucune route ne donne le log d'origine : ne pas en ajouter.
- **À retirer** : le filtre par guilde du joueur à la lecture, y compris dans `log` (`serveur/api.go:334`) : une session n'y suit plus que les logs de son compte.
- **Tests à revoir** : `profil_test.go:457`, `:505`, `:569`, `:690` ; `comptes_test.go:198` ; `details_test.go:220`.
- **Documentation** : `serveur/LISEZMOI.md:24`, `:37-40`, `:50` ; contrôle « sans jeton : lecture » de `serveur/bout-en-bout.sh`, qui attend 401.
- **Fini quand** : les trois routes répondent 200 sans jeton ; tests des noms sans jeton, jeton périmé, appareil, session par clé (masqués), session par mot de passe (affichés) ; aucune réponse masquée ne contient un nom de compte du log ; contrôles du serveur passent.

## Lot 3. Protection : débit, cache, moteurs de recherche

- **But** : éviter qu'un visiteur ne bloque les autres, et garder les combats hors des moteurs de recherche.
- **Dépend de** : lot 2.
- **Lire** : [compte-utilisateur.md](compte-utilisateur.md), « Lecture publique ».
- **Débit** : nouvelle limite par adresse sur les trois routes de combats, séparée de `limiteIP` (20 par minute, partagée avec la connexion) : `serveur/debit.go:74`, `serveur/api.go:32` et `:45`, `serveur/config.go:84`. Valeur choisie pendant le lot, réglable par variable d'environnement.
- **Cache** : `/details` relit le JSON à chaque appel, un à la fois (`serveur/details.go:588`). Garder en mémoire le détail complet, en nombre ou taille limités, et masquer une **copie** à chaque réponse. Si la réponse compressée est gardée, une entrée par version (avec ou sans noms). Contrôler la visibilité du combat avant de lire le cache ; un log reconverti ou un nouveau log principal doit donner une nouvelle entrée.
- **Réponses** : garder `Cache-Control: no-store` (`serveur/api.go:145`), sinon un cache extérieur mélangerait les deux versions.
- **Moteurs de recherche** : `<meta name="robots" content="noindex">` dans le HTML de `/historique/`, par une option de `src/layouts/Base.astro:16`. Pas de blocage par `robots.txt` : le moteur ne lirait pas `noindex`. En-tête `X-Robots-Tag: noindex` sur l'API.
- **Documentation** : `serveur/LISEZMOI.md` (variables), valeurs choisies dans [rendu-combats.md](rendu-combats.md).
- **Fini quand** : tests du 429 avec `Retry-After`, de la connexion non touchée par cette limite, et des deux versions lues à la suite dans les deux sens ; `noindex` présent sur `/historique/` et `/en/history/` seulement ; contrôles du serveur et du site passent.

## Lot 4. Lecture publique : site

- **But** : page Historique ouverte à tous, sans écran de connexion ; noms de compte pour un visiteur connecté à son compte.
- **Dépend de** : lots 2 et 3.
- **Lire** : [rendu-combats.md](rendu-combats.md), « Demandé » ; [compte-utilisateur.md](compte-utilisateur.md), « Lecture publique ».
- **Fichiers** : `src/pages/historique/index.astro:18-30` (écran de connexion), `:57` (`afficher`), `:75` (`verifier`), `:87` (`rappeler`, à garder pour un visiteur connecté), `:155` (connexion par clé, à retirer) ; `src/lib/historique.js:267-269` (envoyer le jeton s'il existe, sinon rien), `:9`, `:18` et `:29` (messages) ; `src/lib/rendu-combat.js:77` et `:155` (compte absent : personnage seul, sinon « Joueur » et son numéro) ; `tests/session.test.mjs`, `tests/serveur-simule.mjs`.
- **Connexion** : remplacer « Se connecter avec ma clé » (`:21`) par un lien discret vers `/compte/`, pour se connecter ou créer un compte et voir les noms de compte. À la connexion ou à la déconnexion, relire le combat ; aucun nom de compte ne doit rester affiché après la déconnexion.
- **Attention** : la visite de cette page renouvelait la preuve d'appartenance (`profil()`, `src/lib/historique.js:183`). Le garder en arrière-plan pour un joueur connecté : l'accès de son PC et l'activité de sa guilde en dépendent. Son échec n'empêche pas de lire.
- **Textes** : `src/pages/compte/index.astro:14`, `:185`, `:195`, `:214`, `:254`, `:281` ; `src/fonctions.js:24` ; `README.md:25`. Dire avant l'envoi que les combats sont publics avec les noms de personnage, et que les noms de compte sont réservés aux visiteurs connectés à leur compte.
- **Fini quand** : liste et combat s'affichent dans un navigateur vide, seuls et en iframe, sans nom de compte ; les noms de compte s'affichent après connexion par mot de passe ; contrôles du site et captures sans anomalie.

## Lot 5. Retrait de la connexion par clé : serveur

- **But** : la clé prouve un compte GW2 et ses guildes, sans ouvrir de session.
- **Dépend de** : lot 1. Avancé avant les lots 2 à 4 : la page Historique demande alors une session par mot de passe, jusqu'au lot 4. **Enchaîner avec le lot 6** : entre les deux, le site ne peut plus créer de compte (sans effet, rien n'est déployé).
- **Lire** : [compte-utilisateur.md](compte-utilisateur.md), « Identité et sessions » et « API » ; [historique.md](historique.md), « Preuve du compte GW2 ».
- **À retirer** : `POST /api/connexions` (`serveur/api.go:60`, `serveur/comptes.go:123`) ; le genre `cle` (`serveur/jetons.go:29`, `:43`, `serveur/profil.go:111`) ; la portée `lecture` et les accès `session` et `suivi` (`serveur/jetons.go:16-24`), qui se confondent alors avec `gestion` et `envoi`.
- **À garder** : `POST /api/defis`, `prouver` (`serveur/comptes.go:69`), `serveur/gw2.go`, `POST /api/appartenance`, `enregistrerCompte` et `enregistrerGuildes`.
- **Création de compte** : elle dépend aujourd'hui de la session par clé (`serveur/api.go:68`, `demanderCompte` dans `serveur/profil.go:202`). `POST /api/courriels` devient sans session, avec `{courriel, defi, sous_cle}` : il prouve le compte, refuse sans guilde admise (403 `guilde`) ou si le compte est vérifié (409 `deja_verifie`), enregistre compte et guildes, puis envoie le mail. La réponse ne dit toujours pas si l'adresse est connue.
- **Migration** : révoquer les jetons `cle`, garder les lignes.
- **Tests** : `b.connecter` et `b.site` (`serveur/comptes_test.go:101-112`) ouvrent la session par clé de presque tous les tests : changer d'abord ces fonctions.
- **Documentation** : `serveur/LISEZMOI.md`, tableau des routes ; message de `compte detacher` (`serveur/main.go:117`).
- **Fini quand** : tests de la création (réussie, sous-clé refusée, sans guilde, déjà vérifié, adresse prise) et de la preuve par `/api/appartenance` ; `/api/connexions` répond 404 ; un ancien jeton `cle` répond 401 ; contrôles du serveur passent.

## Lot 6. Retrait de la connexion par clé : site

- **But** : une seule connexion, par adresse mail et mot de passe. Succès des guides inchangés.
- **Dépend de** : lot 5.
- **Lire** : [compte-utilisateur.md](compte-utilisateur.md), « API » ; [compte-api.md](compte-api.md), « En place ».
- **Fichiers** : `src/lib/historique.js:59` (`session`), `:133` (`connecter`, à retirer), `:194` (`associerCourriel` : envoyer la preuve avec l'adresse) ; `src/pages/compte/index.astro:53`, `:80-81`, `:136-146`, `:361-365` (états `lecture` et `!mdp`), `:612` ; `tests/serveur-simule.mjs:16`, `:37`, `tests/historique.test.mjs`, `tests/session.test.mjs`.
- **Avant le lot 4** : retirer aussi la connexion par clé de `src/pages/historique/index.astro:21` et `:155`, au profit d'un lien vers `/compte/`.
- **Attention** : sans session, le site ne sait pas si le compte est déjà vérifié : proposer « se connecter » et « créer un compte », et traiter 409 `deja_verifie`. Une session `cle` restée dans le navigateur est effacée, sans toucher à la clé API.
- **Fini quand** : tests de la création sans session et d'une ancienne session `cle` ; aucun texte ne parle de se connecter avec sa clé ; succès affichés avec la clé seule ; contrôles du site et captures de `/compte/` sans anomalie.

## Lot 7. Archivage et restauration

- **But** : cacher les historiques sans compte actif, les rendre au retour d'un membre.
- **Dépend de** : lots 2, 3 et 5.
- **Lire** : [compte-utilisateur.md](compte-utilisateur.md), « Conservation des historiques ».
- **Fichiers** : `serveur/base.go:36` (migrations), `serveur/acces.go:164` (`enregistrerGuildes`, preuve et départ), `serveur/profil.go:123` (`detacher`, aussi appelé à la suppression) et `:334` (`confirmer`, le compte devient vérifié), les trois routes de combats.
- **Proposé** : garder une date d'archivage par guilde, et par compte pour les logs sans guilde. Chaque preuve d'un compte vérifié, et chaque départ, suppression ou détachement d'un compte encore actif, la met à 30 jours plus tard. Date passée : archivé ; 90 jours après : à supprimer. Aucune tâche périodique pour archiver ni restaurer. À la migration : 30 jours à partir de ce jour.
- **Attention** : un départ efface `compte_guildes` : lire les guildes perdues avant. Un PC peut encore envoyer pour une guilde devenue inactive. Un ancien log sans ligne dans `envois` n'a ni guilde ni compte : lui donner aussi une échéance.
- **Réponse** : combat archivé, 410 avec le code `archive`, sans autre donnée ; « à classer » reste en 404.
- **Fini quand** : tests à 29 et 31 jours de la dernière preuve, puis d'un départ et d'une suppression du dernier compte actif (rien d'archivé le jour même) ; retour d'un membre, deux guildes, log sans guilde ; un combat archivé est absent de la liste, et ses deux routes répondent 410, même s'il était en cache.

## Lot 8. Suppression définitive

- **But** : effacer après 90 jours d'archivage.
- **Dépend de** : lot 7.
- **Lire** : même section que le lot 7.
- **Fichiers** : `serveur/base.go:68-111` (liens entre tables), `:262-266` (chemins), `serveur/file.go:60` (exemple de nettoyage), `serveur/main.go:131` (tâches de fond ; plusieurs exemplaires du serveur possibles).
- **À effacer** : log d'origine et JSON (`logs.chemin`, `logs.chemin_json`), puis `logs`, `combats`, `joueurs`, `envois`.
- **Attention** : `logs.combat_id` n'a pas de suppression en cascade : effacer les logs avant le combat. Revérifier dans la transaction qu'aucun membre n'est revenu. Un arrêt entre base et fichiers ne doit laisser aucun fichier orphelin. Traiter aussi les logs sans combat (échec, en attente).
- **Fini quand** : tests à 89 et 91 jours d'archivage, retour simultané d'un membre et arrêt au milieu ; plus aucune ligne ni aucun fichier après suppression, et le lien répond 404 `combat`.

## Lot 9. Avertissement et invitation

- **But** : prévenir pendant les 15 jours avant l'archivage, et inviter à créer un compte.
- **Dépend de** : lots 4, 6 et 7.
- **Lire** : même section que le lot 7.
- **Fichiers** : `serveur/combats.go:98` (forme `Combat` : ajouter `archivage_le`, seulement pendant ces 15 jours), `src/pages/historique/index.astro:101` (liste) et `:130` (combat), `src/lib/historique.js:7` (message `archive`), `tests/serveur-simule.mjs`.
- **Lien d'un combat archivé** : « combat archivé », avec la même invitation, sur la réponse 410 `archive`.
- **Attention** : se connecter par mot de passe sans clé dans le navigateur ne prouve pas l'appartenance. Le texte doit aussi s'adresser aux membres déjà inscrits : se connecter, avec sa clé API enregistrée.
- **Fini quand** : tests à 16 et 14 jours de l'archivage, après un départ, et avec deux guildes (la plus tardive compte) ; avertissement daté et lien vers `/compte/` visibles sur un combat concerné, absents des autres ; lien d'un combat archivé ; captures à 320 et 880 px.

## Lot 10. Masquage d'un joueur : serveur

**Avant de coder, poser ces questions au responsable** (il l'a demandé). Ne rien appliquer d'office.

1. **Comment obtenir l'empreinte SHA-256 de la clé ?** Le serveur ne reçoit aujourd'hui qu'une sous-clé temporaire, différente à chaque demande.
   - **Calculée par le navigateur (recommandé)** : la clé ne quitte pas le navigateur, la règle d'AGENTS.md ne change pas.
     Mais le serveur ne peut pas vérifier l'empreinte ; seule la sous-clé prouve le compte.
   - **Vraie clé envoyée au serveur** : empreinte sûre, calculée par le serveur, qui oublie ensuite la clé.
     Mais la clé transite par notre serveur : nouvelle exception à la règle d'AGENTS.md, à annoncer au joueur.
2. **Comment reconnaître le compte dans les combats futurs sans garder son nom ?** Recommandé : garder seulement une empreinte du nom de compte, calculée avec un secret du serveur (HMAC), secret hors de la base. C'est encore une trace indirecte : le dire au responsable et au joueur. Un nom de compte changé ensuite n'est plus reconnu : nouvelle demande.
3. **Que deviennent les logs d'origine concernés ?** Réécrits sans le nom (outil à créer, format à préserver) ou supprimés (plus simple, mais le combat ne peut plus être recalculé). Même choix pour les logs futurs.
4. **Que devient le compte du joueur sur notre serveur, s'il en a un ?** Il contient son nom et son identifiant GW2 : le supprimer, ou refuser la demande tant qu'il existe. Dire aussi s'il peut en recréer un.

- **But** : un joueur se fait remplacer par « anon », sans approbation.
- **Dépend de** : lots 3 et 5. À faire avant la mise en ligne.
- **Lire** : [compte-utilisateur.md](compte-utilisateur.md), « Masquage d'un joueur ».
- **Fichiers** : `serveur/base.go:36` (migration : demandes de masquage), `serveur/comptes.go:69` (`prouver`), `serveur/debit.go:74` et `:84` (débit, `adresseClient` : l'IP du demandeur, pas celle du proxy), la fonction de masquage du lot 2, `serveur/details.go:104` (nom des acteurs de la carte).
- **Route proposée** : `POST /api/masquages`, sans session, avec `{defi, sous_cle}` et l'empreinte selon la réponse. Ne pas exiger de guilde admise : un joueur de passage doit pouvoir le demander. Ne pas créer de compte.
- **Noms à effacer, en base** (`serveur/base.go`) : `joueurs.compte` et `joueurs.personnage` (`:88-89`), clés de `logs.portees` (`:150`), `envois.nom` (`:154`), `comptes.nom` et `comptes.gw2_id` (`:40-41`, selon la question 4).
- **Noms à effacer, en fichiers** : log d'origine (`logs/`, `serveur/base.go:262`, écrit par `serveur/api.go:266`) et JSON d'Elite Insights (`json/`, `serveur/base.go:264`, écrit par `serveur/file.go:188`). Copies de travail dans `tmp/` : `serveur/api.go:225`, `serveur/file.go:221`, nettoyées par `serveur/file.go:60`.
- **Combats futurs** : remplacer les noms avant `ranger` et `enregistrerCombat` (`serveur/file.go:176-191`). Le log d'origine est rangé avant la conversion : le traiter aussi. Un ancien log renvoyé par un PC, ou reconverti, ne doit pas ramener le nom.
- **Attention** : vider le cache du lot 3. Un arrêt entre base et fichiers ne doit laisser aucun nom. `logs.sha256` sert à reconnaître un fichier déjà reçu : le garder même si le log est réécrit ou supprimé. IP effacée après 12 mois par une tâche de fond. Ni nom, ni empreinte, ni IP dans les journaux.
- **Sauvegardes** : elles gardent les noms jusqu'à leur échéance (à fixer, voir « Autres tâches ouvertes »). Après une restauration, refaire les masquages.
- **Documentation** : `serveur/LISEZMOI.md` (route), [compte-utilisateur.md](compte-utilisateur.md) (« API »).
- **Fini quand** : tests d'une demande valable, d'une sous-clé refusée, d'un joueur sans guilde admise, d'un combat passé déjà en cache, d'un combat futur et d'un ancien log renvoyé ; empreinte et IP en base, IP effacée après 12 mois ; ni nom de compte ni personnage du joueur dans la base et les fichiers ; ni compte ni personnage du joueur dans les réponses, connecté ou non ; contrôles du serveur passent.

## Lot 11. Masquage d'un joueur : site

- **But** : faire la demande depuis `/compte/`, avec sa clé API.
- **Dépend de** : lots 6 et 10.
- **Lire** : même section que le lot 10.
- **Fichiers** : `src/pages/compte/index.astro`, `src/lib/historique.js:102` (`prouver`), `src/lib/rendu-combat.js:77` et `:155`, `tests/serveur-simule.mjs`.
- **Attention** : la demande ne demande pas de compte sur notre serveur. Avant confirmation, prévenir : masquage **définitif, sans annulation**, combats passés et futurs, plus aucune trace du pseudo ni du nom de compte ; sort de son compte sur notre serveur (lot 10) ; noms encore présents dans les sauvegardes jusqu'à leur échéance ; empreinte de la clé gardée, et celle du nom de compte si elle est retenue ; adresse IP gardée 12 mois, pour le protéger d'un retrait demandé par une personne mal intentionnée. Plusieurs « anon » dans un même combat doivent rester distincts dans les calculs et les sélections.
- **Fini quand** : tests de la demande acceptée et refusée ; combat avec deux « anon » correct ; lien vers la demande sur la page Historique ; contrôles du site et captures sans anomalie.

## Lot 12. Programme du PC pour Mac

- **Premier point, avant tout code** : établir si arcdps produit des logs sur Mac, et où. **Non vérifié à ce jour.** Sans réponse sûre, s'arrêter et le dire au responsable.
- **Lire** : [programme-pc.md](programme-pc.md), dont « Reste à faire » qui détaille la version Mac.
- **Fichiers** : `gw2_arcdps_loader/src/systeme/mod.rs:5`, `src/icone/mod.rs:8`, `construire.sh`, `deny.toml` ; notice `src/pages/compte/index.astro:240`.
- **Fini quand** : `sh gw2_arcdps_loader/construire.sh tester` passe et le programme est essayé sur un vrai Mac.

## Lot 13. Image de la carte « Historique et statistiques de raid »

- **But** : remplacer la carte vide de l'accueil.
- **Lire** : [architecture.md](architecture.md), « Illustrations » ; [recherche-pdf-licence.md](recherche-pdf-licence.md) pour les droits.
- **Fichiers** : `src/pages/index.astro:9` (images des cartes), `src/lib/illustrations.js:8` (bannière : proportion 2,6, 880 px de large). Les images viennent aujourd'hui de `source/`, à ne pas modifier : prévoir un dossier du site.
- **Fini quand** : image validée par le responsable, origine et licence notées ; `npm run -s captures -- / --largeurs 320,880` sans anomalie, avec `PUBLIC_API` à la génération.

## Lot 14. Variables d'environnement en anglais

- **But** : plus aucune variable d'environnement en français. Rien n'est déployé : pas d'ancien nom accepté en double.
- **Lire** : [conventions.md](conventions.md).
- **Noms proposés** :

| Actuel | Nouveau |
|---|---|
| `ECOUTE` | `LISTEN_ADDR` |
| `BD_ADRESSE`, `BD_FICHIER` | `DATABASE_URL`, `DATABASE_URL_FILE` |
| `DONNEES` | `DATA_DIR` |
| `GUILDES` | `GUILDS` |
| `ORIGINES` | `ALLOWED_ORIGINS` |
| `PROXYS` | `TRUSTED_PROXIES` |
| `SITE` | `SITE_URL` |
| `API_GW2` | `GW2_API_URL` |
| `JETON_SITE_JOURS`, `JETON_APPAREIL_JOURS` | `SITE_TOKEN_DAYS`, `DEVICE_TOKEN_DAYS` |
| `DEMANDES_PAR_MIN` | `REQUESTS_PER_MINUTE` |
| `SMTP_HOTE`, `SMTP_EXPEDITEUR`, `SMTP_UTILISATEUR` | `SMTP_HOST`, `SMTP_FROM`, `SMTP_USER` |
| `SMTP_MDP`, `SMTP_MDP_FICHIER` | `SMTP_PASSWORD`, `SMTP_PASSWORD_FILE` |
| `SMTP_SANS_TLS=oui` | `SMTP_DISABLE_TLS=true` |
| `EI_COMMANDE`, `EI_DELAI_S` | `EI_COMMAND`, `EI_TIMEOUT_SECONDS` |
| `EI_ESSAIS_MAX`, `EI_REESSAI_S` | `EI_MAX_ATTEMPTS`, `EI_RETRY_SECONDS` |
| `LOG_TAILLE_MAX_MO`, `LOG_TAILLE_BRUTE_MAX_MO` | `LOG_MAX_SIZE_MB`, `LOG_MAX_RAW_SIZE_MB` |
| `LOG_ENVOIS_PAR_MIN` | `LOG_UPLOADS_PER_MINUTE` |
| `COMBAT_TOLERANCE_S` | `FIGHT_TOLERANCE_SECONDS` |
| `EI_LICENCE_SHA256` (image) | `EI_LICENSE_SHA256` |
| `PORT_SERVEUR`, `PORT_MAILS` | `SERVER_PORT`, `MAIL_PORT` |
| `DONNEES_PC`, `CONTENEUR`, `IMAGE_SERVEUR` | `HOST_DATA_DIR`, `CONTAINER_NAME`, `SERVER_IMAGE` |
| `MAILS=essai` | `MAIL_MODE=test` |
| `NAVIGATEUR` (scripts) | `BROWSER_PATH` |
| `TEST_BD` (tests du serveur) | `TEST_DATABASE_URL` |

  Inchangées : `SMTP_PORT`, `DETAILS_JSON`, `EI_VERSION`, `EI_SHA256`, `GUIDES_DIR`, `PUBLIC_API`.
- **Fichiers** : `serveur/config.go`, `serveur/courriel.go`, `serveur/*_test.go`, `serveur/local.sh`, `serveur/bout-en-bout.sh`, `serveur/Containerfile`, `serveur/LISEZMOI.md`, `gw2_arcdps_loader/` (scripts, `Containerfile`), `scripts/`, et les mémoires, dont les lots de ce fichier.
- **Attention** : dans `.env.local`, ne regarder que les noms, jamais les valeurs ; ne pas le modifier, donner au responsable les noms à changer.
- **Fini quand** : une recherche des anciens noms (mots entiers) ne trouve plus que ce tableau ; contrôles du serveur et du site passent.

## Lot 16. Code existant en anglais

**Décidé** (26 décembre 2026) : tout le code passe en anglais, commentaires compris ([conventions.md](conventions.md)). Les lots 16c à 16q sont faits la nuit, par des tâches cloud planifiées. 16a, 16b et 16r à 16t se font en local, avec le responsable.

**Autorisation du responsable** (26 décembre 2026, inscrite dans `AGENTS.md`) : ces tâches cloud, et elles seules, peuvent faire des commits et les pousser sur la seule branche `lot-16-anglais`. Jamais sur `main` ni `historique`, sans fusion ni push forcé. Il relit avant toute fusion.

### Règles des lots de nuit

- **Autonome** : clone neuf, sans conversation, `.env.local`, `source/` ni vrai log, et personne pour répondre. Tout nom vient de la table du lot 16a. Un nom absent : prendre l'équivalent anglais évident pour un nom interne, l'ajouter à la table et le signaler ; pour un nom du contrat (route, JSON, code, base), s'arrêter. L'agent fait lui-même le travail, sans déléguer.
- **Départ** : `git fetch origin lot-16-anglais && git switch lot-16-anglais`. Le clone part sinon de la branche par défaut, `main`. Relire ensuite `AGENTS.md` : celui de `main`, chargé au départ, peut ne pas contenir l'autorisation de commit.
- **Suite, sans parallèle** : chaque lot part du précédent. Le dernier commit doit être celui du lot précédent, `Lot 16x terminé`, et les contrôles doivent passer **avant** toute modification. Sinon : s'arrêter, sans rien modifier ni pousser, et dire pourquoi.
- **Fin** : contrôles du lot passés, lot retiré d'ici, puis un seul commit `Lot 16x terminé`, contrôles et réserves dans le message, et push sur `lot-16-anglais`. En échec ou incomplet : ni commit ni push, donc les nuits suivantes s'arrêtent d'elles-mêmes.
- **Renommage seulement** : même comportement, textes affichés inchangés. Exceptions : les journaux du serveur (16i) et du programme du PC (16o à 16q), et les anomalies à signaler, sans les corriger. Les textes affichés restent en français jusqu'aux lots 17.
- **Commentaires** : traduits en anglais, sans en ajouter ni en perdre, par le lot qui traite le fichier (16g à 16r). Les lots 16c à 16f n'écrivent en anglais que ceux qu'ils ajoutent ou modifient. Les libellés des tests (noms de cas, messages d'échec) comptent comme des commentaires. Garder les renvois vers `memoire/`.
- **Ne jamais renommer** : migrations déjà écrites (en ajouter une) ; constantes de chiffrement de `src/lib/chiffrement.js` (`gw2-portail-v1`, `preuve`, `coffre`, `gw2-coffre-v1`), sinon mots de passe et coffres sont perdus ; champs d'Elite Insights et de l'API GW2 ; champs de `donnees.json` et noms des fichiers de `gw2_guides` ; classe et message d'iframe (`embedded`, `guilde-embed-height`), connus du site hôte ; adresses publiques françaises ; noms des volumes et secrets de la base locale.
- **Commandes** : les noms des scripts, de leurs options et du dossier `serveur/` ne changent qu'au lot 16r, pour que les contrôles restent les mêmes chaque nuit.

### Contrôles du lot 16

Vérifié dans les scripts et la documentation de Claude Code le 26 décembre 2026 ; **aucun essai dans le cloud** (lot 16b). L'image cloud fournit Docker, Node 22, Go, Rust et Chrome, mais podman n'y est pas annoncé.

**S, serveur.** En local : `sh serveur/local.sh tester` (podman, images `postgres:18` et `golang:1.27.5-trixie`, modules Go). Dans le cloud, même contenu avec Docker, depuis la racine :

```sh
docker run -d --name pg-tests --tmpfs /var/lib/postgresql -e POSTGRES_USER=historique \
  -e POSTGRES_HOST_AUTH_METHOD=trust docker.io/library/postgres:18 -c fsync=off -c max_connections=300
until docker exec pg-tests pg_isready -q -h 127.0.0.1 -U historique; do sleep 1; done
docker run --rm --network container:pg-tests -v "$PWD/serveur:/src:ro" -w /src \
  -e TEST_DATABASE_URL=postgres://historique@127.0.0.1:5432/historique docker.io/library/golang:1.27.5-trixie \
  sh -c 'test -z "$(gofmt -l . | tee /dev/stderr)" && go vet ./... && go test -race -count=1 ./...'
docker rm -f pg-tests
```

**W, site.** `npm ci`, `npm test`, puis `GUIDES_DIR=<clone de gw2_guides> PUBLIC_API=http://127.0.0.1:8787 npm run build`. Node 22.23.4 au moins. Pas besoin de l'API GW2.

**P, programme du PC.** En local : `sh gw2_arcdps_loader/construire.sh tester` (podman ; construit une image Debian). Dans le cloud, sans conteneur, car les dépôts Debian ne sont pas dans la liste réseau par défaut :

```sh
apt-get install -y cmake gcc-mingw-w64-x86-64
rustup toolchain install 1.100.1 --component clippy,rustfmt --target x86_64-pc-windows-gnu
cd gw2_arcdps_loader && export RUSTUP_TOOLCHAIN=1.100.1 CARGO_TARGET_DIR=/tmp/cible
cargo fmt --check && cargo clippy --locked --all-targets -- -D warnings
cargo clippy --locked --all-targets --target x86_64-pc-windows-gnu -- -D warnings
cargo test --locked
```

**N, noms.** `node scripts/check-names.mjs <lot>`, écrit au lot 16a : aucun ancien nom de ce lot ne reste, hors exceptions de la table. À partir de 16g, il signale aussi les commentaires des fichiers du lot qui semblent français (accents, mots courants). C'est un repérage, pas une preuve : l'agent relit le reste.

**Contrôlable en local seulement** (lot 16t) : vrais logs et Elite Insights (`serveur/bout-en-bout.sh`), migration d'une copie de la vraie base, captures d'écran (Chrome refuse en principe de démarrer en `root` sans option que `scripts/captures.mjs` ne passe pas), programme Windows sous Wine, association d'un vrai PC, vraie clé API, vrais mails.

### Lot 16a. Table des noms, en local

- **But** : tous les choix écrits avant la première nuit, et validés par le responsable.
- **Dépend de** : lots 1, 5, 6 et 14.
- **Lire** : [conventions.md](conventions.md) ; [compte-utilisateur.md](compte-utilisateur.md), « API » ; [programme-pc.md](programme-pc.md), « Associer un PC ».
- **À écrire** : `memoire/correspondances.md`, tableaux ancien nom → nouveau nom, avec le lot qui le change.
  - Codes d'erreur, y compris ceux à créer pour les réponses qui n'ont qu'un texte (`erreur()` dans `serveur/api.go`), et forme `{"code", "message"}`, message en anglais pour le diagnostic seulement.
  - Routes, paramètres et champs JSON, par route ; valeurs échangées ou stockées : `logs.etat`, `jetons.genre`, `jetons.portees`, `liens.but`, `doublon`, `inconnu`.
  - Tables, colonnes, index et contraintes ; champs gardés dans la colonne JSON `combats.cibles` (`nom`, `vie_restante`).
  - Fichiers et principaux types ou fonctions de chaque partie ; commandes du serveur ; clés de `localStorage` ; classes CSS et ancres.
  - Programme du PC : port local (`/associer`, `/suite`, `serveur`, `code`), options (`--discret`, `--fenetre`), `etat.json`, `jeton`, `journal.txt`, tube.
- **À écrire aussi** : `scripts/check-names.mjs`, qui lit cette table (mots entiers, sortie courte, exceptions par fichier) et repère les commentaires français (contrôle N).
- **À faire valider** : contrat (routes, JSON, codes, base) ; reprise des réglages déjà sur le PC du responsable (recommandé : anciens noms d'`etat.json` et `--discret` acceptés en lecture, écriture en anglais) ; reprise de `gw2-surveillance` gardée ou retirée (recommandé : retirée, seul le responsable l'a utilisé).
- **Fini quand** : table validée, sans nom du contrat manquant ni doublon ; elle, ce fichier et les lots précédents sont poussés par le responsable ou à sa demande ; branche `lot-16-anglais` créée de là, dernier commit `Lot 16a terminé`.

### Lot 16b. Essai du cloud, avec le responsable

- **But** : savoir quels contrôles marchent dans le cloud, avant la première nuit.
- **Dépend de** : lot 16a.
- **À préparer par le responsable** : accès GitHub de Claude à ce dépôt et, en second dépôt, à `gw2_guides` (lecture seulement, aucun push) ; environnement au réseau « Limited » avec « Allow package managers » ; aucun secret ni connecteur ; protection de `main` et `historique` sur GitHub.
- **À faire** : lancer à la main une tâche qui exécute S, W, P et N **sans rien modifier**. Points incertains : images Docker et modules Go à travers le proxy du cloud, version de Node, durée (10 minutes au plus par commande au premier plan, sinon en arrière-plan), place (30 Go), push vers une branche sans préfixe `claude/`.
- **Si un contrôle ne marche pas** : corriger ici la commande, ou faire en local les lots qui en dépendent. Ne pas lancer de nuit sans contrôle.
- **Fini quand** : commandes ci-dessus corrigées et marquées vérifiées ; dernier commit `Lot 16b terminé`.

### Lot 16c. Contrat : erreurs

- **But** : toute erreur de l'API a un code anglais ; le site et le programme du PC choisissent leur texte.
- **Dépend de** : lot 16b.
- **Lire** : `memoire/correspondances.md`, « Codes d'erreur ».
- **Fichiers** : `serveur/api.go` (`erreur`, `erreurCode`, `refus`), autres `refus{` de `serveur/` ; `src/lib/historique.js` (`MESSAGES_HISTORIQUE`), `src/lib/compte.js` (`MESSAGES`) et codes comparés dans `src/` ; `gw2_arcdps_loader/src/client.rs` (`Erreur`, `lire_reponse`), `envoi.rs`, `association.rs` ; tests des trois parties, `tests/serveur-simule.mjs` ; `serveur/bout-en-bout.sh`.
- **Attention** : le programme du PC affiche aujourd'hui le texte reçu (`erreur`). Il lui faut un texte français par code, et un texte général pour un code inconnu.
- **Fini quand** : un test du serveur vérifie que toute réponse d'erreur a un code de la liste ; un code inconnu reste lisible sur le site et le PC ; S, W, P et `N 16c` passent.

### Lot 16d. Contrat : comptes, sessions et appareils

- **But** : routes, champs et valeurs de ces fonctions en anglais, dans les trois parties à la fois.
- **Dépend de** : lot 16c.
- **Lire** : `memoire/correspondances.md`, routes et valeurs ; [compte-utilisateur.md](compte-utilisateur.md), « API ».
- **Fichiers** : `serveur/api.go` (routes), `comptes.go`, `profil.go`, `jetons.go`, `acces.go`, leurs tests ; `src/lib/historique.js`, `src/pages/compte/index.astro`, `src/lib/compte.js`, `tests/` ; `gw2_arcdps_loader/src/association.rs`, `porte.rs` (adresse locale), `tests.rs` ; `serveur/bout-en-bout.sh`.
- **Attention** : une migration change les valeurs exposées (`genre`, `portees`, `but`) et leurs contraintes, sans toucher aux noms de colonnes. L'adresse locale change à la fois dans le site et le programme. Le lien des mails, `/compte/#lien=`, ne change pas.
- **Fini quand** : test de cette migration avec des lignes existantes ; S, W, P et `N 16d` passent.

### Lot 16e. Contrat : logs et combats

- **But** : routes, champs, paramètres et valeurs des logs, combats, détails et classements en anglais.
- **Dépend de** : lot 16d.
- **Lire** : `memoire/correspondances.md`, routes et valeurs.
- **Fichiers** : `serveur/api.go`, `combats.go`, `details.go`, `resume.go`, `classement.go`, `file.go`, leurs tests ; `src/lib/historique.js`, `combats.js`, `rendu-combat.js`, `src/pages/historique/index.astro`, partie « à classer » de `src/pages/compte/index.astro`, `tests/` ; `gw2_arcdps_loader/src/envoi.rs`, `etat.rs` (`suivi`), `tube.rs`, `tests.rs` ; `serveur/bout-en-bout.sh`.
- **Attention** : la migration change `logs.etat`, sa valeur par défaut, sa contrainte et l'index `logs_file`, et réécrit les champs de `combats.cibles`. Le programme du PC doit relire un ancien `suivi`. Les paramètres de `/historique/` restent français. Ne pas confondre nos champs avec ceux d'Elite Insights, dans les mêmes fichiers.
- **Fini quand** : tests de la migration avec des combats existants et d'un ancien `etat.json` ; S, W, P et `N 16e` passent. Si le lot dépasse 25 appels, le finir quand même : le contrat ne se coupe pas en deux.

### Lot 16f. Base de données

- **But** : tables, colonnes, index et contraintes en anglais.
- **Dépend de** : lot 16e.
- **Lire** : `memoire/correspondances.md`, base.
- **Fichiers** : `serveur/base.go` (une migration de plus, par `ALTER … RENAME`, sans recopier de données ; table `migrations` et sa colonne traitées par `migrer`), toutes les requêtes SQL de `serveur/*.go` et des tests, requêtes `sql` de `serveur/bout-en-bout.sh`.
- **Attention** : `migrer` lit la table `migrations` avant toute migration : le plus simple est de garder son nom et de ne changer que `faite_le`, en acceptant une base neuve comme une ancienne.
- **Fini quand** : test d'une base ancienne remplie, puis migrée, sans perte ; base neuve et base migrée ont le même schéma ; S et `N 16f` passent.

### Lot 16g. Serveur : socle, configuration, ligne de commande

- **But** : noms internes, noms de fichiers et commentaires du socle en anglais, commandes comprises.
- **Dépend de** : lot 16f.
- **Fichiers** (environ 1 500 lignes) : `serveur/main.go`, `config.go`, `base.go`, `api.go`, `jetons.go`, `acces.go`, `debit.go`, `gw2.go` ; commandes appelées par `serveur/local.sh`, `bout-en-bout.sh` et `Containerfile` (`CMD`). Tests : seulement ce qu'il faut pour compiler.
- **Méthode** : `git mv` pour les fichiers, `gopls rename` si disponible, sinon par identifiant, en compilant souvent.
- **Attention** : les commentaires SQL des migrations déjà écrites ne changent pas. Les textes de l'aide et des erreurs de la ligne de commande restent français jusqu'au lot 17h ; seuls les noms de commandes changent.
- **Fini quand** : S et `N 16g` passent ; `sh -n` accepte les scripts modifiés.

### Lot 16h. Serveur : comptes et mails

- **But** : même travail pour les comptes, le profil et les mails.
- **Dépend de** : lot 16g.
- **Fichiers** (environ 1 200 lignes) : `serveur/comptes.go`, `profil.go`, `preuve.go`, `courriel.go`. Tests : seulement ce qu'il faut pour compiler.
- **Attention** : texte des mails inchangé.
- **Fini quand** : S et `N 16h` passent.

### Lot 16i. Serveur : combats, Elite Insights, journaux

- **But** : reste du serveur en anglais ; messages et champs des journaux (`slog`) en anglais dans tout `serveur/`.
- **Dépend de** : lot 16h.
- **Fichiers** (environ 1 400 lignes) : `serveur/combats.go`, `details.go`, `resume.go`, `classement.go`, `file.go`, `evtc/` ; appels `slog` de tous les fichiers, et causes d'erreur internes qu'ils écrivent ; textes cherchés dans le journal par `bout-en-bout.sh`. Tests : seulement ce qu'il faut pour compiler.
- **Attention** : ni adresse mail, ni nom, ni jeton dans un journal, comme aujourd'hui.
- **Fini quand** : S et `N 16i` passent ; aucun message français dans un appel `slog`.

### Lot 16j. Serveur : tests

- **But** : fichiers, fonctions, commentaires et libellés des tests en anglais.
- **Dépend de** : lot 16i.
- **Fichiers** (environ 2 100 lignes) : `serveur/comptes_test.go`, `profil_test.go`, `serveur_test.go`, `details_test.go`. Aucun autre fichier.
- **Attention** : ne changer ni une valeur attendue, ni un cas. Les anciens noms écrits par les tests de migration restent.
- **Fini quand** : S et `N 16j` passent, avec le même nombre de tests et de sous-tests qu'avant (`go test -v`).

### Lot 16k. Site : modules du compte et de la session

- **But** : noms, fichiers et commentaires de ces modules en anglais.
- **Dépend de** : lot 16j.
- **Fichiers** (environ 1 600 lignes, tests compris) : dans `src/lib/`, `historique.js`, `compte.js`, `compte-navigateur.js`, `chiffrement.js`, `guildes.js`, `barre-visible.js`, `mise-en-page.js`, `panneaux.js` ; `src/config.js`, `src/fonctions.js` ; `tests/` sauf `combats.test.mjs` ; imports de `src/`.
- **Attention** : clés de `localStorage` (`gw2-compte`, `gw2-succes`, `gw2-historique`, `historique-sections`) : l'ancienne valeur est reprise, puis effacée. Sans cela, une clé API oubliée resterait dans le navigateur. Vecteurs fixes de `tests/chiffrement.test.mjs` inchangés.
- **Fini quand** : test de cette reprise ; W et `N 16k` passent ; même nombre de pages et de liens qu'avant dans la sortie de `npm run build`.

### Lot 16l. Site : modules des combats et des guides

- **But** : même travail pour le reste de `src/lib/`.
- **Dépend de** : lot 16k.
- **Fichiers** (environ 1 500 lignes) : dans `src/lib/`, `combats.js`, `rendu-combat.js`, `dimensions.js`, `marques.js`, `guides.js`, `donnees.js`, `illustrations.js`, `recherche.js` ; `src/data/maitrises.json` et `scripts/maitrises.mjs` ; `tests/combats.test.mjs` ; imports de `src/` et de `scripts/`.
- **Attention** : les noms de fichiers et de champs de `gw2_guides`, et les textes repris de `COPYRIGHT.md` par `guides.js`, ne changent pas. Les classes CSS attendent le lot 16m.
- **Fini quand** : W et `N 16l` passent ; même nombre de guides, de pages et de liens qu'avant.

### Lot 16m. Site : classes, identifiants et styles

- **But** : classes CSS, variables CSS et identifiants HTML en anglais, partout à la fois ; commentaires des styles.
- **Dépend de** : lot 16l.
- **Fichiers** : `src/styles/`, et tout ce qui emploie ces noms dans `src/components/`, `src/layouts/`, `src/pages/` et `src/lib/` ; `THEME-GUILDE.md` seulement pour nos classes, pas pour ce qui engage le site hôte. Aucun autre renommage.
- **Méthode** : remplacer par script d'après la table, puis relire les noms construits par morceaux.
- **Attention** : les ancres publiques de `/compte/` (`#cle-api`, `#profil`…) restent, avec `src/pages/recherche.json.js`. Une classe oubliée ne fait échouer aucun test : comparer les classes utilisées et celles des styles, avant et après.
- **Fini quand** : W et `N 16m` passent ; pas plus de classes sans style, ni de styles sans usage, qu'avant. Affichage à recontrôler en local (16t).

### Lot 16n. Site : pages et composants

- **But** : composants, propriétés, scripts de page et leurs commentaires en anglais.
- **Dépend de** : lot 16m.
- **Fichiers** (environ 1 600 lignes) : `src/components/`, `src/layouts/`, `src/pages/`, `astro.config.mjs`.
- **Attention** : les noms des fichiers de `src/pages/` font les adresses françaises : ne pas les changer. Les champs de `/recherche.json` sont internes, mais à changer aussi dans le composant de recherche.
- **Fini quand** : W et `N 16n` passent ; même nombre de pages et de liens qu'avant.

### Lot 16o. Programme du PC : cœur

- **But** : surveillance, envoi et réglages en anglais, commentaires et journal compris.
- **Dépend de** : lot 16n.
- **Fichiers** (environ 1 500 lignes) : `gw2_arcdps_loader/src/archive.rs`, `client.rs`, `envoi.rs`, `etat.rs`, `journal.rs`, `veille.rs`, `tests.rs`.
- **Attention** : anciens réglages selon la table (`#[serde(alias = "…")]` et anciens noms de fichiers lus, puis réécrits). Une reprise manquée renverrait les logs ou perdrait l'association. Garder l'en-tête `X-Gw2-Arcdps-Loader`. Un texte servant à la fois à la fenêtre et au journal est à séparer : français affiché, code ou cause en anglais dans le journal.
- **Fini quand** : test d'un ancien dossier de réglages complet ; P et `N 16o` passent ; aucun message français dans un appel `journal!` de ces fichiers.

### Lot 16p. Programme du PC : démarrage, association, tube

- **But** : même travail pour ces fichiers.
- **Dépend de** : lot 16o.
- **Fichiers** (environ 800 lignes) : `gw2_arcdps_loader/src/main.rs`, `association.rs`, `porte.rs`, `tube.rs`, et leurs tests dans `tests.rs`.
- **Attention** : l'ancien démarrage automatique lance le programme avec `--discret` : l'accepter encore, selon la table. Ni code ni jeton dans le journal. Le port ne change pas.
- **Fini quand** : P et `N 16p` passent ; aucun message français dans un appel `journal!` de ces fichiers.

### Lot 16q. Programme du PC : fenêtre, icône, système

- **But** : reste du programme en anglais, commentaires et journal compris.
- **Dépend de** : lot 16p.
- **Fichiers** (environ 1 300 lignes) : `gw2_arcdps_loader/src/fenetre.rs`, `dessin.rs`, `icone/`, `systeme/`, `build.rs` (qui inclut `dessin.rs`), et leurs tests.
- **Attention** : le code Windows n'est vu que par clippy sur la cible Windows.
- **Fini quand** : P et `N 16q` passent ; aucun message français dans un appel `journal!` du programme.

### Lot 16r. Scripts et dossiers, en local

- **But** : finir les renommages, et traduire les commentaires des scripts et fichiers de configuration.
- **Dépend de** : lot 16q, et relecture de la branche par le responsable.
- **Fichiers** : dossier `serveur/` et ses scripts, `gw2_arcdps_loader/` (`construire.sh`, `Containerfile`, `deny.toml`), `scripts/` et leurs options, `package.json`, `serveur/Containerfile`.
- **Attention** : volumes, secrets et données de la base locale gardent leur nom ; `.gitignore` et `.containerignore` suivent le nouveau dossier (`serveur/donnees/` contient de vrais logs) : le vérifier avec `git status` avant tout commit.
- **Fini quand** : S, W, P et N passent pour tous les lots, avec les nouvelles commandes.

### Lot 16s. Documentation, en local

- **But** : documentation toujours en français, avec les nouveaux noms.
- **Dépend de** : lot 16r.
- **Fichiers** : `README.md`, les `LISEZMOI.md`, `memoire/`, dont les lots restants de ce fichier (chemins, lignes et noms). `AGENTS.md` : proposer les changements au responsable.
- **Fini quand** : aucun chemin ni commande cité n'est introuvable, hors `memoire/correspondances.md` ; liens entre fichiers valides.

### Lot 16t. Contrôle final, en local

- **But** : contrôler ce que le cloud ne peut pas.
- **Dépend de** : lot 16s.
- **Contrôles** : S, W, P et N pour tous les lots ; `sh serveur/bout-en-bout.sh <log>` ; migration d'une **copie** de la vraie base ; captures de `/`, `/guides/`, `/historique/` et `/compte/` à 320 et 880 px, seules et en iframe ; programme avec une copie des réglages actuels, puis sous Wine ; association complète depuis un navigateur.
- **Fini quand** : tous passent ; `scripts/check-names.mjs` retiré ou gardé, au choix du responsable ; la fusion reste sa décision.

## Lot 17. Traduction en français et en anglais

Méthode validée : [conventions.md](conventions.md), « Méthode de traduction », à lire pour chaque lot. Tous dépendent du lot 16 terminé et fusionné, et se suivent dans l'ordre. **Fichiers désignés par leur nom actuel** : le nouveau se lit dans la table du lot 16a, `memoire/correspondances.md`.

Règles communes : textes français inchangés, sauf une phrase assemblée par morceaux, à réécrire entière ; aucune clé sans usage ; « Fini quand » comprend les contrôles communs de la partie touchée.

### Lot 17a. Site : catalogues, adresses et test

- **But** : le mécanisme, sans page traduite.
- **Dépend de** : lot 16t.
- **À créer** : `fr.json` et `en.json` du site ; module `t(lang, clé, paramètres)` avec pluriels, dates et nombres par `Intl` (anglais : `en-GB` recommandé, jour avant le mois et heures sur 24) ; table des adresses et des paramètres, avec une fonction pour passer d'une langue à l'autre ; moyen de donner aux scripts d'une page les seuls textes de sa langue.
- **Fichiers** : `src/config.js`, `src/fonctions.js` (nom et description par clé, adresse par langue), `tests/`.
- **Attention** : une clé inconnue fait échouer la génération, sans se voir en silence.
- **Fini quand** : test des clés et paramètres identiques, et des clés manquantes ou sans usage ; tests d'un pluriel à 0, 1 et 2 dans les deux langues, et du passage d'adresse avec paramètres, dont guide → `/en/guides/` ; le site français ne change pas.

### Lot 17b. Site : cadre commun et pages simples

- **But** : `/en/` et `/en/credits/`, avec le choix de langue sur toutes les pages.
- **Dépend de** : lot 17a.
- **Fichiers** : `src/layouts/Base.astro` (`lang`, `hreflang`, menu, `#key=` et `#link=`), `src/components/Droits.astro`, `Deconnexion.astro`, `Recherche.astro` (textes seulement), `src/pages/index.astro`, `credits.astro`, `404.astro`, nouvelles pages sous `src/pages/en/`, `src/styles/`, `scripts/captures.mjs` si besoin.
- **Méthode** : un composant par page, reçu par deux fichiers de route très courts, pour ne pas écrire deux fois la page.
- **Attention** : tant qu'une page anglaise n'existe pas, son lien et le choix de langue mènent à `/en/`, sans lien cassé. Crédits : le texte vient de `COPYRIGHT.md`, en français. Recommandé : courte présentation anglaise au catalogue, puis l'original marqué `lang="fr"` ; mention ArenaNet reprise telle quelle. Une seule page 404, avec une phrase dans chaque langue : un serveur statique n'en sert en général qu'une.
- **Fini quand** : choix de langue, choix gardé en ouvrant `/`, ligne proposée à un navigateur anglais et effacement à la déconnexion contrôlés, stockage bloqué compris ; captures de `/` et `/en/` à 320 et 880 px, seules et en iframe.

### Lot 17c. Site : page anglaise des guides et recherche

- **But** : `/en/guides/` et `/en/search.json`.
- **Dépend de** : lot 17b ; réponse du responsable sur les recommandations de [conventions.md](conventions.md).
- **Lire aussi** : [guides.md](guides.md), « Source des guides ».
- **Page** : guides pas encore disponibles en anglais, invitation à les écrire avec un lien vers <https://github.com/mmaura/gw2_guides>, puis en dessous un lien vers `/guides/`, annoncé en français (`hreflang="fr"` sur ce lien). Aucune copie ni liste de guides.
- **Fichiers** : nouvelle page sous `src/pages/en/`, `src/pages/recherche.json.js` et son équivalent anglais, `src/components/Recherche.astro` (adresse de l'index et ligne « Search the French guides »), choix de langue sur `src/pages/guides/`, `scripts/verifier.mjs` (son compte de guides ne doit pas changer).
- **Fini quand** : depuis une page de guide, « English » mène à `/en/guides/`, dont « Français » mène à `/guides/` ; une recherche anglaise sans résultat ouvre la même recherche dans les guides français ; aucune autre page sous `/en/guides/` ; captures des deux pages.

### Lot 17d. Site : historique et rendu des combats

- **But** : `/en/history/`.
- **Dépend de** : lot 17c.
- **Lire aussi** : [rendu-combats.md](rendu-combats.md).
- **Fichiers** : `src/pages/historique/index.astro`, `src/lib/combats.js`, `rendu-combat.js`, `marques.js` (repères), partie combats de `MESSAGES_HISTORIQUE` dans `src/lib/historique.js`, `tests/combats.test.mjs`.
- **Attention** : adresses et paramètres par la table (`?fight=`, `?result=`), le choix de langue garde le combat ouvert. Titre du combat en anglais selon la recommandation de [conventions.md](conventions.md) ; l'instance, connue seulement en français par les guides, n'est pas affichée. Un repère de carte sans nom anglais garde le sien, marqué `lang="fr"`. Les noms donnés par Elite Insights ne sont pas traduits.
- **Fini quand** : tests du rendu dans les deux langues ; plus de `"fr-FR"` dans ces fichiers ; captures de la liste et d'un combat dans les deux langues, à 320 et 880 px.

### Lot 17e. Site : panneau et messages du compte

- **But** : clé API, succès, session et erreurs dans les deux langues.
- **Dépend de** : lot 17d.
- **Fichiers** : `src/components/Compte.astro`, `ChampMotDePasse.astro`, `src/lib/compte.js` (`MESSAGES`), reste de `src/lib/historique.js`, `guildes.js`, `tests/`.
- **Attention** : les modules rendent un code, la page choisit le texte. Les composants présents seulement sur les guides (`Avancement.astro`, `ResumeSucces.astro`) restent français.
- **Fini quand** : un test vérifie que chaque code d'erreur du serveur a un texte dans les deux langues, et qu'un code inconnu donne un texte général ; panneau contrôlé sur `/en/`.

### Lot 17f. Site : page du compte

- **But** : `/en/account/`.
- **Dépend de** : lot 17e.
- **Lire aussi** : [compte-utilisateur.md](compte-utilisateur.md), pour ne pas changer le sens des promesses faites au joueur.
- **Fichiers** : `src/pages/compte/index.astro`, partie « compte » de la recherche, `tests/session.test.mjs`.
- **Attention** : ancres anglaises sur la page anglaise, à ajouter à la table et à la recherche ; ancres françaises inchangées. Un lien de mail ouvert dans une langue marche aussi dans l'autre.
- **Fini quand** : création, connexion, mot de passe oublié, association et suppression contrôlés en anglais avec `tests/serveur-simule.mjs` ; captures des deux pages.

### Lot 17g. Serveur : mails et langue du compte

- **But** : mails dans la langue du destinataire.
- **Dépend de** : lot 17f.
- **Lire aussi** : [compte-utilisateur.md](compte-utilisateur.md), « API ».
- **Fichiers** : `serveur/courriel.go`, `profil.go`, `comptes.go`, `base.go` (une migration : colonne `language`, `fr` par défaut), catalogues du serveur et leur test, `serveur/profil_test.go` ; côté site, langue envoyée à la création et réglage dans le profil (`src/lib/historique.js`, `src/pages/compte/index.astro`) ; `serveur/LISEZMOI.md`.
- **Attention** : une langue inconnue est refusée à l'enregistrement. La langue employée ne doit pas révéler à l'auteur d'une demande qu'une adresse est connue. Lien : `/compte/#lien=` ou `/en/account/#link=`.
- **Fini quand** : tests des trois mails dans les deux langues, d'un compte anglais demandé depuis la page française, d'un ancien compte (français) et du changement de langue ; mails lus dans Mailpit.

### Lot 17h. Serveur : ligne de commande

- **But** : aide, résultats et erreurs selon la locale.
- **Dépend de** : lot 17g.
- **Fichiers** : `serveur/main.go`, erreurs affichées par ses commandes, catalogues, `serveur/local.sh` (transmettre `LC_ALL`, `LC_MESSAGES` et `LANG` à `podman exec`), `serveur/LISEZMOI.md`.
- **Attention** : les noms de commandes ne se traduisent pas. Les erreurs de la commande qui lance le serveur vont au journal, donc en anglais. `serveur/bout-en-bout.sh` ne doit pas dépendre de la langue du PC.
- **Fini quand** : tests du choix de langue (`LC_ALL` avant `LANG`, `C`, vide, `en_GB.UTF-8`) et de l'aide dans les deux langues ; essai par `local.sh`.

### Lot 17i. Programme du PC : catalogues, langue et codes

- **But** : le mécanisme, et des codes au lieu de phrases dans les réglages.
- **Dépend de** : lot 17h.
- **Lire aussi** : [programme-pc.md](programme-pc.md).
- **Fichiers** : `gw2_arcdps_loader/Cargo.toml` (`sys-locale`), catalogues et leur test, `src/etat.rs` (réglage de langue, codes), `client.rs`, `envoi.rs`, `association.rs`, `veille.rs`, `main.rs`, `tube.rs`, `tests.rs`.
- **Attention** : une phrase déjà enregistrée dans un ancien `etat.json` reste lisible. Vérifier la licence et les dépendances de `sys-locale` avec `deny.toml`.
- **Fini quand** : tests des clés, du choix de langue (système, réglage, langue inconnue → français) et d'un ancien `etat.json` ; `sh gw2_arcdps_loader/construire.sh tester` passe.

### Lot 17j. Programme du PC : fenêtre, icône, notifications

- **But** : tout ce que voit le joueur dans sa langue, avec le réglage « Système, Français, English ».
- **Dépend de** : lot 17i.
- **Fichiers** : `gw2_arcdps_loader/src/fenetre.rs` (une cinquantaine de textes), `porte.rs` (pages du port local, `lang` compris), `icone/`, `systeme/`, `tests.rs`, `gw2_arcdps_loader/LISEZMOI.md`.
- **Attention** : un changement de réglage agit sans redémarrer, icône comprise. Vérifier que les textes anglais tiennent dans la fenêtre.
- **Fini quand** : `construire.sh tester` passe ; aucun texte affiché hors des catalogues ; fenêtre vue dans les deux langues sous Linux et, si possible, sous Wine.

### Lot 17k. Contrôle final de la traduction

- **But** : aucune page ni aucun texte oublié.
- **Dépend de** : lots 17a à 17j.
- **Fichiers** : `scripts/verifier.mjs` (échec si une page manque dans une langue, guides exceptés ; `hreflang` réciproques ; lien d'une page anglaise vers une page française, sauf liens voulus), `README.md`, [architecture.md](architecture.md), [conventions.md](conventions.md) (« État vérifié »).
- **Fini quand** : recherche de textes français dans les pages anglaises générées, hors passages `lang="fr"` ; plus de `"fr-FR"` hors du module de langue et des pages de guides ; captures de toutes les pages anglaises, seules et en iframe ; textes anglais relus par le responsable.

## Autres tâches ouvertes

- Valider la page de rendu d'un combat et les points « à valider » de [historique.md](historique.md), [programme-pc.md](programme-pc.md) et [rendu-combats.md](rendu-combats.md).
- Sessions et bilan par boss (tries avant le down, meilleur temps, meilleur try) : proposés, ni validés ni commencés.
- Déploiement sur K3S : PostgreSQL, volume persistant, sauvegardes de la base et des fichiers (échéance à fixer), vrai serveur de mails (`SMTP_*`), `PROXYS` réglé, sinon tous les visiteurs partagent la même limite de débit.
- Tableau de bord du joueur : [compte-api.md](compte-api.md).
- Mise à disposition du programme du PC : [programme-pc.md](programme-pc.md), « Reste à faire ».
