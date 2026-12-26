#!/bin/sh
# Serveur d'historique en local, avec podman, joignable depuis ce PC seulement.
#   sh serveur/local.sh construire | tester | lancer | arreter | journal
#   sh serveur/local.sh jeton lister           (ou jeton revoquer <id>, log relancer-echecs)
#   sh serveur/local.sh compte detacher <nom>  (joueur sans adresse ni mot de passe)
#   sh serveur/local.sh psql                   (console PostgreSQL)
#   MAILS=essai sh serveur/local.sh lancer     (avec un faux serveur de mails, Mailpit)
#   Vrai serveur de mails : variables SMTP_*, voir LISEZMOI.md
# PostgreSQL n'a aucun port ouvert sur le PC. Son mot de passe, tiré au hasard,
# reste dans les secrets de podman : aucun fichier dans le dépôt.
set -eu
ici=$(cd "$(dirname "$0")" && pwd)
image=${IMAGE_SERVEUR:-localhost/gw2-historique}
mailpit=docker.io/axllent/mailpit:v1.35.1
postgres=docker.io/library/postgres:18
golang=docker.io/library/golang:1.27.5-trixie
nom=${CONTENEUR:-gw2-historique}
donnees=${DONNEES_PC:-$ici/donnees}
bd=$nom-bd
mails=$nom-mails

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
		-e "TEST_BD=postgres://historique@$t:5432/historique" "$golang" \
		sh -c 'test -z "$(gofmt -l . | tee /dev/stderr)" && go vet ./... && go test -race -count=1 ./...'
	;;
lancer)
	mkdir -p "$donnees"
	lancer_bd
	# « -e NOM » sans valeur : podman la lit dans l'environnement, si elle y est.
	export ORIGINES="${ORIGINES:-http://localhost:4321}"
	export SITE="${SITE:-${ORIGINES%%,*}}"
	podman rm -f --ignore "$mails" >/dev/null
	if [ "${MAILS:-}" = essai ]; then
		# Aucun mail ne sort du PC : ils se lisent dans la page de Mailpit.
		podman run -d --name "$mails" --network "$nom" --cap-drop=all --security-opt=no-new-privileges --memory=256m \
			-p "127.0.0.1:${PORT_MAILS:-8025}:8025" "$mailpit" >/dev/null
		export SMTP_HOTE="$mails" SMTP_PORT=1025 SMTP_SANS_TLS=oui SMTP_EXPEDITEUR="Portail <essai@localhost>"
		unset SMTP_UTILISATEUR SMTP_MDP SMTP_MDP_FICHIER
		echo "Mails d'essai : http://127.0.0.1:${PORT_MAILS:-8025}"
	fi
	# Le mot de passe passe par un secret : ni ligne de commande, ni variable du conteneur.
	if [ -n "${SMTP_MDP_FICHIER:-}" ]; then
		podman secret create --replace "$mails-mdp" "$SMTP_MDP_FICHIER" >/dev/null
	elif [ -n "${SMTP_MDP:-}" ]; then
		printf %s "$SMTP_MDP" | podman secret create --replace "$mails-mdp" - >/dev/null
	fi
	set --
	[ -z "${SMTP_MDP_FICHIER:-}${SMTP_MDP:-}" ] ||
		set -- --secret "$mails-mdp,uid=1654,gid=1654,mode=0400" -e "SMTP_MDP_FICHIER=/run/secrets/$mails-mdp"
	# keep-id : les données restent la propriété de l'utilisateur du PC.
	podman run -d --name "$nom" --replace --init --network "$nom" --userns=keep-id:uid=1654,gid=1654 \
		--read-only --tmpfs /tmp --tmpfs /home/app/.local/share:mode=1777 --tmpfs /home/app/.config:mode=1777 \
		--cap-drop=all --security-opt=no-new-privileges --memory=2g --pids-limit=512 \
		--secret "$bd-adresse,uid=1654,gid=1654,mode=0400" -e "BD_FICHIER=/run/secrets/$bd-adresse" \
		-e GUILDES -e ORIGINES -e SITE -e SMTP_HOTE -e SMTP_PORT -e SMTP_EXPEDITEUR -e SMTP_UTILISATEUR -e SMTP_SANS_TLS \
		-p "127.0.0.1:${PORT_SERVEUR:-8787}:8787" -v "$donnees:/donnees:Z" "$@" "$image" >/dev/null
	echo "http://127.0.0.1:${PORT_SERVEUR:-8787}/api/sante"
	[ -n "${GUILDES:-}" ] || echo "Connexion par le site fermée : la variable GUILDES n'est pas réglée."
	;;
arreter) podman stop "$nom" "$bd" >/dev/null && podman rm "$nom" "$bd" >/dev/null && podman rm -f --ignore "$mails" >/dev/null ;;
journal) podman logs "$nom" ;;
jeton | log | compte) podman exec "$nom" historique "$@" ;;
psql) shift; podman exec -i $([ -t 0 ] && echo -t) "$bd" psql -U historique "$@" ;;
*) sed -n '2,10p' "$0"; exit 1 ;;
esac
