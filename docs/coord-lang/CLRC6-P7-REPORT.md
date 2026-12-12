# CLRC/6 — Lot P7 report: Python codec + Go⇄Python cross-conformance

Mission M-COORD-LANG-GEL-01 (issue #97). Branch `mission/lang-gel-01-p7` (VPS commit `a1351c6`, GitHub `79500b0` + `34d546f`), **merged to `main` of dbouzon/coord-public as `5692062`** (PR coord-public#8, pilot-approved). Report date: 2026-12-12.

## 1. Python reference codec — `clrc6.py` (17 276 B, stdlib only)
- Strict mirror of the Go codec: 12-opcode registry (version bits first → E_VERSION, then whitelist → E_OPCODE), framing (0x00 marker, minimal ULEB128 ≤ 3 bytes with non-minimal rejection, body 1..1 MiB, HB single byte, unambiguous 0x13 in body).
- Strict envelope decode: local {m,p}, remote {m,p,v,s,i,q,k}; duplicate keys, unknown keys, floats, NaN/Infinity, residue after the object, out-of-place placeholders → E_PAYLOAD; v≠6 → E_VERSION; missing k → E_PROFILE; q<1 → E_PAYLOAD.
- Closed payload schema registry per (opcode, sub-type): unknown sub-type → E_OPCODE; unknown/missing field → E_PAYLOAD; int bounds (f/pf 1..2^31-1, progress 0..100); grant amount 0 → E_POLICY; EUR only; scope whitelist; `__CURRENT__` only in expected_state_rev; all placeholders forbidden elsewhere; int64 range enforced.
- Fail-closed everywhere: `Rejet` with the closed 16-code registry; the codec never repairs, completes or interprets.

## 2. Cross-conformance (gate: 100 % of vectors agreeing)
- Shared bank `recette/clrc6/vecteurs_codec.json`: 72 machine-readable vectors (opcodes, frame encode/decode, ULEB128 edge cases, HB-in-body, local/remote envelope rejections including the P2 review vectors, payload subtypes, bounds, placeholders, grant rules).
- Python: `runner_concordance.py` (reference adapter, implements nothing) → 72/72 OK.
- Go: `go/internal/clrc6/vecteurs_test.go` replays the same bank → 72/72 OK.
- **Go and Python agree on 100 % of the 72 vectors.**

## 3. Verification (VPS, Go 1.27.4 / Python 3.x)
| Check | Result |
| --- | --- |
| `bash run_clrc6.sh` | 32/32 battery, 72/72 vectors |
| `gofmt -l` | clean |
| `go vet ./internal/clrc6/` | EXIT=0 |
| `go test ./internal/clrc6/ -count=1` | ok, incl. TestVecteursCodec 72/72 |
| `-race` | ok, 13.5 s, 0 race |
| Fidelity VPS → GitHub | md5 verified, 10/10 |

Housekeeping: final-newline restore on the four P6 files (GitHub-blob transfer artifact, caught by `gofmt -l`, same as P5).

## 4. Mission state after P7
- Merged to `main`: P1 `8636eea`, P2 `ea3d675`, P3 `c2c4ec6`, P4 `61f437c`, P5 `07889f4`, P6 `b15d879`, **P7 `5692062`**.
- Next: P8 — replay of flow01/mvps01/oa81/v1.5 scenarios + concurrent local/remote sessions in the same mission (full gel test).
- All merge decisions remain with the pilot.
