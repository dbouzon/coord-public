# BRIEF VIBE CODE — M-COORD-A2A-CONSOL-01 (coord-a2a)

**Mission :** consolidation des modules Go A2A de COORD en un module unique `coord/a2a/`.
**Issue :** https://github.com/dbouzon/coord/issues/73
**Spec :** `docs/spec-coord-a2a-v1.0.md` (FIGÉE, branche `mission/coord-a2a-consol-01`) — CONTRAT À RESPECTER.
**Base :** main `4c9a536` (vérifiée : aucun changement des modules A2A depuis `a6ad38e`). **Branche :** `mission/coord-a2a-consol-01` (déjà créée, contient la spec figée). Travailler UNIQUEMENT sur cette branche.
**Environnement :** VPS, clone `/home/ubuntu/work/coord`, Go via `/usr/local/bin/go` (toolchain 1.27.4). git disponible. JAMAIS de push GitHub : push vers le bare local `origin` seulement.

## Ce qu'il faut faire (étapes 2 à 4 de la spec §5)

1. **Inventaire CI** : vérifier si `.github/workflows/coord-go-ci.yml` référence `a2a-agent` en dur ; noter le constat dans le rapport.
2. **Déplacement consolidé** (un commit atomique, `git mv` uniquement, jamais de recopie manuelle) :
   - `a2a-agent/socle/` → `a2a/socle/` ; `runner/` → `a2a/runner/` ; `mistral/` → `a2a/mistral/` ; `claudecode/` → `a2a/claudecode/` ; `agents/` → `a2a/agents/` ; `cmd/*` → `a2a/cmd/*`.
   - Fichiers racine `a2a/` (rail.go, factices.go, tests, README) : RESTENT EN PLACE (le chemin d'import du rail est invariant).
   - `go.mod`/`go.sum` : consolidation dans `a2a/go.mod` (go 1.27, deps `a2a-go/v2 v2.9.0`, `golang.org/x/sys`, `coordengine` replace `../go`) ; `go mod tidy` uniquement ; diff relu ; SUPPRIMER `a2a-agent/go.mod` et `a2a-agent/go.sum` avec le répertoire `a2a-agent/` (aucun doublon).
   - Imports : remplacer `github.com/dbouzon/osnias-clearing/coord/a2a-agent/` par `github.com/dbouzon/osnias-clearing/coord/a2a/` dans tous les fichiers déplacés. Procédure fail-fast : (1) `grep -rn 'a2a-agent'` → zéro référence résiduelle AVANT build ; (2) `go build ./...` module + moteur ; (3) `go vet`. Correction à la racine, jamais `sed` aveugle ; en cas d'échec répété, `git revert` du commit de déplacement et repartir propre.
   - `go/internal/a2a/adaptateur.go` : NE PAS TOUCHER (byte-identique attendu, sha256 `e758d93689fde49352fba6c78a489036f5428258d90962bbc98c3c858928181e`).
3. **Tests de non-import R1..R4** (nouveaux, dans `a2a/`) : test qui échoue si un paquet du noyau (racine, socle, runner) importe `coordengine/*` (R1) ; si un paquet agents (mistral, claudecode, agents, cmd) importe `coordengine/internal/*` (R2) ; si le moteur importe autre chose que le noyau du module (R3, vérification du go.mod/import du pont) ; pas d'imports croisés noyau ⇄ agents (R4).
4. **Step CI « invariance pont »** : dans `.github/workflows/coord-go-ci.yml`, un step qui calcule le sha256 de `go/internal/a2a/adaptateur.go` et le compare à `e758d93689fde49352fba6c78a489036f5428258d90962bbc98c3c858928181e` (échec CI si écart).
5. **README consolidé** `a2a/README.md` : fusion des deux README actuels, sections Rail / Socle / Agents, frontière publique, invariants (spec §2), isolation, qualification, cartographie complète agents/CLI (y compris Claude Code), en-tête Copyright © 2026 Denis Bouzon — ORCID https://orcid.org/0009-0007-8894-8902 — SPDX AGPL-3.0-only.
6. **Qualification** (tout rejouer, consigner les empreintes sha256) :
   - `cd a2a && go vet ./... && go build ./... && go test ./...` (recettes M1..M6 inchangées)
   - `cd go && go vet ./... && go build ./... && go test ./...` (moteur, y compris `internal/a2a` et tests SEC-01 `sec01_attaque_test.go` / `sec01_pilot_test.go` = preuve V-A)
   - Démos : `go run ./cmd/coord-agent -demo-local` (dans `a2a/cmd`), vibe-factice, claude-factice : exit 0.
   - `sha256sum go/internal/a2a/adaptateur.go` = empreinte de référence (C2).
   - Empreintes byte-identiques à l'étape 1 pour les recettes rejouées.
7. **Matrice invariants ⇔ preuves (V-E)** : dresser le tableau §2 ⇔ V-A..V-D avec, pour chaque ligne, le test exécuté et son empreinte ; toute ligne sans preuve = NON VÉRIFIÉ = échec. À livrer dans le rapport.
8. **Rapport** : `docs/rapport-m-coord-a2a-consol-01.md` (constats CI, déplacement, qualification avec empreintes, matrice V-E, limites/réserves). Conventions : messages de commit impératifs courts, une tâche par commit.

## Interdits absolus

- AUCUNE modification de sémantique (rail, agents, moteur) : déplacement pur + imports + tests ajoutés + README + CI.
- AUCUN appel réseau réel facturable : tout en mode factice/loopback, 0 €.
- AUCUNE clé/secret dans le repo. Aucune exposition réseau. MCP inchangé. Protocole COORD (N-01..N-20) inchangé.
- PAS de fusion dans main, PAS de push GitHub : fusion et clôture réservées au pilote.

## Fin de mission attendue

Branche poussée sur le bare, tête notée dans le rapport ; qualification verte complète avec empreintes ; matrice V-E sans NON VÉRIFIÉ ; grep final `'a2a-agent'` = 0 référence (hors historique git et présent rapport/brief). La PR et la réception OpenAI seront pilotées ensuite par Mistral avec le pilote.
