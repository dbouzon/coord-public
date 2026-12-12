#!/usr/bin/env bash
# Copyright © 2026 Denis Bouzon
# SPDX-License-Identifier: AGPL-3.0-only
# Batterie et concordance du codec CLRC/6 (lot P7).
set -euo pipefail
cd "$(dirname "$0")"
python3 tests_clrc6.py
python3 recette/clrc6/runner_concordance.py
echo "Batterie et concordance CLRC/6 : OK"