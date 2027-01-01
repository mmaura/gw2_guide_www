# gw2_arcdps_loader

Tourne sur le PC du joueur, sous Windows ou Linux (version Mac à faire) : il surveille le dossier de logs d'arcdps et envoie chaque combat fini au [serveur d'historique](../serveur/LISEZMOI.md). Un seul fichier à lancer, écrit en Rust, avec une icône dans la zone de notification et ses propres fenêtres.

```bash
sh gw2_arcdps_loader/construire.sh           # tests, puis dist/ : exécutables, archives à donner et SHA256SUMS
sh gw2_arcdps_loader/construire.sh tester
sh gw2_arcdps_loader/construire.sh auditer   # failles connues et licences des bibliothèques
sh gw2_arcdps_loader/construire.sh cargo …   # par exemple : cargo fmt, cargo update
```

Il faut seulement `podman`. `dist/` n'est pas suivi par git ; `Cargo.lock` l'est. L'exécutable Linux demande la glibc 2.35 ou plus récente (Ubuntu 22.04, Debian 12) et OpenGL.

## Archives à donner aux joueurs

`dist/gw2_arcdps_loader-<version>-windows-x86_64.zip` et `…-linux-x86_64.tar.gz` contiennent l'exécutable, la notice du joueur (`LISEZ-MOI.txt`, écrite dans `packaging/notice.fr.txt`), la licence du projet et celles des bibliothèques. Donner la somme de l'archive, lue dans `dist/SHA256SUMS`, par un autre moyen que l'archive.

`packaging/package.py` fabrique les archives dans l'image de construction, sans outil de plus. La liste des bibliothèques vient de `Cargo.lock`, et leurs textes de licence des sources téléchargées par `cargo`, polices comprises ; s'y ajoutent ceux de Rust et de MinGW. Une bibliothèque publiée sans texte est utilisée sous Apache-2.0 si elle le permet, et citée à la construction ; sinon, la construction échoue.

Licence AGPL : le code source exact de la version donnée doit être public. Le pousser sur GitHub avant de donner une archive.

## Construction sur GitHub

`.github/workflows/loader.yml` lance le même `construire.sh` sur GitHub à chaque push sur `dev` ou `main` et à chaque pull request qui touche `gw2_arcdps_loader/`, `LICENSE`, `NOTICE.md` ou ce fichier. Pour le lancer à la main : onglet « Actions », « Loader », « Run workflow » (bouton visible une fois le fichier sur `main`).

Les deux archives et `SHA256SUMS` sont en bas de la page de l'exécution, dans « Artifacts », pendant 30 jours ; il faut être connecté à GitHub pour les télécharger. Une étiquette `loader-v<version>` les publie en plus dans une pré-version (« Releases » sur GitHub), téléchargeable sans compte ; commande dans `memoire/programme-pc.md`, texte dans `packaging/release-notes.md`. `SHA256SUMS` cite aussi les exécutables seuls : vérifier avec `sha256sum -c --ignore-missing SHA256SUMS`.

`auditer` tourne à part : s'il échoue, les archives restent disponibles. Sans cache, tout est recompilé à chaque fois.

## Utilisation

1. Lancer `gw2_arcdps_loader` (Linux) ou `gw2_arcdps_loader.exe` (Windows). La fenêtre s'ouvre.
2. Sur la page « Mon compte » du site, se connecter avec son adresse mail et son mot de passe : il faut un compte vérifié. Dans « Mes appareils », cliquer sur « Associer ce PC », puis sur le lien proposé. Confirmer dans la fenêtre du programme.
3. Choisir le dossier des logs trouvé, ou un autre, et confirmer. Par défaut, seuls les prochains combats sont envoyés.

Fermer la fenêtre n'arrête pas la surveillance. L'icône dit où en est le programme : flèche dorée, tout va bien ; deux barres grises, en pause ; point d'exclamation rouge, rien ne part. Son menu : Ouvrir, Mettre en pause, Quitter. Sans zone de notification (GNOME sans extension), relancer le programme rouvre la fenêtre, où se trouve aussi « Quitter le programme ».

Le programme parle français ou anglais : la langue du système, ou celle choisie dans l'onglet « Réglages » (« Système, Français, English »). Le changement agit sans redémarrer, sur la fenêtre, l'icône, les notifications et les pages du port local. Les textes sont dans `i18n/fr.json` et `en.json`.

`--background` lance sans fenêtre : c'est ce qu'utilise le démarrage automatique, désactivé par défaut.

## Fonctionnement

- Le dossier est relu toutes les 3 secondes, en lecture seule. Un `.zevtc` part quand il n'a pas bougé depuis 5 secondes et que son archive est entière ; un `.evtc`, s'il reste seul une minute.
- Un fichier incomplet pendant 10 minutes est refusé, et repris s'il change.
- Serveur absent : nouvel essai de 5 secondes à 10 minutes plus tard, même après un redémarrage. 429 et 503 : attente demandée par le serveur, même après un redémarrage, sans compter d'échec. 413 et 422 : refus définitif. 401 : envois arrêtés, nouvelle association demandée, logs gardés en attente. Compte bloqué : envois arrêtés, logs gardés ; après le déblocage, associer de nouveau le PC.
- Une notification prévient d'une association perdue ou d'un log refusé, une seule fois.
- La fenêtre montre si le log est converti, pas si c'est un down ou un try : le jeton du programme permet seulement d'envoyer.
- La fenêtre est le même programme, lancé une seconde fois avec `--window` : elle reçoit l'état à afficher et rend les actions demandées (`src/pipe.rs`).

## Fichiers

Dans `~/.config/gw2_arcdps_loader/` (Linux) ou `%AppData%\gw2_arcdps_loader\` (Windows) :

| Fichier | Contenu |
|---|---|
| `state.json` | réglages et suivi des logs |
| `token` | jeton d'envoi : lisible par le seul utilisateur (Linux), chiffré par Windows avec DPAPI |
| `log.txt` | journal, en anglais, sans code ni jeton |

Au premier lancement, les fichiers d'une version précédente (`etat.json`, `jeton`, `etat.abime.json`) sont repris sous ces noms : association et suivi des logs sont gardés. L'ancien `journal.txt` est effacé.

Démarrage automatique : `~/.config/autostart/gw2_arcdps_loader.desktop`, ou la clé `Run` de l'utilisateur dans le registre. Sous Windows, le programme inscrit aussi son nom dans `HKCU\Software\Classes\AppUserModelId`, pour ses notifications.
