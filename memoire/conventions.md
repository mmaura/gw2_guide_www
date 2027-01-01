# Conventions de code et traduction

## Demandé (26 décembre 2026)

- Variables d'environnement : **toutes en anglais**.
- Respecter le standard de codage international.
- Le programme du PC et les serveurs (historique et site) doivent pouvoir être traduits, pour être utilisés en plusieurs langues.
- Langues : **français et anglais**. Français par défaut et langue de repli.
- Journaux du serveur et du programme du PC : en anglais seulement. Ligne de commande : langue selon la locale du système.
- **Tout le code existant passe en anglais** : fichiers, fonctions, types, tables et colonnes, routes, champs JSON, codes d'erreur et **commentaires** (lot 16 de [a-faire.md](a-faire.md)).
- Documentation (`memoire/`, `AGENTS.md`, `README.md`, `LISEZMOI.md`) : en français.
- Adresses : le français garde les actuelles (`/historique/`, `/compte/`) ; l'anglais va sous `/en/`, avec des noms anglais (`/en/history/`).
- Guides : en français seulement, **sans copie sous `/en/guides/`**. Cette adresse est une page unique : elle dit que les guides n'existent pas encore en anglais, invite à les écrire avec un lien vers <https://github.com/mmaura/gw2_guides>, et donne en dessous un lien vers les versions françaises. Une traduction se ferait dans ce dépôt-là, pas ici.
- Méthode de traduction ci-dessous.

## Recommandé

- Conventions habituelles de chaque langage (gofmt, rustfmt), UTF-8, dates ISO 8601 en UTC et codes de langue BCP 47 (`fr`, `en`) dans les échanges.
- **Tout nouveau code est en anglais, commentaires compris.** Dans un fichier pas encore renommé, les noms déjà là restent, ainsi que les noms français cités par un lot ; pas de renommage au passage, le lot 16 s'en charge.

## Méthode de traduction (validée le 26 décembre 2026, en cours)

Réalisation : lots 17a à 17k de [a-faire.md](a-faire.md).

- **Catalogues** : un fichier JSON par langue et par partie, `fr.json` et `en.json`, clé anglaise → phrase, ou `{"one", "other"}` pour un pluriel ; paramètres `{name}`. Même format partout. Un test par partie vérifie que les deux langues ont les mêmes clés et les mêmes paramètres.
- **Aucune bibliothèque de traduction** :
  - Site : dictionnaires et petite fonction `t()`, comme la recette officielle d'Astro. Son routage `i18n` n'apporte ni catalogue ni noms d'adresses traduits. Pluriels, dates et nombres : `Intl`. Une page ne reçoit que les textes de sa langue.
  - Serveur : `embed` et `encoding/json`, déjà dans Go. `golang.org/x/text/message` est encore en version 0 et demande un outil d'extraction.
  - Programme du PC : `include_str!` et `serde_json`, déjà là. Seule dépendance ajoutée : `sys-locale` 0.3.2 (MIT ou Apache-2.0), pour lire la langue du système.
- **Langue du site** : celle de l'adresse, et chaque lien interne la garde. Choix « Français | English » dans la barre d'outils, visible aussi en iframe, vers la même page dans l'autre langue, paramètres compris.
  - Exception : une page de guide, ou `/guides/`, n'a pas d'équivalent anglais. Le choix y mène à `/en/guides/`, et de là à `/guides/`.
  - Pas de redirection d'après le navigateur : une adresse donne toujours la même langue. Si le navigateur préfère l'anglais, une ligne discrète le propose.
  - Choix gardé dans `localStorage`, utilisé seulement en ouvrant `/`. En iframe, ce stockage est séparé par site hôte et peut être bloqué : l'hôte choisit donc sa langue par l'adresse de l'iframe, `/` ou `/en/`.
  - La déconnexion efface aussi ce choix, comme tout le stockage local ; l'adresse garde la langue.
- **Adresses** : une seule table dans le code, utilisée par les liens, le menu, la recherche, le choix de langue et le contrôle de génération. Celui-ci échoue si une page n'existe pas dans les deux langues, guides exceptés.

