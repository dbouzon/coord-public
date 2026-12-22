
# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
PYTHON ?= python3
MODULE ?= all
PREFIX ?= /usr/local
DESTDIR ?=
ALLOW_SYSTEM_INSTALL ?= 0
export MODULE PREFIX DESTDIR ALLOW_SYSTEM_INSTALL

.PHONY: help catalog status ports doctor build test install
help:
	@echo "make catalog|status|ports|doctor|build|test|install MODULE=all"
	@echo "Installation de recette : make install MODULE=coord-front DESTDIR=/tmp/coord-stage"

catalog status ports doctor build test install:
	$(PYTHON) scripts/coord-pack.py $@
