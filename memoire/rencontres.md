# Rencontres PVE

Compte rendu qui regroupe les combats d'une même activité : raid, strike, fractale, world boss, convergence… Un ou plusieurs boss, zéro ou plusieurs trash. Pas de gestion d'inscriptions : un site externe s'en charge. **Rien n'est codé.**

## Demandé (26 décembre 2026)

### Création, modification, suppression

- Champs modifiables : nom, description, date et heure de début et de fin.
- Création : automatique à l'envoi d'un log si aucune rencontre ne correspond, par un utilisateur connecté, ou par webhook.
- Modification et suppression : par un utilisateur connecté ou par webhook.
- **Rattachement automatique** : au moins 60 % de joueurs identiques, et au plus 20 minutes entre la fin d'un combat et le début du suivant. La guilde n'est pas un critère : deux activités simultanées par guilde, jusqu'à 10 guildes dans un groupe, 6 guildes par joueur.
- **Paternité et droits** : à l'uploader du log à l'origine de la rencontre, ou, pour une création par webhook, à l'utilisateur détenteur du jeton. Chacun ne peut supprimer que ses propres envois.
- **Suppression** : demander s'il faut aussi supprimer les logs. Par webhook, c'est un paramètre, dont la valeur par défaut se règle dans le profil du détenteur du jeton.
- **Jeton de webhook** : créé depuis un compte utilisateur de notre serveur, et lié à lui.

### Contenu

- Participants groupés par compte GW2, avec les personnages joués : icône de profession, nom, rôle si connu (alacrité, quickness, dps, heal, tank).
- Pour un raid : date du premier down de l'aile **connu chez nous**, pas celle de killproof.me.
- Essais et réussites dans l'ordre temporel, avec filtre échecs / réussites ; chacun mène à la vue détaillée du combat.

### killproof.me

- Vraie intégration, pas un simple lien : Legendary Insight, Unstable Fractal Essence, Boneskinner Ritual Vial, nombre de titres de CM. Chaque information mène à la page killproof.me correspondante du compte.
- Dungeon Frequenter : ignoré, car absent du JSON.
- Compteurs gardés en base. Actualisation : « Validé par le responsable », plus bas.

### Joueur « anon »

- Toutes ses informations sont effacées, killproofs compris, sauf ce qui permet de se rappeler son choix. Ses killproofs ne peuvent donc plus être connus.
- Le regroupement de ses personnages par compte est caché, pour protéger l'anonymat.
- Sa demande ne supprime ni combat ni rencontre : il y devient « anon ».
- Règles générales, distinctes de la suppression de compte : [compte-utilisateur.md](compte-utilisateur.md), « Masquage d'un joueur » et « Suppression du compte ».

## Vérifié (26 décembre 2026)

- `GET https://killproof.me/api/kp/{kpid}?lang=en` renvoie du JSON : `titles` (avec un champ `mode`), `killproofs`, `tokens`, `account_name`, `kpid`, `last_refresh`, `next_refresh`.
- Ni documentation ni conditions d'usage trouvées.
- Appel de l'API par nom de compte : **non testé**. La FAQ annonce l'adresse `/proof/NomCompte.1234`.
- Page `history` : grille par semaine, absente du JSON.

## Validé par le responsable (26 décembre 2026)

- **Rencontre créée à la main ou par webhook** : elle reçoit les logs qui commencent dans ses horaires et où joue son propriétaire. Le webhook peut aussi fournir une liste de comptes, comparée à 60 %.
- **60 %** : calculés sur le plus grand des deux groupes, par comparaison avec le combat précédent. Un raid de 10 séparé en deux fractales de 5 donne trois rencontres.
- **20 minutes** au plus entre deux combats, conservées telles quelles. Bouton pour fusionner deux rencontres ou détacher un combat : **refusé, ne pas le reproposer**.
- **killproof.me** : requête faite par le serveur seulement, jamais par le navigateur, au moment de l'importation du log en base, au maximum une fois toutes les 24 h par compte GW2. Afficher une page ne déclenche aucune requête.
- **Premier down de l'aile** : date à laquelle tous les boss de l'aile ont été vaincus au moins une fois, connue chez nous. Conservée à part et sans limite, même après la suppression des historiques ; effacée si le joueur devient anon.
- **Compteurs killproof** : visibles de tout le monde, sans connexion. Aucun pour un joueur anon.
- **Rencontre sans combat** : visible de son seul propriétaire jusqu'au premier combat ; sans propriétaire, voir « Rencontre sans propriétaire ».
- **Propriétaire qui supprime son compte** : ses rencontres sont gardées, dans la limite de la conservation des historiques, et ses jetons de webhook révoqués. Déduit : elles n'ont plus de propriétaire ; voir « Rencontre sans propriétaire ». Il doit passer par là avant de demander l'anonymat.
- **Nom et description, à une demande d'anonymat** : le nom de compte et les noms de personnages exacts du joueur y sont remplacés automatiquement, dans toutes les rencontres. Il est prévenu que les surnoms peuvent rester.
- **Ordre des lots** : laissé à notre choix. Retenu : 18 à 25 après le lot 16 et les lots 2 à 4 et 26.

