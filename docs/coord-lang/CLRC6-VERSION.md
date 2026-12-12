# Coord Lang — version CLRC/6 (gel v1.0, lots P1–P9)

Archivage de la version Coord Lang CLRC/6 dans le repo privé, sur décision du pilote (12/12/2026).

> **GEL V1.0 PRONONCÉ PAR LE PILOTE le 12/12/2026** — Coord Lang CLRC/6 est figé en v1.0 sur main de dbouzon/coord-public au commit `9450a85` (PR #9, #10, #11 fusionnées ; job CI `clrc6` vert au run #44 ; recette VPS complète PASS). Toute évolution ultérieure passe par un nouveau numéro de version et une nouvelle mission sous gouvernance du pilote.

## Contenu (`go/internal/clrc6/`)
- **P1** : `opcode.go`, `frame.go` — opcodes fermés et trames.
- **P2** : `envelope.go`, `payload.go`, `rejets.go` — enveloppe, charge utile, registre des rejets ; correctifs de revue fusionnés.
- **P3** : `hub.go`, `phases.go`, `audit.go` — hub, machine à états des phases, journal d'audit à chaîne de hachage.
- **P4** : `vault.go` — voûte monétaire fail-closed (scopes call/mission/session, politique `coord-default-v1`, grants idempotents, dérogation écrite pour montant nul).
- **P5** : `session_local.go`, `peercred_linux.go`, `peercred_autre.go` — profil local sur socket Unix, SO_PEERCRED à la connexion, listes d'autorisation UID/GID (vides = personne).
- **P6** : `sidecar.go`, `session_distant.go` — résolution des placeholders, profil distant TLS 1.3 mutuel (HMAC par participant, séquence q, déduplication (i, q), temps constant).
- **P7** : `clrc6.py`, `tests_clrc6.py`, `recette/clrc6/vecteurs_codec.json` (72 vecteurs), `recette/clrc6/runner_concordance.py`, `run_clrc6.sh` — codec Python miroir strict et concordance Go⇄Python 72/72.
- **P8** : `gel_test.go` — test de gel complet : rejou flow01/mvps01/oa81 sur le codec v6, sessions locale et distante concurrentes dans la même mission.
- **P8b (correction A_CORRIGER)** : `TraiteurDistant` reçoit l'opcode réel de la trame ; `deduireOpcode` supprimé ; deux vecteurs de mismatch E_OPCODE (local et distant) ; `session_distant_test.go`, `sidecar*.go`, `vecteurs_test.go` alignés (finaux de ligne restaurés).
- **P9** : schémas JSON 2020-12 (`recette/clrc6/schemas/` : enveloppes locale/distante + payloads par opcode en miroir exact de `payload.go`), validateur `recette/clrc6/valider_schemas.py`, job CI `clrc6` (`run_clrc6.sh` + schémas), rapport de conformité `docs/coord-lang/CLRC6-P9-RAPPORT-CONFORMITE.md`.
- Batteries de tests correspondantes (P5 sous build tag `linux`).

## État
- Fusionné dans `main` de dbouzon/coord-public : P1 `8636eea`, P2 `ea3d675`, P3 `c2c4ec6`, P4 `61f437c`, P5 `07889f4`, P6 `b15d879`, P7 `5692062`, P8 `3bf6dbf` (PR #9), P8b `4084ff6` (PR #10), **P9 `9450a85` (PR #11)**.
- Réception P8 : verdict **A_CORRIGER** (comment 7658498134), correction livrée et fusionnée (PR #10). Recette VPS sur main `9450a85` : gofmt/vet propres, `go test -race` PASS, concordance 72/72, schémas 2020-12 conformes.
- Décision de gel v1.0 : **PRONONCÉE par le pilote le 12/12/2026** (recommandation du rapport P9 acceptée ; conditions vérifiées : PR #10 et #11 fusionnées, job `clrc6` vert sur main au run #44).
- Mission de référence : issue dbouzon/coord#97 (M-COORD-LANG-GEL-01).

## Rapports
- `docs/coord-lang/CLRC6-P5-REPORT.md` — lot P5 (profil local).
- `docs/coord-lang/CLRC6-P6-REPORT.md` — lot P6 (sidecar + profil distant).
- `docs/coord-lang/CLRC6-P7-REPORT.md` — lot P7 (codec Python + concordance).
- `docs/coord-lang/CLRC6-P8-REPORT.md` — lot P8 (test de gel complet) et sa correction A_CORRIGER.
- `docs/coord-lang/CLRC6-P9-RAPPORT-CONFORMITE.md` — rapport de conformité pour la décision de gel (copie de référence ; l'original vit dans coord-public `docs/coord-lang/`).

## Note de conception
La voûte est volontairement self-contained dans `internal/clrc6` (aucune dépendance à `internal/budget`) ; le branchement à `budget.ReserverCentimes` se fera à l'intégration. `RoleHub` (`"hub"`) est le rôle technique d'audit du hub, jamais un rôle de mission. Le profil local hors Linux refuse tout pair (fail-closed). Le codec Go reste autoritaire ; les schémas JSON 2020-12 servent de contrat lisible et de vecteur de conformité, jamais de source de vérité d'exécution.

Ce dépôt est une copie de référence ; l'historique de développement complet vit dans coord-public (fusionné) et sur le VPS.
