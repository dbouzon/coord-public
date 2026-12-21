#!/bin/sh
# Recette VPS — étape B annuaire (PR #156, branche vibe/coder-annuaire-58fb3c).
# CI GitHub Actions en panne (jobs échoués avant exécution) : ce script est le
# banc de recette de repli sur le bare VPS. Loopback uniquement, aucun
# déploiement, aucune exposition réseau. Échec non nul au premier écart.
#
# Usage : sh recette-annuaire-etape-b.sh [chemin-du-depot] [branche]
# Défaut : répertoire courant, branche vibe/coder-annuaire-58fb3c.

set -u
DEPOT="${1:-.}"
BRANCHE="${2:-vibe/coder-annuaire-58fb3c}"
RAPPORT="rapport-recette-annuaire-etape-b.txt"

cd "$DEPOT" || { echo "[ECHEC] depot introuvable : $DEPOT"; exit 1; }
git fetch origin "$BRANCHE" || { echo "[ECHEC] fetch branche $BRANCHE"; exit 1; }
git checkout -B recette-vps-annuaire-etape-b "origin/$BRANCHE" || { echo "[ECHEC] checkout"; exit 1; }
echo "SHA recette : $(git rev-parse HEAD)" | tee "$RAPPORT"

cd go || { echo "[ECHEC] pas de répertoire go/"; exit 1; }

echo "[1/4] go test -race -count=1 ./internal/annuaire ./internal/coordlang ./internal/coordrail ./internal/coordnet" | tee -a "../$RAPPORT"
go test -race -count=1 ./internal/annuaire ./internal/coordlang ./internal/coordrail ./internal/coordnet >> "../$RAPPORT" 2>&1 \
  || { echo "[ECHEC] tests Go -race"; tail -20 "../$RAPPORT"; exit 1; }

echo "[2/4] go vet ./internal/annuaire ./internal/coordlang ./internal/coordrail ./internal/coordnet" | tee -a "../$RAPPORT"
go vet ./internal/annuaire ./internal/coordlang ./internal/coordrail ./internal/coordnet >> "../$RAPPORT" 2>&1 \
  || { echo "[ECHEC] go vet"; exit 1; }

echo "[3/4] go build ./... (moteur complet)" | tee -a "../$RAPPORT"
go build ./... >> "../$RAPPORT" 2>&1 || { echo "[ECHEC] go build"; exit 1; }

cd ../coord-rail || { echo "[ECHEC] pas de coord-rail/"; exit 1; }
echo "[4/4] python3 coord_rail11.py (batterie moteur Rail, 68 tests)" | tee -a "../$RAPPORT"
python3 coord_rail11.py >> "../$RAPPORT" 2>&1 || { echo "[ECHEC] batterie Rail"; tail -20 "../$RAPPORT"; exit 1; }

echo "RECETTE OK — rapport : $DEPOT/$RAPPORT" | tee -a "$RAPPORT"
