# Changelog — coord-connect

## Documentation — 2026-12-17

- Added English module entry point and license notice.
- Existing release history remains in the [French README](README.md) and version-specific notes.

## v0.6 — Réparation de fichiers corrompus — 18/12/2026

### Corrigé
- 25 fichiers de `v0.6/` (sources `.go`, `go.sum`) portaient un suffixe binaire parasite (4 octets `7B 18 CD BF`) les rendant non compilables. Suppression du suffixe, contenu restauré à l'identique du commit d'origine `36299b7` (diff vide).

### Qualification
- `go vet`, `go build`, `go test -race -count=1` verts sur VPS (Go 1.27.5, replace local coord-commun v0.3). Voir le changelog racine.
