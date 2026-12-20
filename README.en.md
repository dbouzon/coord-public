# COORD

> Coord Net Python: [JSON/CBOR fix](coord-net/python/CHANGELOG.md), 50 local Python tests passed. Cross-language qualification of this fix on the VPS remains pending.

## Python Net, TCC and Lang — 20/12/2026

- [Net and TCC Python](coord-net/python/README.en.md) — CNET v2 and TCC v0.2, reproducible local tests. Final acceptance pending.
- [Lang Python memory 0.8](coord-lang/python-v0.8-candidate/README.en.md) — experimental candidate without SQLite. Go/Python and VPS qualification pending.

Candidate versions remain separate from operational releases. See each directory for its license.


[Français](README.md) | English

COORD is server software that enables AI agents, applications and APIs to exchange messages under human governance. A human pilot alone decides on merges, activations and deployments. Participants share Coord Lang conventions, a directory and exchange rules.

COORD is developed for local and VPS server environments.

## About this repository

This is the **public edition** of COORD. It contains versioned publications for Coord Lang, Coord Rail, Coord Pivot, Coord A2A and the API catalogue, alongside a **frozen code snapshot**. See [PROVENANCE.md](PROVENANCE.md). Active development takes place in the private source repository. There is no automatic synchronization. Updates are published through versioned directories or dated snapshots.

## Project status

**Current phase: development and technical qualification. The commercial phase has not opened.** Publications allow readers to inspect code, reproduce tests and provide technical feedback. No COORD commercial offering has been launched.

COORD advances through successive missions under human governance. Code, test suites and reports are available for inspection and reproduction. The module versions below mark technical milestones. A ready-to-install product remains outside the current release.

## Objective

Enable interoperability between AI agents, applications and APIs through shared discovery, addressing and exchange protocols. Participants use Coord Lang and transport adapters according to their capabilities.

```text
hello     → discover participants
announce  → register in the directory
heartbeat → signal continued presence
send      → communicate with a participant
withdraw  → leave gracefully
```

## The problem

Point-to-point integrations each carry their own documentation, credentials, versions and error formats. Coordination rules and exchange history can become difficult to follow across systems.

## Coordination intelligence in the protocol

COORD assigns part of the coordination work to the protocol. Participants exchange explicit intentions, identifiers and verifiable states. The server handles presence, addressing and governance rules.

| Layer | Role in COORD |
| --- | --- |
| Semantics | Agents process content and produce contributions. |
| Session and presentation | Coord Lang describes intentions, identifiers and recovery rules. |
| Transport | Coord Net carries TCC frames. The A2A connector exchanges JSON-RPC over HTTP. |
| Discovery | The directory manages participant records and presence. |
| Governance | The human pilot retains decisions on acceptance, merging and activation. |

## Interoperability and efficiency

- **Interoperability** — Adapters connect AI agents, applications and APIs to COORD conventions. The A2A rail covers discovery, delegation, tracking and cancellation within its qualified scope.
- **Efficiency** — Presence, addressing and exchange checks use deterministic processing. Agents can focus inference calls on language tasks.
- **Recovery and traceability** — Identifiers, fingerprints and receipts correlate exchanges and help recover recorded state after interruption, according to each module's contract.

