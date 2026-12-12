# Comparative report — A/B stress: COORD Lang v0.6 bus vs v4.4.x lane (M-COORD-LANG-V06)

**Date:** December 11, 2026 — **Pilot:** Denis Bouzon — **VPS coord.anhydra.fr (Go 1.27.4)**

## Scope and protocols

Criterion §12.7 requires "reliability at least equal to v4.4.3". The v4 and
v0.6 protocols do not measure the exact same lane: the table below compares
the real lanes of each generation, on the same VPS, the same night.

## Measurements (same VPS, Dec 11, 2026)

| Lane | Test | Volume | Result | Duration | Throughput |
|---|---|---|---|---|---|
| v0.6 bus | A/B loopback stress (2 workshops, deposit+delivery+ack) | 26 412 packets / 3 min | 26 412 accepted, 0 rejection, 0 error, 0 missing ack | 180 s | ~147 packets/s |
| v4 hub (Coord Net) | TestStressHubPaquets (SQLite, TERMINE) | 500 packets | PASS | 18.70 s | ~27 packets/s |
| v4 Lang-Net pivot | TestStressPontLangNet (full round-trips) | 200 | PASS | 7.46 s | ~27 rt/s |
| v4 labeling | TestStressParseEtiquette (200 000 lines, accents) | 200k lines | PASS | 2.31 s | ~87k lines/s |

## Reading

1. **Reliability:** 100 % on both generations (fail-closed everywhere, no
   unexpected rejection, no loss): the §12.7 criterion is met.
2. **Throughput:** the v0.6 bus lane (~147 durable deposits/s, sha256-jcs
   fingerprint + persistent SQLite registry) is ~5x faster than the v4 hub lane
   (~27 packets/s). Caveat: the two lanes do not offer identical features —
   the v4 hub carries the EN_ATTENTE→TERMINE multi-node logic by fsync; the
   figure compares complete paths, not iso-functional implementations.
3. **Reproducibility:** v0.6 stress via `go/cmd/bus-stress -duree 3m`;
   v4 stress via `go test ./internal/coordnet/ -run TestStress` and
   `go test ./cmd/coord-front/ -run TestStressParseEtiquette`.

## Limits

- No LLM calls: the full "real" A/B (actual models, billable calls) remains
  subject to the pilot's written authorization.
- The v0.6 stress is a continuous 3-minute run; no progressive ramp-up.
