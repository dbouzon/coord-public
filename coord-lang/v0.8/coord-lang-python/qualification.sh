#!/usr/bin/env bash
# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
set -euo pipefail
racine="$(git -C "$(dirname "$0")" rev-parse --show-toplevel)"
cd "$racine"
printf 'SHA %s\n' "$(git rev-parse HEAD)"
python3 --version
python3 -m unittest discover -s coord-lang/v0.8/coord-lang-python -p 'test_*.py' -v
cd go
go version
go test -count=1 -timeout 10m ./internal/spike/langpythonmem
go test -race -count=1 -timeout 10m ./internal/spike/langpythonmem
