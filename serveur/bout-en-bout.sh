#!/bin/sh
# Test de bout en bout avec la vraie image et de vrais logs, à refaire quand
# la version d'Elite Insights change. Données, conteneurs et volume jetables.
# SERVER_IMAGE choisit une autre image que celle de « local.sh construire ».
#   sh serveur/bout-en-bout.sh <log.zevtc>...
# N'affiche ni nom de joueur ni jeton.
set -eu
[ $# -gt 0 ] || { sed -n '2,7p' "$0"; exit 1; }
ici=$(cd "$(dirname "$0")" && pwd)
# Les réglages du vrai serveur, s'ils sont dans l'environnement, ne servent pas ici.
unset GUILDS ALLOWED_ORIGINS SITE_URL MAIL_MODE SMTP_HOST SMTP_PORT SMTP_FROM SMTP_USER SMTP_PASSWORD SMTP_PASSWORD_FILE SMTP_DISABLE_TLS GW2_API_URL
# Never the settings file of the developer: it holds a real API key.
export ENV_FILE=/dev/null
export CONTAINER_NAME=gw2-historique-essai SERVER_PORT="${SERVER_PORT:-8799}" MAIL_PORT="${MAIL_PORT:-8798}"
tmp=$(mktemp -d)
api=http://127.0.0.1:$SERVER_PORT/api
effacer() { # tout ce qui porte le nom d'essai, rien d'autre
	podman rm -f "$CONTAINER_NAME" "$CONTAINER_NAME-bd" "$CONTAINER_NAME-mails" >/dev/null 2>&1 || true
	podman volume rm "$CONTAINER_NAME-bd" >/dev/null 2>&1 || true
	podman secret rm "$CONTAINER_NAME-bd-mdp" "$CONTAINER_NAME-bd-adresse" "$CONTAINER_NAME-mails-mdp" >/dev/null 2>&1 || true
	podman network rm "$CONTAINER_NAME" >/dev/null 2>&1 || true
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
	export HOST_DATA_DIR="$tmp/$1"
	local_ lancer >/dev/null
	i=0
	until curl -fsS "$api/health" >/dev/null 2>&1; do
		i=$((i + 1)); [ $i -lt 50 ] || { podman logs "$CONTAINER_NAME"; exit 1; }; sleep 0.2
	done
}
sql() { local_ psql -Atqc "$1"; }
# Verified sender, member of the only allowed guild, with a site session (token 1).
# Only the token hash goes through the command line.
nouveau_jeton() {
	token=gw2h_$(od -An -N32 -tx1 /dev/urandom | tr -d ' \n')
	printf 'Authorization: Bearer %s\n' "$token" >"$tmp/entete"
	sql "INSERT INTO accounts (gw2_id, name, membership_verified_at, email, password_hash) VALUES ('SENDER', 'Sender.5678', now(), 'sender@exemple.test', 'x');
		INSERT INTO account_guilds (account_id, guild_id) SELECT id, '$guild' FROM accounts WHERE gw2_id = 'SENDER';
		INSERT INTO tokens (kind, account_id, name, scopes, secret_hash, expires_at)
			SELECT 'password', id, 'Sender', '{upload,manage}', '$(printf %s "$token" | sha256sum | cut -d ' ' -f 1)', now() + interval '1 day'
			FROM accounts WHERE gw2_id = 'SENDER'"
}
envoyer() { api --data-binary "@$1" -H 'Content-Type: application/octet-stream' "$api/logs"; }
attendre() { # tous les logs de 1 à $1
	k=1
	while [ $k -le "$1" ]; do
		i=0
		while etat=$(api "$api/logs/$k" | jq -r .status); [ "$etat" = pending ] || [ "$etat" = processing ]; do
			i=$((i + 1)); [ $i -lt 600 ] || { echo "ECHEC log $k toujours $etat"; exit 1; }; sleep 0.5
		done
		k=$((k + 1))
	done
}

guild=AAAAAAAA-0000-0000-0000-000000000001 # fictive
effacer
export GUILDS="$guild"
demarrer a
nouveau_jeton
controle "sans jeton : lecture" "$(code "$api/fights")" 200
controle "sans jeton : état d'un log" "$(code "$api/logs/1")" 401
controle "sans jeton : envoi" "$(code --data-binary x "$api/logs")" 401
n=0
for f in "$@"; do
	n=$((n + 1))
	controle "envoi du log $n" "$(envoyer "$f" | jq -r '"\(.id) \(.duplicate)"')" "$n false"
	attendre $n
	api "$api/logs/$n" | jq -r '"      log \(.id) : \(.status), combat \(.fight_id) \(.error // "")"'
	c=$(api "$api/logs/$n" | jq -r '.fight_id // empty')
	[ -z "$c" ] || api "$api/fights/$c" | jq -r '"      combat \(.id) : \(.result), boss \(.boss_id), cm \(.cm), échelle \(.fractal_scale), \(.started_at), \(.duration_ms) ms, vie \(.health_left) %, \(.players | length) joueurs, \(.log_count) log(s)"'
done
# Account names: for a site session only. Counts, never the names.
[ -z "$c" ] || for path in "fights/$c" "fights/$c/details"; do
	controle "noms de compte masqués sans jeton : $path" "$(curl -sS "$api/$path" | jq '(.players | length > 0) and all(.players[]; has("account_name") | not)')" true
	controle "noms de compte avec une session : $path" "$(api "$api/$path" | jq 'any(.players[]; has("account_name"))')" true
done
controle "même fichier renvoyé" "$(envoyer "$1" | jq -r '"\(.id) \(.duplicate)"')" "1 true"
head -c 200000 "$1" >"$tmp/coupe"
controle "log coupé" "$(api -o /dev/null -w '%{http_code}' --data-binary "@$tmp/coupe" "$api/logs")" 422
{ printf 'EVTC20260101'; head -c 5000 /dev/zero; } >"$tmp/faux"
envoyer "$tmp/faux" >/dev/null
attendre $((n + 1))
controle "faux log refusé par Elite Insights" "$(api "$api/logs/$((n + 1))" | jq -r .status)" failed
api "$api/logs/$((n + 1))" | jq -r '"      \(.error), \(.attempts) essai(s)"'
controle "adresse d'instance absente des JSON" "$(find "$HOST_DATA_DIR/json" -name '*.gz' -exec zcat {} + | grep -c instanceIP || true)" 0
controle "jeton et mot de passe absents du journal" "$(podman logs "$CONTAINER_NAME" 2>&1 | grep -cE 'gw2h_|postgres://' || true)" 0
controle "mot de passe absent des variables du conteneur" "$(podman inspect "$CONTAINER_NAME" "$CONTAINER_NAME-bd" | grep -c 'postgres://historique' || true)" 0
controle "PostgreSQL sans port ouvert" "$(podman port "$CONTAINER_NAME-bd" | wc -l)" 0
podman exec "$CONTAINER_NAME" sh -c 'cat /sys/fs/cgroup/memory.peak' 2>/dev/null | awk '{printf "      mémoire maximale du conteneur : %d Mo\n", $1/1048576}'
local_ jeton revoquer 1
controle "jeton révoqué" "$(api -o /dev/null -w '%{http_code}' "$api/account")" 401
controle "jeton révoqué : lecture en visiteur" "$(api -o /dev/null -w '%{http_code}' "$api/fights")" 200

effacer
# Vrai serveur de mails, avec des valeurs fictives : réglages transmis, mot de passe caché.
mdp=essai-$(od -An -N12 -tx1 /dev/urandom | tr -d ' \n')
(
	unset GUILDS
	export SITE_URL=https://exemple.test SMTP_HOST=smtp.exemple.test SMTP_PORT=465 \
		SMTP_FROM='Portail <robot@exemple.test>' SMTP_USER=robot SMTP_PASSWORD="$mdp"
	demarrer smtp
)
controle "preuve du compte GW2 fermée sans guilde" "$(code -X POST "$api/challenges")" 403
controle "réglages SMTP transmis" "$(podman exec "$CONTAINER_NAME" printenv SITE_URL SMTP_HOST SMTP_PORT SMTP_USER | tr '\n' ' ')" "https://exemple.test smtp.exemple.test 465 robot "
controle "mot de passe SMTP lisible par le serveur seul" "$(podman exec "$CONTAINER_NAME" cat "/run/secrets/$CONTAINER_NAME-mails-mdp")" "$mdp"
controle "mot de passe SMTP absent du conteneur et du journal" "$( (podman inspect "$CONTAINER_NAME"; podman logs "$CONTAINER_NAME") 2>&1 | grep -cF "$mdp" || true)" 0

effacer
MAIL_MODE=test demarrer b
nouveau_jeton
# Mot de passe oublié, par un vrai serveur de mails.
sql "INSERT INTO accounts (gw2_id, name, membership_verified_at, email, password_hash) VALUES ('ESSAI', 'Essai.1234', now(), 'essai@exemple.test', 'x')"
poster() { curl -sS -H 'Content-Type: application/json' -d "$2" "$api/$1"; }
controle "oubli demandé" "$(poster password-resets '{"email":"essai@exemple.test"}' | jq -r .requested)" true
i=0
until lien=$(curl -fsS "http://127.0.0.1:$MAIL_PORT/api/v1/message/latest" 2>/dev/null | jq -r .Text | sed -n 's/^.*#lien=\([A-Za-z0-9_-]*\).*$/\1/p') && [ -n "$lien" ]; do
	i=$((i + 1)); [ $i -lt 50 ] || { echo "ECHEC aucun mail reçu"; podman logs "$CONTAINER_NAME"; exit 1; }; sleep 0.2
done
controle "lien du mail" "$(poster email-links/preview "{\"token\":\"$lien\"}" | jq -r .purpose)" password_reset
preuve=$(head -c 32 /dev/zero | base64 | tr '+/' '-_' | tr -d '=')
controle "nouveau mot de passe" "$(poster email-links/confirm "{\"token\":\"$lien\",\"password_proof\":\"$preuve\"}" | jq -r .verified)" true
controle "connexion" "$(poster sessions "{\"email\":\"essai@exemple.test\",\"password_proof\":\"$preuve\"}" | jq -r .verified)" true
local_ compte detacher Essai.1234 >/dev/null
controle "compte détaché" "$(poster sessions "{\"email\":\"essai@exemple.test\",\"password_proof\":\"$preuve\"}" | jq -r .code)" invalid_credentials
controle "adresse, preuve et lien absents des journaux" "$( (podman logs "$CONTAINER_NAME"; podman logs "$CONTAINER_NAME-bd") 2>&1 | grep -cF -e exemple.test -e "$preuve" -e "$lien" || true)" 0
for f in "$@"; do envoyer "$f" >/dev/null; done
i=0
until [ "$(sql "SELECT count(*) FROM logs WHERE status = 'processing'")" = 1 ] || [ $i -gt 100 ]; do i=$((i + 1)); done
podman kill "$CONTAINER_NAME" >/dev/null
reste=$(sql "SELECT count(*) FROM logs WHERE status IN ('pending', 'processing')")
echo "      arrêt brutal avec $reste log(s) non convertis, dont $(sql "SELECT count(*) FROM logs WHERE status = 'processing'") en cours"
[ "$reste" -gt 0 ] || { echo "ECHEC rien à reprendre"; exit 1; }
demarrer b
attendre $#
controle "reprise après arrêt brutal" "$(sql "SELECT count(*) FROM logs WHERE status = 'done'")" $#
echo "Tout est bon."
