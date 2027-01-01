#!/bin/bash
# build-pack.sh — construit les archives du pack COORD Server autonome (M-COORD-SERVER-01).
# Copyright 2026 Denis Bouzon — ORCID 0009-0000-8894-8902 — SPDX-License-Identifier: AGPL-3.0-only
#
# Usage : deploy/pack/build-pack.sh
# Sortie : dist/coord-server-<sha>-linux-amd64.tar.gz,
#          dist/coord-server-<sha>-windows-amd64.zip,
#          dist/SHA256SUMS
# Aucun secret embarqué : configuration initiale sans clés, licences AGPL-3.0 + commerciale.

set -euo pipefail
cd "$(dirname "$0")/../.."

SHA=a7244e6
DIST="dist"
STAGE=$(mktemp -d)
trap 'rm -rf "$STAGE"' EXIT

mkdir -p "$DIST"
rm -f "$DIST"/coord-server-"$SHA"-*.tar.gz "$DIST"/coord-server-"$SHA"-*.zip "$DIST"/SHA256SUMS

echo "=== build pack COORD Server ($SHA) ==="

cd go
go build -o "$STAGE/coord-manager-linux-amd64" ./cmd/coord-manager
GOOS=windows GOARCH=amd64 go build -o "$STAGE/coord-manager-windows-amd64.exe" ./cmd/coord-manager
GOOS=windows GOARCH=amd64 go build -o "$STAGE/coord-service.exe" ./cmd/coord-service-windows
cd ..

# --- Linux : tar.gz + unité systemd ---
L="$STAGE/linux"
mkdir -p "$L/bin" "$L/systemd" "$L/config" "$L/docs" "$L/licenses"
cp "$STAGE/coord-manager-linux-amd64" "$L/bin/coord-manager"
cp deploy/pack/coord-manager.service "$L/systemd/"
cp docs/catalogue/api.json "$L/config/api.json"
cp deploy/pack/config.init.json "$L/config/config.init.json"
cp deploy/pack/README-pack.md deploy/pack/README-pack.en.md CHANGELOG.md "$L/docs/"
cp LICENSE "$L/licenses/LICENSE-AGPL-3.0"
cp LICENSE-COMMERCIALE.md "$L/licenses/LICENSE-COMMERCIALE.md"
tar -czf "$DIST/coord-server-$SHA-linux-amd64.tar.gz" -C "$STAGE" linux

# --- Windows : zip + installateur PowerShell + service ---
W="$STAGE/windows"
mkdir -p "$W/bin" "$W/config" "$W/docs" "$W/licenses"
cp "$STAGE/coord-manager-windows-amd64.exe" "$W/bin/coord-manager.exe"
cp "$STAGE/coord-service.exe" "$W/bin/coord-service.exe"
cp deploy/pack/config.init.json "$W/config/config.init.json"
cp deploy/pack/install.ps1 "$W/"
cp docs/catalogue/api.json "$W/config/api.json"
cp deploy/pack/README-pack.md deploy/pack/README-pack.en.md CHANGELOG.md "$W/docs/"
cp LICENSE "$W/licenses/LICENSE-AGPL-3.0"
cp LICENSE-COMMERCIALE.md "$W/licenses/LICENSE-COMMERCIALE.md"
( cd "$STAGE" && zip -qr "$OLDPWD/$DIST/coord-server-$SHA-windows-amd64.zip" windows )

cd "$DIST"
sha256sum coord-server-"$SHA"-linux-amd64.tar.gz coord-server-"$SHA"-windows-amd64.zip > SHA256SUMS
sha256sum --quiet -c SHA256SUMS
echo "=== pack prêt : $DIST (SHA $SHA) ==="
ls -la
