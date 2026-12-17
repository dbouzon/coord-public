# M-COORD-VECTEURS-01 — Rapport de qualification

Base : `66974a44648ababeaffb6d551290fef37f992f86`.

## Preuves

- SHA `3db1b5725460c4652cfd7a2ccd7ad3f7d54b94f3`
- CI https://github.com/dbouzon/coord-public/actions/runs/50173981638
- `go test -race -count=1 ./...` : PASS sur le runner.
- `python -m pytest -q coord-rail` : 4 passed, 22 subtests passed.
- Tests historiques Python Rail (68) et TCC (23) réussis localement.
  Non-régression uniquement.

## Écarts et limites

| Cas | Cause et suite |
| --- | --- |
| JCS | Go limité aux entiers COORD. Oracle Python de test partiel. |
| Lang | Paquets JSON Go et texte Rail Python de couches différentes. Homologue Python absent. |
| Profils | Go émet LANG. Python traite aussi RAIL. Recoupement TCC limité à LANG. |
| Rejeu | Registre côté Python, absent du lecteur Go. Spécifier la règle de session et les séquences avec état. |
| Attendus | Exemples RFC identifiés. TCC dérivé du codec Python, sans sortie Go utilisée comme oracle. Validation normative indépendante encore nécessaire pour les cas synthétiques. |

Aucun comportement du moteur ni du SDK modifié. Revue indépendante requise.
