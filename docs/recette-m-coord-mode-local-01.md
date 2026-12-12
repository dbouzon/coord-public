# Recette formelle — Mode Local (M-COORD-MODE-LOCAL-01)

**Branche :** mission/coord-mode-local-01
**Date :** 7 décembre 2026
**Spécification de référence :** SPEC-MODE-LOCAL-01 v0.4 (figée, critiques intégrées)
**Verdicts :** étude Vibe A_CORRIGER → ACCEPTEE_AVEC_RESERVES_NON_BLOQUANTES après critiques OpenAI n°1 et n°2 intégrées en v0.3 puis v0.4.

## Exécution

```sh
cd go
go vet ./internal/modelocal/
go test ./internal/modelocal/ -v
```

Résultat du 07/12/2026 : **11/11 tests PASS**, `go vet` propre, `go build ./...` ok.

## Critères d'acceptation §13 v0.4 — vérification

| # | Critère (§13) | Preuve | Statut |
| --- | --- | --- | --- |
| 1 | Créer une mission crée exactement 01-ENTREE, 02-SORTIE, _COORD | `TestCreationMission` | PASS |
| 2 | COORD ne peut ni modifier ni supprimer 01-ENTREE | Aucune opération d'écriture n'existe vers 01-ENTREE ; garde applicative + références typées ; `TestEntreeInviolable` (nom avec séparateur refusé) | PASS |
| 3 | COORD ne peut lire qu'à l'intérieur du dossier de mission (remontée bloquée, descente autorisée, symlinks refusés) | `verrouAscendant` par segment ; `TestVerrouAscendant` (symlink refusé, `../` refusé, sous-dossier autorisé) | PASS |
| 4 | Fichier d'entrée modifié entre cadrage et lecture => mission bloquée (empreinte sha256, un seul passage en mémoire) | `TestAntiTOCTOU` + `TestContratStorageConnector` (parcours factice identique) | PASS |
| 5 | Aucun fichier client présent dans _COORD | _COORD ne reçoit que journal, manifeste, temporaires référencés ; `TestEntreeInviolable` vérifie l'inventaire | PASS |
| 6 | Le journal contient moteur/tokens/durée/coût sans contenu client ; noms empreintés par défaut | `journal-mission.jsonl` append-only ; `TestEntreeInviolable` (ni « secret », ni « brief.md » en clair) | PASS |
| 7 | Le cadrage affiche la liste des moteurs IA destinataires | Géré au niveau de l'interface utilisateur du cadrage (mission du front) ; le backend refuse toute lecture/écriture avant cadrage armé (`ErrMissionNonCadree`) | PARTIEL (back end conforme, affichage au front à recetter séparément) |
| 8 | Jamais de livrable partiel visible (écriture atomique) | `writeAtomic` (.part + fsync + rename) ; `TestEcritureAtomique` (aucun résidu .part) | PASS |
| 9 | Après nettoyage, aucune copie de contenu client dans les espaces COORD ; aucun extrait de texte dans _COORD | Journal et manifeste : métadonnées uniquement (noms empreintés, tailles, sha256) ; `Close()` libère les buffers maîtrisés | PASS |
| 10 | Archives refusées si taille décompressée au-delà du quota, sans écrire hors périmètre | Protection structurelle : archives jamais éligibles au cadrage (`ErrArchiveNonEligible`, zip-bomb impossible par construction) ; `TestTypesEtCadrageNonArme` | PASS |
| 11 | Plafond monétaire : aucun appel IA émis, aucun livrable produit, état `ECHEC_PLAFOND` terminal, coût engagé journalisé | `MissionLocale.AutoriserAppelIA` (budget.VerifierAvantAppel + ReserverCentimes avant appel) ; `TestPlafondMonetaireFailClosed`, `TestAdaptateurSansPlafond` | PASS |
| 12 | Contrat d'interface : même parcours avec tout connecteur satisfaisant StorageConnector, vérifié par connecteur factice | `TestContratStorageConnector` exécuté sur LocalConnector et ConnecteurFactice, rejouable tel quel sur le premier connecteur cloud | PASS |

## Points tranchés par le pilote

- Pas de détection ni d'avertissement sur la nature du répertoire client (local, réseau, cloud mappé) : COORD accepte tout répertoire autorisé (§1, journal des versions v0.4).
- L'IA d'analyse est définie pendant la discussion de la mission, après choix des répertoires, consignée avant toute lecture (§5, étape 2).

## Limites et suites

- Critère 7 : l'affichage de la liste des moteurs au cadrage relève du front (mission séparée).
- Raccordement au référentiel de missions (`go/internal/missions`) : les enregistrements de missions restent gérés par le moteur existant ; `MissionLocale` est prêt à y être branché à la fusion.
- Les adaptateurs IA réels (OpenAI/Mistral, mode REEL) restent sous triple verrou et autorisation écrite du pilote : hors périmètre de cette mission.
- Load test réel mesuré : voir `docs/rapport-charge-m-coord-mode-local-01.md`.

— Fin de la recette —
