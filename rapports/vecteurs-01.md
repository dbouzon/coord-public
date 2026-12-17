# M-COORD-VECTEURS-01 — Rapport de qualification

Base examinée : `66974a44648ababeaffb6d551290fef37f992f86`.

## Résultats locaux

- `python3 -m pytest -q coord-rail` sur les nouveaux fichiers et les
  sources de référence copiées à l'identique : 4 tests, 22 sous-cas réussis
  après ajout des cas RFC. Voir la CI pour le résultat du clone.
- `python3 coord-rail/coord_rail11.py` : 68 tests, OK.
- `python3 coord-rail/coord_rail11_stack.py` : 23 tests, OK.
- CI du SHA `750f0390a0eb5de0928f34899076eb36d867d6e8` :
  https://github.com/dbouzon/coord-public/actions/runs/50173728755
  `go test -race -count=1 ./...` : succès, packages coordconnect,
  coordlang, coordrail et jcs. `python -m pytest -q coord-rail` :
  4 passed, 22 subtests passed. Les tests Go ont été exécutés sur le runner.
  Aucun verdict indépendant de réception n'est encore acquis.

## Écarts et limites

| Cas | Cause | Attribution / suite |
| --- | --- | --- |
| JCS nombres RFC fractionnaires et exponentiels | Le SDK limite les nombres aux entiers sûrs. Le moteur Rail Python ne fournit pas de canonicaliseur JCS général. | Périmètre du contrat COORD. L'oracle de test vérifie le refus. RFC complète non démontrée. |
| CoordLang | Le moteur Python est un analyseur de langage Rail textuel. Le SDK traite des paquets JSON Lang. | Pas de service Python homologue identifié. Oracle partiel de spécification pour les cas fournis, parité de service non démontrée. |
| CoordRail profil | Le codec Go du SDK émet le profil LANG ; les échanges textuels Rail Python utilisent aussi le profil RAIL. | Différence de périmètre des implémentations. Comparaison des octets limitée à l'enveloppe LANG. |
| Reprise / rejeu | Le parseur Python accepte un ensemble d'identifiants consommés. Le lecteur TCC Go n'a pas ce registre. | Couche d'intégration différente. Le test Go couvre les octets retransmis, pas le refus d'un rejeu par un service complet. Arbitrage nécessaire. |

Aucun comportement du moteur Python ou du SDK n'est modifié. Les tests ne
prouvent pas une équivalence générale. Les erreurs de CI éventuelles doivent
être ajoutées au rapport avant réception. La revue indépendante de chaque PR
reste à obtenir.
