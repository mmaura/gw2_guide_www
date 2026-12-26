# À faire

Un lot = un agent neuf, environ 25 appels d'outils. Ne lire que la mémoire citée par le lot. Lot fini : le retirer d'ici, corriger la mémoire concernée. Lignes relevées le 26 décembre 2026 : les retrouver par le nom si elles ont bougé.

Ordre, un seul lot à la fois (validé par le responsable le 26 décembre 2026) :

1. Lot 15, choix de la méthode de traduction : **terminé**, résultat dans [conventions.md](conventions.md).
2. Lot 16 : passage à l'anglais (16a, table des noms, **terminé** : [correspondances.md](correspondances.md) ; 16b, essai du cloud, **terminé** : [Contrôles du lot 16](#contrôles-du-lot-16)).
3. Lots 17a à 17k : traduction.
4. Lots 2, 3, 4, 26, 27, puis 7 à 11 (place des lots 26 et 27 proposée, à valider), écrits directement en anglais et traduisibles. Leurs noms français de fichiers, routes et champs se lisent alors dans la table du lot 16a. Tout texte va dans les deux catalogues ; une page citée vaut pour ses deux langues, captures comprises. Le lot 10 attend une réponse, sans retenir les autres.

Lots 18 à 25, rencontres PVE : après le lot 16 et les lots 2 à 4 et 26 (ordre laissé à notre choix par le responsable).

Les lots 12 et 13 sont indépendants, mais pas pendant les nuits du lot 16.

Contrôles communs :

- Serveur : `sh serveur/local.sh tester` (gofmt, vet, tests avec PostgreSQL).
- Site : `npm test`, puis `PUBLIC_API=http://127.0.0.1:8787 npm run build`.
- Affichage : `npm run -s captures -- /historique/ --largeurs 320,880`, seul puis avec `--iframe`.

## À trancher avec le responsable

- Avant le lot 17c : recherche anglaise, combats en anglais et textes autour des guides, « Recommandé, à valider » dans [conventions.md](conventions.md).
- Avant les lots 7 et 27 : conservation, quotas et seuils, prolongation des appareils, « À trancher » dans [compte-utilisateur.md](compte-utilisateur.md).
- Avant le lot 19 : revendication et rôle de la guilde, « À trancher » dans [rencontres.md](rencontres.md), avec les autres points sur les rencontres.

Les interprétations « à confirmer » de [compte-utilisateur.md](compte-utilisateur.md) s'appliquent en attendant.

## Lot 2. Lecture publique et noms masqués : serveur

