# Copyright © 2026 Denis Bouzon
# SPDX-License-Identifier: AGPL-3.0-or-later
#
# Qualification complète TCC/Net Python contre les références Go
# (mission M-COORD-CI-NET-TCC-PY-01, issue #197).
# Échoue au premier défaut ; aucun saut silencieux.
# Les vecteurs vivent dans un répertoire temporaire créé par mktemp,
# propre à cette exécution : le script ne supprime que ce qu'il crée.

set -eu

cd "$(dirname "$0")"
GO_DIR="${NTT_GO_DIR:-../../go}"

VEC="$(mktemp -d /tmp/ntt-vec.XXXXXX)"
trap 'rm -rf "$VEC"' EXIT

export NTT_VEC_PY="$VEC/py" NTT_VEC_GO="$VEC/go" NTT_SPIKE="$PWD"
mkdir -p "$NTT_VEC_PY" "$NTT_VEC_GO"

echo "== vecteurs Python de référence =="
python3 interop_vecteurs.py ecrire "$NTT_VEC_PY"

echo "== tests unitaires Python =="
python3 -m unittest test_tcc test_net

echo "== interop Go (vecteurs + sessions réseau réelles) =="
( cd "$GO_DIR" && go test ./internal/spike/nettccpy/ -count=1 -v )

echo "== vérification Python des vecteurs Go =="
python3 interop_vecteurs.py verifier "$NTT_VEC_GO"

echo "== non-régression coordrail =="
( cd "$GO_DIR" && go test ./internal/coordrail/ -count=1 )

echo "QUALIFICATION OK"
