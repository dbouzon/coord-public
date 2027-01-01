#!/usr/bin/env bash
# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
set -euo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
ROOT=$(git -C "$HERE" rev-parse --show-toplevel)
STAGE=$(mktemp -d)
trap 'rm -rf "$STAGE"' EXIT
mkdir -p "$STAGE/go"
git -C "$ROOT" archive c44a6c18cc8f89179c651ebf61742e1c73b04047 modules/coord-firefox/go | tar -xf - -C "$STAGE/go" --strip-components=3
cp -R "$HERE/overlay/." "$STAGE/"
cp "$HERE/CHANGELOG.md" "$STAGE/CHANGELOG.md"
bash "$STAGE/deploy/pack/build-pack.sh"
mkdir -p "$HERE/dist"
cp "$STAGE/dist/"* "$HERE/dist/"
echo "Archives : $HERE/dist"