| Français | Anglais |
|---|---|
| `/` | `/en/` |
| `/guides/` et `/guides/…` | `/en/guides/`, page unique |
| `/historique/?combat=&page=&resultat=` | `/en/history/?fight=&page=&result=` |
| `/compte/` | `/en/account/` |
| `/credits/` | `/en/credits/` |
| `/mentor/` (à venir) | `/en/mentor/` |
| `/recherche.json` | `/en/search.json` |

  Ancres de la page du compte, français → anglais (table `anchors` de `src/routes.js`, traduite par le choix de langue) : `connexion` → `sign-in`, `cle-api` → `api-key`, `profil` → `profile`, `a-classer` → `unassigned`, `appareils` → `devices`, `import` → `upload`, `possibilites` → `features`, `protection` → `data-protection`.

  `#cle=` et `#lien=` restent acceptés partout ; `#key=` et `#link=` s'y ajoutent. `/fichiers/` et `/illustrations/` sont communs aux deux langues. Liens `hreflang` réciproques dans chaque page, sauf `/guides/`, ses pages et `/en/guides/`, qui ne sont pas des traductions l'une de l'autre.
- **Mails** : colonne `language` du compte (`fr` par défaut, ou `en`), prise de la page où le compte est créé, modifiable dans le profil. Mail « vous avez déjà un compte » et mot de passe oublié : langue du compte qui a cette adresse, pas celle de la demande. Le lien ouvre la page de la même langue.
- **Ligne de commande** : première variable non vide parmi `LC_ALL`, `LC_MESSAGES` et `LANG` ; `en…` → anglais, tout le reste, `C` et absence compris → français. Un conteneur ne reçoit pas la locale du PC : `serveur/local.sh` doit la transmettre à `podman exec` ; sur K3S, l'écrire dans la commande (`env LANG=en_US.UTF-8 …`).
- **Programme du PC** : langue du système, avec un réglage « Système, Français, English » dans la fenêtre. Fenêtre, icône, notifications et pages du port local dans la même langue. `state.json` garde des codes, pas des phrases, pour suivre un changement de langue.

**Validé** (26 décembre 2026, suites de la décision sur les guides) :

