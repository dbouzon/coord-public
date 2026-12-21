# Rapport de mission — M-COORD-MANAGER-MISSION-01, Lot 1

**Mission** : sous-module Mission de Coord Manager — cœur de domaine local (SPEC-COORD-MISSION-01 v1.2, §11 Lot 1).
**Branche** : `mission/coord-manager-mission-01` (base : `main` VPS `28117e11ac8efb0afa92905d11d527e5b89cff7b`).
**Périmètre** : format de définition v1, validation stricte, empreinte SHA-256 (JCS/RFC 8785 via `internal/jcs`), scellement, révisions d'affectations locales, catalogue mémoire. Aucun réseau, aucune clé API, aucun appel facturable (0 €).

## Livrables (go/internal/manager/mission/)

| Fichier | Rôle | sha256 (VPS, après gofmt) |
| --- | --- | --- |
| mission.go | Format v1 : types, registre d'actions, décodage strict (DisallowUnknownFields) | 764093c03cb69c023968aae4af3ea8092e0c641403595fd64dcddbbe333da5c |
| validation.go | ValiderDefinition, codes stables, profil chambre exige directeur, sous-ensemble JSON Schema, ValiderEntree/ValiderSortie | a41829c038c359dcf185abc3a64b1eeeca481804905a7c4bc58025f1be0da660 |
| empreinte.go | EmpreinteDefinition (hors champ empreinte), Sceller/Verifier | 3a8730e4b7d81717f0378d4a78b213c929d1b6e2b3224d35ccfef238dc61a2c8 |
| bindings.go | Affectation/RevisionAffectations, ValiderAffectations (rôles, secrets par référence, destinations https/loopback) | c0d9b9161309f631707de8518436f84beb99ef156d3cb56259378a5b71851540 |
| catalogue.go | Catalogue mémoire : brouillon/approuvée/révoquée, contenu immuable auditable | 7ed0a0ee39b2a752c1d6d759ad34efcba27a6aaedee8f8ad4523c18ba87f70d8 |
| schema/definition-v1.schema.json | JSON Schema 2020-12 du format de définition v1 | 93a0f69b97422fee3d36f4e2aab2a1a0612e78435b1e9b265cf0e389d1ff146d |
| mission_test.go | 13 tests de définition/validation/empreinte | 8e5adc0b8b93dfd771891d4d1f1c7359c52991d941283b000cb5338e0cf2f9f7 |
| bindings_test.go | 10 tests d'affectations et de cycle catalogue | a87b96e6e9b31df4ec86ba8055053f89bba32f702775cca529b25422a24bdc96 |
| demo_lot1_test.go | Démonstration tracée du Lot 1 (TestDemoLot1) | 79a40dd6592135a459f67639f81e48ee208330ce2a4eb376c639116453e8264e |

## Vérifications (VPS, Go 1.27.5, GOCACHE=/tmp/gocache)

- `gofmt -l internal/manager/mission/` : vide (formatage idempotent).
- `go vet ./internal/manager/mission/` : aucun diagnostic.
- `go test -v ./internal/manager/mission/` : **24/24 PASS**, y compris TestDemoLot1 avec trace complète (création, scellement, empreinte `30580dda…d1789391`, approbation, révision b1, 3 rôles résolus, secrets par référence uniquement).

## Écarts d'inventaire documentés (spec §2, décision pilote)

1. SHA de spec à 39 caractères (`e98ebb91…f275dc`) : coquille du SHA GitHub réel `e98ebb91221c15863f27fdc8c345d8c95399c09`.
2. Le `main` GitHub avance sur le `main` VPS (PR #153 fusionnée sur GitHub) ; sur décision du pilote, le codage part du `main` VPS `28117e11`.
3. L'arborescence racine VPS ne contient pas les modules cités par l'inventaire spec (coord-commun, connect, net, lang, bridge, core) ; les paquets correspondants vivent sous `go/internal/` (missions, pilot, clients, persist, jcs, coordlan, coordnet, mcpserver…). Le paquet `manager` n'existait pas avant ce travail.

## Corrections apportées pendant la réalisation

- Transfert à fidélité vérifiée : chaque fichier comparé octet par octet (md5 par tranches) après transfert ; environ 15 altérations d'un ou deux octets (lettres accentuées, backticks, ponctuation) détectées et corrigées avant commit.
- Incohérence de nommage du brouillon : le type `Limites` (bindings) renommé `Limits` pour correspondre à `mission.go` et au format JSON anglais (`limits`/`max_calls`).
- Bug de test dans le brouillon : motif de remplacement non fermé dans TestChambreExigeDirecteur (JSON invalide après mutation) ; corrigé.

## Limites et suite

- Catalogue en mémoire seulement ; persistance (SQLite, §12) et workers (§13) = lots suivants, sur ordre du pilote.
- Les seuils de charge restent proposés au pilote (spec §14).
- Fusion, activation, dåploiement et backup GitHub : décision du pilote uniquement.
