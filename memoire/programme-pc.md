# Programme du PC : gw2_arcdps_loader

Utilisation, construction et fichiers : [gw2_arcdps_loader/LISEZMOI.md](../gw2_arcdps_loader/LISEZMOI.md). Serveur et état d'ensemble : [historique.md](historique.md).

## Demandé

- Ne dépendre d'aucun navigateur : la surveillance est donc faite par un programme sur le PC, pas par une page.
- Le programme du PC reçoit du site, par le navigateur, l'adresse du serveur et de quoi obtenir son jeton, sur un port ouvert sur `localhost`.
- Programme du PC : **`gw2_arcdps_loader`, en Rust**, dans la zone de notification, avec ses propres fenêtres plutôt que le navigateur.
- Joueurs sous Windows, Linux et Mac (Mac demandé le 26 décembre 2026, à faire).

## Choisi par nous, à valider

- Port : 28787.
- La fenêtre est un second processus du même exécutable, lancé à la demande et relié par un tube privé. Elle s'ouvre ainsi toujours devant, et rien de graphique ne reste en mémoire une fois fermée. Bibliothèques : egui, ksni (icône Linux), tray-icon (icône Windows).
- Parcours du dossier toutes les 3 secondes plutôt que les notifications du système, peu sûres sous Wine. Anciens logs envoyés seulement sur demande. Démarrage automatique désactivé par défaut.
- Changer de serveur ne renvoie pas les logs déjà envoyés à l'ancien.

## Associer un PC : contrat du programme

Depuis « Mes appareils », dans `/compte/`, avec une session par mot de passe (compte vérifié), le site ouvre dans un nouvel onglet :

`http://127.0.0.1:28787/pair?server=<adresse de l'API, sans /api>&code=<code>`

Le code vaut 2 minutes et une seule fois ; il ne vaut plus rien si la session du site est fermée. Le jeton lui-même ne passe jamais par le navigateur.

1. Le programme lit `server` et `code`, les garde en mémoire et redirige (303) vers une page sans paramètre, qui dit de continuer dans sa fenêtre.
2. Il appelle `POST {serveur}/api/pairings/preview` avec `{"code": "…"}` : réponse `{account_name, expires_at}`, sans consommer le code.
3. Il ouvre **sa fenêtre** au premier plan, avec le **serveur**, le **compte** et un bouton de confirmation. Rien n'est changé avant.
4. Après confirmation, `POST {serveur}/api/pairings/exchange` avec `{"code": "…", "device_name": "<nom du PC>"}` (1 à 60 caractères) : réponse 201 `{token, id, account_name, scopes: ["upload"], expires_at}`.
5. Il range le jeton dans un fichier lisible par le seul utilisateur, puis envoie les logs avec `POST /api/logs`. Sur 401, il arrête ses envois et demande une nouvelle association ; autres refus : « Refus du serveur ». Un log en doublon n'est pas à suivre.

Protections du programme, en place et testées :

- Écouter sur `127.0.0.1` seulement ; refuser tout `Host` autre que `127.0.0.1:28787`, contre le détournement DNS.
- N'accepter `/pair` qu'en navigation (`Sec-Fetch-Dest: document`, si présent) et par `GET`. Aucun en-tête CORS.
- Le port local ne confirme ni ne change rien : tout passe par la fenêtre.
- Une demande à la fois : tant qu'elle attend, les autres sont refusées sans ouvrir de fenêtre. 5 secondes au moins entre deux demandes.
- Pages avec `Content-Security-Policy` fermée et `Cache-Control: no-store`, sans rien reprendre de l'adresse reçue.
- Exiger `https` pour le serveur, sauf `127.0.0.1` et `localhost`. Ne suivre aucune redirection.
- Demander une confirmation renforcée si le serveur ou le compte diffère de ceux déjà associés : un lien piégé peut mener à un faux serveur, ou envoyer les logs du joueur vers le compte d'un autre.
- Ne jamais écrire le code ni le jeton dans un journal.

## Refus du serveur (lot 27b, 27 décembre 2026)

Codé et testé.

- **429, ou 503 avec `Retry-After`** : plus aucun envoi avant l'heure donnée (24 h au plus), gardée dans `state.json` (`server_wait`) et donc valable après un redémarrage. Le log reste en attente, sans essai compté ni échec. La fenêtre dit pourquoi et jusqu'à quand. À valider : « Réessayer maintenant » est masqué pendant cette attente. Le suivi des conversions continue.
- **503 sans `Retry-After`, serveur muet** : nouvel essai de 5 secondes à 10 minutes plus tard, comme avant.
- **403 `account_blocked`** : jeton effacé, `blocked` gardé dans `state.json`, une notification, plus aucune demande. Les logs restent en attente. Reprise : débloquer le compte, puis associer de nouveau le PC.
- **409 `device_limit_reached`** : la fenêtre dit de révoquer un PC dans « Mes appareils ».
- **`Expect: 100-continue`** à chaque envoi : le serveur refuse avant de lire le corps (compte bloqué, jeton refusé, disque plein). Vérifié avec un serveur Go et un fichier de 20 Mo : sans cet en-tête, la liaison se coupe et le refus n'est jamais lu ; avec, il l'est à chaque fois. Sans réponse en 3 secondes, le log part quand même. À travers nginx, vérifié avec `curl` ([DEPLOIEMENT.md](../DEPLOIEMENT.md)). **À vérifier au déploiement** : le proxy de K3S.

