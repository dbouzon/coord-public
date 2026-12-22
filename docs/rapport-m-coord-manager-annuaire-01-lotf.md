<!--
Copyright Â© 2026 Denis Bouzon | ORCID https://orcid.org/0009-0007-8894-8902 | SPDX-License-Identifier: AGPL-3.0-only
-->

# Rapport de qualification â M-COORD-MANAGER-ANNUAIRE-01, Lot F (recettes R1âR8)

**Mission** : sous-module Annuaire de Coord Manager (#158, SPEC-COORD-ANNUAIRE-01 candidate v0.5). ExÃ©cutant : Mistral.
**SHA figÃ©** : e02f839 (branche mission/coord-manager-annuaire-01, bare VPS + GitHub privÃ©).
**Banc** : MCP/VPS de rÃ©fÃ©rence, Go 1.27.5, GOCACHE local. 0 EUR, loopback uniquement, aucun secret, aucun appel facturable.

## Carte TCP vÃ©rifiÃ©e (demande pilote)

| Surface TCP | Port | AutoritÃ© |
| --- | --- | --- |
| DÃ©couverte Net | 49152 (configurable) | Net (spec Â§5) |
| Listeners connecteurs (dont service Annuaire) | 49153-49280, bind systÃ¨me | Net (spec Â§2, Â§8) |
| HTTP Coord Manager (app de pilotage) | 127.0.0.1:8790 par dÃ©faut (flag -addr) | code existant cmd/coord-manager ; la spec ne fixe AUCUN port HTTP : vÃ©rifiÃ© |

- 8790 est hors de la plage Net (49152, 49153-49280) : aucune collision possible ; l'allocateur Net ne peut jamais choisir le port HTTP du Manager.
- Les deux surfaces restent distinctes : le service Annuaire n'Ã©coute jamais sur le port HTTP ; l'app Manager (UI/OpenAPI sur 8790) consomme le service en bibliothÃ¨que (assemblage Lot E, in-process). Le seul TCP du service = listeners allouÃ©s par Net dans la plage connecteurs.
- Â« Le port ne dÃ©signe jamais un participant Â» (Â§3) : respectÃ© (allocation_id opaque, pas de port dans les fiches).

## Recettes exÃ©cutÃ©es (commandes rÃ©elles, rÃ©sultats rÃ©els)

| Recette | ExÃ©cution | RÃ©sultat |
| --- | --- | --- |
| R1 RÃ©gression Lang v0.7 / Net v2 / registre, fixtures intactes | go test -race -count=1 ./internal/annuaire/ ./internal/coordlang/ ./internal/coordrail/ ./internal/coordnet/ | ok 33,6 s / 5,5 s / 16,3 s / 45,0 s â aucun FAIL, aucune fixture modifiÃ©e |
| R2 DÃ©couverte v3 : valides et refus | tests Lot D : aller-retour, jeton court, nonce nul, version inconnue (aucun repli v3 vers v2), preuve falsifiÃ©e, ts hors fenÃªtre | PASS ; admission v3 FERMÃE (ActivationV3=false, dÃ©cision pilote requise) |
| R3 Rail et Lang, mÃªme registre, mÃªme dÃ©cision | TestDirectoryMemeDecisionQueLangR3 (Lot C) | PASS |
| R4 Partage de port autorisÃ©, sockets isolÃ©es, dÃ©diÃ© interdit, Ã©puisement, bind refusÃ© | suite baux (14 tests, listeners/droits dÃ©diÃ©s) + torture coordrail | PASS (ok 16,3 s race) |
| R5 Allocation liÃ©e au principal, expiration, rÃ©vocation, rejeu, conflit request_id, release idempotent | TestRequestIDIdempotenceEtConflit, TestConnectionRequestReleaseLang, anti-rejeu v3 (nonce + fenÃªtre 300 s), epoch Â§10 | PASS |
| R6 Trames Rail rÃ©elles, CRC, plafond, SOURCE_ID, SESSION_ID, langue, VIA, discussion sans Lang | suite coordrail complÃ¨te (race) + adaptateur DIRECTORY + moteur Python de rÃ©fÃ©rence | PASS (coord_rail11.py OK, coord_rail11_stack.py OK) |
| R7 Pagination, quotas, rÃ©vocation entre pages, absence de fuite, redÃ©marrage sans port fictif | suite annuaire complÃ¨te (instantanÃ©s/curseurs, quotas, torture fd) + TestRedemarrageInvalideBauxAncienneGeneration | PASS (ok 33,6 s race) |
| R8 -race + vet paquets touchÃ©s + Python + suites complÃ¨tes | voir ci-dessous | PASS |

## R8 â commandes consolidÃ©es et rÃ©sultats

    go vet ./internal/annuaire/ ./internal/coordlang/ ./internal/coordrail/ ./internal/coordnet/ ./internal/manager/annuaire/   -> VET_OK
    go test -race -count=1 ./internal/annuaire/ ./internal/coordlang/ ./internal/coordrail/ ./internal/coordnet/ ./internal/manager/...
      ok coordengine/internal/annuaire 33.571s ; coordlang 5.500s ; coordrail 16.326s ; coordnet 45.035s ; manager/annuaire 1.247s ; manager/mission 1.079s -> RACE_OK
    python3 coord-rail/coord_rail11.py -> OK ; python3 coord-rail/coord_rail11_stack.py -> OK
    go test -count=1 ./... (moteur complet) -> 36 paquets ok, MOTEUR_OK

**Ãchecs prÃ©existants : aucun.** GOFMT : vide. Secrets en dÃ©pÃ´t/journaux : aucun (vÃ©rification manuelle des nouveauy fichiers).

## Empreintes (sha256, 16 premiers caractÃ¨res)

| Fichier | Empreinte |
| --- | --- |
| internal/annuaire/baux.go | e3a5933c281c79df |
| internal/annuaire/politique.go | d2d27b747304df85 |
| internal/annuaire/annuaire.go | 9ffabae8c2b54ef5 |
| internal/coordrail/directory.go | 0376b988a3f4fded |
| internal/coordrail/cnetv3.go | 1b308ad44855981e |
| internal/manager/annuaire/annuaire.go | 59d15472345d73b0 |

## Verrous maintenus

- Admission CNET v3 FERMÃE (annexe sÃ©curitÃ© v1 soumise Ã  contre-lecture ; activation = dÃ©cision pilote).
- Protocoles figÃ©s intacts (Lang v0.7, CNET v2, TCC v0.2, grammaire Rail v1.1) ; fixtures non modifiÃ©es.
- Aucune exposition rÃ©seau au-delÃ  du loopback ; aucun dÃ©ploiement.
