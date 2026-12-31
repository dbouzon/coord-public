#!/bin/sh
# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
# Lanceur coord-vscode — fonctionne depuis n'importe quel répertoire ;
# exit != 0 si un test échoue.
set -e
cd "$(dirname "$0")"
python3 test_coord_vscode.py
