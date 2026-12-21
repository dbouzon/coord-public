#!/usr/bin/env bash
# Banc M-COORD-CI-ANNUAIRE-BANC-01 (#218) : qualification du banc Annuaire
# sur le VPS. Modes :
#   ./qualification-annuaire.sh                  -> unitaires + scénarios + non-régression
#   ./qualification-annuaire.sh --charge        -> ajoute le spike de charge (BANC_ANNUAIRE_EXE=1)
#   ./qualification-annuaire.sh --panne-injectee -> selftest : le test de panne POSITIF doit RÉUSSIR
# Journal complet (tee), RC fiable (set -euo pipefail), un banc à la fois.
# Les scénarios obligatoires doivent tous PASSER (vérifiés un par un) ; seuls
# les deux tests gated (charge, panne) peuvent rester SKIP hors de leur mode.
# Copyright © 2026 Denis Bouzon — SPDX-License-Identifier: AGPL-3.0-only

set -euo pipefail

cd "$(dirname "$0")"
RAPPORT="$(pwd)/qualification-annuaire.log"
JOURNAL="$(pwd)/go/internal/spike/annuairebanc/mesures"
mkdir -p "$JOURNAL"

# Scénarios obligatoires : chacun doit apparaître en "--- PASS:".
OBLIGATOIRES=(
  "TestBancLangCycleComplet"
  "TestBancRailCycleComplet"
  "TestBancRailCorrélationRéponse"
  "TestBancÉquivalenceDécisions"
  "TestBancNégatifsRefusEtEffet"
  "TestBancNégatifsFiltrage"
  "TestBancCNETv3RefuséSansActivation"
  "TestBancExpirationBailHorlogeContrôlée"
  "TestBancManagerDécodageStrict"
  "TestBancManagerAssemblageFilaire"
  "TestBancMissionValidation"
  "TestBancEnveloppeRéponseInvalide"
)

{
  echo "=== qualification-annuaire $(date -u +%FT%TZ) mode=$* ==="
  go version

  echo "--- gofmt (fichiers touchés)"
  TEST_GOFMT="$(gofmt -l go/internal/spike/annuairebanc go/internal/annuaire go/internal/coordlang go/internal/coordrail go/internal/manager)"
  if [ -n "$TEST_GOFMT" ]; then
    echo "gofmt : fichiers non formatés : $TEST_GOFMT"
    exit 1
  fi
  echo "gofmt OK"

  echo "--- go vet"
  ( cd go && go vet ./internal/spike/annuairebanc ./internal/annuaire ./internal/coordlang ./internal/coordrail ./internal/manager/... )
  echo "vet OK"

  echo "--- build"
  ( cd go && go build ./... )
  echo "build OK"

  echo "--- tests banc (chaque scénario obligatoire doit PASSER)"
  JOURNAL_BANC="$(mktemp)"
  ( cd go && go test -count=1 -timeout 300s -v ./internal/spike/annuairebanc | tee "$JOURNAL_BANC" )
  for t in "${OBLIGATOIRES[@]}"; do
    if ! grep -q -- "--- PASS: ${t} " "$JOURNAL_BANC"; then
      echo "ÉCHEC : test obligatoire non passé : $t"
      exit 1
    fi
  done
  echo "scénarios obligatoires : ${#OBLIGATOIRES[@]}/${#OBLIGATOIRES[@]} PASS"
  echo "--- SKIP déclarés (uniquement les deux tests gated)"
  grep -- "--- SKIP" "$JOURNAL_BANC" | grep -vE "TestBancChargeAnnuaire|TestBancPanneInjectée" && {
    echo "ÉCHEC : SKIP inattendu parmi les tests obligatoires"
    exit 1
  } || true
  grep -c -- "--- SKIP" "$JOURNAL_BANC" || true

  echo "--- non-régression (paquets concernés)"
  ( cd go && go test -count=1 -timeout 600s ./internal/annuaire ./internal/coordlang ./internal/coordrail ./internal/manager/... )
  echo "non-régression OK"

  echo "--- course : détection de courses (banc + paquets concernés)"
  ( cd go && go test -race -count=1 -timeout 600s ./internal/spike/annuairebanc ./internal/annuaire ./internal/coordrail )
  echo "race OK"

  if [ "${1:-}" = "--charge" ]; then
    echo "--- spike de charge (BANC_ANNUAIRE_EXE=1, un banc à la fois, PASS nominatif)"
    JOURNAL_CHARGE="$(mktemp)"
    ( cd go && BANC_ANNUAIRE_EXE=1 go test -count=1 -run '^TestBancChargeAnnuaire$' -timeout 900s -v ./internal/spike/annuairebanc | tee "$JOURNAL_CHARGE" )
    if ! grep -q -- "--- PASS: TestBancChargeAnnuaire " "$JOURNAL_CHARGE"; then
      echo "ÉCHEC : PASS nominatif de TestBancChargeAnnuaire absent (SKIP ou non exécuté)"
      exit 1
    fi
    echo "charge OK (PASS nominatif vérifié) ; brut dans $JOURNAL/charge-annuaire.jsonl"
  fi

  if [ "${1:-}" = "--panne-injectee" ]; then
    echo "--- selftest panne injectée : le test POSITIF doit RÉUSSIR (PASS nominatif)"
    JOURNAL_PANNE="$(mktemp)"
    ( cd go && BANC_ANNUAIRE_PANNE=1 go test -count=1 -run '^TestBancPanneInjectée$' -timeout 60s -v ./internal/spike/annuairebanc | tee "$JOURNAL_PANNE" )
    if ! grep -q -- "--- PASS: TestBancPanneInjectée " "$JOURNAL_PANNE"; then
      echo "ÉCHEC : PASS nominatif de TestBancPanneInjectée absent (SKIP ou non exécuté)"
      exit 1
    fi
    echo "selftest OK : panne injectée, fail-closed prouvé (PASS nominatif vérifié)"
  fi

  echo "=== qualification terminée $(date -u +%FT%TZ) ==="
} 2>&1 | tee "$RAPPORT"
echo "journal : $RAPPORT"
