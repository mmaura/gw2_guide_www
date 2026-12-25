#!/bin/sh
# Récupère ou met à jour les guides dans source/ (jamais modifié à la main).
set -e
cd "$(dirname "$0")/.."
if [ -d source/.git ]; then
  git -C source pull -q --ff-only
else
  git clone -q --depth 1 --filter=blob:none --sparse --branch main https://github.com/mmaura/gw2_guides.git source
  git -C source sparse-checkout set fiches icones memoire LICENSES
fi
git -C source log -1 --format='guides : %h du %cs'
