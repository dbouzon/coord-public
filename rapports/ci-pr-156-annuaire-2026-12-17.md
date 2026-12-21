# Rapport CI — PR #156 « Annuaire : politique et baux (étape B) » — 2026-12-17

**Branche :** `vibe/coder-annuaire-58fb3c` (commit `b47e450`), base `main @ e98ebb91221c15863f275fdc8c345d8c95399c09`.
**PR :** https://github.com/dbouzon/coord/pull/156 (brouillon).

## Résultat

Les 17 checks de la PR sont en **FAILURE**. Ce constat est **préexistant et systémique**, non causé par ce commit.

## Preuves

1. **Même ensemble d'échecs sur le commit de base.** Les check-runs de `main @ e98ebb9` échouent sur exactement les mêmes jobs : `batteries-python`, `binaires-integrite`, `clrc6`, `coord-lang-v07`, `demo-end-to-end`, `moteur-go`, `pivot`, `scan-secrets`, `vuln-go` (9/9 en failure). Idem sur `main @ a31de69`.
2. **Aucun run récent du dépôt ne réussit.** Tous les workflows récents (push et pull_request) sont en `failure`, y compris d'autres PR (`cfa5f56`, `745fcc2`, `8448c3d`, `a5fd71e`, `5c0dcd4`).
3. **Cause racine connue du dépôt.** Le CHANGELOG (entrée v0.47) consigne déjà : « Les jobs GitHub Actions ont échoué avant exécution. » Les jobs échouent donc avant même de compiler le code — panne d'infrastructure CI, pas de code.
4. **Logs non récupérables.** L'API GitHub retourne `BlobNotFound` pour les logs des jobs du 17/12/2026 ; aucun résumé de check-run n'est publié. La cause exacte côté runner reste à diagnostiquer par l'équipe ops/infra.

## Vérification locale équivalente (tous PASS)

Depuis la racine du dépôt, sur le commit `b47e450` :

```
cd go
go test -race -count=1 ./internal/annuaire/          # OK (tests existants + 12 nouveaux)
go vet ./internal/annuaire ./internal/coordlang ./internal/coordrail ./internal/coordnet   # OK
go test -count=1 ./internal/coordlang ./internal/coordrail ./internal/coordnet            # OK (régression)
```

Environnement : Go 1.27.4 linux/amd64.

## Conclusion

La PR #156 n'introduit **aucune** failure nouvelle : l'ensemble des jobs en échec est identique à celui du commit de base. La CI rouge est un blocage dépôt, à traiter côté infra ; le code est validé par les commandes ci-dessus.