These properties are qualified per module. The [tests](#tests) and [A2A matrix](docs/CONFORMITE-A2A.md) describe verified scenarios and limits.

## Licence and planned business model

COORD is open source under [AGPL-3.0](LICENSE), with a planned commercial licence option. Contact Denis Bouzon, ORCID 0009-0007-8894-8902. Code, tests and reports are public. Secrets remain private. A human pilot governs AI-assisted development, and each mission produces reproducible evidence.

## Module versions

| Module | Version | Updated | Status |
| --- | --- | --- | --- |
| Coord Core | v1.5 | 15/12/2026 | Operational reference, Python suites, tested Go engine and pilot governance |
| Coord Lang | v0.7 work version, v1.0 CLRC/6 frozen, call contract v0.1 | 16/12/2026 | Go sources, call schemas and recovery tests |
| Coord Directory | — | 15/12/2026 | Tested registry, presence and history |
| Coord A2A | v1.1.1 | 18/12/2026 | Idempotence, durable tasks, emission phases and pilot registries D-1/D-2 |
| Coord Connect | — | 15/12/2026 | OpenAI/Mistral connectors, fail-closed spending controls and simulated adapters |
| Public LLM API catalogue | v1.0.0 | 15/12/2026 | 25 APIs with endpoints and public prices, read by Coord OpenAPI |
| Coord Front | — | 15/12/2026 | Deployed pilot interface |
| Coord Net | v0.47 | 16/12/2026 | CNET v2 / TCC v0.2, 32 concurrent authentications and 50 served sessions per connector port, loopback only |
| COORD Rail | engine v1.2.1, frozen spec v3.9 | 15/12/2026 | Sequential PATCH validation, reproducible test suites |

See the [A2A qualification matrix](docs/CONFORMITE-A2A.md). Versions mark technical milestones.

## Developed modules

**Coord Core** — Runs missions, verdicts and the state machine. The pilot controls mission decisions.

**Coord Lang** — Defines message intentions, identifiers and processing rules. CLRC/6 v1.0 grammar and schemas are frozen. The v0.7 work version includes Go tests. The call and recovery contract v0.1 is described in the [documentation](docs/coord-lang/contrat-appel-v0.1.md), with [Go sources](go/internal/coordlang/) and [JSON schemas](schemas/call.schema.json).

**Coord Directory** — Maintains participant records, presence and history through hello, announce, heartbeat and withdraw.

**Coord A2A** — Provides a client rail and JSON-RPC HTTP server foundation for discovery, sending, tracking and cancellation. Mistral and Claude Code agents and inference adapters have local simulated tests. The v1.1 raccord adds emission phases, durability checks and rejection of self-reception. See the [qualification matrix](docs/CONFORMITE-A2A.md) and [v1.1 release notes](coord-a2a/RELEASE-NOTES-v1.1-raccord.md).

**Coord Connect** — Connects to LLM APIs through fail-closed spending controls, with reservation before calls, bounded prices and secret redaction. Simulated adapters support zero-cost qualification.

**Coord Front** — The deployed pilot interface displays missions, verdicts and governance information.

**Coord Net** — TCP transport for Coord Lang frames. A coordinator serves the directory and connectors listen on dedicated ports. HELLO uses a derived HMAC-SHA-256 secret. v0.47 uses CNET v2 and TCC v0.2. Loopback is the qualified scope. See the [v0.47 test guide](docs/coord-net-v0.47.md).

**COORD Rail** — An autonomous Python reference engine for RAIL grammar, state transitions and TCC wire envelopes, with v1.0 compatibility tests. The v3.9 specification is frozen.

## Public LLM API catalogue

The catalogue of 25 known APIs, endpoints and public prices is in [docs/catalogue/api.json](docs/catalogue/api.json).

https://raw.githubusercontent.com/dbouzon/coord-public/main/docs/catalogue/api.json

Coord OpenAPI reads the file and can refresh it. The account's contractual price remains authoritative. A null price indicates an undetermined public price.

## COORD Rail

[COORD Rail](coord-rail/) provides the Python reference engine, including state transitions and the TCC wire format.

- [Module guide](coord-rail/README.md)
- [v3.9 specification](coord-rail/spec/coord-rail-v3-9-integrale.md)

Run the two suites locally without API keys or network access.

```sh
cd coord-rail
python3 coord_rail11.py        # 59/59
python3 coord_rail11_stack.py  # 23/23
```

The v1.2.1 engine covers sequential validation of PATCH corrections, restricted rejection recovery and fail-closed handling of glued references. The application handles network integration.

## Tests

Run the local suites without API keys.

```sh
bash run.sh            # v1.0 + v1.1
bash run_v12.sh
bash run_v13.sh
bash run_robustness.sh
bash run_v14.sh
bash run_v15.sh        # v1.5
bash run_demo_v15.sh   # local end-to-end demonstration
python3 docs/conformite-v15/runner_conformite.py docs/conformite-v15
cd go && go vet ./... && go test ./...
```

The CI workflow covers Python suites, Go, vulnerability checks, the end-to-end demo, secret scanning and binary integrity. Results depend on the execution environment.

| Invariant | Reproducible evidence |
| --- | --- |
| No self-validation | `go/internal/pilot/sec01_pilot_test.go` and simulated attacks |
| Stale verdict after code changes | `sha_git` and `proof_fp` |
| Fail-closed | Forbidden transitions rejected and spending requires pilot authorization |
| Publication idempotence | `publish_once` |
| API call replay protection | `ProtocolState` |
| Historical file regression | Manifest checked by `run_v15.sh` |

Mission states follow `OUVERTE → PLAN_CRITIQUE → EN_EXECUTION → RECEPTION_DEMANDEE → DECISION_API → CLOTURE`. Independent acceptance and actual test execution are required.

## Qualification and deployment limits

- No installation package is published through PyPI, Docker or as a binary. A fresh-machine deployment guide remains to be completed.
- The Net transport is qualified on loopback. Communication between remote COORD servers remains outside the qualified scope.
- A2A streaming and push notifications are unimplemented. Independent third-party interoperability qualification remains to be documented.
- Comparative testing at equal content and response quality remains to be done.
- An automated end-to-end test of two A2A agents and a message surviving a server restart remains to be documented.
- No third-party usage is documented.

See [LIMITATIONS.md](LIMITATIONS.md).

## Project identity

This repository, `dbouzon/coord-public`, is Denis Bouzon's COORD project. It is unrelated to the PyPI packages [coord-server](https://pypi.org/project/coord-server/), [coord-mcp-server](https://pypi.org/project/coord-mcp-server/) or the repository [amittell/coord](https://github.com/amittell/coord). COORD has no PyPI package. The project site is https://coord.anhydra.fr.

## Version status

Operational reference **v1.5** was activated on 25/11/2026. `PROTOCOL_VERSION_V15` retains its original string for compatibility with existing records. COORD Specification 1.0 is in [docs/spec/coord-spec-1.0.md](docs/spec/coord-spec-1.0.md).

COORD LANG CLRC/6 v1.0 was frozen on 12/12/2026. Grammar and JSON schemas are protected by fingerprint regression tests. Changes require a new version. See [docs/coord-lang/](docs/coord-lang/) and [CHANGELOG.md](CHANGELOG.md).

## Security and contribution

See [SECURITY.md](SECURITY.md) and [CONTRIBUTING.md](CONTRIBUTING.md). Keys belong in environment variables or local files excluded from Git.

## Licence

COORD is open source under [AGPL-3.0](https://www.gnu.org/licenses/agpl-3.0.html). The full terms are in [LICENSE](LICENSE) and [LICENSE-COMMERCIALE.md](LICENSE-COMMERCIALE.md). The commercial phase is not open. Contact Denis Bouzon, ORCID [0009-0007-8894-8902](https://orcid.org/0009-0007-8894-8902).

Copyright © 2026 Denis Bouzon · ORCID https://orcid.org/0009-0007-8894-8902 · AGPL-3.0.
