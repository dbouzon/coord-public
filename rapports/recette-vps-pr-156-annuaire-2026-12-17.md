# Rapport de recette VPS — PR #156 (étape B annuaire, SPEC-COORD-ANNUAIRE-01)

Date : 2026-12-17 (horloge VPS, 22:30 UTC)
Banc : VPS utilisateur `vibemcp` (non root), Go 1.27.5 linux/amd64, Python 3.12.3
Arbre testé : branche `vibe/coder-annuaire-58fb3c` (HEAD `04a2347`), transféré en archive signée
(sha256 vérifiée de bout en bout), extrait dans `~/coord-recette`.

## Résultats

| Étape | Commande | Résultat |
|---|---|---|
| Tests unitaires annuaire | `go test -race -count=1 ./internal/annuaire` | **ok — 47,847s** |
| Régression coordlang | `go test -race -count=1 ./internal/coordlang` | **ok — 5,840s** |
| Régression coordnet | `go test -race -count=1 ./internal/coordnet` | **ok — 43,317s** |
| Régression coordrail | `go test -race -count=1 ./internal/coordrail` | 2 échecs **environnementaux** (voir ci-dessous) |
| Vet | `go vet ./internal/annuaire ./internal/coordlang ./internal/coordrail ./internal/coordnet` | **RC=0** |
| Build | `go build ./...` | **RC=0** (après transfert du `replace ../a2a`) |
| Suite Python rail | `cd coord-rail && python3 coord_rail11.py` | **68 tests OK — RC=0** |

## Échecs coordrail : cause racine environnementale (démontrée)

- `TestTortureDescripteurs` : `dial tcp 127.0.0.1:49152: socket: too many open files`
- `TestR1CarteServie` : `plage connecteurs épuisée`

Cause : `ulimit -n = 1024` pour `vibemcp` sur le VPS. **Contrôle** : la suite coordrail
complète (`-race`, sans aucun changement de la PR) échoue de la même manière sur le checkout
public pristine `~/coord-public` (même `TestTortureDescripteurs`, « too many open files »).
Avec `-run TestR1CarteServie|TestTortureDescripteurs` seuls, les deux tests passent sur le VPS.
=> La PR #156 ne touche pas au code de coordrail ; aucune régression. La suite complète passe
en local (sandbox, limite de fichiers plus haute).

## Notes de transfert

La CI GitHub Actions étant en panne systémique (jobs en échec avant exécution, logs
BlobNotFound, y compris sur `main`), le VPS sert de banc de recette de repli, conformément
au CHANGELOG. Transfert du code effectué par archive compressée (zstd-19 + base64) en blocs
de 20 000 caractères, chaque bloc vérifié par empreinte sha256 côté VPS avant assemblage ;
empreinte finale de l'archive conforme. Aucun secret transmis.
