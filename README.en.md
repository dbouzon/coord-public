# COORD — low-level coordination for AI agents and applications

## Why COORD?

**A2A delegates. MCP connects tools. LangGraph orchestrates. COORD governs acceptance.**

Agents can communicate, call tools and chain tasks. A mission raises another question **who may accept a deliverable, and on what evidence?**

COORD governs the mission around these exchanges, independently of models and providers.

- **Separation of roles** — An executor cannot accept its own work. An independent evaluator reviews the deliverable.
- **Anchored verdict** — The verdict refers to the deliverable SHA and evidence fingerprint. A change makes the previous acceptance obsolete.
- **Human authority** — Closure, merging and activation remain the human pilot’s decisions.
- **Budget control** — A billable call subject to budget control requires a prior reservation. Without one, the call is refused.

COORD can govern missions using A2A, MCP, LangGraph or conventional applications. Available guarantees depend on the modules and their qualification. The [local demonstration](#try-it-locally) shows rejection of self-validation and fingerprint checking with simulated identities.


COORD organizes missions involving AI agents and applications. A human pilot sets the objective and decides on acceptance. An executor submits work and a separate evaluator reviews it. Decisions refer to a code revision and a fingerprint of the evidence.

[Français](README.md) · [HTML overview](index.html) · [Specification 1.0](docs/spec/coord-spec-1.0.md) · [Changelog](CHANGELOG.md)

COORD provides lightweight low-level coordination protocols. Missions produce deliverables through proposals, criticism and revision, with independent review and a human decision.

## Measured performance

On the historical Rail over Net/TCC loopback benchmark on a single-vCPU VPS, throughput was **2.14–2.87×** that of the HTTP/JSON/TCP control, depending on payload size. This measures protocol throughput and excludes model generation time. Transport guarantees differ. See the [report and limitations](rapport-stress-coord-lang-c-rail.md).

## Try it locally

From the repository root, with Python 3 and no account or API key:

```sh
sh run_demo_v15.sh
```

The demonstration simulates two agents and a pilot. It shows review, correction, acceptance, rejection of self-validation and recovery after interruption. Expect `BILAN DEMONSTRATION: CONFORME` and exit code 0. Identities are simulated, so this does not qualify real provider authentication.

## Server-side coordination

The COORD server governs missions: objectives, roles, states, decisions and evidence remain under human supervision. Depending on the enabled modules, it coordinates exchanges between AI agents and applications. Coord Rail structures dialogue between AI agents, Coord Lang organizes application messages, and Coord Net/TCC transports frames and manages sessions.

Coordination runs without MCP. Firefox provides a lightweight view of server state through the HTTP/JSON gateway without a heavy local COORD engine. The 0.4.2 client is read-only on v1, with reliable download tracking (USER_CANCEL vs technical error) and consent revoked on any piece, producer or text change. The v2 gateway adds local delivery: complete SHA-256 manifest, download, acknowledgement and automatic purge after confirmation.

## COORD Client for Firefox

[COORD Client Firefox 0.4.2](coord-plugin-firefoxe/README.md) displays missions, budget and the event feed exposed by the v1 gateway read-only, with reliable download tracking (USER_CANCEL vs ERREUR) and consent revoked on any piece, producer or text change. The v2 gateway adds local delivery: SHA-256 manifest, file download, acknowledgement and purge. Permissions and counters remain on the server. Connections are restricted to `127.0.0.1`; use an SSH tunnel to an authorized VPS gateway.

The source is published here. Temporary installation on Firefox 140 or later is documented in the guide. Mozilla signing and AMO publication remain to be qualified.

## COORD for VS Code

[coord-vscode 0.8.0](interfaces/coord-vscode/README.md) opens and tracks missions from VS Code: native CNET/TCC/Lang transport over TLS with fingerprint pinning, read-only A0 gateway, per-server-identity secrets (`coord.setSecret` command), explicit call-state consultation (`coord.consultState`), durable call journal before send with no replay after a cut. The changelog reports 74 passing Node tests for version 0.8.0. Install from the published [VSIX or ZIP](interfaces/coord-vscode/releases/). See the [extension journal](interfaces/coord-vscode/CHANGELOG.md). AGPL-3.0-only; no Marketplace publication.

The [experimental Python connector](connecteur/coord-vscode/README.md) exposes a stdio interface and exchanges messages with the Manager through CNET/TCC/Lang. The sealed [mission-vscode definition](go/internal/manager/mission/missionvscode.json) is version 1.0.0. The extension still defaults to the TypeScript transport. Integration of the Python connector into the actual extension remains to be qualified.

The Python suite reports 48 PASS. The Go call harness reports 11 PASS and the Manager API reports 13 PASS with authorized deterministic execution. These are separate benches. Production service jobs remain in memory, non-loopback connections require TLS qualification, and business-level stop is unavailable.

```sh
sh connecteur/coord-vscode/run.sh
(cd go && go build -o /tmp/harnais-vscode ./cmd/harnais-vscode-interop)
python3 connecteur/coord-vscode/qualif_manager_go.py /tmp/harnais-vscode
(cd go && go build -o /tmp/coord-manager ./cmd/coord-manager)
python3 connecteur/coord-vscode/qualif_manager_prod.py /tmp/coord-manager
```

## COORD Linear and mission-linear

The [Python connector](connecteur/coord-linear/README.md) receives authenticated Linear events, persists their state and exchanges messages with the Manager through Coord Net/TCC and Lang. The [mission-linear definition](go/internal/manager/mission/missionlinear.json) v1.0.0 is sealed in the catalog. The pilot explicitly creates and associates an instance with the connector. Simulated execution requires configuration.

The [integration bench](recette/banc-290/qualif_manager.py) reports 12/12 PASS with simulated Linear. [PR #107](https://github.com/dbouzon/coord-public/pull/107) documents qualification and limitations. The bench needs no real Linear or AI calls.

From the repository root on Linux, select a free HTTP port and available CNET ports.

```sh
sh connecteur/coord-linear/run.sh
(cd go && go build -o /tmp/coord-manager-linear ./cmd/coord-manager)
python3 recette/banc-290/qualif_manager.py /tmp/coord-manager-linear 18791
```

The Python suite marks the cross-language check BLOCKED; the Manager bench covers it separately. Keep secrets outside the repository.

## Architecture

| Function | Module | Role |
|---|---|---|
| Governance | Coord Core / Mission | Objectives, roles, transitions and pilot decisions |
| Administration | Coord Manager | Service configuration and supervision |
| Conversation | [Coord Rail](coord-rail/README.en.md) | Grammar for exchanges between AI agents |
| Messages | [Coord Lang](coord-lang/README.md) | Submission, mailbox and acknowledgements between applications |
| Transport | [Coord Net / TCC](coord-net/python/README.en.md) | TCP sessions and frame encoding |
| Discovery | Coord Directory | Participant presence and capabilities |
| Integration | Coord Connect / A2A | External API and agent adapters |

Rail and Lang are distinct exchange profiles. Net/TCC provides transport. Applications own their business decisions and data. Module guides describe their scope and status.

## Versions and evidence

- **COORD v1.5**: operational reference activated on 25 November 2026; [language-neutral specification](docs/spec/coord-spec-1.0.md). Earlier versions remain historical.
- **Rail**: Python engine 1.2.2, dictionary 1.1; [changes](coord-rail/CHANGELOG.md).
- **Lang**: Go v0.7 documentation and Python memory candidate 0.8; [changelog](coord-lang/CHANGELOG.md). The C batching contract is experimental.
- **Net/TCC**: CNET v2 and TCC v0.2; [Python tests](coord-net/python/README.en.md).
- **Directory, Manager, Mission**: roles are described here. See provenance for the distinction between published code and private development qualification.

```sh
sh run_v15.sh
python3 coord-rail/coord_rail11.py
(cd coord-net/python && python3 -m unittest test_tcc test_net)
```

These commands run local suites. For Go, run `go vet ./...` and `go test ./...` from `go/`, using the Go version declared in `go.mod` and access to dependencies.

[Rail and Lang C comparison with HTTP/JSON/TCP](rapport-stress-coord-lang-c-rail.md) · [Rail benchmark](spikes/rail/README.md). Historical measurements used one vCPU on loopback. The workloads differ and do not predict production throughput. The public Rail runner has a Net API incompatibility noted in the index; the report retains historical measurements.

## Provenance and limits

This repository is the public edition, published as versioned modules and dated snapshots from the private development repository. There is no automatic synchronization. `main` is authoritative for the contents of this edition. See [PROVENANCE](PROVENANCE.md) and [LIMITATIONS](LIMITATIONS.md).

## Security and licence

Never publish secrets. Example configurations use fictitious values. See [SECURITY](SECURITY.md) and [CONTRIBUTING](CONTRIBUTING.md).

COORD is offered under two licensing options. [AGPL-3.0](LICENSE) permits private and commercial use subject to its copyleft terms. Distribution and, for modified versions, network access can trigger corresponding-source obligations. A separate [commercial licence](LICENSE-COMMERCIALE.md) may be agreed for proprietary integration without those copyleft obligations, on the terms of the contract. Module notices also apply. Commercial licensing contact [coordbycoord@gmail.com](mailto:coordbycoord@gmail.com).

This repository is dual-licensed: GNU AGPL-3.0 (`LICENSE`) with a commercial option (`LICENSE-COMMERCIALE.md`). No separate restrictions file applies; the scope of any commercial authorisation depends on the applicable contract.

Copyright © 2026 Denis Bouzon · ORCID https://orcid.org/0009-0007-8894-8902

## Project Status & Maintenance

**COORD** is an independent project designed and maintained by Denis Bouzon.

- **Current status** — Active qualification. COORD favors lightweight protocols, deterministic behavior and explicit refusal of unauthorized operations (*fail-closed*).
- **Public edition** — Published specifications, Python and Go reference implementations, connectors and qualification benches.
- **Development** — Work takes place in the private reference repository. Public releases are selected and versioned.
- **Licensing** — GNU AGPL-3.0 with a negotiated commercial option.
- **Maintenance** — Corrections and technical feedback are tracked through [GitHub issues](https://github.com/dbouzon/coord-public/issues).

### Contact

For integration, commercial licensing or publisher partnership inquiries.

- **Official website** — [coord.anhydra.fr](https://coord.anhydra.fr/)
- **Email** — [coordbycoord@gmail.com](mailto:coordbycoord@gmail.com)
- **GitHub** — [dbouzon/coord-public](https://github.com/dbouzon/coord-public)

