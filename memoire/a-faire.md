# À faire

Un lot = un agent neuf, environ 25 appels d'outils. Ne lire que la mémoire citée par le lot. Lot fini : le retirer d'ici, corriger la mémoire concernée. Lignes relevées le 26 décembre 2026 : les retrouver par le nom si elles ont bougé.

Ordre : du lot 1 au lot 11, un seul à la fois ; le lot 10 attend une réponse, sans retenir les autres. Les lots 12 et 13 sont indépendants, à tout moment.

Contrôles communs :

- Serveur : `sh serveur/local.sh tester` (gofmt, vet, tests avec PostgreSQL).
- Site : `npm test`, puis `PUBLIC_API=http://127.0.0.1:8787 npm run build`.
- Affichage : `npm run -s captures -- /historique/ --largeurs 320,880`, seul puis avec `--iframe`.

## À trancher avec le responsable

Masquage d'un joueur : questions en tête du [lot 10](#lot-10-masquage-dun-joueur--serveur), à poser au moment de le commencer.

Les interprétations « à confirmer » de [compte-utilisateur.md](compte-utilisateur.md) s'appliquent en attendant.

## Lot 1. Retrait de l'administration

- **But** : plus de jeton ni d'envoi sans compte. Les tâches du serveur se font en ligne de commande.
- **Lire** : [compte-utilisateur.md](compte-utilisateur.md), « Identité et sessions ».
- **À retirer** : la commande `jeton creer` (`serveur/main.go:21`, `:46`, `:66`) ; le genre `admin` (`serveur/jetons.go:28`, `:37`) ; les cas `j.Compte == nil` (`serveur/acces.go:94`, `:131`, `:149`, `serveur/api.go:335`, `:400`, `serveur/details.go:543`).
- **À garder** : `jeton lister`, `jeton revoquer`, `log relancer-echecs`, `compte detacher`.
- **Migration** (à la fin de `serveur/base.go:36`) : révoquer les jetons `admin`. Garder leurs lignes, car `logs.jeton_id` les désigne, donc aussi la contrainte de genre. Leurs logs restent sans guilde, donc invisibles.
- **Outils** : `serveur/local.sh:4` (aide) ; `serveur/bout-en-bout.sh:45` (`nouveau_jeton`) crée un jeton d'administration pour tout le test. Insérer plutôt par `sql` un compte vérifié, sa guilde et son jeton (empreinte : SHA-256 en hexadécimal, `serveur/base.go:254`), et régler `GUILDES`. Le contrôle « connexion fermée sans guilde » passe dans la partie `smtp`. Le compte détaché plus loin ne doit pas être celui qui envoie.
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
- **Fini quand** : tests du 429 avec `Retry-After`, de la connexion non touchée par cette limite, et des deux versions lues à la suite dans les deux sens ; `noindex` présent sur `/historique/` seulement ; contrôles du serveur et du site passent.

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
- **Dépend de** : lot 4. **Enchaîner avec le lot 6** : entre les deux, le site ne peut plus créer de compte (sans effet, rien n'est déployé).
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

## Autres tâches ouvertes

- Valider la page de rendu d'un combat et les points « à valider » de [historique.md](historique.md), [programme-pc.md](programme-pc.md) et [rendu-combats.md](rendu-combats.md).
- Sessions et bilan par boss (tries avant le down, meilleur temps, meilleur try) : proposés, ni validés ni commencés.
- Déploiement sur K3S : PostgreSQL, volume persistant, sauvegardes de la base et des fichiers (échéance à fixer), vrai serveur de mails (`SMTP_*`), `PROXYS` réglé, sinon tous les visiteurs partagent la même limite de débit.
- Tableau de bord du joueur : [compte-api.md](compte-api.md).
- Mise à disposition du programme du PC : [programme-pc.md](programme-pc.md), « Reste à faire ».
