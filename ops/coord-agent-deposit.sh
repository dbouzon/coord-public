#!/bin/bash
# coord-agent-deposit — dépose le binaire coord-agent depuis le bare local
# (M-COORD-HUB-DEPOT-01, issue #89, modèle coord-front-deposit)
# Copyright 2026 Denis Bouzon — ORCID 0009-0007-8894-8902 — SPDX-License-Identifier: AGPL-3.0-only
# Usage : sudo coord-agent-deposit <sha40>
# Extrait go/ du bare, go vet + go test du package agent, build reproductible,
# dépôt versionné avec empreinte sha256 + manifeste. Idempotent, fail-closed,
# aucun secret en journal. La mise en service (unité systemd) reste au pilote
# via ops/coord-agent-install.sh.
set -euo pipefail

PRIVE="/srv/coord/private"
REPO_GIT="/home/ubuntu/repos/coord.git"
JOURNAL="$PRIVE/recette/agents-depots.log"
export PATH=/usr/local/bin:/usr/local/go/bin:$PATH

[ "$(id -u)" -eq 0 ] || { echo "[PRIVILEGES] root requis — relancer avec sudo" >&2; exit 1; }
[ $# -eq 1 ] || { echo "usage : coord-agent-deposit <sha40>" >&2; exit 2; }
SHA="$1"
case "$SHA" in
  ????????????????????????????????????????) ;;
  *) echo "[ARG_INVALIDE] sha40 attendu" >&2; exit 2 ;;
esac
case "$SHA" in ''|*[!0-9a-f]*) echo "[ARG_INVALIDE] sha invalide" >&2; exit 2 ;; esac

command -v go >/dev/null 2>&1 || { echo "[BUILD_OUTIL_ABSENT] toolchain go absente" >&2; exit 1; }
git -C "$REPO_GIT" cat-file -e "$SHA^{commit}" 2>/dev/null || { echo "[BUILD_SHA_INTROUVABLE] sha introuvable dans le bare local" >&2; exit 1; }

SHA8=$(printf '%s' "$SHA" | cut -c1-8)
DEST="$PRIVE/agents/$SHA8"
mkdir -p "$DEST"

TRAVAIL=$(mktemp -d /tmp/coord-agent-deposit.XXXXXX)
trap 'rm -rf "$TRAVAIL"' EXIT
git -C "$REPO_GIT" archive "$SHA" go | tar -x -C "$TRAVAIL"
cd "$TRAVAIL/go"

echo "[INFO] vet + tests du package agent ($SHA8)"
go vet ./internal/agent/ ./cmd/coord-agent/ || { echo "[BUILD_TEST_ECHEC] go vet agent" >&2; exit 1; }
go test ./internal/agent/ || { echo "[BUILD_TEST_ECHEC] go test agent" >&2; exit 1; }

echo "[INFO] build reproductible"
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$DEST/coord-agent" ./cmd/coord-agent/ || { echo "[BUILD_TEST_ECHEC] build coord-agent" >&2; exit 1; }
chmod 0755 "$DEST/coord-agent"

EMPREINTE=$(sha256sum "$DEST/coord-agent" | cut -d' ' -f1)
printf '%s %s %s %s\n' "$(date -Is)" "DEPOT" "$SHA8" "$EMPREINTE" > "$DEST/manifeste.txt"
mkdir -p "$PRIVE/recette"
touch "$JOURNAL"
printf '%s %s %s %s\n' "$(date -Is)" "DEPOT_AGENT" "$SHA8" "$EMPREINTE" >> "$JOURNAL"
printf '[INFO] coord-agent déposé : %s/coord-agent\n[INFO] sha256 : %s\n' "$DEST" "$EMPREINTE"
printf '[INFO] mise en service pilote :\n'
printf '[INFO]   sudo install -m 0755 %s/coord-agent /usr/local/bin/coord-agent\n' "$DEST"
printf '[INFO]   sudo bash ops/coord-agent-install.sh <bus> <hub> <facade> <modele> [--binaire /usr/local/bin/coord-agent]\n' 
