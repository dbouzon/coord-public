# Coord Core v1.5

[Français](README.md) · [Changelog](../CHANGELOG.md) · [License](LICENSE)

Standalone Go module for the normative COORD engine. It exposes the state machine, authorization rules, JCS fingerprints, budget, stop and resume mechanisms, and the local mission repository.

## Usage

The public package is `github.com/dbouzon/coord/coord-core/v1.5`. Internal components are included in the module. The calling application is responsible for authenticating identities and for the pilot's decisions.

## Verification

From this directory with Go 1.27

```sh
go build ./...
go vet ./...
go test -race -count=1 ./...
```

The specification is available in [spec/coord-spec-1.0.md](spec/coord-spec-1.0.md).

## Provenance

Sources were extracted from `go/internal/` at private repository commit `fa1a7d0fe9fa5b12569be7b85ad81b3d13ced4ed`. Imports were adapted to the standalone module. The JCS test uses a local copy of the shared `docs/conformite-v15/ordre_cles_utf16.json` vector. The original engine remains unchanged.

Source code is licensed under AGPL-3.0-only with a commercial option as described in the license files. Specification notices are preserved.
