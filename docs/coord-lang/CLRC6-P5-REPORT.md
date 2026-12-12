# CLRC/6 — Lot P5 report: local session profile (Unix socket + SO_PEERCRED + UID/GID allow-lists)

Mission M-COORD-LANG-GEL-01 (issue #97). Branch `mission/lang-gel-01-p5` (VPS commit `2457b61`, GitHub commit `028f75e`), **merged to `main` of dbouzon/coord-public as `07889f4`** (PR coord-public#6, pilot-approved). Report date: 2026-12-12.

## 1. Delivered scope (spec v6, §4 — local profile)

### `session_local.go` (4 916 B, gofmt-clean)
- Transport profile over a Unix domain socket (`ProfilLocal`), started with `Demarrer()`, stopped with idempotent `Fermer()`.
- Peer identity via SO_PEERCRED, captured **once, at connection time**, never after (spec requirement).
- UID/GID allow-lists, exact match, UID list OR GID list. **Empty lists authorize nobody** (fail-closed).
- Refused peer: connection closed immediately, audited as `session_locale_refus` with code `E_AUTH`.
- Authorized session: frame loop reusing `LireTrame`/`EcrireTrame` (0x00 marker, ULEB128, 1 MiB cap). HB single-byte keep-alive: no effect, session stays open.
- Ordinary frames dispatched to an injected `TraiteurLocal`; a non-zero returned opcode writes the response frame; any handler error closes the session without repair, audited with the exact rejection code.
- Malformed frame: session closed, audited (`session_locale_trame_invalide`, e.g. `E_FRAME`).
- Every open/refuse/error/stop appended to the `Journal` hash chain (role `hub`, socket path as reference).

### `peercred_linux.go` / `peercred_autre.go` (build tags)
- `linux`: SO_PEERCRED via `UnixConn.SyscallConn().Control`; any error or non-Unix socket → `E_AUTH`.
- `!linux`: no provable identity → `E_AUTH` for everyone. Fail-closed portability; the local profile runs on Linux (CI Ubuntu) only, per plan §6.

### `session_local_test.go` (build tag `linux`): 8 tests, all PASS
1. UID-authorized session: HB + ordinary frame echo round-trip; open audited.
2. GID-authorized session (UID list empty).
3. Empty allow-lists: refusal, socket closed, `session_locale_refus`/`E_AUTH` in the journal.
4. Malformed first byte (0xFF): session closed, `E_FRAME` audited.
5. Handler error (`E_PAYLOAD`): session closed, audited.
6. `Fermer()` then dial fails; double `Fermer` idempotent; double `Demarrer` → `E_STATE`.
7. Config validation: empty path or nil handler → `E_PROFILE`.
8. HB-only burst keeps the session open and responsive.

## 2. Housekeeping included in the lot
- `vault.go`, `vault_test.go`: gofmt-clean state restored (the P4 merge to `main` had lost the final trailing newline, a transfer artifact caught by `gofmt -l` on the VPS). md5 now byte-for-byte identical to the VPS: `a289bdf029654833d0ca902b03e169c0` / `12920be91399e7fd66dc900da105a699`.

## 3. Verification (VPS, Go 1.27.4, branch `mission/lang-gel-01-p5`)
| Check | Result |
| --- | --- |
| `gofmt -l internal/clrc6/` | clean |
| `go vet ./internal/clrc6/` | EXIT=0 |
| `go test ./internal/clrc6/ -count=1` | ok — full P1–P5 suite |
| `go test ./internal/clrc6/ -count=1 -race` | ok, 14.1 s, 0 race |
| Fidelity VPS → GitHub | md5 verified, 6/6 files |

## 4. Mission state after P5
- Merged to `main`: P1 (`8636eea`), P2 (`ea3d675`), P3 (`c2c4ec6`), P4 (`61f437c`), **P5 (`07889f4`)**.
- Next: P6 — `sidecar.go` (placeholder resolution, rejection without repair) + `session_distant.go` (mutual TLS 1.3, constant-time HMAC).
- All merge decisions remain with the pilot.
