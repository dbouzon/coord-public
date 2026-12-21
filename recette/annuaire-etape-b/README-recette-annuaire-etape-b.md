# Recette VPS — étape B annuaire (PR #156) — guide reproductible (FR)

**Pourquoi un banc VPS :** la CI GitHub Actions du dépôt échoue avant exécution
(jobs en failure sur `main @ e98ebb9` et toutes les PR récentes — voir
`rapports/ci-pr-156-annuaire-2026-12-17.md`). En attendant la réparation infra,
cette recette est le banc de repli sur le bare VPS, comme le prévoit le
CHANGELOG (« le rapprochement du bare VPS reste nécessaire avant déploiement »).

**Périmètre :** branche `vibe/coder-annuaire-58fb3c` (contrat commun annuaire :
politique + baux). Loopback uniquement. Aucun déploiement, aucune exposition
réseau, aucun changement de protocole CNET (v3 toujours bloqué par la
validation sécurité de l'addendum A).

## Composants (ce dossier)

| Fichier | Rôle |
| --- | --- |
| `recette-annuaire-etape-b.sh` | driver : checkout de la branche, puis les 4 blocs ci-dessous, rapport `rapport-recette-annuaire-etape-b.txt`, code de sortie non nul au premier échec |

## Blocs exécutés

1. `go test -race -count=1 ./internal/annuaire ./internal/coordlang ./internal/coordrail ./internal/coordnet` — tests du contrat commun (12 nouveaux : droits, TTL, idempotence `request_id`, partage de listener, libération, expiration, révocation, concurrence) + régression des paquets voisins.
2. `go vet` sur les mêmes paquets.
3. `go build ./...` — le moteur complet compile.
4. `python3 coord_rail11.py` — batterie embarquée du moteur Rail (68 tests, vecteurs byte-exact).

## Lancement sur le VPS

```sh
git clone <url-du-depot> coord && cd coord
sh recette/annuaire-etape-b/recette-annuaire-etape-b.sh . vibe/coder-annuaire-58fb3c
```

Prérequis : Go 1.27+, Python 3.10+. Le rapport est écrit à la racine du dépôt
et peut être consigné dans `rapports/`.
