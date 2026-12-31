#!/bin/sh
# Serveur d'historique en local, avec podman, joignable depuis ce PC seulement.
#   sh serveur/local.sh construire | tester | lancer | arreter | journal
#   sh serveur/local.sh token list             (ou token revoke <id>, log retry-failed)
#   sh serveur/local.sh account detach <nom>   (joueur sans adresse ni mot de passe)
#   sh serveur/local.sh account block <nom>    (ou account unblock <nom ou numéro>, account blocks)
#   sh serveur/local.sh psql                   (console PostgreSQL)
#   MAIL_MODE=test sh serveur/local.sh lancer  (avec un faux serveur de mails, Mailpit)
#   Vrai serveur de mails : variables SMTP_*, voir LISEZMOI.md
#   Compte initial : GW2_API_KEY et FIRST_MAIL dans .env.local, voir LISEZMOI.md
# PostgreSQL n'a aucun port ouvert sur le PC. Son mot de passe, tiré au hasard,
# reste dans les secrets de podman : aucun fichier dans le dépôt.
set -eu
ici=$(cd "$(dirname "$0")" && pwd)
image=${SERVER_IMAGE:-localhost/gw2-historique}
mailpit=docker.io/axllent/mailpit:v1.35.1
postgres=docker.io/library/postgres:18
golang=docker.io/library/golang:1.27.5-trixie
nom=${CONTAINER_NAME:-gw2-historique}
donnees=${HOST_DATA_DIR:-$ici/donnees}
bd=$nom-bd
mails=$nom-mails
env_file=${ENV_FILE:-$ici/../.env.local}
initial_secret=$nom-initial-account
hash_secret=$nom-account-hash

reseau() { podman network exists "$nom" || podman network create "$nom" >/dev/null; }
attendre_bd() {
	i=0
	# Par TCP : pendant sa préparation, PostgreSQL n'écoute que sur sa prise locale.
	until podman exec "$1" pg_isready -q -h 127.0.0.1 -U historique; do
		i=$((i + 1)); [ $i -lt 100 ] || { podman logs --tail 20 "$1"; exit 1; }; sleep 0.3
	done
}
lancer_bd() {
	if ! podman secret exists "$bd-mdp" || ! podman secret exists "$bd-adresse"; then
		if podman volume exists "$bd"; then
			echo "Le volume $bd existe sans son mot de passe : le restaurer, ou l'effacer avec « podman volume rm $bd »." >&2; exit 1
		fi
		mdp=$(od -An -N24 -tx1 /dev/urandom | tr -d ' \n')
		printf %s "$mdp" | podman secret create --replace "$bd-mdp" - >/dev/null
		printf %s "postgres://historique:$mdp@$bd:5432/historique" | podman secret create --replace "$bd-adresse" - >/dev/null
		unset mdp
	fi
	reseau
	podman container exists "$bd" && [ "$(podman inspect -f '{{.State.Running}}' "$bd")" = true ] ||
		podman run -d --name "$bd" --replace --network "$nom" --security-opt=no-new-privileges --memory=1g \
			--secret "$bd-mdp,uid=999,gid=999,mode=0400" -e "POSTGRES_PASSWORD_FILE=/run/secrets/$bd-mdp" \
			-e POSTGRES_USER=historique -v "$bd:/var/lib/postgresql" "$postgres" >/dev/null
	attendre_bd "$bd"
}
# Value of one variable of the settings file, which is read but never executed.
env_value() {
	sed -n "s/^[[:space:]]*\(export[[:space:]]\{1,\}\)\{0,1\}$1[[:space:]]*=[[:space:]]*//p" "$env_file" | tail -n 1 | tr -d '\r' |
		sed -e 's/[[:space:]]\{1,\}#.*$//' -e 's/[[:space:]]*$//' -e 's/^"\(.*\)"$/\1/' -e "s/^'\(.*\)'$/\1/"
}
# Temporary sub-key: account permission, two addresses, five minutes. The key goes
# through standard input, hidden from the process list, to ArenaNet only: another
# address (GW2_API_URL) is accepted only with another settings file (ENV_FILE).
make_subtoken() {
	url=https://api.guildwars2.com
	[ -z "${ENV_FILE:-}" ] || url=${GW2_API_URL:-$url}
	case "$1" in *[!A-Za-z0-9-]*) return 1 ;; esac
	expire=$(date -u -d "@$(($(date +%s) + 300))" +%Y-%m-%dT%H:%M:%SZ) || return 1
	printf 'Authorization: Bearer %s\n' "$1" |
		curl -fsS --max-time 15 -H @- "$url/v2/createsubtoken?permissions=account&urls=%2Fv2%2Ftokeninfo%2C%2Fv2%2Faccount&expire=$expire" 2>/dev/null |
		tr -d '\n' | sed -n 's/.*"subtoken"[[:space:]]*:[[:space:]]*"\([A-Za-z0-9_-]*\.[A-Za-z0-9_-]*\.[A-Za-z0-9_-]*\)".*/\1/p'
}
# Gives the address and the sub-key to the server through a podman secret.
# Fails if nothing is configured.
prepare_initial_account() {
	[ -r "$env_file" ] || return 1
	gw2_key=$(env_value GW2_API_KEY)
	first_mail=$(env_value FIRST_MAIL)
	[ -n "$gw2_key" ] && [ -n "$first_mail" ] || return 1
	subtoken=$(make_subtoken "$gw2_key") || subtoken=
	[ -n "$subtoken" ] || echo "Attention : pas de sous-clé de l'API Guild Wars 2 (panne ou clé refusée). Un compte initial absent ne sera pas créé." >&2
	printf '%s\n%s\n' "$first_mail" "$subtoken" | podman secret create --replace "$initial_secret" - >/dev/null
	unset gw2_key first_mail subtoken
}

