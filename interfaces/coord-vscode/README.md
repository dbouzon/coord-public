# COORD for VS Code (coord-vscode)

Autonomous VS Code extension to open a mission on a COORD server, retrieve a
mission and follow AI exchanges from VS Code. COORD remains responsible for
coordination, rights, states, decisions and persistence. MCP stays optional.

## Version 0.7.0

`coord.openMissionVscode` sends `mission-vscode.open` over CNET/TCC and Coord Lang after confirmation. The task is required; repository, branch and instructions are optional. Coord Rail remains on the server.

The Manager definition is a draft and business execution remains disabled (`503 EXECUTION_NON_CONFIGUREE`). The reported VPS replay used the TypeScript client and Go harness. At 50 clients, 972/1000 calls succeeded and 28 connections were refused. See the [strike report](https://github.com/dbouzon/coord/pull/276#issuecomment-8147580631).

## Status

Lots P0–P5 of M-COORD-VSCODE-01 (#246) are implemented and received as
conformant: pinned dependencies, native CNET v2 / TCC v0.2 / Lang v0.6
transport over TLS, read-only A0 gateway view, mission open/resume/refresh
commands, optional read-only mission detail webview, bounded timeouts and
per-server-identity secret storage. P6 packages the VSIX. P7 qualified the 0.6.0 artifact on the VPS.
Version 0.6.1 adds secret provisioning and server identity corrections.

## Layout

- `src/protocol/` — types, codec and validation, independent of VS Code
- `src/transport/` — TCP/TLS connection and network cycle (`node:net`, `node:tls`)
- `src/mission/` — mission client, controller and displayed state
- `src/views/` — activity bar tree and status bar
- `src/commands/` — open, resume and refresh commands
- `src/host/` — configuration, secrets and lifecycle
- `tests/` — unit tests, `demo/` — simulated server scenario

## Build

```sh
npm install
npm run compile
node out/tests/extension.test.js
npm run package
```

Requires a VS Code-compatible host (Node.js embedded in VS Code). No Python,
Go, SQLite or local server is needed on the developer workstation.

## Commands

- `COORD: Open mission` (`coord.openMission`)
- `COORD: Resume mission` (`coord.resumeMission`)
- `COORD: Refresh` (`coord.refresh`)
- `COORD: Mission detail` (`coord.missionDetail`, command palette and
  context menu of mission nodes)
- `COORD: Set server secret` (`coord.setSecret`, provisions the token for the
  current server identity; the identity key covers address, both ports, TLS
  name and fingerprint)

## Configuration

All settings live under `COORD` and are read from the user scope only;
workspace overrides of the sensitive settings are ignored.

| Setting | Default | Purpose |
| --- | --- | --- |
| `coord.server.address` | `127.0.0.1` | COORD server host or IP (user scope only) |
| `coord.server.port` | `7700` | COORD server TCP port (native CNET discovery) |
| `coord.server.gatewayPort` | `8090` | A0 read-only gateway port on the same host (user scope only) |
| `coord.server.tlsName` | `""` | Expected TLS hostname outside loopback |
| `coord.server.trustFingerprint` | `""` | Trusted SHA-256 fingerprint of the server certificate |

The connection secret is provisioned with `coord.setSecret` and stored in the
VS Code SecretStorage under a key derived from the full server identity
(`sha256(address|port|gatewayPort|tlsName|fingerprint)`); a modal confirmation
is shown before any transfer when the identity changes.

## Limits

- Plain TCP is refused outside loopback; TLS with a server name is required.
- The A0 gateway is strictly read-only; mission writes go through the native
  CNET/TCC/Lang transport only.
- A cut before or after the admission receipt is reported as
  `UNKNOWN`/`indetermine` with the `requestId` and the original parameters
  kept and displayed. There is no automatic retry and explicit replay stays
  disabled until the server contract guarantees business idempotence
  (Lang v0.6 clause r2 only guarantees id/empreinte/payload identity):
  consulting the call state (`coord.lang.call.state.v1`) is the preferred
  resolution path.
- The last business call and the last state consultation are tracked
  separately; a refresh never overwrites the business call.
- On identity change, a secret transfer is proposed only if the destination
  identity has no secret yet; the destination secret is re-checked
  immediately before the write and is always preserved, as are the secrets of
  other identities.
- Mission details beyond the first 20 are loaded on demand via A0
  (`coord.missionDetail`, command palette and context menu); a failed detail
  is isolated per mission and reported as unavailable while the list is kept;
  a list failure is distinguished from a genuinely empty list.
- The truncation indicator is kept even when proofs are present.
- Server settings are `application`-scoped; workspace-level overrides are
  ignored on read even if legacy workspace settings exist.
- A0 gateway: strictly read-only HTTP(S) on `coord.server.gatewayPort`
  (default 8090, same host). The extension sends no application credential;
  outside loopback TLS with server name is required **and certificate
  fingerprint pinning is mandatory** (an empty fingerprint is rejected by
  the A0 client). Responses are capped at 1 MiB and stream errors/aborts are
  surfaced as errors.
- `coord.consultState` explicitly consults the state of a call via its real
  `request_id` (last business call by default) — no automatic replay.
- The mission detail webview is read-only: scripts disabled, CSP
  `default-src 'none'`, HTML escaped.
- vsce does not produce bit-identical VSIX files across builds (zip entry
  timestamps); the published SHA-256 fingerprint identifies the exact
  artifact built once and qualified on the VPS (P7).

## VSIX

```sh
npm run package        # vsce package -> coord-vscode-0.6.1.vsix
sha256sum coord-vscode-0.6.1.vsix
code --install-extension coord-vscode-0.6.1.vsix
```

The qualified 0.6.1 VSIX SHA-256 is
`dffe504e395cbf2600133c7c9298032f2c2673fe39b84ee11504e4d3e3badeed`
(see PR #249 and issue #246). The VPS
qualification report for `main` after merge `92144cb` records `tsc` and 40 tests
passing. A rebuild from `main` matched all 43 files in the qualified VSIX byte
for byte; the ZIP hash differed due to entry timestamps. This comparison
predates the documentation-only changes described in the changelog.

To replay the CI checks after installing dependencies, run:

```sh
npx tsc -p ./
node out/tests/extension.test.js
```

Expected output includes `ALL TESTS PASS`. The real editor qualification used
headless VS Code; interactive secret entry remains for the pilot to verify.

## License

AGPL-3.0-only for COORD works (`LICENSE`), with the commercial option described
in `LICENSE-COMMERCIALE.md`.