## Langue (lot 17i, 31 décembre 2026)

Méthode : [conventions.md](conventions.md). Catalogues `gw2_arcdps_loader/i18n/fr.json` et `en.json`, code `src/i18n.rs`. Réglage `language` de `state.json` : `fr`, `en`, ou vide pour suivre le système ; langue inconnue → français. Un texte qui doit suivre la langue est gardé comme `Message` (code et paramètres) et mis en phrase à l'affichage. Une phrase simple dans `state.json` (ancienne version, ou erreur de conversion du serveur) est montrée telle quelle.

## Vérifié (25 décembre 2026)

- Dossier d'arcdps : `Documents/Guild Wars 2/addons/arcdps/arcdps.cbtlogs/<boss> (<identifiant>)/AAAAMMJJ-HHMMSS.zevtc`.
- arcdps écrit d'abord un `.evtc`, puis le compresse et le supprime (commentaire du code d'EI, non observé).
- Essais dans un bureau virtuel isolé, avec le vrai serveur : association, écriture progressive, serveur en erreur, arrêt brutal, jeton révoqué, changement de compte, liens en série, reprise des réglages de l'ancien programme. Sous X11 et Wayland (Weston), à 100 et 200 %.
- Au repos, fenêtre fermée : 10 à 12 Mo, processeur non mesurable ; fenêtre ouverte : 120 Mo de plus.
- Version Windows, sous Wine : fenêtre, icône, association, jeton chiffré, envoi, tests unitaires. Wine ne permet d'essayer ni les clics sur l'icône, ni les notifications.
- Sur le PC du responsable (Linux) : association depuis le navigateur, avec sa vraie clé et sa guilde, et 2 logs convertis en `down`, avec l'ancien client Go, supprimé depuis. Le client Rust y a ensuite repris les réglages, et le responsable l'a validé.

## Publier une version (décidé le 27 décembre 2026)

Pré-version dans les Releases GitHub, créée par `.github/workflows/loader.yml` quand on pousse une étiquette `loader-v<version>`, à la demande du responsable. La version doit être celle de `Cargo.toml` ; relire avant `packaging/release-notes.md`. Une fois le workflow réussi sur `dev` :

```sh
git tag -a loader-v0.2.0 -m "gw2_arcdps_loader 0.2.0" && git push origin loader-v0.2.0
```

Une étiquette publiée ne se déplace pas : corriger, puis publier une nouvelle version.

## À vérifier

- `gw2_arcdps_loader` sous un vrai Windows : clics et menu de l'icône, notifications, passage au premier plan, avertissement SmartScreen (exécutable non signé), antivirus, dossier Documents dans OneDrive.
- Mac : si et comment arcdps y fonctionne, et où il écrit ses logs. Non vérifié ; à établir avant de commencer la version Mac.
- Le programme pendant une vraie partie, avec arcdps qui écrit.
- Une association avec le client Rust depuis un vrai navigateur.
- Le passage d'un site en `https` vers `http://127.0.0.1:28787`, dans Firefox, Chrome et Safari : essayé seulement depuis `http://localhost`. Testé dans le code seulement : un lien d'association avec une adresse `https` est accepté, et le code ne part que chiffré ; pas d'échange complet avec un certificat reconnu.

## Reste à faire

- Version Mac : un module `macos` dans `src/system/` (réglages, notification, jeton, dossier des logs, démarrage automatique) et dans `src/tray/`, une cible dans `construire.sh` et `deny.toml`, puis la notice de `/compte/`, qui dit qu'il n'en existe pas.
- Mise à disposition publique : page de téléchargement sur le site, signature Windows, mises à jour. Le programme ne peut pas révoquer lui-même son jeton : le joueur le fait sur le site.
- Installation sous Linux, **demandée pour plus tard** (27 décembre 2026) : joindre à l'archive une icône, un fichier `.desktop` et un `install.sh` sans droits d'administrateur, qui copie le tout dans `~/.local` et sait aussi désinstaller (recommandé). Fichiers dans `packaging/`, ajoutés par `package.py`. À vérifier : entrée du menu, et démarrage automatique, qui inscrit le chemin du programme lancé : s'il était déjà activé depuis un autre dossier, il faut le mettre à jour. Textes affichés traduisibles.
- **Pas d'AppImage** (décidé le 27 décembre 2026) : le programme est déjà un seul fichier presque sans dépendance, la glibc 2.35 resterait nécessaire, et le démarrage automatique inscrirait un chemin temporaire. À revoir avec une page de téléchargement publique.
