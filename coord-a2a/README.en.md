# coord-a2a — COORD A2A rail and A2A agents

Copyright © 2026 Denis Bouzon — ORCID https://orcid.org/0009-0007-8894-8902 — SPDX-License-Identifier: AGPL-3.0-only

*[French version](README.md) · [Changelog](CHANGELOG.md) · [Licence](LICENCE.md)*

**Position (2026-12-18, pilot decision): this module is the current version of the COORD A2A agent server.** The `a2a/` directory at the repository root becomes an **archived old release** (the Gemini REEL mode is kept as its heritage, see the changelog).

**Public version: v1.1.1** (edition of module coord-a2a v1.1.0-raccord) — hardened rail hookup (SPEC-COORD-A2A-RACCORD-01 v0.6, pilot arbitrations of 2026-12-15). See VERSION and RELEASE-NOTES-v1.1-raccord.md.

## Module directory

This directory is the **single module directory** of the COORD A2A rail on the private repository `main`: every new coord-a2a version is published here — standalone Go module code (`github.com/dbouzon/coord-public/coord-a2a`), `VERSION` file, and per-version `RELEASE-NOTES-<version>.md`. The public edition (`coord-public`) receives the same tree by propagation, after private merge, on pilot decision.

## Overview

**coord-a2a** is the standalone, self-contained Go module of the COORD
multi-agent orchestration project that speaks A2A: a client rail
(delegation, follow-up, idempotence, pilot-only resolution), a
mutualisable A2A server socle, a supervised subprocess runner, provider
inference agents (Mistral, Anthropic, OpenAI, Gemini), the `coord-agent`
CLI, and a live-directory client for Coord Lang v0.7. It builds and passes
its full test suite with **Go 1.27+ alone**: no engine, no keys, no
network (fakes/loopback only, zero cost).

Since v1.1 it also embeds the **hardened hookup** (quantified limits,
emission phases, verified durability, OU self-reception, D-1/D-2
participant registries). Since v1.1.1 it adopts the common file lock
from `coord-commun` (v0.3.2) instead of its former local lock.

The detailed documentation is maintained in French in [README.md](README.md).

## Test bench (fakes, zero cost)

```
cd coord-a2a
go vet ./...
go build ./...
go test -count=1 ./...
go run ./cmd/coord-agent -demo-local
```

## License

[LICENCE.md](LICENCE.md) — AGPL-3.0 + commercial option, see the
repository [LICENSE](../../LICENSE).
