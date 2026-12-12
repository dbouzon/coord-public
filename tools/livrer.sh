#!/bin/bash
# livrer.sh — build + depot du front + bascule + verifications prod.
# Copyright 2026 Denis Bouzon — ORCID 0009-0000-8894-8902 — SPDX-License-Identifier: AGPL-3.0-only
#
# Usage : tools/livrer.sh <sha8> <nom-front> "notes" [--dry-run]
#
# Enchaine les 4 gestes du deploiement (M-COORD-OUTILS-01, pilote
# 04/12/2026), depuis la racine du repo de travail :
#   1. build   : sudo -n coord-deploy --build <sha8> --front <nom> --notes
#   2. depot   : mkdir -p + cp -a front vers /srv/coord/private/fronts/<sha8>/<nom>
#      (SANS sudo, ACL vibemcp:rwx ; le --build s'attend a un MANIFESTE_INVALIDE,
#      comportement normal de l'etape de build seul)
#   3. bascule : sudo -n coord-deploy <sha8> --front <nom> --notes
#   4. verifs  : /api/sante public + accueil 200 + mission.js 200
#
# --dry-run : affiche les commandes sans rien executer.
# Aucun secret manipule ; coord-deploy reste l'unique point de deploiement.

set -euo pipefail
cd "$(dirname "$0")/.."

usage() {
  echo "usage : $0 <sha8> <nom-front> \"notes\" [--dry-run]" >&2
  exit 2
}

[ $# -ge 3 ] || usage
SHA="$1"; FRONT="$2"; NOTES="$3"; DRY=""
if [ "$#" -ge 4 ] && [ "$4" = "--dry-run" ]; then DRY=1; fi

run() {
  if [ -n "$DRY" ]; then
    echo "[DRY] $*"
  else
    echo "[LIVRER] $*"
    "$@"
  fi
}

echo "=== livrer.sh : release $SHA, front $FRONT ==="
# Etape 1 : build SEUL — il se termine TOUJOURS par MANIFESTE_INVALIDE
# (le front n est pas encore depose) : c est le deroulement normal.
if [ -n "$DRY" ]; then
  echo "[DRY] sudo -n coord-deploy --build $SHA --front $FRONT --notes ..."
else
  SORTIE_BUILD=$(sudo -n coord-deploy --build "$SHA" --front "$FRONT" --notes "$NOTES" 2>&1 || true)
  echo "$SORTIE_BUILD" | tail -2
  if ! echo "$SORTIE_BUILD" | grep -q "build termin"; then
    echo "[LIVRER] ECHEC du build :" >&2
    echo "$SORTIE_BUILD" >&2
    exit 1
  fi
fi
run mkdir -p "/srv/coord/private/fronts/$SHA"
run cp -a front "/srv/coord/private/fronts/$SHA/$FRONT"
run sudo -n coord-deploy "$SHA" --front "$FRONT" --notes "$NOTES"

if [ -n "$DRY" ]; then
  echo "[DRY] verifications prod non jouees"
  exit 0
fi

echo "=== verifications prod ==="
SANTE=$(curl -s https://coord.anhydra.fr/api/sante)
ACCUEIL=$(curl -s -o /dev/null -w "%{http_code}" https://coord.anhydra.fr/)
JS=$(curl -s -o /dev/null -w "%{http_code}" https://coord.anhydra.fr/js/ecrans/mission.js)
if echo "$SANTE" | grep -q '"etat":"ok"' && [ "$ACCUEIL" = "200" ] && [ "$JS" = "200" ]; then
  echo "[LIVRE] ok : sante ok, accueil 200, mission.js 200"
  echo "[PILOTE] verifier le rendu visuel sur la page concernee"
else
  echo "[LIVRE] ATTENTION : sante=$SANTE accueil=$ACCUEIL mission.js=$JS" >&2
  exit 1
fi