## Rencontre sans propriétaire (26 décembre 2026)

**À revoir** : écrit avant la levée de la limitation de guilde ([compte-utilisateur.md](compte-utilisateur.md), « Ouverture à tous les joueurs »). Voir « À trancher ».

- **Validé** : une rencontre encore vide dont le propriétaire a supprimé son compte n'est pas supprimée. Un joueur de la même guilde peut la revendiquer et en devient propriétaire.
- **Interprétation, annoncée au responsable** :
  - la reprise vaut pour toute rencontre sans propriétaire, vide ou non ; premier arrivé, premier servi ;
  - il faut un compte vérifié et une appartenance prouvée à la guilde ;
  - le nouveau propriétaire peut modifier et supprimer la rencontre, mais ne supprime toujours que ses propres envois.
- **Déduit** :
  - une rencontre vide n'a aucun log, donc aucune guilde connue : une guilde est enregistrée à la création à la main ou par webhook, d'office si le propriétaire n'a qu'une guilde, sinon choisie (paramètre du webhook), et facultative ;
  - rencontre avec combats : guildes de ses combats, l'une d'elles suffit ;
  - la guilde ne devient pas un critère de rattachement des logs ;
  - une rencontre vide sans propriétaire est visible des membres connectés de sa guilde, sinon personne ne pourrait la revendiquer ;
  - rencontre vide : conservée selon la règle de sa guilde, comme un combat.

## Retenu sauf avis contraire

Annoncé au responsable le 26 décembre 2026, sans objection de sa part :

- Modification réservée au propriétaire, comme la suppression. Sans propriétaire : personne, jusqu'à une revendication.
- Log en retard qui relie deux rencontres : fusion automatique, sauf si l'une a été modifiée à la main. La plus ancienne créée garde son propriétaire.
- Suppression sans les logs : les combats restent dans l'historique et ne recréent pas de rencontre. Avec les logs : seulement ceux du demandeur ; un combat aussi envoyé par quelqu'un d'autre reste.
- Suppression des logs par webhook : « non » par défaut.
- Joueurs anon exclus du calcul des 60 %.
- Date des données killproof affichée ; anciens chiffres gardés si le site ne répond pas.
- Visiteur non connecté : pas de regroupement des personnages par compte.

## Recommandé, pas validé

- **Lien vers killproof.me réservé aux connectés** : il révèle le nom de compte.
- **Compteurs pour un visiteur non connecté** : affichés une seule fois, sur le personnage le plus joué de la rencontre, pour ne pas révéler que deux personnages sont au même joueur.
- Combats tous archivés : rencontre traitée comme une rencontre sans combat.
- Requête killproof après l'importation, en tâche séparée : elle ne la retarde pas et ne la fait pas échouer. Aucun appel pour un joueur anon. Mémoriser aussi 24 h l'absence de profil.

## À vérifier avant de coder killproof

- Recherche par nom de compte dans l'API.
- Accord de l'équipe de killproof.me.

## À trancher

- **Qui peut revendiquer une rencontre sans propriétaire** : la règle « même guilde » laisse de côté les joueurs et les combats sans guilde. Proposé : tout compte vérifié qui a participé à l'un de ses combats, sans condition de guilde.
- **Rôle de la guilde d'une rencontre** : simple étiquette, comme pour un combat, ou condition pour revendiquer et pour voir une rencontre vide sans propriétaire. Proposé : simple étiquette. Une rencontre vide, sans participant connu, ne serait alors ni visible ni revendicable après la suppression du compte : à concilier avec ce qui est validé plus haut.
- **Création sans guilde** : permise, la guilde n'étant plus une condition d'accès. Reste à décider sa revendication (points précédents) et sa conservation ([compte-utilisateur.md](compte-utilisateur.md), « À trancher »).
- **Nom saisi après la demande d'anonymat** : le remplacement ne porte que sur les textes existants. Recommandé : à chaque saisie, remplacer aussi les noms de compte dont l'empreinte est celle d'un joueur anon ; ses personnages ne sont plus reconnaissables.

Lots de développement : 18 à 25 de [a-faire.md](a-faire.md#lots-18-à-25-rencontres-pve).
