# Liste et rendu des combats

Page Historique, en place, à valider : elle a été corrigée deux fois à la demande du responsable. Code : `src/lib/combats.js`, `src/lib/rendu-combat.js`, `serveur/details.go`. Serveur et règles sur les logs : [historique.md](historique.md). La page deviendra publique, avec les noms de compte masqués : règles dans [compte-utilisateur.md](compte-utilisateur.md), « Lecture publique » et « Masquage d'un joueur » ; travail dans [a-faire.md](a-faire.md), lots 2 à 4 et 9 à 11.

## Demandé (26 décembre 2026)

Trois demandes successives, réunies dans leur état final :

- Titre « <Boss> - <Instance> ».
- Une seule barre d'avancement et de commandes, toujours visible au défilement.
- Sections repliables : DPS de chacun, défiance brisée, boons reçus par chacun, boons donnés par les joueurs, carte.
- Chaque mesure en total et en histogramme, pas de valeurs en tableau ; lisible pour un combat de 10 minutes. Trait rouge au milieu de la tranche, devant les histogrammes.
- Joueurs montrés par l'icône de leur métier avec leur numéro : pleine, vide à terre, barrée à la mort.
- Liste de cases à cocher pour les cibles, ennemis réunis par nom.
- Alacrité et Célérité en premier, icônes officielles des boons.
- Carte : positions selon le temps, comme sur `dps.report` ; zoom de 600 unités à toute la carte, manuel ou automatique selon les joueurs et l'apparition des monstres ; icônes distinctes pour le boss, les mécaniques et les trash.
- Quadrillage horizontal à deux couleurs sur tous les graphiques : pour le DPS, une ligne claire tous les 5 k et une plus visible tous les 10 k.
- Boss et adds : icônes officielles des événements (<https://wiki.guildwars2.com/wiki/Category:Event_icons>), sur la carte et, si possible, dans le choix des cibles.

## Choisi par nous

Annoncé au responsable, sans réponse à ce jour :

- Adresses : `/historique/?combat=<id>`, et `?page=` et `?resultat=` pour la liste. Une valeur inconnue est ignorée.
- Le serveur tire un détail léger du JSON gardé, à chaque lecture et sans cache (cache accepté : lot 2 de [a-faire.md](a-faire.md)). Il découpe le combat en 300 tranches au plus : 1 s jusqu'à 5 minutes, 2 s jusqu'à 10, 3 s au-delà. Le site les regroupe pour garder 2,5 px par barre : 6 s pour 10 minutes à 320 px.
- Une ligne par joueur plutôt qu'un graphique à dix couleurs : total, barre, histogramme, tous à la même échelle. L'instant est commun à toute la page.
- Repères des joueurs (`src/lib/marques.js`) : dessinés à la génération depuis `icones/specialisations` et `icones/professions` des guides, contour compris. Métier inconnu : disque numéroté.
- Cibles : boss coché par défaut, choix séparé pour les dégâts et la défiance. Elite Insights ajoute une place et un rang aux ennemis de même nom (« Anomalie de flux NW 1 ») : ils sont retirés. Les noms restent dans la langue du log.
- « Autres ennemis » : total moins cibles nommées. Absent si la différence est négative à un moment.
- Boons donnés : moyenne par joueur qui reçoit, comme Elite Insights. Noms des boons en français, relevés dans l'API officielle.
- Positions sur un fond neutre, avec une grille en unités du jeu. Le plan d'arène d'Elite Insights est une image d'`i.imgur.com` : le navigateur ne la charge pas. L'afficher demanderait de l'héberger nous-mêmes, droits à vérifier.
- Instance : dernier niveau du fil d'Ariane du guide trouvé par `triggerID` (`rencontre`, dans `guides.js`). Une mission d'attaque a sa page pour instance. Boss sans guide : nom du log, sans instance.
- Barre en `position: sticky`. Dans une iframe agrandie à la hauteur de son contenu, elle ne suivrait pas le défilement de l'hôte : `src/lib/barre-visible.js` la déplace d'après la partie visible que donne `IntersectionObserver`, même chez un autre site. L'hôte n'a rien à changer.
- Sections ouvertes au départ ; celles que l'on replie sont gardées dans le navigateur (`historique-sections`). Repliée, la carte n'est plus dessinée.
- Zoom automatique : cadre les joueurs vivants, tout ennemi pendant les 5 s qui suivent son apparition, puis seulement ceux à moins de 1 500 unités d'un joueur vivant. Un mort ou un ennemi resté loin ne l'élargit donc pas. Cadre lissé sur 2 s avant et après ; par paliers de 10 s si le système demande moins de mouvement.
- Zoom manuel : curseur, Ctrl et molette, deux doigts, glisser à la souris, clavier (flèches, +, −, 0, A). La molette seule et un seul doigt font défiler la page.
- Quadrillage (`gridStep`, `combats.js`) : une ligne plus visible sur deux, avec sa valeur à gauche. Pas habituels : DPS 5 k / 10 k, boons en % 10 / 20, cumuls 5 / 10. S'il donne plus de 10 lignes, ou aucune ligne visible, le plus petit pas rond (1, 2 ou 5 × 10ⁿ) qui convient le remplace : 10 k / 20 k pour une échelle de 100 k. La défiance suit toujours cette règle. Histogrammes passés de 48 à 80 px de haut.
- Icônes de la carte et du choix des cibles : `Event boss (map icon)` et `Event swords (map icon)` du wiki, copiées sans modification dans `public/icons/` (droits : `NOTICE.md`). Seul le signe des mécaniques reste dessiné pour le site. Boss : cible `MAIN` d'Elite Insights. « Trash et autres ennemis » : toutes les autres cibles. Mécaniques : celles propres au combat, sans les communes (`id >> 24 = 1` : à terre, repoussé…), pendant 2 s au-dessus de l'acteur touché, avec leur nom en anglais.

## Vérifié (26 décembre 2026)

Sur les deux logs de Skorvald, avec Elite Insights 3.34.1.0 :

- Le réglage actuel d'EI (`ParseCombatReplay=true`) suffit : rien à reconvertir.
- `damage1S` et `targetDamage1S` : cumul à chaque seconde, puis à la fin du combat ; l'indice 0 contient déjà les premiers coups. `states` et `statesPerSource` (par nom de personnage) : `[instant, valeur]`, valeur tenue jusqu'au suivant.
- `uptime` et `generation` : cumuls moyens si `stacking`, sinon % du temps. `groupBuffs` et `squadBuffs` ne comptent pas le joueur lui-même. `offGroupBuffs` manque dans un groupe de 5.
- Positions en pixels du plan (`sizes`), y vers le bas, tous les `pollingRate` (300 ms), aux multiples de ce pas ; `inchToPixel` donne l'échelle. Superposées à l'image d'arène : elles suivent les plateformes.
- `targets`, `dpsTargets` et `targetDamage1S` ne couvrent pas tout : 0,1 à 3 % des dégâts des joueurs vont à des ennemis que le JSON ne nomme pas. À chaque seconde, le total dépasse ou égale la somme des cibles : la différence est exacte.
- `breakbarDamage`, `breakbarDamage1S` et `targetBreakbarDamage1S` suivent la même forme et donnent les mêmes totaux. Affichés sans facteur ; l'échelle par rapport à la barre du jeu n'est pas établie.
- Les tranches redonnent les totaux d'EI : 0,009 au plus sur 342 mesures de boons, dégâts et défiance à l'unité, par cible et au total.
- Détail d'un combat de 3 minutes : 149 Ko, 19 Ko compressé, 40 ms. Raid fictif de 10 minutes à 10 joueurs : 555 Ko, 174 Ko compressé, 50 ms.
- Page essayée dans Brave sans fenêtre, à 1000, 880 et 320 px et dans une iframe de 880 px, avec ce raid fictif (2 groupes, 17 ennemis, morts et joueurs à terre) : 60 images par seconde en lecture 16 ×.
- Mécaniques : `mechanicsData` donne l'instant et l'acteur, jamais un lieu. Zones au sol, orbes et projectiles, ainsi que les ennemis hors de `targets`, n'ont aucune position dans le JSON : ils ne sont pas montrés.
- Barre unique, dans Brave : en haut de l'écran à toute position, à 320, 880 et 1000 px ; de même dans une iframe d'un autre site, à 1000 et 360 px, où elle se recale une image après le défilement. Au clavier, aucun élément ne reste dessous.
- Quadrillage, carte et choix des cibles : données simulées seulement, à 320 et 880 px, carte aussi en iframe ; échelles de 50 k et 250 k.

## À vérifier

- Barre dans la vraie page hôte : un en-tête fixe de l'hôte la couvrirait. Iframe non essayée dans Firefox et Safari.
- Rendu d'un vrai raid : 10 joueurs, plusieurs boss, durée de lecture et mémoire du serveur.
- Rendu dans Firefox et Safari, sur un vrai téléphone et avec un lecteur d'écran.
