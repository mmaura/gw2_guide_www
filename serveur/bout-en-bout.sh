#!/bin/sh
# Test de bout en bout avec la vraie image et de vrais logs, à refaire quand
# la version d'Elite Insights change. Données, conteneurs et volume jetables.
#   sh serveur/bout-en-bout.sh <log.zevtc>...
# N'affiche ni nom de joueur ni jeton.
set -eu
[ $# -gt 0 ] || { sed -n '2,6p' "$0"; exit 1; }
ici=$(cd "$(dirname "$0")" && pwd)
export NOM=gw2-historique-essai PORT="${PORT:-8799}"
tmp=$(mktemp -d)
api=http://127.0.0.1:$PORT/api
effacer() { # tout ce qui porte le nom d'essai, rien d'autre
	podman rm -f "$NOM" "$NOM-bd" >/dev/null 2>&1 || true
	podman volume rm "$NOM-bd" >/dev/null 2>&1 || true
	podman secret rm "$NOM-bd-mdp" "$NOM-bd-adresse" >/dev/null 2>&1 || true
	podman network rm "$NOM" >/dev/null 2>&1 || true
}
fin() { effacer; rm -rf "$tmp"; }
trap fin EXIT
trap 'exit 1' INT TERM
local_() { sh "$ici/local.sh" "$@"; }
controle() { if [ "$2" = "$3" ]; then echo "ok    $1"; else echo "ECHEC $1 : obtenu « $2 », voulu « $3 »"; exit 1; fi; }
# Le jeton passe par un fichier : il n'apparaît pas dans la liste des processus.
api() { curl -sS -H "@$tmp/entete" "$@"; }
code() { curl -sS -o /dev/null -w '%{http_code}' "$@"; }
demarrer() {
	export DONNEES="$tmp/$1"
	local_ lancer >/dev/null
	i=0
	until curl -fsS "$api/sante" >/dev/null 2>&1; do
		i=$((i + 1)); [ $i -lt 50 ] || { podman logs "$NOM"; exit 1; }; sleep 0.2
	done
}
nouveau_jeton() { printf 'Authorization: Bearer %s\n' "$(local_ jeton creer Essai 2>/dev/null)" >"$tmp/entete"; }
envoyer() { api --data-binary "@$1" -H 'Content-Type: application/octet-stream' "$api/logs"; }
attendre() { # tous les logs de 1 à $1
	k=1
	while [ $k -le "$1" ]; do
		i=0
		while etat=$(api "$api/logs/$k" | jq -r .etat); [ "$etat" = en_attente ] || [ "$etat" = en_cours ]; do
			i=$((i + 1)); [ $i -lt 600 ] || { echo "ECHEC log $k toujours $etat"; exit 1; }; sleep 0.5
		done
		k=$((k + 1))
	done
}

sql() { local_ psql -Atqc "$1"; }

effacer
demarrer a
nouveau_jeton
controle "sans jeton : lecture" "$(code "$api/combats")" 401
controle "sans jeton : envoi" "$(code --data-binary x "$api/logs")" 401
n=0
for f in "$@"; do
	n=$((n + 1))
	controle "envoi du log $n" "$(envoyer "$f" | jq -r '"\(.id) \(.doublon)"')" "$n false"
	attendre $n
	api "$api/logs/$n" | jq -r '"      log \(.id) : \(.etat), combat \(.combat_id) \(.erreur // "")"'
	c=$(api "$api/logs/$n" | jq -r '.combat_id // empty')
	[ -z "$c" ] || api "$api/combats/$c" | jq -r '"      combat \(.id) : \(.resultat), boss \(.boss_id), cm \(.cm), échelle \(.echelle), \(.debut), \(.duree_ms) ms, vie \(.vie_restante) %, \(.joueurs | length) joueurs, \(.nb_logs) log(s)"'
done
controle "même fichier renvoyé" "$(envoyer "$1" | jq -r '"\(.id) \(.doublon)"')" "1 true"
head -c 200000 "$1" >"$tmp/coupe"
controle "log coupé" "$(api -o /dev/null -w '%{http_code}' --data-binary "@$tmp/coupe" "$api/logs")" 422
{ printf 'EVTC20260101'; head -c 5000 /dev/zero; } >"$tmp/faux"
envoyer "$tmp/faux" >/dev/null
attendre $((n + 1))
controle "faux log refusé par Elite Insights" "$(api "$api/logs/$((n + 1))" | jq -r .etat)" echec
api "$api/logs/$((n + 1))" | jq -r '"      \(.erreur), \(.essais) essai(s)"'
controle "adresse d'instance absente des JSON" "$(find "$DONNEES/json" -name '*.gz' -exec zcat {} + | grep -c instanceIP || true)" 0
controle "jeton et mot de passe absents du journal" "$(podman logs "$NOM" 2>&1 | grep -cE 'gw2h_|postgres://' || true)" 0
controle "mot de passe absent des variables du conteneur" "$(podman inspect "$NOM" "$NOM-bd" | grep -c 'postgres://historique' || true)" 0
controle "PostgreSQL sans port ouvert" "$(podman port "$NOM-bd" | wc -l)" 0
controle "connexion par le site fermée sans guilde" "$(code -X POST "$api/defis")" 403
podman exec "$NOM" sh -c 'cat /sys/fs/cgroup/memory.peak' 2>/dev/null | awk '{printf "      mémoire maximale du conteneur : %d Mo\n", $1/1048576}'
local_ jeton revoquer 1
controle "jeton révoqué" "$(api -o /dev/null -w '%{http_code}' "$api/combats")" 401

effacer
demarrer b
nouveau_jeton
for f in "$@"; do envoyer "$f" >/dev/null; done
i=0
until [ "$(sql "SELECT count(*) FROM logs WHERE etat = 'en_cours'")" = 1 ] || [ $i -gt 100 ]; do i=$((i + 1)); done
podman kill "$NOM" >/dev/null
reste=$(sql "SELECT count(*) FROM logs WHERE etat IN ('en_attente', 'en_cours')")
echo "      arrêt brutal avec $reste log(s) non convertis, dont $(sql "SELECT count(*) FROM logs WHERE etat = 'en_cours'") en cours"
[ "$reste" -gt 0 ] || { echo "ECHEC rien à reprendre"; exit 1; }
demarrer b
attendre $#
controle "reprise après arrêt brutal" "$(sql "SELECT count(*) FROM logs WHERE etat = 'termine'")" $#
echo "Tout est bon."
