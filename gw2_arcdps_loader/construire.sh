#!/bin/sh
# gw2_arcdps_loader : tests et exécutables, avec podman seulement.
#   sh gw2_arcdps_loader/construire.sh           teste, puis écrit gw2_arcdps_loader/dist/
#   sh gw2_arcdps_loader/construire.sh tester
#   sh gw2_arcdps_loader/construire.sh auditer   failles connues et licences des dépendances
#   sh gw2_arcdps_loader/construire.sh cargo …   toute commande cargo
set -eu
ici=$(cd "$(dirname "$0")" && pwd)
image=localhost/gw2-loader-construction
windows=x86_64-pc-windows-gnu
dans() { # $1 : options du montage du code ; le reste : commande
	acces=$1; shift
	podman run --rm -v "$ici:/src:$acces" -v gw2-loader-cargo:/usr/local/cargo/registry -v gw2-loader-cible:/cible \
		-e CARGO_TARGET_DIR=/cible -w /src "$image" "$@"
}
tester() {
	dans ro sh -ec "cargo fmt --check
		cargo clippy --locked --all-targets -- -D warnings
		cargo clippy --locked --all-targets --target $windows -- -D warnings
		cargo test --locked"
}
podman build -q -t "$image" "$ici" >/dev/null
case "${1:-}" in
tester) tester ;;
auditer) dans ro sh -ec 'cargo install --locked --root /cible/outils cargo-deny && /cible/outils/bin/cargo-deny check' ;;
cargo) dans rw "$@" ;;
"")
	tester
	mkdir -p "$ici/dist"
	dans rw sh -ec "cargo build --locked --release
		cargo build --locked --release --target $windows
		install /cible/release/gw2_arcdps_loader /cible/$windows/release/gw2_arcdps_loader.exe dist/
		cd dist && sha256sum gw2_arcdps_loader gw2_arcdps_loader.exe | tee SHA256SUMS"
	;;
*) sed -n '2,6p' "$0"; exit 1 ;;
esac
