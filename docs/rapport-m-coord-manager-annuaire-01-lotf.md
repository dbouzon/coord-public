# Rapport de qualification — M-COORD-MANAGER-ANNUAIRE-01, Lot F (recettes R1–R8)

**Mission** : sous-module Annuaire de Coord Manager (#158, SPEC-COORD-ANNUAIRE-01 candidate v0.5). Exécutant : Mistral.
**SHA figé** : e02f839 (branche mission/coord-manager-annuaire-01, bare VPS + GitHub privé).
**Banc** : MCP/VPS de référence, Go 1.27.5, GOCACHE local. 0 EUR, loopback uniquement, aucun secret, aucun appel facturable.

## Carte TCP vérifiée (demande pilote)

| Surface TCP | Port | Autorité |
| --- | --- | --- |
| Découverte Net | 49152 (configurable) | Net (spec §5) |
| Listeners connecteurs (dont service Annuaire) | 49153-49280, bind système | Net (spec §2, §8) |
| HTTP Coord Manager (app de pilotage) | 127.0.0.1:8790 par défaut (flag -addr) | code existant cmd/coord-manager ; la spec ne fixe AUCUN port HTTP : vérifié |

- 8790 est hors de la plage Net (49152, 49153-49280) : aucune collision possible ; l'allocateur Net ne peut jamais choisir le port HTTP du Manager.
- Les deux surfaces restent distinctes : le service Annuaire n'écoute jamais sur le port HTTP ; l'app Manager (UI/OpenAPI sur 8790) consomme le service en bibliothèque (assemblage Lot E, in-process). Le seul TCP du service = listeners alloués par Net dans la plage connecteurs.
- « Le port ne désigne jamais un participant » (§3) : respecté (allocation_id opaque, pas de port dans les fiches).

## Recettes exécutées (commandes réelles, résultats réels)

| Recette | Exécution | Résultat |
| --- | --- | --- |
| R1 Régression Lang v0.7 / Net v2 / registre, fixtures intactes | go test -race -count=1 ./internal/annuaire/ ./internal/coordlang/ ./internal/coordrail/ ./internal/coordnet/ | ok 33,6 s / 5,5 s / 16,3 s / 45,0 s — aucun FAIL, aucune fixture modifiée |
| R2 Découverte v3 : valides et refus | tests Lot D : aller-retour, jeton court, nonce nul, version inconnue (aucun repli v3 vers v2), preuve falsifiée, ts hors fenêtre | PASS ; admission v3 FERMÉE (ActivationV3=false, décision pilote requise) |
| R3 Rail et Lang, même registre, même décision | TestDirectoryMemeDecisionQueLangR3 (Lot C) | PASS |
| R4 Partage de port autorisé, sockets isolées, dédié interdit, épuisement, bind refusé | suite baux (14 tests, listeners/droits dédiés) + torture coordrail | PASS (ok 16,3 s race) |
| R5 Allocation liée au principal, expiration, révocation, rejeu, conflit request_id, release idempotent | TestRequestIDIdempotenceEtConflit, TestConnectionRequestReleaseLang, anti-rejeu v3 (nonce + fenêtre 300 s), epoch §10 | PASS |
| R6 Trames Rail réelles, CRC, plafond, SOURCE_ID, SESSION_ID, langue, VIA, discussion sans Lang | suite coordrail complète (race) + adaptateur DIRECTORY + moteur Python de référence | PASS (coord_rail11.py OK, coord_rail11_stack.py OK) |
| R7 Pagination, quotas, révocation entre pages, absence de fuite, redémarrage sans port fictif | suite annuaire complète (instantanés/curseurs, quotas, torture fd) + TestRedemarrageInvalideBauxAncienneGeneration | PASS (ok 33,6 s race) |
| R8 -race + vet paquets touchés + Python + suites complètes | voir ci-dessous | PASS |

## R8 — commandes consolidées et résultats

    go vet ./internal/annuaire/ ./internal/coordlang/ ./internal/coordrail/ ./internal/coordnet/ ./internal/manager/annuaire/   -> VET_OK
    go test -race -count=1 ./internal/annuaire/ ./internal/coordlang/ ./internal/coordrail/ ./internal/coordnet/ ./internal/manager/...
      ok coordengine/internal/annuaire 33.571s ; coordlang 5.500s ; coordrail 16.326s ; coordnet 45.035s ; manager/annuaire 1.247s ; manager/mission 1.079s -> RACE_OK
    python3 coord-rail/coord_rail11.py -> OK ; python3 coord-rail/coord_rail11_stack.py -> OK
    go test -count=1 ./... (moteur complet) -> 36 paquets ok, MOTEUR_OK

**C�checs préexistants : aucun.** GOFMT : vide. Secrets en dépôt/journaux : aucun (vérification manuelle des nouveauy fichiers).

## Empreintes (sha256, 16 premiers caractères)

| Fichier | Empreinte |
| --- | --- |
| internal/annuaire/baux.go | e3a5933c281c79df |
| internal/annuaire/politique.go | d2d27b747304df85 |
| internal/annuaire/annuaire.go | 9ffabae8c2b54ef5 |
| internal/coordrail/directory.go | 0376b988a3f4fded |
| internal/coordrail/cnetv3.go | 1b308ad44855981e |
| internal/manager/annuaire/annuaire.go | 59d15472345d73b0 |

## Verrous maintenus

- Admission CNET v3 FERMÉE (annexe sécurité v1 soumise à contre-lecture ; activation = décision pilote).
- Protocoles figés intacts (Lang v0.7, CNET v2, TCC v0.2, grammaire Rail v1.1) ; fixtures non modifiées.
- Aucune exposition réseau au-delà du loopback ; aucun déploiement.