- **But** : lire les combats sans jeton, noms de compte masqués par le serveur ; envoi et gestion inchangés.
- **Lire** : [compte-utilisateur.md](compte-utilisateur.md), « Lecture publique » et « Identité et sessions ».
- **Fichiers** : `serveur/api.go:56-58` (routes), `:178` (`protege`), `:313` (`log`), `:354` (`combat`), `:394` (`combats`) ; `serveur/details.go:48` et `:380` (joueurs du détail), `:535` (`combatLisible`) ; `serveur/acces.go:38` (`combatVisible`), `:130` (`guildesLisibles`, encore utilisée par `classement.go:54` et `:98`).
- **Jeton facultatif** : absent, périmé ou révoqué, il vaut « visiteur » et ne donne jamais 401 sur ces trois routes. Seule une session `mot_de_passe` voit les noms de compte.
- **Combats publics** : tous, avec ou sans guilde, « à classer » compris. Retirer `combatVisible`, sans le remplacer par un filtre sur `a.config.Guildes`.
- **Masquage** : une seule fonction pour `/api/combats/{id}` et `/details`. Champ `compte` absent, pas vide ni remplacé.
- **Ne devient pas public** : `GET /api/logs/{id}`. Aucune route ne donne le log d'origine : ne pas en ajouter.
- **À retirer** : le filtre par guilde du joueur à la lecture, y compris dans `log` (`serveur/api.go:334`) : une session n'y suit plus que les logs de son compte.
- **Tests à revoir** : `profil_test.go:457`, `:505`, `:569`, `:690` ; `comptes_test.go:198` ; `details_test.go:220`.
- **Documentation** : `serveur/LISEZMOI.md:24`, `:37-40`, `:50` ; contrôle « sans jeton : lecture » de `serveur/bout-en-bout.sh`, qui attend 401.
- **Fini quand** : les trois routes répondent 200 sans jeton, aussi pour un combat sans guilde ; tests des noms sans jeton, jeton périmé, appareil (masqués), session par mot de passe (affichés) ; aucune réponse masquée ne contient un nom de compte du log ; contrôles du serveur passent.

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
- **Fichiers** : `src/pages/historique/index.astro:18-30` (écran de connexion), `:57` (`afficher`), `:75` (`verifier`), `:87` (`rappeler`, à garder pour un visiteur connecté) ; `src/lib/historique.js:267-269` (envoyer le jeton s'il existe, sinon rien), `:9`, `:18` et `:29` (messages) ; `src/lib/rendu-combat.js:77` et `:155` (compte absent : personnage seul, sinon « Joueur » et son numéro) ; `tests/session.test.mjs`, `tests/serveur-simule.mjs`.
- **Connexion** : remplacer les deux boutons « Se connecter » et « Créer un compte » par un lien discret vers `/compte/`, pour se connecter ou créer un compte et voir les noms de compte. À la connexion ou à la déconnexion, relire le combat ; aucun nom de compte ne doit rester affiché après la déconnexion.
- **Attention** : la visite de cette page renouvelait la preuve d'appartenance (`profil()`, `src/lib/historique.js:183`). Le garder en arrière-plan pour un joueur connecté : l'accès de son PC en dépend encore, et la conservation peut-être (« À trancher » de [compte-utilisateur.md](compte-utilisateur.md)). Son échec n'empêche pas de lire.
- **Textes** : `src/pages/compte/index.astro:14`, `:185`, `:195`, `:214`, `:254`, `:281` ; `src/fonctions.js:24` ; `README.md:25`. Dire avant l'envoi que les combats sont publics avec les noms de personnage, et que les noms de compte sont réservés aux visiteurs connectés à leur compte.
- **Fini quand** : liste et combat s'affichent dans un navigateur vide, seuls et en iframe, sans nom de compte ; les noms de compte s'affichent après connexion par mot de passe ; contrôles du site et captures sans anomalie.

## Lot 7. Archivage et restauration

- **But** : cacher les historiques sans compte actif, les rendre au retour d'un membre.
- **Dépend de** : lots 2, 3, 5 et 26 ; réponse du responsable : conservation par guilde ou, recommandé, par compte actif. La suite est écrite **par guilde** : à adapter à la réponse, ici et aux lots 8 et 9.
- **Lire** : [compte-utilisateur.md](compte-utilisateur.md), « Conservation des historiques ».
- **Fichiers** : `serveur/base.go:36` (migrations), `serveur/acces.go:164` (`enregistrerGuildes`, preuve et départ), `serveur/profil.go:123` (`detacher`, aussi appelé à la suppression) et `:381` (`confirmer`, le compte devient vérifié), les trois routes de combats.
- **Proposé** : garder une date d'archivage par guilde, et par compte pour les logs sans guilde. Chaque preuve d'un compte vérifié, et chaque départ, suppression ou détachement d'un compte encore actif, la met à 30 jours plus tard. Date passée : archivé ; 90 jours après : à supprimer. Aucune tâche périodique pour archiver ni restaurer. À la migration : 30 jours à partir de ce jour.
- **Attention** : un départ efface `compte_guildes` : lire les guildes perdues avant. Un PC peut encore envoyer pour une guilde devenue inactive. Un ancien log sans ligne dans `envois` n'a ni guilde ni compte : lui donner aussi une échéance.
- **Réponse** : combat archivé, 410 avec le code `archive`, sans autre donnée.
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
- **Attention** : se connecter par mot de passe sans clé dans le navigateur ne prouve pas l'appartenance (à revoir si la conservation passe au compte). Le texte doit aussi s'adresser aux membres déjà inscrits : se connecter, avec sa clé API enregistrée.
- **Fini quand** : tests à 16 et 14 jours de l'archivage, après un départ, et avec deux guildes (la plus tardive compte) ; avertissement daté et lien vers `/compte/` visibles sur un combat concerné, absents des autres ; lien d'un combat archivé ; captures à 320 et 880 px.

## Lot 10. Masquage d'un joueur : serveur

**Règles décidées** : [compte-utilisateur.md](compte-utilisateur.md), « Masquage d'un joueur ». Aucun combat ni aucune rencontre n'est supprimé ; un joueur qui a un compte vérifié est refusé.

**Décidé le 26 décembre 2026** : seule reste l'empreinte HMAC du nom de compte, avec un secret du serveur hors de la base ; ni adresse IP, ni empreinte de la clé. La sous-clé temporaire suffit à prouver le compte. Un nom de compte changé ensuite n'est plus reconnu : nouvelle demande. Secret perdu : plus aucun anon n'est reconnu, donc le sauvegarder à part.

**Oubli relevé dans « Noms à effacer, en base »** : `combats.comptes` (`serveur/base.go`, table `combats`) contient les noms de compte de tout le groupe. Cette colonne sert aussi à reconnaître un même combat envoyé deux fois (`rattacher`, `serveur/combats.go`) : le remplacement doit garder cette comparaison juste. Si les lots 18 à 25 sont faits avant, y ajouter leurs tables (premiers downs, compteurs killproof, listes de comptes des webhooks). Sinon, chacun de ces lots traite ses propres tables.

**Nom et description des rencontres** (validé) : y remplacer le nom de compte et les noms de personnages exacts du joueur, dans toutes les rencontres, vides ou sans propriétaire comprises. Relever ses personnages **avant** d'effacer `joueurs`. Mots entiers seulement : « Ana » ne change pas « Anatole ». Ce remplacement ne compte pas comme une modification à la main. Si ce lot précède le lot 18, le lot 19 s'en charge.

- **But** : un joueur se fait remplacer par « anon », sans approbation.
- **Dépend de** : lots 3 et 5. À faire avant la mise en ligne : recommandé d'autant plus que l'inscription est ouverte à tous.
- **Lire** : [compte-utilisateur.md](compte-utilisateur.md), « Masquage d'un joueur ».
- **Fichiers** : `serveur/base.go:36` (migration : demandes de masquage), `serveur/comptes.go:69` (`prouver`), `serveur/debit.go:74` et `:84` (débit, `adresseClient` : l'IP du demandeur, pas celle du proxy, jamais enregistrée avec la demande), la fonction de masquage du lot 2, `serveur/details.go:104` (nom des acteurs de la carte).
- **Route proposée** : `POST /api/masquages`, sans session, avec `{defi, sous_cle}`. Aucune condition de guilde. Ne pas créer de compte. Compte vérifié existant : refus avec un code d'erreur propre, sans rien modifier ; contrôle dans la même transaction que la demande.
- **Noms à effacer, en base** (`serveur/base.go`) : `joueurs.compte` et `joueurs.personnage` (`:88-89`), clés de `logs.portees` (`:150`), `envois.nom` (`:154`), `comptes.nom` et `comptes.gw2_id` (`:40-41`), gardés par la ligne non vérifiée d'un compte supprimé.
- **Noms à effacer, en fichiers** : log d'origine (`logs/`, `serveur/base.go:262`, écrit par `serveur/api.go:266`) et JSON d'Elite Insights (`json/`, `serveur/base.go:264`, écrit par `serveur/file.go:188`). Copies de travail dans `tmp/` : `serveur/api.go:225`, `serveur/file.go:221`, nettoyées par `serveur/file.go:60`.
- **Logs d'origine** : supprimer ceux où il apparaît, quel que soit l'expéditeur, et anonymiser le JSON (choisi par nous, annoncé au responsable). La ligne de `logs` reste ; un combat sans log d'origine ne se recalcule plus.
- **Compte créé ensuite par un joueur anon** : la réponse à la preuve par clé le signale, pour l'avertir avant la création. Retirer l'empreinte HMAC quand le compte devient vérifié, pas avant. Les anciens combats restent « anon », même si un autre joueur envoie plus tard son propre log de l'un d'eux ; proposé : garder sur le compte la date de sa vérification, et anonymiser le joueur dans tout combat commencé avant.
- **Combats futurs** : remplacer les noms avant `ranger` et `enregistrerCombat` (`serveur/file.go:176-191`). Le log d'origine est rangé avant la conversion : le supprimer ensuite. Un log en attente ou en échec n'a pas de joueurs connus en base : prévoir son cas. Un ancien log renvoyé par un PC, ou reconverti, ne doit pas ramener le nom.
- **Attention** : vider le cache du lot 3. Un arrêt entre base et fichiers ne doit laisser aucun nom. `logs.sha256` sert à reconnaître un fichier déjà reçu : le garder même si le fichier est supprimé. Ni nom, ni empreinte, ni IP dans les journaux.
- **Sauvegardes** : elles gardent les noms jusqu'à leur échéance (à fixer, voir « Autres tâches ouvertes »). Après une restauration, refaire les masquages.
- **Documentation** : `serveur/LISEZMOI.md` (route), [compte-utilisateur.md](compte-utilisateur.md) (« API »).
- **Fini quand** : tests d'une demande valable, d'une sous-clé refusée, d'un joueur qui a un compte (refusé, rien de modifié), du même après suppression de son compte (accepté, ligne `comptes` sans nom), d'un joueur anon qui crée un compte (visible dans un nouveau combat, « anon » dans les anciens), d'un log envoyé par un autre (fichier supprimé, combat gardé), d'un joueur sans guilde, d'un combat passé déjà en cache, d'un combat futur et d'un ancien log renvoyé, d'une rencontre dont le nom et la description citent son compte et un personnage (remplacés, mots voisins intacts) ; seule l'empreinte HMAC en base, ni IP ni empreinte de la clé ; ni nom de compte ni personnage du joueur dans la base et les fichiers ; ni compte ni personnage du joueur dans les réponses, connecté ou non ; contrôles du serveur passent.

## Lot 11. Masquage d'un joueur : site

- **But** : faire la demande depuis `/compte/`, avec sa clé API.
- **Dépend de** : lots 6 et 10.
- **Lire** : même section que le lot 10.
- **Fichiers** : `src/pages/compte/index.astro`, `src/lib/historique.js:102` (`prouver`), `src/lib/rendu-combat.js:77` et `:155`, `tests/serveur-simule.mjs`.
- **Compte existant** : ce n'est pas un choix proposé. Le site explique qu'il faut d'abord supprimer son compte, puis faire la demande. La page de suppression ne propose ni ne déclenche l'anonymat.
- **Joueur anon qui crée un compte** : le prévenir avant la création qu'il redeviendra visible dans les nouveaux combats, et que les anciens resteront « anon ».
- **Attention** : la demande se fait sans compte sur notre serveur. Avant confirmation, prévenir : combats passés et futurs, **définitif pour les combats passés** ; plus aucune trace du pseudo ni du nom de compte ; combats et rencontres gardés ; dans le nom et la description des rencontres, seuls les noms exacts sont remplacés, les surnoms peuvent rester ; noms encore présents dans les sauvegardes jusqu'à leur échéance ; seule l'empreinte de son nom de compte est gardée, pour se rappeler son choix. Plusieurs « anon » dans un même combat doivent rester distincts dans les calculs et les sélections.
- **Fini quand** : tests de la demande acceptée, refusée, et refusée pour un compte existant avec son explication ; avertissement à la création d'un compte par un joueur anon ; combat avec deux « anon » correct ; lien vers la demande sur la page Historique ; contrôles du site et captures sans anomalie.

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

## Lot 16. Code existant en anglais

**Décidé** (26 décembre 2026) : tout le code passe en anglais, commentaires compris ([conventions.md](conventions.md)). Les lots 16c à 16q sont faits la nuit, par des tâches cloud planifiées. 16a et 16b sont terminés ; 16r à 16t se font en local, avec le responsable.

**Autorisation du responsable** (26 décembre 2026, inscrite dans `AGENTS.md`) : ces tâches cloud, et elles seules, peuvent faire des commits et les pousser sur la seule branche `lot-16-anglais`. Jamais sur `main` ni `dev`, sans fusion ni push forcé. Il relit avant toute fusion. Protection faite sur GitHub : suppression et push forcé interdits sur `main` et `dev`.

### Calendrier des tâches cloud

- **Décidé** (26 décembre 2026) : lots 16 **et 17** faits par des tâches cloud pendant les vacances du responsable, du 30 décembre 2026 au 2 janvier 2027, à toute heure, en évitant de saturer ses sessions Claude. Pas avant. L'autorisation de commit et de push vaut aussi pour le lot 17, sur la seule branche `lot-17-traduction`.
- **Avant le 30 décembre** : essai réel du programme du PC par le responsable (27 au soir), réponses du lot 17c, tâches planifiées avec son accord. 16b est terminé.
- **À confirmer par le responsable** : environnement cloud sans secret, `gw2_guides` en lecture seulement. « Sans connecteur » est vérifié pour la tâche d'essai.
- **Validé** (26 décembre 2026) : le lot 17 commence dès la fin du 16q, avant la relecture du lot 16. Les lots 16r à 16t et 17k demandent le responsable ou son PC : les faire à son retour ; partir de `Lot 16q terminé` pour créer `lot-17-traduction` et commencer 17a, sans attendre la fusion. Les contrôles locaux des lots 17 (captures, Mailpit, fenêtre) se font alors aussi au retour. Un lot à la fois, à intervalle régulier. Les règles ci-dessous valent aussi pour le lot 17, avec sa branche et ses contrôles ; « Renommage seulement » et « Commandes » ne concernent que le lot 16.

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

**Vérifié dans le cloud le 26 décembre 2026** (lot 16b) : S, W, P, N et le push sur `lot-16-anglais`. Machine : Ubuntu 24.04, `root`, 4 processeurs, 15 Gio de mémoire, 60 Go libres, Node 22.24.0, Go 1.27.5, Rust 1.100.1, Docker 29.10.2.

**S, serveur.** En local : `sh serveur/local.sh tester` (podman, images `postgres:18` et `golang:1.27.5-trixie`, modules Go). Dans le cloud, même contenu avec Docker, depuis la racine. Le démon est arrêté au départ. Sans le certificat du proxy (`ca-bundle.crt`), les modules Go échouent (`x509: certificate signed by unknown authority`) ; avec, ils passent. Vérifié dans le cloud : deux passages de suite réussis, environ 1 min 40 avec le téléchargement de l'image Go, 1 min 30 ensuite, dont environ 51 s de tests.

```sh
dockerd > /tmp/dockerd.log 2>&1 &
until docker info >/dev/null 2>&1; do sleep 1; done
docker run -d --name pg-tests --tmpfs /var/lib/postgresql -e POSTGRES_USER=historique \
  -e POSTGRES_HOST_AUTH_METHOD=trust docker.io/library/postgres:18 -c fsync=off -c max_connections=300
until docker exec pg-tests pg_isready -q -h 127.0.0.1 -U historique; do sleep 1; done
docker run --rm --network container:pg-tests -v "$PWD/serveur:/src:ro" -w /src \
  -v /root/.ccr/ca-bundle.crt:/ca.crt:ro -e SSL_CERT_FILE=/ca.crt \
  -e TEST_DATABASE_URL=postgres://historique@127.0.0.1:5432/historique docker.io/library/golang:1.27.5-trixie \
  sh -c 'test -z "$(gofmt -l . | tee /dev/stderr)" && go vet ./... && go test -race -count=1 -timeout 3m ./...'
docker rm -f pg-tests
```

Au premier essai, `TestClassement` s'est bloqué : une transaction demandait une deuxième connexion à un pool de 4. Corrigé, et vérifié en local et dans le cloud. Les tests tournent maintenant avec un pool de 1 (4 pour les demandes simultanées), quelle que soit la machine : un tel blocage échoue en 20 s, et toute la suite s'arrête à 3 minutes.

**W, site.** `npm ci`, `npm test`, puis `GUIDES_DIR=<clone de gw2_guides> PUBLIC_API=http://127.0.0.1:8787 npm run build`. Node 22.23.4 au moins. Pas besoin de l'API GW2. Vérifié dans le cloud : 60 tests et génération réussis, moins de 30 s en tout.

**P, programme du PC.** En local : `sh gw2_arcdps_loader/construire.sh tester` (podman ; construit une image Debian). Dans le cloud, sans conteneur, car les dépôts Debian ne sont pas dans la liste réseau par défaut. Vérifié : tout passe, environ 4 minutes en tout ; `apt-get update` est indispensable.

```sh
apt-get update
apt-get install -y cmake gcc-mingw-w64-x86-64
rustup toolchain install 1.100.1 --component clippy,rustfmt --target x86_64-pc-windows-gnu
cd gw2_arcdps_loader && export RUSTUP_TOOLCHAIN=1.100.1 CARGO_TARGET_DIR=/tmp/cible
cargo fmt --check && cargo clippy --locked --all-targets -- -D warnings
cargo clippy --locked --all-targets --target x86_64-pc-windows-gnu -- -D warnings
cargo test --locked
```

**N, noms.** `node scripts/check-names.mjs <lot>`, écrit au lot 16a : aucun ancien nom de ce lot ne reste, hors exceptions de la table. À partir de 16g, il signale aussi, dans les fichiers du lot, les noms internes contenant un mot français de la table, et les commentaires et journaux qui semblent français (accents, mots courants). Un faux signalement : ajouter une exception à la table, avec sa raison, plutôt que renommer à tort. C'est un repérage, pas une preuve : l'agent relit le reste. Vérifié dans le cloud : le script marche.

**Contrôlable en local seulement** (lot 16t) : vrais logs et Elite Insights (`serveur/bout-en-bout.sh`), migration d'une copie de la vraie base, captures d'écran (Chrome refuse en principe de démarrer en `root` sans option que `scripts/captures.mjs` ne passe pas), programme Windows sous Wine, association d'un vrai PC, vraie clé API, vrais mails.

### Lot 16c. Contrat : erreurs

- **But** : toute erreur de l'API a un code anglais ; le site et le programme du PC choisissent leur texte.
- **Dépend de** : lot 16b.
- **Lire** : `memoire/correspondances.md`, « Codes d'erreur ».
- **Fichiers** : `serveur/api.go` (`erreur`, `erreurCode`, `refus`), autres `refus{` de `serveur/` ; `src/lib/historique.js` (`MESSAGES_HISTORIQUE`), `src/lib/compte.js` (`MESSAGES`), `chiffrement.js` et codes comparés dans `src/` ; `gw2_arcdps_loader/src/client.rs` (`Erreur`, `lire_reponse`), `envoi.rs`, `association.rs` ; tests des trois parties, `tests/serveur-simule.mjs` ; `serveur/bout-en-bout.sh`.
- **Attention** : le programme du PC affiche aujourd'hui le texte reçu (`erreur`). Il lui faut un texte français par code, et un texte général pour un code inconnu.
- **Fini quand** : un test du serveur vérifie que toute réponse d'erreur a un code de la liste ; un code inconnu reste lisible sur le site et le PC ; S, W, P et `N 16c` passent.

### Lot 16d. Contrat : comptes, sessions et appareils

- **But** : routes, champs et valeurs de ces fonctions en anglais, dans les trois parties à la fois.
- **Dépend de** : lot 16c.
- **Lire** : `memoire/correspondances.md`, routes et valeurs ; [compte-utilisateur.md](compte-utilisateur.md), « API ».
- **Fichiers** : `serveur/api.go` (routes), `comptes.go`, `profil.go`, `jetons.go`, `acces.go`, `initial_account.go`, leurs tests ; `src/lib/historique.js`, `src/components/`, `src/pages/compte/index.astro`, `src/lib/compte.js`, `tests/` ; `gw2_arcdps_loader/src/association.rs`, `porte.rs` (adresse locale), `tests.rs` ; `serveur/bout-en-bout.sh`.
- **Attention** : une migration change les valeurs exposées (`genre`, `portees`, `but`) et leurs contraintes, sans toucher aux noms de colonnes. Le site garde la réponse de connexion telle quelle dans `gw2-historique` : relire une session aux anciens champs et la réécrire, avec un test, sinon le joueur est déconnecté. L'adresse locale change à la fois dans le site et le programme. Le lien des mails, `/compte/#lien=`, ne change pas.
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
- **Fini quand** : test d'une base ancienne remplie, puis migrée, sans perte ; base neuve et base migrée ont le même schéma, noms de contraintes compris ; S et `N 16f` passent.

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
- **Fichiers** (environ 1 200 lignes) : `serveur/comptes.go`, `profil.go`, `preuve.go`, `courriel.go`, `initial_account.go` (déjà en anglais, sauf les noms qu'il emploie). Tests : seulement ce qu'il faut pour compiler.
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
- **Fichiers** (environ 2 100 lignes) : `serveur/comptes_test.go`, `profil_test.go`, `serveur_test.go`, `details_test.go`, `initial_account_test.go`. Aucun autre fichier.
- **Attention** : ne changer ni une valeur attendue, ni un cas. Les anciens noms écrits par les tests de migration restent.
- **Fini quand** : S et `N 16j` passent, avec le même nombre de tests et de sous-tests qu'avant (`go test -v`).

### Lot 16k. Site : modules du compte et de la session

- **But** : noms, fichiers et commentaires de ces modules en anglais.
- **Dépend de** : lot 16j.
- **Fichiers** (environ 1 600 lignes, tests compris) : dans `src/lib/`, `historique.js`, `compte.js`, `compte-navigateur.js`, `chiffrement.js`, `guildes.js`, `barre-visible.js`, `mise-en-page.js`, `panneaux.js` ; `src/config.js`, `src/fonctions.js` ; `tests/` sauf `combats.test.mjs` ; imports de `src/`.
- **Attention** : clés de `localStorage` (`gw2-compte`, `gw2-succes`, `gw2-historique`, `historique-sections`) et leurs champs : l'ancienne valeur est reprise, puis effacée. Sans cela, une clé API oubliée resterait dans le navigateur. Vecteurs fixes de `tests/chiffrement.test.mjs` inchangés.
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
- **Attention** : l'ancien démarrage automatique lance le programme avec `--discret` : l'accepter encore, selon la table. `systeme/` écrit cette option au démarrage automatique : y changer cette seule option ici, sans attendre 16q. Ni code ni jeton dans le journal. Le port ne change pas.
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

Méthode validée : [conventions.md](conventions.md), « Méthode de traduction », à lire pour chaque lot. Ils se suivent dans l'ordre, à partir du lot 16q, sans attendre la fusion du lot 16 (« Calendrier des tâches cloud »). **Fichiers désignés par leur nom actuel** : le nouveau se lit dans la table du lot 16a, `memoire/correspondances.md`.

Règles communes : textes français inchangés, sauf une phrase assemblée par morceaux, à réécrire entière ; aucune clé sans usage ; « Fini quand » comprend les contrôles communs de la partie touchée.

### Lot 17a. Site : catalogues, adresses et test

- **But** : le mécanisme, sans page traduite.
- **Dépend de** : lot 16q.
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

## Lots 18 à 25. Rencontres PVE

Règles, décisions et points à trancher : [rencontres.md](rencontres.md), à lire pour chaque lot. **Ordre**, laissé à notre choix : après le lot 16 et les lots 2 à 4 et 26, puis 18, 19, 20, 21 ; les lots 22 à 25 sont ensuite indépendants entre eux.

Règles communes : fichiers désignés par leur nom actuel, le nouveau se lit dans [correspondances.md](correspondances.md) ; identifiants en anglais (`encounters`) ; textes dans les deux catalogues (créés au lot 17) ; aucune liste de boss en dur. Noms de tables, routes et champs ci-dessous : proposés. « Fini quand » comprend les contrôles communs de la partie touchée.

### Lot 18. Rencontres : tables, rattachement, fusion

- **But** : chaque combat importé rejoint une rencontre ou en crée une. Rien de visible.
- **Dépend de** : lot 16.
- **Fichiers** : `serveur/base.go` (migration, verrous), `serveur/combats.go` (`enregistrerCombat`, `rattacher`), nouveau `serveur/encounters.go` et ses tests, `serveur/main.go` (commande de reprise).
- **Tables** : `encounters` (nom et description facultatifs, début, fin, propriétaire, guilde, origine, modifiée à la main, créée le), propriétaire vide si son compte est supprimé ; guilde remplie à la création à la main ou par webhook, vide pour une rencontre automatique (guildes de ses combats) ; dans `combats`, la rencontre et un indicateur « détaché par une suppression ». Nom vide en base : l'affichage le compose à partir des boss, dans la langue du visiteur.
- **Règle** : dans la transaction d'`enregistrerCombat`, sur `combats.debut` et sa fin, jamais sur `logs.recu_le`. La guilde n'est jamais un critère. Comparer au combat précédent **et** au suivant, pour les logs en retard. Plusieurs candidates : la plus forte part de joueurs communs, puis la plus proche. Compter des comptes distincts, sans les anon. Propriétaire : compte du premier expéditeur (`logs.jeton_id`).
- **Attention** : le verrou actuel est par boss, or deux boss d'une même soirée peuvent être importés ensemble. Prendre un verrou commun, toujours dans le même ordre, ou remplacer celui par boss (la transaction est courte, la conversion est faite avant). Un log plus complet change `debut` et `duree_ms` : refaire le rattachement et les horaires automatiques, sans toucher à des horaires modifiés à la main. Un combat détaché ne recrée rien et ne sert pas de combat précédent, même après un log plus complet.
- **Reprise** : une commande rattache les combats déjà en base, dans l'ordre de leur début ; la relancer ne change rien.
- **Fini quand** : tests à 59 et 60 %, à 20 min et juste après ; raid de 10 puis deux fractales de 5 (trois rencontres) ; deux groupes simultanés ; logs reçus dans le désordre (même résultat) ; fusion, et fusion refusée après une modification à la main ; deux boss importés en même temps ; log plus complet ; joueurs anon ; reprise lancée deux fois.

### Lot 19. Rencontres : API et droits

- **But** : lire, créer, modifier et supprimer une rencontre.
- **Dépend de** : lots 2, 3, 18 et 26 ; réponses du responsable sur la revendication et le rôle de la guilde (« À trancher » de [rencontres.md](rencontres.md)). Ce qui en dépend ci-dessous, et aux lots 20 et 21, suit l'ancienne règle « même guilde ».
- **Fichiers** : `serveur/api.go` (routes), `serveur/encounters.go`, la fonction de masquage du lot 2, `serveur/LISEZMOI.md`, `serveur/bout-en-bout.sh`, [compte-utilisateur.md](compte-utilisateur.md) (« API »).
- **Routes** : `GET /api/encounters` et `/{id}`, jeton facultatif, avec la limite de débit du lot 3 ; `POST`, `PATCH` et `DELETE`, session obligatoire. Modification et suppression : propriétaire seulement. Revendication : `POST /api/encounters/{id}/claim`, session obligatoire.
- **Guilde à la création** : facultative. D'office si le propriétaire n'a qu'une guilde ; sinon champ `guild`, parmi les siennes. Sans guilde, la création est acceptée.
- **Lecture** : un combat archivé n'est ni montré ni compté ; un combat sans guilde l'est. Sans session `mot_de_passe` : ni nom de compte, ni regroupement par compte, et aucun identifiant ni ordre qui le révèle. Joueurs anon jamais regroupés. Rencontre sans combat visible : rendue à son seul propriétaire ou, sans propriétaire, aux membres connectés de sa guilde ; 404 pour les autres.
- **Compte du propriétaire supprimé** : la rencontre, même vide, est gardée sans propriétaire et devient revendicable. Retirer le propriétaire dans la transaction de suppression : la ligne `comptes` reste et peut resservir.
- **Revendication** ([rencontres.md](rencontres.md), « Rencontre sans propriétaire ») : compte vérifié, appartenance prouvée à la guilde de la rencontre ou à l'une de celles de ses combats. Premier arrivé, premier servi : mise à jour seulement si le propriétaire est encore vide, sinon 409. Le nouveau propriétaire ne supprime que ses propres envois. Indiquer dans la réponse si le visiteur peut revendiquer.
- **Création à la main** : prend les combats qui commencent dans ses horaires et où joue le propriétaire, déjà en base comme à venir. Décider et noter dans [rencontres.md](rencontres.md) le cas d'un combat déjà dans une autre rencontre ; recommandé : ne le prendre qu'à une rencontre automatique jamais modifiée.
- **Suppression** : paramètre `delete_logs`. Sans : marquer les combats détachés. Avec : retirer l'envoi du demandeur (`envois`) ; n'effacer le log et ses fichiers que s'il n'a plus d'expéditeur, et le combat que s'il n'a plus de log.
- **Attention** : si `combats.log_id` désigne le log supprimé, le remplacer par le meilleur log restant et recalculer le résumé, les joueurs et le cache du lot 3. `logs.combat_id` n'a pas de cascade : logs d'abord, combat ensuite. Aucun fichier orphelin après un arrêt. Partager cette fonction avec le lot 8. Un même fichier renvoyé après suppression recréerait le combat : le dire dans la documentation. Nom et description publics : longueur limitée, texte brut.
- **Fini quand** : tests des droits (visiteur, autre compte, propriétaire) ; rencontre sans combat ; compte du propriétaire supprimé (rencontre gardée, vide ou non, `PATCH` et `DELETE` refusés à tous avant revendication) ; revendication par un membre, refusée hors de la guilde, sans session, ou si elle a un propriétaire, et deux demandes simultanées (une seule réussit) ; rencontre vide sans propriétaire vue de sa seule guilde ; guilde d'office, choisie, absente, ou refusée si ce n'est pas une des siennes ; réponses avec et sans noms ; suppression sans logs, avec logs, avec un même fichier envoyé par deux joueurs, avec deux logs du même combat dont le principal supprimé ; horaires invalides refusés ; aucun fichier ni ligne restant.

### Lot 20. Page des rencontres : lecture

- **But** : liste des rencontres et compte rendu de chacune.
- **Dépend de** : lots 4 et 19.
- **Lire aussi** : [architecture.md](architecture.md), [rendu-combats.md](rendu-combats.md).
- **Fichiers** : `src/pages/historique/index.astro` (lien) et nouvelle page à côté, dans les deux langues ; `src/lib/historique.js`, `src/lib/combats.js` ; `src/lib/guides.js` (`rencontre`, nom et instance d'un boss) ; `tests/`, `tests/serveur-simule.mjs`.
- **Contenu** : nom, description, horaires ; participants et personnages joués avec icône de profession ; essais et réussites dans l'ordre temporel, filtre échecs / réussites, lien vers le combat. Type de contenu : déduit du dossier de la fiche ; boss sans fiche : nom donné par le log, sans type. Rencontre vide sans propriétaire : montrée aux membres connectés de sa guilde, signalée comme à reprendre.
- **Attention** : page `noindex`. Texte saisi par un joueur affiché comme du texte, jamais comme du HTML. Après la déconnexion, aucun nom de compte ni regroupement ne reste affiché.
- **Fini quand** : tests du filtre, du nom composé dans les deux langues, d'un boss sans fiche et de deux anon ; affichage connecté et non connecté ; captures à 320 et 880 px, seules et en iframe, sans anomalie.

### Lot 21. Page des rencontres : création, modification, suppression

- **But** : gérer ses rencontres depuis le site.
- **Dépend de** : lot 20.
- **Fichiers** : la page du lot 20, `src/lib/historique.js`, `tests/session.test.mjs`, `tests/serveur-simule.mjs`.
- **Contenu** : formulaire (nom, description, début, fin, et guilde, facultative, si le joueur en a plusieurs) et suppression avec confirmation, qui demande s'il faut aussi supprimer ses logs et dit que ceux des autres restent. Boutons visibles du seul propriétaire ; bouton « Revendiquer » sur une rencontre sans propriétaire, pour les membres de la guilde. Le serveur contrôle de toute façon.
- **Attention** : heures saisies et affichées dans le fuseau du visiteur, envoyées avec leur décalage. Ni fusion ni détachement à la main.
- **Fini quand** : tests de création, modification, suppression avec et sans logs, revendication acceptée et déjà prise, choix de la guilde, refus du serveur, passage de minuit ; formulaire utilisable au clavier ; captures sans anomalie.

### Lot 22. Rôles des personnages

- **But** : alacrité, quickness, dps, heal, tank, si connus.
- **Dépend de** : lot 20.
- **Fichiers** : `serveur/resume.go`, `serveur/combats.go`, `serveur/base.go` (colonne dans `joueurs`, par combat), `serveur/details.go` (`buffsEI`, génération pour le groupe), `serveur/encounters.go`, page du lot 20.
- **D'abord** : relever sur un vrai JSON de raid les champs utiles. Alacrité (30328) et quickness (1187) se lisent dans la génération pour le groupe. **Heal et tank sont une estimation** (`healing`, `toughness` d'Elite Insights, à vérifier) : sans vrai log, ne livrer que les deux premiers.
- **Attention** : plusieurs rôles possibles pour un personnage ; un doute donne « inconnu », pas « dps ». Seuils réunis au même endroit et notés dans [rencontres.md](rencontres.md). Combats déjà en base : relire le JSON gardé, sans relancer Elite Insights. Aucun extrait de log réel dans le dépôt.
- **Fini quand** : tests de chaque rôle, d'un double rôle et d'un cas inconnu, sur des données inventées ; seuils comparés à au moins un vrai raid, résultat noté ; estimation signalée à l'écran.

### Lot 23. Premier down de l'aile

- **But** : pour un raid, date du premier down de l'aile de chaque compte.
- **Dépend de** : lot 20.
- **Lire aussi** : [donnees-fiches.md](donnees-fiches.md).
- **Fichiers** : `src/lib/guides.js`, `src/lib/donnees.js` et une route qui produit un JSON des boss (type, aile, `boss_ids`) ; `serveur/config.go` (où le lire), `serveur/base.go`, `serveur/combats.go`, `serveur/encounters.go`, page du lot 20.
- **Proposé** : le serveur ne connaît pas les guides ; il lit ce JSON produit par le site. Table à part : premier down par compte et par boss, sans lien de suppression avec `combats`, gardé sans limite. L'aile est faite à la plus tardive de ces dates, quand tous ses boss en ont une.
- **Attention** : garder la date **par boss**, sinon un vieux log supprimé avant la fin de l'aile la fausserait. Une fiche a parfois plusieurs `boss_ids` pour un même boss. Si un boss de l'aile n'a pas d'identifiant, ne pas donner de date. Un log plus ancien reçu en retard avance la date. JSON absent ou illisible : l'importation continue. Un joueur anon n'a aucune ligne. Date visible seulement là où le compte l'est.
- **Fini quand** : tests d'une aile complète et incomplète, d'un log en retard, d'un vieux log supprimé, d'un boss sans identifiant et d'un JSON absent ; reprise des combats en base ; date affichée avec la mention « connue ici ».

### Lot 24. Webhook

- **But** : un autre site crée, modifie et supprime des rencontres.
- **Dépend de** : lot 19.
- **Fichiers** : `serveur/jetons.go` (`creerJeton`, `permet`), `serveur/base.go` (genre `webhook` dans la contrainte de `jetons`, réglage du compte, liste de comptes d'une rencontre), `serveur/api.go`, `serveur/debit.go`, `serveur/encounters.go`, `src/pages/compte/index.astro`, `src/lib/historique.js`, `serveur/LISEZMOI.md`.
- **Jeton** : créé depuis `/compte/`, montré une seule fois, gardé en empreinte, révocable ; portée limitée aux rencontres de son compte, sans envoi ni gestion. La table `jetons` impose une date de fin : choisir la durée et la noter.
- **Routes** : celles du lot 19, avec ce jeton, sauf la revendication, réservée au site (proposé). `guild` : facultatif, d'office si le détenteur n'a qu'une guilde. `accounts` facultatif : liste comparée à 60 % aux joueurs du log, en plus de « le propriétaire joue ». `delete_logs` absent : valeur du profil, « non » par défaut. Proposé : une référence externe facultative, unique par compte, pour qu'un appel répété ne crée pas de doublon.
- **Attention** : jeton dans l'en-tête `Authorization`, jamais dans l'adresse ni dans un journal. Débit limité par jeton. Ne jamais rendre les noms de compte. Retirer de `accounts` les joueurs anon. Compte supprimé ou détaché : jetons révoqués.
- **Fini quand** : tests de chaque route, d'un jeton révoqué, d'un jeton sur une rencontre d'autrui et sur les autres routes (refusés), des deux valeurs du réglage et du paramètre qui l'emporte, d'un appel répété, d'une liste à 59 et 60 %, de `guild` absent sans guilde, avec une et avec plusieurs ; exemple `curl` avec un jeton fictif dans la documentation ; captures de `/compte/`.

### Lot 25. killproof.me

**Avant de coder** : essayer la recherche par nom de compte, et obtenir l'accord de l'équipe de killproof.me (à demander par le responsable). Sans l'un des deux, s'arrêter et le signaler.

- **But** : compteurs de chaque compte dans la rencontre.
- **Dépend de** : lot 20.
- **Fichiers** : nouveau `serveur/killproof.go` et ses tests, `serveur/base.go` (table des compteurs), `serveur/file.go` (`convertir`, après l'enregistrement), `serveur/main.go` (tâche de fond), `serveur/config.go`, `serveur/gw2.go` (exemple d'appel externe), page du lot 20, [NOTICE.md](../NOTICE.md) si une icône ou une mention l'exige.
- **Fonctionnement** : après l'importation, mettre les comptes du combat en attente ; une tâche séparée les lit un par un, à débit limité. Une demande au plus par compte et par 24 h, absence de profil et échec compris, même avec plusieurs exemplaires du serveur. Échec : anciens chiffres gardés.
- **Attention** : seul le nom de compte part chez killproof.me, jamais une clé API ni un jeton. Aucun appel pour un joueur anon ; un joueur devenu anon perd ses compteurs, même si une réponse arrive après. Une donnée absente n'est pas un zéro. Compter les titres de CM par le champ `mode`. Un interrupteur d'environnement coupe la fonction.
- **Affichage** : Legendary Insight, Unstable Fractal Essence, Boneskinner Ritual Vial, titres de CM ; icône, nombre, date des données, visibles de tous. **Recommandé, pas validé** : lien vers la page du compte pour les connectés seulement ; sans connexion, compteurs une seule fois, sur le personnage le plus joué de la rencontre. Le choix se fait dans la réponse du serveur, qui ne dit pas pourquoi les autres personnages n'en ont pas.
- **Fini quand** : réponse sans session sans lien, ni nom de compte, ni compteurs en double pour un joueur à deux personnages ; tests avec un faux serveur (réponse normale, profil absent, panne, lenteur, JSON invalide) ; importation ni retardée ni en échec ; pas de second appel avant 24 h, ni avec deux exemplaires ; aucun appel pour un anon ; aucune requête du navigateur vers killproof.me ; captures sans anomalie.

## Lot 26. Retrait de la limitation de guilde

- **But** : tout compte vérifié s'inscrit, associe un PC et envoie des logs, avec ou sans guilde.
- **Dépend de** : lot 2. Recommandé après le lot 4, qui réécrit une partie des mêmes pages. Mise en ligne seulement après le lot 27.
- **Lire** : [compte-utilisateur.md](compte-utilisateur.md), « Ouverture à tous les joueurs » et « API ».
- **Fichiers, serveur** : `serveur/config.go:31` et `:91` (`GUILDS`), `comptes.go:35` (`ouverte`), `acces.go:21` (`errGuilde`), `:27` (`admises`), `:91` (`noterEnvoi`), `:118` (`guildesDe`), `:126` (`guildesLisibles`), `:141` (`peutEnvoyer`), `:154` (`enregistrerGuildes`), `profil.go:158-190` et `:261` (`registerUnverified`), `classement.go:54-103`, `initial_account.go:140` ; textes de guilde et contrôles d'accès restants dans `api.go` et `details.go` ; `local.sh:137` et `:144`.
- **Fichiers, site** : `src/pages/compte/index.astro` (textes et profil, `:14` à `:273` et `:373`), `src/pages/historique/index.astro:10`, `:19`, `:28`, `src/lib/historique.js:9`, `:10`, `:19` (messages), `src/fonctions.js:24`. Programme du PC : textes « de la guilde » de `Cargo.toml`, `fenetre.rs` et `systeme/linux.rs`.
- **Tests** : `serveur/profil_test.go` (`TestCreationWithoutGuild`, `TestGuildePortee`, `TestDoublonsEtDeparts`, `TestClassement`, `TestAppartenance`), `comptes_test.go` (`TestGuilde`), `initial_account_test.go:214`, `serveur_test.go:107`, `serveur/bout-en-bout.sh:40-104` ; `tests/historique.test.mjs:103`, `session.test.mjs:102`, `serveur-simule.mjs`.
- **À garder** : preuve du compte GW2, étiquette donnée par la guilde représentée, classement facultatif. Une guilde choisie doit toujours être une des siennes.
- **Attention** : une preuve sans guilde révoque aujourd'hui les appareils : elle doit les prolonger comme une autre, tant que la règle de remplacement n'est pas tranchée. Un inconnu sans guilde doit être enregistré. Le rappel « à classer » devient une proposition, pas un avertissement. Retirer les codes `guilde` et `fermee` (`not_in_guild` et `no_guild_allowed` après le lot 16) du serveur, du site et du programme du PC. Aucune migration obligatoire ; les anciens envois ne connaissent que les guildes admises à l'époque.
- **Documentation** : `serveur/LISEZMOI.md` (`GUILDS`, compte initial, refus d'un envoi, exemples), [historique.md](historique.md), [compte-utilisateur.md](compte-utilisateur.md).
- **Fini quand** : tests d'un joueur sans guilde et d'un joueur d'une guilde quelconque (création, association, envoi, combat visible de tous), d'un départ de toutes ses guildes (appareils gardés), d'un compte non vérifié toujours refusé, d'une guilde étrangère refusée au classement ; plus aucun `GUILDS` hors de l'historique des décisions ; contrôles du serveur, du site et du programme du PC, et `bout-en-bout.sh`, passent.

## Lot 27. Garde-fous contre les abus

**Exigé avant la mise en ligne** : l'inscription est ouverte à tous. Valeurs à trancher par le responsable ([compte-utilisateur.md](compte-utilisateur.md), « À trancher ») ; toutes réglables par variable d'environnement.

- **But** : qu'un compte ne puisse ni remplir le disque, ni bloquer la conversion des autres, et qu'on puisse l'arrêter.
- **Dépend de** : lot 26 ; valeurs des quotas et seuils.
- **Lire** : [compte-utilisateur.md](compte-utilisateur.md), « Ouverture à tous les joueurs » et « Identité et sessions » ; [historique.md](historique.md), « Choisi par nous ».
- **Fichiers** : `serveur/api.go:211` (`envoyer`) et `:293` (`dejaRecu`), `comptes.go` (`associer`, `echanger`), `file.go:94` (`prendre`), `jetons.go`, `profil.go:122` (`detacher`), `:261` (`registerUnverified`) et `:381` (`confirmer`), `main.go` (commandes), `config.go`, `base.go` (migration : blocage), `gw2_arcdps_loader/src/client.rs` et `envoi.rs` (nouveaux refus), textes du site, `serveur/LISEZMOI.md`.
- **Quota par compte** : envois et volume par période, comptés en base. La limite actuelle est par jeton (`api.go:213`) : associer plusieurs PC la multiplie.
- **Appareils** : nombre maximal d'accès actifs par compte, contrôlé dans la transaction qui crée le jeton.
- **File Elite Insights** : taille maximale, et tour de rôle entre comptes au lieu de l'ordre d'arrivée (`file.go:104`, `ORDER BY id`), même avec plusieurs exemplaires du serveur.
- **Disque** : sous un seuil d'espace libre, refuser les envois avant de lire le corps ; lecture du site inchangée.
- **Blocage** : commandes pour bloquer et débloquer un compte. Bloqué : tous ses accès sont fermés ; inscription, connexion et envoi refusés. `compte detacher` ne suffit pas : il permet de se réinscrire.
- **Attention** : le blocage doit survivre à la suppression du compte, et à la demande d'anonymat du lot 10, qui efface `comptes.gw2_id` : prévoir comment le reconnaître sans garder de nom. Un refus temporaire (quota, file, disque) porte `Retry-After`, et le programme du PC réessaie plus tard sans perdre le log : il ne lit aujourd'hui `Retry-After` que sur un 429. Un compte bloqué doit arrêter ses envois, au lieu de les réessayer sans fin. Ni nom ni adresse dans les journaux.
- **Fini quand** : tests de chaque limite, juste avant et juste après ; deux PC d'un même compte partagent le quota ; envois et associations simultanés ne dépassent pas les plafonds ; un compte à la file pleine ne retarde pas un autre ; disque sous le seuil ; compte bloqué, supprimé puis réinscrit (refusé), puis débloqué ; reprise par le programme du PC ; contrôles des trois parties passent.

## Autres tâches ouvertes

- Valider la page de rendu d'un combat et les points « à valider » de [historique.md](historique.md), [programme-pc.md](programme-pc.md) et [rendu-combats.md](rendu-combats.md).
- Sessions et bilan par boss (tries avant le down, meilleur temps, meilleur try) : proposés, ni validés ni commencés. **Recommandé** : les fusionner avec les rencontres PVE.
- Déploiement sur K3S, après les lots 26 et 27, et 10 et 11 (recommandé) : PostgreSQL, volume persistant, sauvegardes de la base et des fichiers (échéance à fixer), vrai serveur de mails (`SMTP_*`), `TRUSTED_PROXIES` réglé, sinon tous les visiteurs partagent la même limite de débit.
- Tableau de bord du joueur : [compte-api.md](compte-api.md).
- Mise à disposition du programme du PC : [programme-pc.md](programme-pc.md), « Reste à faire ».