- **Recherche anglaise** : `/en/search.json` ne contient que les pages anglaises, dont `/en/guides/`. Sous les résultats, et surtout s'il n'y en a pas, une ligne « Search the French guides » ouvre `/guides/?q=…` avec la même saisie : `?q=` lance déjà la recherche sur toute page.
- **Combat affiché en anglais** : nom anglais du boss (`nom_en` de la fiche, sinon celui d'Elite Insights), et lien direct vers la fiche, « Boss guide (in French) ».
- **Textes autour d'un guide** (sommaire, impression, étiquettes) : laissés en français dans les pages de guides, qui n'existent qu'en français. À mettre au catalogue le jour où des guides anglais existent.

## Règles pour tout nouveau code

Site, serveur et programme du PC : les catalogues existent (« État vérifié »).

- Aucun texte affiché écrit en dur dans la logique : il va dans un catalogue par langue, sous une clé en anglais. Français par défaut, et langue de repli.
- Phrases entières avec paramètres nommés, sans assemblage de morceaux ; pluriels par les règles de la langue (`Intl.PluralRules` côté site).
- Dates et nombres selon la langue choisie, sans `"fr-FR"` en dur.
- L'API répond par un code d'erreur stable ; le site et le programme du PC choisissent le texte. Seuls les mails sont rédigés par le serveur, dans la langue du destinataire.
- Journaux du serveur et du programme du PC : en anglais, hors catalogue. Un texte affiché n'y est pas recopié : écrire le code ou la cause technique.

## État vérifié

- Variables d'environnement et arguments d'image : tous en anglais, sans ancien nom accepté. Liste dans [serveur/LISEZMOI.md](../serveur/LISEZMOI.md). Les noms des secrets et du volume podman, et le dossier `/donnees` de l'image, restent : les changer couperait l'accès aux données existantes.
- Site, mécanisme en place (lot 17a) ; traduits : accueil, crédits, 404, cadre commun (lot 17b), page anglaise des guides et recherche (lot 17c), historique et rendu des combats (lot 17d), panneau et messages du compte (lot 17e), page du compte (lot 17f ; clés `accountPage.` écrites à la génération, `accountForm.` données au script) :
  - `src/i18n/fr.json` et `en.json` ; `t(lang, clé, paramètres)` et `messagesFor(lang, préfixes)` dans `src/i18n/index.js`, pour la génération. Une clé, une langue ou un paramètre inconnu lève une erreur, donc la génération échoue. Les paramètres numériques sont mis en forme selon la langue : passer une année ou un identifiant en texte.
  - `src/lib/i18n.js` : pluriels, `formatDate`, `formatNumber` (`fr-FR`, `en-GB`). Script d'une page : poser `<PageMessages lang prefixes />` (`src/components/`), puis `pageTranslator()`.
  - `src/routes.js` : table des adresses et des paramètres, `path()` et `switchLanguage()`. `published()` renvoie vers `/en/` les pages anglaises pas encore écrites (liste `PENDING`). `src/lib/fights.js` y lit les paramètres de l'historique.
  - `tests/i18n.test.mjs` : une clé s'emploie comme `t(…, "clé")` ou dans une propriété finissant par `Key`, sinon elle passe pour inutilisée.
  - Une page traduite : un composant dans `src/components/pages/`, deux routes très courtes (`src/pages/` et `src/pages/en/`), `lang` passé à `Base`. Un seul `<PageMessages>`, posé par `Base` : un script de page ajoute ses préfixes par la propriété `messagePrefixes`.
  - Recherche : `src/pages/recherche.json.js` (français) et `src/pages/en/search.json.js`, qui prend seul les fonctions dont la page anglaise est écrite. Sur une page anglaise, « Search the French guides » est le dernier choix de la liste (`Search.astro`).
  - Choix de langue : `src/components/LanguageSwitch.astro`, clé `gw2-language` de `localStorage`.
- Serveur, mails (lot 17g) : `serveur/i18n/fr.json` et `en.json` (`embed`), `translate(langue, clé, nom, valeur…)` dans `serveur/i18n.go` ; pas encore de pluriel, à ajouter au besoin. `serveur/i18n_test.go` compare les clés et les paramètres et refuse une clé sans usage. Colonne `accounts.language`.
- Serveur, ligne de commande (lot 17h) : clés `cli.` des mêmes catalogues. `commandLanguage()` lit la locale. Une erreur montrée par une commande se crée avec `newError` ou `wrapError` (clé, paramètres, cause) et se rédige avec `localize` ; son `Error()` est en anglais, pour le journal de `serve`. Une cause technique (système, PostgreSQL) reste telle quelle. `serveur/cli_test.go`.
- Erreurs : `ACCOUNT_ERRORS` et `HISTORY_ERRORS` (`src/lib/history.js`) associent un code à une clé `error.` ; `explain(erreur, t)` rend le texte, général pour un code inconnu. `tests/errors.test.mjs` lit la liste du serveur : un nouveau code demande sa ligne. Les textes `account.` et `error.` sont donnés à toutes les pages par `Base`.
- Restent en dur dans `src/` : les pages de guides, et les succès affichés dans les guides (`Account.astro`, `Progress.astro`, `AchievementSummary.astro`), qui restent français. Correspondance des codes : `HISTORY_ERRORS` (`src/lib/history.js`) et `REFUSAL_MESSAGES` (`gw2_arcdps_loader/src/client.rs`) associent un code d'erreur du serveur à un texte, avec un texte général pour un code inconnu.
- Programme du PC (lots 17i et 17j) : catalogues `gw2_arcdps_loader/i18n/`, `src/i18n.rs`. La fenêtre reçoit la langue dans la vue (`src/pipe.rs`) ; réglage `language` de `state.json`. Un test refuse une clé inconnue ou sans usage : un nouveau fichier qui lit le catalogue s'ajoute à sa liste (`src/tests.rs`). Restent en français seul : la notice `packaging/notice.fr.txt` et la description du fichier Windows (`build.rs`).
- Toute erreur de l'API a un code de la liste fermée `errorCodes` (`serveur/error_codes_test.go`), contrôlée par un test : un nouveau code s'ajoute là, dans [correspondances.md](correspondances.md) et dans les textes du site ou du programme du PC.
- `fr-FR` en dur dans une dizaine d'endroits de `src/`, `lang="fr"` dans `src/layouts/Base.astro`.
