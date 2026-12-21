# CHANGELOG — COORD Manager

Historique des lots du composant. Format inspiré de « Keep a Changelog ».

## Raccordement de la console latérale et COORD OpenAPI — 18/12/2026

### Ajouté
- Console latérale COORD Manager : inventaire local, synchronisation GitHub, contrôle TCP des ports loopback, fiche COORD OpenAPI.
- COORD OpenAPI : lecture du catalogue public local `docs/catalogue/api.json` via `GET /api/openapi/catalogue`, protégé par le jeton de session (`X-Coord-Manager-Token`), démarrage depuis `go/` avec `-api-catalogue`. Aucun appel fournisseur, aucune mutation.
- Licence AGPL-3.0 du composant, README bilingue (français, anglais), CHANGELOG dédié.

### Qualification
- Recette VPS au SHA de tête `075e97af` : `node --check` (UI), `go vet`, `go test -race -count=1`, `go build` et test de fumée OK (Go 1.27.5).
- Stress test loopback : 17 000 requêtes, 0 erreur, 401 systématique sans jeton ou avec mauvais jeton, p99 sous 352 ms à 200 connexions simultanées.
- Rapport complet : commentaire de recette dans la [PR #159](https://github.com/dbouzon/coord/pull/159).

## Premier lot — 17/12/2026

### Ajouté
- Service Go avec interface HTML embarquée : catalogue de sources, inventaire local déclaré (`-inventory`), contrôle ponctuel des ports IPv4 loopback 49152-49280, jeton de session console, écoute loopback uniquement.
