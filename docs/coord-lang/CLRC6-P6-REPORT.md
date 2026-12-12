# CLRC/6 — Lot P6 report: sidecar (placeholders) + remote session profile

Mission M-COORD-LANG-GEL-01 (issue #97). Branch `mission/lang-gel-01-p6` (VPS commit `7f9a995`, GitHub commit `e0184a8`), **merged to `main` of dbouzon/coord-public as `b15d879`** (PR coord-public#7, pilot-approved). Report date: 2026-12-12.

## 1. Sidecar (spec v6, §7) — `sidecar.go` (5 344 B)
- Atomic placeholder resolution, no repair, no mutation of the input envelope (schema → revision → identifiers → write; failure = nothing applied).
- `__NEW__` in `m`: only for MISSION:DEC subtype `open`, replaced by a hub-generated id (injectable generator, cryptographic default).
- `__CURRENT__`: only as the value of `expected_state_rev` (placement enforced at decode, re-checked defensively), replaced by the mission's current state revision; unknown mission → `E_REFERENCE`.
- `__NEXT__`/`__SIGN__` never accepted in `p` (defensive); the sidecar generates them, the LLM never provides them.
- Poisoned revisions/ids (quotes, backslashes) → `E_REFERENCE` (no JSON injection).

## 2. Remote session profile (spec v6, §9) — `session_distant.go` (11 131 B)
- TLS 1.3 mutual (`RequireAndVerifyClientCert`), client identity by certificate CN, per-participant HMAC secret never transmitted nor exposed to the LLM; unknown participant → immediate close, audited `E_AUTH`.
- `s` and `i` ULID (26-char Crockford base32), fixed at the first message; any change → `E_PAYLOAD`, close.
- `q` u64 initialized at 1 per direction, +1 per non-HB message; HB accepted only on an authenticated session, does not advance `q`, changes no state.
- HMAC-SHA-256 base64url without padding over `UTF8("COORD-LANG-RAIL/6\0") || direction || opcode || canonical JSON (without k)`; verification with `hmac.Equal` (constant time); `k` never enters the signed JSON.
- Replay: identical duplicate `(i,q)` → registered response resent, effect NOT replayed; different content → `E_REPLAY`, close; sequence gap → `E_SEQ_GAP`, close.
- All events audited in the `Journal` hash chain (role `hub`). Key rotation = `Fermer()` + restart with new secrets.

## 3. Tests (19 new, all PASS)
- `sidecar_test.go`: 9 tests — resolution + immutability + audit, `__NEW__` rules, unknown mission, null `m`, out-of-place placeholders, poisoned revision, config validation, pass-through.
- `session_distant_test.go`: 10 tests — HMAC layout, full exchange with HB, identical replay (handler called once), different-content replay, gap, invalid HMAC, changed identity, no-client-cert, config, ULID. Ephemeral certificates generated in the bench, never in the repo.

## 4. Verification (VPS, Go 1.27.4)
| Check | Result |
| --- | --- |
| `gofmt -l` | clean |
| `go vet ./internal/clrc6/` | EXIT=0 |
| `go test ./internal/clrc6/ -count=1` | ok — full P1–P6 suite |
| `-race` | ok, 13.0 s, 0 race |
| Fidelity VPS → GitHub | md5 verified, 4/4 |

## 5. Mission state after P6
- Merged to `main`: P1 (`8636eea`), P2 (`ea3d675`), P3 (`c2c4ec6`), P4 (`61f437c`), P5 (`07889f4`), **P6 (`b15d879`)**.
- Next: P7 — Python codec `clrc6.py` + Go⇄Python cross-conformance on the same vectors.
- All merge decisions remain with the pilot.
