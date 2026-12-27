# gw2_arcdps_loader

Tourne sur le PC du joueur, sous Windows ou Linux (version Mac à faire) : il surveille le dossier de logs d'arcdps et envoie chaque combat fini au [serveur d'historique](../serveur/LISEZMOI.md). Un seul fichier à lancer, écrit en Rust, avec une icône dans la zone de notification et ses propres fenêtres.

```bash
sh gw2_arcdps_loader/construire.sh           # tests, puis dist/ : les deux exécutables et SHA256SUMS
sh gw2_arcdps_loader/construire.sh tester
sh gw2_arcdps_loader/construire.sh auditer   # failles connues et licences des bibliothèques
sh gw2_arcdps_loader/construire.sh cargo …   # par exemple : cargo fmt, cargo update
```

Il faut seulement `podman`. `dist/` n'est pas suivi par git ; `Cargo.lock` l'est. L'exécutable Linux demande la glibc 2.35 ou plus récente (Ubuntu 22.04, Debian 12) et OpenGL.

## Utilisation

1. Lancer `gw2_arcdps_loader` (Linux) ou `gw2_arcdps_loader.exe` (Windows). La fenêtre s'ouvre.
2. Sur la page « Mon compte » du site, se connecter avec son adresse mail et son mot de passe : il faut un compte vérifié. Dans « Mes appareils », cliquer sur « Associer ce PC », puis sur le lien proposé. Confirmer dans la fenêtre du programme.
3. Choisir le dossier des logs trouvé, ou un autre, et confirmer. Par défaut, seuls les prochains combats sont envoyés.

Fermer la fenêtre n'arrête pas la surveillance. L'icône dit où en est le programme : flèche dorée, tout va bien ; deux barres grises, en pause ; point d'exclamation rouge, rien ne part. Son menu : Ouvrir, Mettre en pause, Quitter. Sans zone de notification (GNOME sans extension), relancer le programme rouvre la fenêtre, où se trouve aussi « Quitter le programme ».

`--discret` lance sans fenêtre : c'est ce qu'utilise le démarrage automatique, désactivé par défaut.

## Venir de gw2-surveillance

Arrêter l'ancien programme, puis lancer celui-ci : il copie le dossier choisi, l'association et la liste des logs déjà envoyés. Les fichiers de l'ancien ne sont pas modifiés.

## Fonctionnement

- Le dossier est relu toutes les 3 secondes, en lecture seule. Un `.zevtc` part quand il n'a pas bougé depuis 5 secondes et que son archive est entière ; un `.evtc`, s'il reste seul une minute.
- Un fichier incomplet pendant 10 minutes est refusé, et repris s'il change.
- Serveur absent : nouvel essai de 5 secondes à 10 minutes plus tard, même après un redémarrage. 429 et 503 : attente demandée par le serveur, même après un redémarrage, sans compter d'échec. 413 et 422 : refus définitif. 401 : envois arrêtés, nouvelle association demandée, logs gardés en attente. Compte bloqué : envois arrêtés, logs gardés ; après le déblocage, associer de nouveau le PC.
- Une notification prévient d'une association perdue ou d'un log refusé, une seule fois.
- La fenêtre montre si le log est converti, pas si c'est un down ou un try : le jeton du programme permet seulement d'envoyer.
- La fenêtre est le même programme, lancé une seconde fois avec `--fenetre` : elle reçoit l'état à afficher et rend les actions demandées (`src/tube.rs`).

## Fichiers

Dans `~/.config/gw2_arcdps_loader/` (Linux) ou `%AppData%\gw2_arcdps_loader\` (Windows) :

| Fichier | Contenu |
|---|---|
| `etat.json` | réglages et suivi des logs |
| `jeton` | jeton d'envoi : lisible par le seul utilisateur (Linux), chiffré par Windows avec DPAPI |
| `journal.txt` | journal, sans code ni jeton |

Démarrage automatique : `~/.config/autostart/gw2_arcdps_loader.desktop`, ou la clé `Run` de l'utilisateur dans le registre. Sous Windows, le programme inscrit aussi son nom dans `HKCU\Software\Classes\AppUserModelId`, pour ses notifications.
