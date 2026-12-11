# Coord Lang v0.7 — Stress Test Report

- Date: 2026-12-11
- Target: annuaire v0.7 as deployed (release 28aae6f6) and the v0.6 bus
- Environment: production VPS, Go toolchain 1.27.4, race detector enabled
- Scope: in-process concurrency and persistence stress; loopback bus load.
  No external network, no LLM calls, no billable provider requests, EUR 0.

## 1. Directory (annuaire) — concurrent load

### TestStressAnnuaireConcurrent

- Load: 16 goroutines x 400 mixed operations (paginated hello/snapshots,
  heartbeat, announce, history) over 300 participants, plus 2,000 concurrent
  presence/challenge evaluations; system clock (quotas active).
- Result: PASS in 20.7 s.
- Invariants held: event journal bounded (max 1024 entries), no participant
  lost, no deadlock, no panic.

### TestStressPersistanceConcurrente

- Load: 8 goroutines x 200 heartbeat/announce over 50 participants on a
  persistent SQLite registry; clean close, then reopen.
- Result: PASS in 12.6 s.
- After restart: all 50 records reloaded, profile revisions coherent,
  event history complete.

### TestStressCurseursParalleles

- Load: 8 emitters paginating 100 participants in parallel (page size 13),
  each walking its own snapshot to completion.
- Result: PASS. Zero duplicate or omitted entries; no cursor mixing between
  emitters.

### Race detector

- `go test -race -count=1` over the whole annuaire package
  (24 tests): PASS in 35.5 s, **zero data races detected**.

## 2. v0.6 bus — load test (regression check)

Harness: `cmd/bus-stress`, 30 s, two workshops exchanging real HTTP
packets over the loopback bus (deposit + delivery + ack under load).

| Metric | Value |
|---|---|
| Deposits accepted (HTTP 202) | 4,767 |
| Rejections | 0 |
| Deliveries | 1,194 |
| Acks (HTTP 200) | 1,194 (0 missing) |
| Errors | 0 |
| Steady throughput | ~160 deposits/s |

No regression of the v0.6 bus after the v0.7 directory merge.

## 3. Not covered (pilot decisions pending)

- End-to-end HTTP stress through the public gateway (public ingress);
- GitHub Actions CI matrix (multi-OS) with the race detector.

All results were produced by real executions on the reference VPS; every
PASS above is backed by a command run recorded in the mission reports.
