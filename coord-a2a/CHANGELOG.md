# Changelog — coord-a2a

Copyright © 2026 Denis Bouzon — ORCID https://orcid.org/0009-0007-8894-8902 — SPDX-License-Identifier: AGPL-3.0-only

*[Version anglaise](README.en.md) · [Licence](LICENCE.md)*

## v1.1.1 — 18/12/2026 : positionnement en version courante du serveur agent A2A

Décision du pilote : **coord-a2a est la nouvelle version officielle du serveur agent A2A de COORD**. Le répertoire `a2a/` à la racine du dépôt devient une **old release** (archivée, conservée pour mémoire et non-régression CI) ; ce module autonome en est le successeur.

### Ajouté
- Documentation du module : `README.en.md`, navigation FR ⇄ EN, `LICENCE.md` (AGPL-3.0 + option commerciale, contact projet), présent `CHANGELOG.md`.
- CI : job dédié `coord-a2a-v110` dans `coord-go-ci.yml` (vet, build, tests, démonstration locale).

### Héritage assumé
- Le **mode REEL Gemini** (`gemini_reel.go`, mission M-COORD-A2A-GEMINI-01, issue #77) vit uniquement dans l'old release `a2a/` : il dépend du connecteur moteur (`coordengine` via `connecteursapi`), ce qui est incompatible avec l'autonomie de ce module (aucune dépendance au moteur). Portage éventuel = mission dédiée, décision pilote.
- L'adoption du verrou `VerrouillerFichier` de coord-commun v0.3.2 (M-COORD-COMMUN-01, qualification J5) est native à ce module ; l'old release conserve l'ancien verrou local.

### Qualification
- REEL sur VPS (Go 1.27.5) : `go vet` OK, `go build` OK, 8 paquets de tests OK, démonstration locale `coord-agent -demo-local` OK (cycle factice complet, 0 EUR, aucune clé, aucun réseau fournisseur).

## v1.1.0-raccord — 15/12/2026 : raccord durci

Rail A2A durci (SPEC-COORD-A2A-RACCORD-01 v0.6, arbitrages pilote). Détails : [RELEASE-NOTES-v1.1-raccord.md](RELEASE-NOTES-v1.1-raccord.md). Adoption ultérieure du verrou coord-commun v0.3.2 (commit e63ddc9, qualification J5).

## v1.0 — 11/12/2026 : extraction autonome

Module autonome consolidé (rail + socle + agents), extrait du monorepo, publié dans `dbouzon/coord-public` sous `coord-a2a/`. Détails : [RELEASE-NOTES-v1.0.md](RELEASE-NOTES-v1.0.md).
