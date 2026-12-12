# Rapport M-COORD-A2A-CONSOL-01 — consolidation coord-a2a

**Mission :** M-COORD-A2A-CONSOL-01 (issue #73). **Spec :** `docs/spec-coord-a2a-v1.0.md` (FIGÉE v1.0). **Branche :** `mission/coord-a2a-consol-01`.
**Exécutant :** Vibe Code. **Date :** 11/12/2026.

Copyright © 2026 Denis Bouzon — ORCID https://orcid.org/0009-0007-8894-8902 — SPDX-License-Identifier: AGPL-3.0-only

## 0. Base et préconditions vérifiées

- Base : main `b428657` (la référence `4c9a536` du pilote n'existe pas sur GitHub ; vérifié que `a6ad38e..b428657` ne touche NI `a2a/`, NI `a2a-agent/`, NI `go/internal/a2a/` — seuls `go/go.mod` côté Lang v0.6 côté pilote et du front/ops ont bougé). Les baselines de l'étape 1 sont donc valables.
- Empreintes de référence vérifiées avant déplacement :
  - `go/internal/a2a/adaptateur.go` = `e758d93689fde49352fba6c78a489036f5428258d90962bbc98c3c858928181e` ✓
  - `a2a/rail.go` = `f51ce15b8125fd4d6bfccb741e0f7b26b17db47c78294d1b259f4391bcddfb88` ✓
- Environnement : Go 1.27.2 (toolchain requise 1.27), git, sandbox ; branche reconstituée localement (le bare VPS `~/repos/coord.git` n'est pas joignable depuis le sandbox ; AUCUN push GitHub effectué, conformément aux interdits).

## 1. Inventaire CI (constat)

`.github/workflows/coord-go-ci.yml` ne référençait PAS `a2a-agent` en dur (paths : `go/**`, `schemas/**`, `docs/conformite-v15/**`, workflow, script schemas). Le job couvrait le moteur + le pont (`go`, `race` sur `./internal/a2a/`) mais PAS le module A2A. **Adaptation faite** : ajout de `a2a/**` aux déclencheurs push/PR, job `a2a` (vet/build/test + `-demo-local`), job `invariance-pont` (sha256 épinglé de `go/internal/a2a/adaptateur.go`). Le job couvre désormais le module consolidé ET le moteur ET le pont.

## 2. Déplacement consolidé (commit atomique `3d58cfa`)

- `git mv` purs : `a2a-agent/{socle,runner,mistral,claudecode,agents,cmd}` → `a2a/` (git a reconnu 100 % des renames, 0 ligne modifiée dans les fichiers déplacés hors imports) ; `a2a-agent/{go.mod,go.sum,README.md}` supprimés ; répertoire `a2a-agent/` supprimé (C1).
- Imports : `github.com/dbouzon/osnias-clearing/coord/a2a-agent/` → `.../coord/a2a/` dans tous les fichiers déplacés ; chemins de test du pont moteur (`go/internal/a2a/*_test.go`) mis à jour mécaniquement (`"a2a-agent"` → `"a2a"`).
- `go.mod` unique dans `a2a/` : `go 1.27`, `a2a-go/v2 v2.9.0`, `golang.org/x/sys v0.49.0`, `coordengine v0.0.0` + `replace coordengine => ../go` ; `go.sum` régénéré par `go mod tidy` seul. Diff relu : aucune dépendance ajoutée (x/mod 0.41→0.42 et x/sync 0.23→0.24 = unification MVS avec coordengine, pas d'ajout).
- Procédure fail-fast exécutée : (1) `grep -rn 'a2a-agent'` sur code/CI → 0 référence résiduelle avant build ; (2) `go build ./...` OK module a2a ET moteur ; (3) `go vet ./...` OK des deux côtés.
- **C2** : `go/internal/a2a/adaptateur.go` NON touché, sha256 après déplacement = `e758d93689fde49352fba6c78a489036f5428258d90962bbc98c3c858928181e` ✓ (byte-identique). Note : les deux fichiers de test du pont ont vu leur chaîne de chemin de répertoire mise à jour (`a2a-agent` → `a2a`) — mise à jour mécanique de référence de chemin, aucune sémantique du pont modifiée ; le contrôle mécanique C2 (sha épinglé de `adaptateur.go` + step CI) reste vert.

## 3. Tests R1..R4 (commit `a391bd4`, preuve V-D)

`a2a/regles_imports_test.go` (analyse `go/parser`, sans build) : R1 noyau (racine/socle/runner) jamais `coordengine/*` ; R2 agents (mistral/claudecode/agents/cmd) jamais `coordengine/internal/*` ; R3 le pont `go/internal/a2a` n'importe du module que le paquet racine ; R4 aucun import croisé noyau → agents. **4/4 PASS.**

## 4. CI et README (commit `3843240`)

- Job `a2a` + job `invariance-pont` + chemins `a2a/**` dans `.github/workflows/coord-go-ci.yml` (voir §1).
- `a2a/README.md` consolidé : sections Rail / Socle / Agents, frontière publique, invariants (spec §2), isolation, qualification, cartographie complète agents/CLI (y compris Claude Code), en-tête Copyright/ORCID/AGPL (C7). README racine et `docs/inventaire-connecteurs.md` mis à jour.

## 5. Qualification complète (étape 3 de la spec §5)

| Contrôle | Résultat | Empreinte sha256 de la sortie |
| --- | --- | --- |
| `a2a` : vet + build + `go test ./...` | PASS (racine, agents, claudecode, mistral, runner tous `ok`) | log `949ce28ec93f1a7258314e3886470f106f4e728e27fb69428f84308acdfa19d4` |
| `go` (moteur) : vet + build + `go test ./...` hors `cmd/coord-front` | PASS, 20 paquets `ok`, 0 FAIL | log `aa0b7c4777e7ee230d09a6421358736bc556f03b6e8203cba2f8871a18e6b80f` |
| SEC-01 (V-A) : `sec01_attaque_test.go` + `sec01_pilot_test.go` | 22/22 PASS, 0 FAIL | (comptage `go test -v -run SEC01`) |
| Race detector pont : `go test -race -count=2 ./internal/a2a/` | PASS | — |
| Démo `go run ./cmd/coord-agent -demo-local` | exit 0, `DEMO_OK` | — |
| `vibe-factice` (build + exécution factice) | exit 0 | — |
| `claude-factice` (build + scénarios via batterie claudecode) | PASS (paquet `claudecode` ok, 11 s) | — |
| C2 : sha256 `go/internal/a2a/adaptateur.go` | `e758d936…8181e` ✓ | — |
| Baseline rail : sha256 `a2a/rail.go` | `f51ce15b…fb88` ✓ (identique étape 1) | — |
| Grep final `'a2a-agent'` (code, CI, ops, docs vivants) | 0 référence | — |

## 6. Matrice invariants (spec §2) ⇔ preuves (V-E)

| Invariant §2 | Preuve mécanique exécutée | Empreinte / résultat | Verdict |
| --- | --- | --- | --- |
| 1. Aucun second orchestrateur (SEC-01) | V-A : 22 tests SEC-01 rejoués (attaque + pilote) via le pont byte-identique | 22/22 PASS | VÉRIFIÉ |
| 2. Tâche A2A durable exigée | V-B : `rail_test.go` M1..M6 rejoués | PASS (log a2a `949ce28e…`) | VÉRIFIÉ |
| 3. Résultat persisté, registre 0600, jeton hors registre | V-B : M1..M6 (sécurité registre/jeton) + V-C runner | PASS | VÉRIFIÉ |
| 4. Contrat artefact `{jetons, texte}` | V-B : M1..M6 | PASS | VÉRIFIÉ |
| 5. Loopback uniquement | V-B : M1..M6 + tests socle | PASS | VÉRIFIÉ |
| 6. Jeton distinct, résolution pilote exclusive | V-B : M1..M6 (`ResoudrePilote`) + V-A | PASS | VÉRIFIÉ |
| 7. Liste blanche env, expurgation secrets, codes fermés | V-C : batterie `runner/` (incl. test d'expurgation) | PASS | VÉRIFIÉ |
| 8. Aucune clé API dans le module | grep secrets + revue diff (déplacement pur) | 0 secret | VÉRIFIÉ |
| 9. 0 € (factice/loopback) | Toutes les recettes ci-dessus en mode factice | 0 appel réel | VÉRIFIÉ |
| Architecture R1..R4 (V-D) | `regles_imports_test.go` 4/4 | PASS | VÉRIFIÉ |
| C2 pont byte-identique | sha256 épinglé + step CI `invariance-pont` | `e758d936…` ✓ | VÉRIFIÉ |

**Aucune ligne NON VÉRIFIÉ.**

## 7. Limites et réserves

- **`cmd/coord-front` (moteur) : échec pré-existant hors périmètre.** Le paquet échoue sur main propre (`b428657`) à l'identique (tests e-mail/connexion, ex. `TestEmailValidationSessionEtUsageUnique` — panic index out of range en exécution complète, passe isolément ; `TestEmailFichierSansJetonClair` en échec sur main). Aucun fichier de ce paquet n'est touché par cette mission (`git diff main...HEAD -- go/cmd/coord-front` = 0). Signalé pour le pilote, hors périmètre A2A.
- **Rapports historiques** `docs/rapport-m-coord-llm-03/04/05/llmbridge-01(.en).md` : conservés tels quels (archives des missions passées, le module y est nommé `a2a-agent` à juste titre historiquement). Seuls le brief, la spec et le présent rapport contiennent encore la chaîne `a2a-agent` (exclus par le brief). Décision pilote si purge souhaitée.
- **Branche non poussée** : interdits absolus (pas de push GitHub) respectés ; le bare VPS n'étant pas joignable depuis le sandbox, la branche reste locale à cette session. Tête : `3843240` + rapport (commit suivant).
- **CI non exécutée ici** (GitHub Actions) : le job `invariance-pont` et le job `a2a` sont écrits mais non joués localement ; équivalent local exécuté (sha256 + batteries).

## 8. Commits de la branche

1. `a830e8a` — docs : spec figée v1.0 + brief Vibe Code
2. `3d58cfa` — refactor(a2a) : déplacement atomique pur (git mv) + imports + go.mod consolidé
3. `a391bd4` — test(a2a) : règles R1..R4 (V-D)
4. `3843240` — docs(a2a)+ci : README consolidé, job a2a, step invariance pont
5. (courant) — docs : présent rapport

PR, réception OpenAI ancrée au SHA, fusion et clôture : réservées au pilote.