case "${1:-}" in
construire) sh "$0" tester && podman build -t "$image" "$ici" ;;
tester)
	# Base jetable, en mémoire ; accès sans mot de passe sur un réseau fermé.
	t=gw2-historique-tests
	nettoyer() { podman rm -f "$t" >/dev/null 2>&1 || true; podman network rm -f "$t" >/dev/null 2>&1 || true; }
	trap nettoyer EXIT; trap 'exit 1' INT TERM
	nettoyer
	podman network create "$t" >/dev/null
	podman run -d --name "$t" --network "$t" --tmpfs /var/lib/postgresql -e POSTGRES_USER=historique \
		-e POSTGRES_HOST_AUTH_METHOD=trust "$postgres" -c fsync=off -c max_connections=300 >/dev/null
	attendre_bd "$t"
	podman run --rm --network "$t" -v "$ici:/src:ro,Z" -v gw2-historique-go:/go -v gw2-historique-cache:/root/.cache -w /src \
		-e "TEST_DATABASE_URL=postgres://historique@$t:5432/historique" "$golang" \
		sh -c 'test -z "$(gofmt -l . | tee /dev/stderr)" && go vet ./... && go test -race -count=1 -timeout 3m ./...'
	;;
lancer)
	# A typo must not send real mails instead of test ones.
	case "${MAIL_MODE:-}" in "" | test) ;; *) echo "MAIL_MODE : seule valeur possible, « test »." >&2; exit 1 ;; esac
	mkdir -p "$donnees"
	lancer_bd
	# « -e NOM » sans valeur : podman la lit dans l'environnement, si elle y est.
	export ALLOWED_ORIGINS="${ALLOWED_ORIGINS:-http://localhost:4321}"
	export SITE_URL="${SITE_URL:-${ALLOWED_ORIGINS%%,*}}"
	podman rm -f --ignore "$mails" >/dev/null
	if [ "${MAIL_MODE:-}" = test ]; then
		# Aucun mail ne sort du PC : ils se lisent dans la page de Mailpit.
		podman run -d --name "$mails" --network "$nom" --cap-drop=all --security-opt=no-new-privileges --memory=256m \
			-p "127.0.0.1:${MAIL_PORT:-8025}:8025" "$mailpit" >/dev/null
		export SMTP_HOST="$mails" SMTP_PORT=1025 SMTP_DISABLE_TLS=true SMTP_FROM="Portail <essai@localhost>"
		unset SMTP_USER SMTP_PASSWORD SMTP_PASSWORD_FILE
		echo "Mails d'essai : http://127.0.0.1:${MAIL_PORT:-8025}"
	fi
	# Le mot de passe passe par un secret : ni ligne de commande, ni variable du conteneur.
	if [ -n "${SMTP_PASSWORD_FILE:-}" ]; then
		podman secret create --replace "$mails-mdp" "$SMTP_PASSWORD_FILE" >/dev/null
	elif [ -n "${SMTP_PASSWORD:-}" ]; then
		printf %s "$SMTP_PASSWORD" | podman secret create --replace "$mails-mdp" - >/dev/null
	fi
	# Recognizes the blocked accounts: drawn once, then kept. If it is lost while
	# accounts are blocked, the server refuses to start.
	podman secret exists "$hash_secret" ||
		od -An -N32 -tx1 /dev/urandom | tr -d ' \n' | podman secret create "$hash_secret" - >/dev/null
	set --
	[ -z "${SMTP_PASSWORD_FILE:-}${SMTP_PASSWORD:-}" ] ||
		set -- --secret "$mails-mdp,uid=1654,gid=1654,mode=0400" -e "SMTP_PASSWORD_FILE=/run/secrets/$mails-mdp"
	initial=
	if prepare_initial_account; then
		initial=yes
		# The log holds the initial password: kept with the container and removed
		# with it, instead of staying in the journal of the system.
		set -- "$@" --secret "$initial_secret,uid=1654,gid=1654,mode=0400" -e "INITIAL_ACCOUNT_FILE=/run/secrets/$initial_secret" \
			--log-driver k8s-file --log-opt max-size=10mb
	fi
	[ -z "${ENV_FILE:-}" ] || set -- "$@" -e GW2_API_URL
	code=0
	# keep-id : les données restent la propriété de l'utilisateur du PC.
	podman run -d --name "$nom" --replace --init --network "$nom" --userns=keep-id:uid=1654,gid=1654 \
		--read-only --tmpfs /tmp --tmpfs /home/app/.local/share:mode=1777 --tmpfs /home/app/.config:mode=1777 \
		--cap-drop=all --security-opt=no-new-privileges --memory=2g --pids-limit=512 \
		--secret "$bd-adresse,uid=1654,gid=1654,mode=0400" -e "DATABASE_URL_FILE=/run/secrets/$bd-adresse" \
		--secret "$hash_secret,uid=1654,gid=1654,mode=0400" -e "ACCOUNT_HASH_SECRET_FILE=/run/secrets/$hash_secret" \
		-e UPLOAD_QUOTA_COUNT -e UPLOAD_QUOTA_SIZE_MB -e UPLOAD_QUOTA_HOURS -e MAX_DEVICES \
		-e QUEUE_MAX_PER_ACCOUNT -e QUEUE_MAX_TOTAL -e MIN_FREE_SPACE_GB \
		-e ALLOWED_ORIGINS -e SITE_URL -e SMTP_HOST -e SMTP_PORT -e SMTP_FROM -e SMTP_USER -e SMTP_DISABLE_TLS \
		-p "127.0.0.1:${SERVER_PORT:-8787}:8787" -v "$donnees:/donnees:Z" "$@" "$image" >/dev/null || code=$?
	# The container has its own copy, which also serves its restarts.
	[ -z "$initial" ] || podman secret rm "$initial_secret" >/dev/null
	[ "$code" = 0 ] || exit "$code"
	[ -z "$initial" ] || echo "Compte initial : résultat, et mot de passe tant qu'il n'est pas changé, avec « sh serveur/local.sh journal »."
	echo "http://127.0.0.1:${SERVER_PORT:-8787}/api/health"
	[ -n "${SMTP_HOST:-}" ] || echo "Mails fermés, donc création de compte et mot de passe oublié aussi : ni SMTP_HOST ni MAIL_MODE=test."
	;;
arreter) podman stop "$nom" "$bd" >/dev/null && podman rm "$nom" "$bd" >/dev/null && podman rm -f --ignore "$mails" >/dev/null ;;
journal) podman logs "$nom" ;;
# The container does not get the locale of the PC: it is passed for the language of the command.
token | log | account) podman exec -e LC_ALL -e LC_MESSAGES -e LANG "$nom" historique "$@" ;;
psql) shift; podman exec -i $([ -t 0 ] && echo -t) "$bd" psql -U historique "$@" ;;
*) sed -n '2,12p' "$0"; exit 1 ;;
esac
