#!/bin/bash
# coord-front-deposit — dépose le front d'une release depuis le bare local (M-COORD-OPS-01)
# Copyright 2026 Denis Bouzon — ORCID 0009-0007-8894-8902 — SPDX-License-Identifier: AGPL-3.0-only
# Usage : sudo coord-front-deposit <sha> <nom-front>
# Extrait front/ du bare local vers /srv/coord/private/fronts/<sha8>/<nom>/ (idempotent).
set -euo pipefail
PRIVE="/srv/coord/private"
REPO_GIT="/home/ubuntu/repos/coord.git"
[ "$(id -u)" -eq 0 ] || { echo "[PRIVILEGES] root requis — relancer avec sudo" >&2; exit 1; }
[ $# -eq 2 ] || { echo "usage : coord-front-deposit <sha> <nom-front>" >&2; exit 2; }
SHA="$1"; FRONT="$2"
case "$SHA" in ''|*[!0-9a-f]*) echo "[ARG_INVALIDE] sha invalide" >&2; exit 2 ;; esac
case "$FRONT" in ''|*[!a-zA-Z0-9._-]*) echo "[ARG_INVALIDE] nom de front invalide" >&2; exit 2 ;; esac
git -C "$REPO_GIT" cat-file -e "$SHA^{commit}" 2>/dev/null || { echo "[BUILD_SHA_INTROUVABLE] sha introuvable dans le bare local" >&2; exit 1; }
SHA8=$(printf '%s' "$SHA" | cut -c1-8)
DEST="$PRIVE/fronts/$SHA8/$FRONT"
mkdir -p "$DEST"
git -C "$REPO_GIT" archive "$SHA" front | tar -x --strip-components=1 -C "$DEST"
[ -f "$DEST/index.html" ] || { echo "[MANIFESTE_INVALIDE] index.html absent après extraction" >&2; exit 1; }
printf '[INFO] front déposé : %s (%s)\n' "$DEST" "$(date -Is)"
