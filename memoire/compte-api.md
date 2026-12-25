# Compte joueur et clé API Guild Wars 2

## Demandé

Si l'utilisateur saisit sa clé API, ou si elle est passée dans l'URL (intégration en iframe) :

- la clé et le nom de compte sont conservés dans le navigateur, sans limite de durée ;
- il voit s'il a obtenu les succès et les points de maîtrise des boss ;
- il voit ses killproofs, avec leur date si elle est connue ;
- un tableau de bord montre son avancement PVE et ses 3 derniers historiques de sessions (raids, strikes ou fractales).

## Décidé (25 décembre 2026)

- La clé passe dans le fragment de l'adresse (`#cle=…`), retiré dès sa lecture. Jamais dans `?cle=…`, qui finit dans les journaux des serveurs.
- Elle est gardée dans `localStorage` sans limite de durée (les clés sont en lecture seule), avec un bouton d'effacement visible.
- Les guides PVE passent d'abord ; l'historique viendra ensuite, avec `dps.report` au cœur et [Elite Insights](https://github.com/baaron4/GW2-Elite-Insights-Parser) (licence MIT) comme outil possible.

## En place

Succès et points de maîtrise dans les guides. Killproofs, tableau de bord et historique : à faire.

- `src/lib/compte.js` (clé, appels, cache, erreurs ; testé par `npm test`, API simulée), `src/components/Compte.astro` (panneau et affichage), présents sur chaque page. Une future fonction réutilise ce module.
- Enregistrement : contrôle du format, `tokeninfo`, `account`, puis `account/achievements`. Permissions exigées : `account` et `progression`.
- Succès gardés 30 minutes dans `localStorage`, partagés par toutes les pages, avec bouton « Actualiser ». Après un échec, pas de nouvel essai automatique pendant 2 minutes ; les anciens succès restent affichés.
- Clé reçue par un lien : prise si aucune n'est enregistrée ou si c'est le même compte. Pour un autre compte, le joueur choisit : un lien piégé ne peut donc pas remplacer sa clé.
- Un succès sans identifiant est « État inconnu », jamais « Non obtenu ». Un succès répétable déjà fait une fois compte comme obtenu.
- Points de maîtrise : `src/data/maitrises.json`, écrit par `npm run maitrises`. À relancer quand la génération signale un succès absent.
- Rien de personnel dans l'impression ni le PDF.

### Passer la clé depuis le site hôte

```js
iframe.src = "https://MON-SITE/guides/#cle=" + encodeURIComponent(cle);
```

- Le portail retire la clé de l'adresse avant tout autre chargement. Changer seulement le fragment suffit, sans recharger.
- Risques restants : la clé est lisible dans la page hôte (attribut `src`), et un lien `#cle=…` ouvert directement ou partagé peut rester dans l'historique du navigateur ou une messagerie. Ne jamais écrire un tel lien dans une page publique.
- Le stockage d'une iframe est séparé de celui du portail ouvert seul (vérifié sur Brave) : la clé est à donner dans les deux.
- Si le navigateur bloque le stockage dans l'iframe, la clé est oubliée au changement de page ; le panneau le dit.

## Clé de test

`GW2_API_KEY` dans `.env.local`, ignoré par git. Ne jamais l'afficher, ni l'envoyer ailleurs qu'à `api.guildwars2.com`, ni la préfixer par `PUBLIC_` : Astro la publierait. Espacer les appels.

## Faits vérifiés (25 décembre 2026)

API officielle, `https://api.guildwars2.com/v2/` :

- Appelable depuis le navigateur (`Access-Control-Allow-Origin: *`), donc sans serveur. La requête préalable `OPTIONS` répond 404 : l'en-tête `Authorization` échouerait dans un navigateur. Passer la clé par `?access_token=`.

| Besoin | Point d'accès | Permissions (wiki) | Date ? |
|---|---|---|---|
| Nom de compte | `account` | `account` | non |
| Droits de la clé | `tokeninfo` | `account` | non |
| Succès | `account/achievements` | `progression` | **non** : fait ou non, progression |
| Points de maîtrise | `account/mastery/points` | `progression` | non : totaux par région et identifiants |
| Boss de raid vaincus | `account/raids` | `progression` | **non** : semaine en cours seulement |
| Monnaies | `account/wallet` | `wallet` | non |
| Objets killproof | `account/bank`, `account/materials`, `account/inventory`, `characters` | `inventories`, plus `characters` | non |

- Testé avec une vraie clé : tous les points d'accès du tableau répondent, et aucun ne donne de date. `account/achievements` ne liste que les succès entamés ou faits. `account/raids` est une liste d'identifiants comme `vale_guardian`.
- Limite de débit : l'en-tête `X-Rate-Limit-Limit` annonce 600 ; le [wiki](https://wiki.guildwars2.com/wiki/API:Best_practices) indique 300 requêtes d'un coup, puis 5 par seconde et par IP. Retenir la valeur du wiki, et attendre après un 429.
- Le nom d'une clé (`tokeninfo`) peut contenir du HTML : toujours l'échapper.
- Un succès donne son point de maîtrise dans `achievements` (`rewards`, type `Mastery`, avec un `id`), présent dans `unlocked` de `account/mastery/points` une fois obtenu (306 cas sur 306).
- Les identifiants de succès viennent des `donnees.json` : [donnees-fiches.md](donnees-fiches.md).

Services tiers :

- **killproof.me** : API JSON appelable depuis le navigateur (`/api/kp/<identifiant>`). Le site annonce la date du dernier rafraîchissement et les totaux, selon la confidentialité du compte.
- **dps.report** : `getUploads` donne les logs envoyés avec un `userToken`, dates de combat comprises (`encounterTime`). Ce jeton se protège comme un mot de passe et ne se déduit pas de la clé API.
- Un log public de dps.report donne `encounter.bossId`, `isCm`, `isLegendaryCm`, `success`, `duration`, `encounterTime` et `players`. `bossId` égale le `triggerID` du JSON Elite Insights (vérifié sur un log d'Arkk). L'envoi est limité à 25 requêtes par minute.
- **gw2wingman** : API JSON appelable depuis le navigateur (testé sur `/api/bosses`).

## À vérifier

- Une vraie clé sans `progression` (seulement simulée), et le stockage dans une iframe sur Chrome, Firefox et Safari.
- killproof.me : les champs exacts, une date par killproof, l'accord du site pour cet usage.
- gw2wingman : l'accès à l'historique d'un joueur.

## Conséquences

- L'API officielle ne fournit ni historique de sessions ni date de killproof : il faut une source tierce, ou des relevés datés faits par le site à partir de la première visite.
- Strikes et fractales n'ont pas d'équivalent trouvé de `account/raids` ; leurs succès restent consultables.

## Recommandations (non validées)

- Accepter aussi la clé par `postMessage`, avec contrôle de l'origine.
- Pour les killproofs, demander en plus `wallet`, `inventories` et `characters`, sans les exiger pour les succès.
- N'envoyer la clé qu'à `api.guildwars2.com`, jamais dans un journal ou une mesure d'audience. Pas de script tiers sur les pages qui la lisent.
