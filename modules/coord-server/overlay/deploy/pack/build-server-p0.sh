#!/bin/bash
# build-server-p0.sh — construit les archives plug & play du binaire unique
# COORD Server P0 (SPEC-COORD-SERVER-P0 v2.0, issue #308).
# Copyright 2026 Denis Bouzon — ORCID 0009-0000-8894-8902 — SPDX-License-Identifier: AGPL-3.0-only
#
# Usage : bash deploy/pack/build-server-p0.sh
# Sortie : dist-p0/coord-server-linux-amd64.tar.gz
#          dist-p0/coord-server-windows-amd64.zip
#          dist-p0/SHA256SUMS
# Chaque archive contient exclusivement : le binaire, README-DEMARRAGE.md,
# README-START.md et LICENSE. Aucun secret embarque.

set -euo pipefail
cd "$(dirname "$0")/../.."

SHA=8f636be23901da8b0364c5d42d22d59d52052d51
VERSION=$SHA
DIST="dist-p0"
STAGE=$(mktemp -d)
trap 'rm -rf "$STAGE"' EXIT

mkdir -p "$DIST"
rm -f "$DIST"/coord-server-*.tar.gz "$DIST"/coord-server-*.zip "$DIST"/SHA256SUMS

echo "=== build COORD Server P0 ($VERSION / $SHA) ==="

LDFLAGS="-X main.version=$VERSION -X coordengine/internal/managerapp.Version=$VERSION"

(cd go && GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$LDFLAGS" -o "$STAGE/coord-server" ./cmd/coord-server)
(cd go && GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "$LDFLAGS" -o "$STAGE/coord-server.exe" ./cmd/coord-server)

L="$STAGE/linux"
mkdir -p "$L"
cp "$STAGE/coord-server" "$L/coord-server"
cp deploy/pack/README-DEMARRAGE.md "$L/"
cp deploy/pack/README-START.md "$L/"
cp LICENSE "$L/LICENSE"
tar -czf "$DIST/coord-server-linux-amd64.tar.gz" -C "$STAGE" linux

W="$STAGE/windows"
mkdir -p "$W"
cp "$STAGE/coord-server.exe" "$W/coord-server.exe"
cp deploy/pack/README-DEMARRAGE.md "$W/README-DEMARRAGE.md"
cp deploy/pack/README-START.md "$W/README-START.md"
cp LICENSE "$W/LICENSE"
( cd "$STAGE" && zip -qr "$OLDPWD/$DIST/coord-server-windows-amd64.zip" windows )

cd "$DIST"
sha256sum coord-server-linux-amd64.tar.gz coord-server-windows-amd64.zip > SHA256SUMS
sha256sum --quiet -c SHA256SUMS
echo "=== pack P0 pret : $DIST (version $VERSION, SHA $SHA) ==="
ls -la
