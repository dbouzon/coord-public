<!--
Copyright © 2026 Denis Bouzon | ORCID https://orcid.org/0009-0007-8894-8902 | SPDX-License-Identifier: AGPL-3.0-only
-->

# Matrice R3 — chemins codés en dur (recensement lot 1, v2)

Mission M-COORD-ARCHI-DEPOT-01 (issue #241). Base : main `5286b07`. Recensement exhaustif des lanceurs et workflows (une ligne par script `.sh` hors `go/` et `coord-lang/v0.7/`, et par workflow `.yml`, conformément à `git ls-tree`), avec références et adaptation prévue aux lots de déplacement. Couverture contrôlée par `controle-couverture.py` (sortie : `controle-couverture-sortie.txt`).

## 1. Lanceurs racine (9)

| Chemin exact | Références | Adaptation prévue |
|---|---|---|
| `run.sh` | `tests_coord06.py`, `tests_coord06_v11.py` | aucune (D5 : inchangé) |
| `run_v12.sh` | `tests_coord06_v12.py` | aucune |
| `run_v13.sh` | `tests_coord06_v13.py` | aucune |
| `run_v14.sh` | `tests_coord06_v14.py` | aucune |
| `run_v15.sh` | `tests_coord06_v15.py` | aucune |
| `run_robustness.sh` | `tests_coord06_robustness.py` | aucune |
| `run_clrc6.sh` | `tests_clrc6.py`, `recette/clrc6/runner_concordance.py` | suivre recette/ si déplacé |
| `run_demo_v15.sh` | `demo/demo_v15.py` | suivre demo/ si déplacé |
| `qualification-annuaire.sh` | `go/internal/spike/annuairebanc/mesures` (JOURNAL), `go/internal/{annuaire,coordlang,coordrail,manager,spike/annuairebanc}` (gofmt, vet, test, race), `go build ./...` | aucune (module Go inchangé, R2) ; JOURNAL relatif à la racine |

## 2. Scripts imbriqués (16)

| Chemin exact | Références | Adaptation prévue |
|---|---|---|
| `coord-lang/v0.8/coord-lang-python/qualification.sh` | `go/internal/spike/langpythonmem` (tests Go croisés), répertoire courant | suit protocols/coord-lang/python/ au déplacement : adapter le chemin relatif vers go/ |
| `spikes/net-tcc-python-01/qualifier.sh` | `../../go`, `./internal/coordrail`, `./internal/spike/nettccpy` (depuis go/), vecteurs VEC | suivre spikes/ si déplacé : adapter la profondeur vers go/ |
| `tools/livrer.sh` | `coord.anhydra.fr/api/sante`, `coord.anhydra.fr/js/ecrans/mission.js`, `/srv/coord/private/fronts` | exploitation : suivre ops/ (procédures existantes) |
| `tools/recette.sh` | `../go`, `./cmd/coord-front` | suivre ops/ : adapter le chemin relatif vers go/ |
| `ops/coord-agent-deposit.sh` | `/srv/coord/private`, fronts | procédures existantes : inchangé (R8) |
| `ops/coord-agent-install.sh` | `/srv/coord/private` | inchangé |
| `ops/coord-deploy.sh` | `./cmd/coord-front`, fronts, `8090/api/sante` | inchangé (déploiement lit le bare local uniquement) |
| `ops/coord-front-deposit.sh` | `home/ubuntu/repos/coord.git`, `/srv/coord/private/fronts` | inchangé |
| `ops/coord-nettoyage.sh` | nettoyage VPS | inchangé |
| `front/outils/creer-compte.sh` | `./cmd/coord-front`, `./cmd/coord-maieutique` (depuis go/), `../front`, ports 8787/8788 | suivre interfaces/web/ : adapter chemins relatifs vers go/ |
| `recette/annuaire-etape-b/recette-annuaire-etape-b.sh` | `../coord-rail`, `./internal/{annuaire,coordlang,coordnet,coordrail}` (depuis go/), `-vibe/coder-annuaire-58fb3c` | dépendance croisée recette ↔ coord-rail : adapter si l'un des deux bouge |
| `recette/flow01/recette-flow01.sh` | `./cmd/harnais-flow01` (go/), `go-toolchain`, FACTLOG | adapter chemin vers go/ |
| `recette/mvps01/recette-mvps01.sh` | `MV/bin/coord-mission`, `MV/bin/harnais-mvps01` (binaires go build) | adapter les chemins de build |
| `recette/oa81/essai-reel-oa81.sh` | idem recette oa81 | idem |
| `recette/oa81/recette-oa81.sh` | `MV/bin/coord-mission`, `harnais-mvps01` | idem |
| `recette/oa81/recette-vault-oa81.sh` | voûte monétaire, binaires go | idem |

## 3. Workflows GitHub Actions (5)

| Chemin exact | Références | Adaptation prévue |
|---|---|---|
| `.github/workflows/ci.yml` | `run*.sh` (8), `coord-rail/coord_rail11.py`, `PYTHONPATH=coord-rail:preuves` + `coord_rail11_stack.batterie`, `go/`, `go/internal/pivot/schemas/manifeste.json`, `recette/clrc6/valider_schemas.py`, `docs/conformite-v15`, `SHA256SUMS-binaires`, `coord-lang/v0.7` | mettre à jour déclencheurs et chemins au déplacement de coord-rail/ et preuves/ (pile TCC exige les deux au même niveau) |
| `.github/workflows/coord-go-ci.yml` | filtres `go/**`, `coord-lang/**`, `coord-connect/**`, `coord-commun/**`, `a2a/**`, `schemas/**`, `docs/conformite-v15/**`, `.github/scripts/coord-validate-schemas.py` ; `../docs/conformite-v15` (vector-runner) | réviser filtres et chemins relatifs au déplacement de schemas/ et coord-lang/ |
| `.github/workflows/coord-manager.yml` | `go/cmd/coord-manager/**` (node --check, vet, test -race, build) | inchangé (R2) |
| `.github/workflows/coord-plugin-firefoxe.yml` | chemins du plugin Firefox | suivre interfaces/firefox/ |
| `.github/workflows/generate-assets.yml` | assets | suivre assets/ |

## 4. Dépendances Python des lanceurs (complément, hors périmètre du contrôle .sh)

- `tests_coord06*.py` (7), `tests_clrc6.py`, `demo/demo_v15.py` : importent uniquement les modules racine `coord06*.py`, `clrc6.py` via sys.path racine. Aucune dépendance vers les répertoires de protocole.
- `docs/conformite-v15/runner_conformite.py` : `import coord06_v15` via sys.path à 3 niveaux au-dessus (profondeur fixe).
- `recette/clrc6/runner_concordance.py` : racine via RACINE à 3 niveaux au-dessus.
- `preuves/coord_rail11_stack/` : module importé par ci.yml via `PYTHONPATH=coord-rail:preuves` — couplage coord-rail/ + preuves/ au même niveau.
- `.github/scripts/coord-validate-schemas.py` : validateur de schémas (filtré par coord-go-ci.yml).
- `qualification-annuaire.log` : journal de sortie de qualification-annuaire.sh (racine).

## 5. Sortie R3 (conclusion)

Aucun chemin n'entrave le lot 1 (documentaire). Pour les lots de déplacement : (a) pile TCC = coord-rail/ + preuves/ côte à côte jusqu'à adaptation de ci.yml ; (b) deux runners à profondeur de répertoire fixe ; (c) recette/annuaire-etape-b dépend de ../coord-rail ; (d) filtres paths des workflows à suivre ; (e) qualification-annuaire.sh entièrement interne au module Go (aucune adaptation tant que R2 tient).
