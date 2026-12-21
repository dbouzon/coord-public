# Proposition de rangement — M-COORD-RANGEMENT-PUBLIC-01 — 2026-12-21

**Mission :** dbouzon/coord#222. **Départ mesuré :** `dbouzon/coord-public` main @ `33c5bdf5ee90ce58fcc439c0e47e3427dd64c326` (PR #80 incluse, bare VPS resynchronisé avant mesure). **Privé :** `dbouzon/coord` main @ `14da348`. Verdict OpenAI : PLAN_ACCEPTE_AVEC_CORRECTIONS (commentaire 7906273578).

## 1. Inventaire mesuré (clone propre)

| Mesure | Valeur |
|---|---|
| Fichiers suivis | 1 552 |
| Poids du HEAD | 27,2 Mo |
| Binaires non textuels | 163 (images, icônes, PDF, 1 ELF) |
| Groupes d'empreintes sha256 en doublon | 167 |
| Liens relatifs vérifiés (md + html) | 406 |
| Liens relatifs cassés | 20, tous préexistants (§5) |

## 2. Classification

| Classe | Éléments | Décision proposée |
|---|---|---|
| Binaire généré | `tests-import/consommateur/coord-consommateur` (11 881 898 o, ELF x86-64, sha256 `67adeeffb8a4a28c05583f0d192353064dcf5ecdefd313271bc36bd39f0bb696`) | **Retrait du HEAD proposé** (§3, P1) |
| Référence active — favicons | `assets/favicons/` (servi par le FileServer, référencé par `index.html` racine, `front/index.html`, workflow `generate-assets.yml`, `assets/README.md`) **et** `front/assets/favicons/` (référencé par `front/index.html` servi depuis `front/`) | **Conservation des deux** — aucun n'est un doublon inutilisé, chacun correspond à un mode de service distinct |
| Référence active — docs « dupliquées » | `docs/rapport-stress-ab-v06.md` (référencé par `LIMITATIONS.md`, `docs/CONFORMITE-A2A.md`, release notes v0.6), `docs/guide-branchement-app.md`, `docs/coord-lang-v0.6/0.7.md` | **Conservation** — chaque copie supplémentaire vit dans une publication de version figée |
| Publications versionnées | `coord-lang/v0.5.5…v0.8` + `archive/`, `coord-core/v1.5`, `coord-connect/v0.6`, `coord-a2a/v1.1.0-raccord`, `coord-commun/v0.1…v0.3` | **Conservation** (archives historiques, hors périmètre confirmé) |
| Jumeaux `a2a/` vs `coord-a2a/` | contenu identique sur la partie commune | Hors périmètre, instruction séparée |
| Images front | 5 decks PDF (2,5 Mo), `og-image.png`, logos SVG/JPG | **Conservation** (références actives du site) |

## 3. Retrait proposé au pilote (P1)

| Élément | Justification |
|---|---|
| `tests-import/consommateur/coord-consommateur` | Exécutable ELF régénérable (sources `main.go`, `go.mod`, `go.sum` suivis à côté). **Reconstruction testée** sur le VPS : `cd tests-import/consommateur && go build -o /tmp/cc-rebuild .` → OK, ELF 11 871 304 o. **Références :** zéro usage hors `tests-import/` (grep exhaustif md/yml/sh/py/html/json, workflows inclus). Gain : −11,9 Mo sur le HEAD (−44 %), sans effet sur l'historique Git. Retrait du HEAD uniquement, aucune réécriture. |

**Aucun autre retrait proposé** : l'analyse des références a invalidé les pistes initiales P2 (favicons) et P3 (docs) — chaque copie est référencée ou fait partie d'une version figée. Les retirer casserait des liens ou amputerait des archives.

## 4. Compatibilité vérifiée

- `index.html` (racine) et `front/index.html` : liens favicons/`/assets` vérifiés — intacts (aucun changement de fichier effectué dans cette PR).
- Workflows `.github/` : aucun ne référence `tests-import/` ; `generate-assets.yml` fonctionne sur `assets/favicons/generate.py` (intact).
- README FR (`README.md`) et EN (`README.en.md`) : liens principaux vérifiés ; aucun ne référence le binaire ni `tests-import/`.
- Imports et scripts : `go.mod`/`go.sum` de `tests-import/consommateur` restent suivis ; le binaire n'est ni importé ni invoqué par un script.

## 5. Liens relatifs cassés préexistants (constat, hors périmètre)

Vérification exhaustive : 406 liens relatifs parcourus, **20 cassés, tous préexistants** au SHA de départ (aucun ajouté par cette proposition). Extrait : `coord-a2a/LICENCE.md → ../../LICENSE`, `coord-connect/LICENCE.md → ../../LICENSE(-COMMERCIALE).md`, `coord-lang/README(.en).md → docs/coord-lang/CLRC6-VERSION.md`, `coord-connect/archive/v0.5/README.md → ../../docs/…`, `docs/revue-licence.md → LICENSE`, `coord-bridge/v1.0/README.md → v1.0/`, `coord-lang/archive/README-index.md → v0.7/`. Liste complète disponible sur demande ; correction possible en mission séparée.

## 6. Conduite

Cette PR est une **revue sans fusion** : elle n'effectue **aucune suppression**. Le retrait P1 sera exécuté uniquement sur décision explicite du pilote, après quoi la reconstruction documentée au §3 sert de preuve de réversibilité. Historique Git préservé, tout déplacement éventuel via `git mv`.
