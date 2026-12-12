#!/bin/bash
# recette.sh — batterie COMPLETE de recette COORD en une commande.
# Copyright 2026 Denis Bouzon — ORCID 0009-0000-8894-8902 — SPDX-License-Identifier: AGPL-3.0-only
#
# Usage : tools/recette.sh
# Joue le harnais i18n, les 9 batteries front, puis go test coord-front.
# Sortie : un tableau une ligne par batterie ; exit 1 si un seul ECHEC.
# Les messages courts des tests restent visibles (OK/ECHOCS/PASS/FAIL).

set -uo pipefail
cd "$(dirname "$0")/.."

ECHECS=0
ligne() { printf "%-28s %s\n" "$1" "$2"; }

jouer() {
  local nom="$1"; shift
  local sortie
  sortie=$("$@" 2>&1 | tail -1)
  local code=$?
  if echo "$sortie" | grep -qi "OK\|PASS"; then
    ligne "$nom" "OK ($sortie)"
  else
    ligne "$nom" "ECHEC ($sortie)"
    ECHECS=$((ECHECS + 1))
  fi
}

echo "=== recette COORD ==="

cd front
jouer "harnais i18n" python3 test-ui.py
jouer "demo-doc (31)" node test-ui-demo-doc.js .
jouer "demo-bar (17)" node test-ui-demo-bar.js .
jouer "bar01" node test-ui-bar01.js .
jouer "creation04 (14)" node test-ui-creation03.js .
jouer "chat01 (45)" node test-ui-chat01.js .
jouer "tarifs01 (17)" node test-ui-tarifs01.js .
jouer "tarifs02" node test-ui-tarifs02.js .
jouer "exec" node test-ui-exec.js .
jouer "github (38)" node test-ui-github.js .
cd ../go
jouer "go test coord-front" go test -count=1 ./cmd/coord-front/

echo "=== bilan ==="
if [ "$ECHECS" -eq 0 ]; then
  echo "RECETTE : 100 % VERT"
  exit 0
fi
echo "RECETTE : $ECHECS ECHEC(S)" >&2
exit 1
