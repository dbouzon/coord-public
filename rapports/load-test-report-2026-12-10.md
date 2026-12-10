# Coord Lang load test report — 2026-12-10

**Pilot:** Denis Bouzon. **Environment:** production VPS (1 CPU, production service running), Go 1.27.4, label parser v4.4.3.

## Scope

Load campaign on the Coord Lang label parser: sustained volume in series, concurrent parsing, and a long-run volume test. Temporary test harness (not committed); fail-closed assertions on exact counts: no label guessed, no out-of-format line counted as valid.

## Results

| Test | Volume | Valid labels | Out-of-format | Duration | Throughput | Result |
|---|---|---|---|---|---|---|
| Series | 200 000 lines | 150 000 | 50 000 | 38.9 s | ~5 140 lines/s | PASS |
| Concurrent (8 workers) | 200 000 lines | 150 000 | 50 000 | 38.7 s | ~5 172 lines/s | PASS |
| Long run (series) | 1 000 000 lines | 750 000 | 250 000 | 3 m 52 s | ~4 300 lines/s (*) | PASS |

(*) Long run measured while residual load-test processes were still finishing; reference serial throughput on the single core is ~5 100-5 600 lines/s.

## Input mix

Each run rotated the same 8 line shapes: plain label, accented id with bold Markdown label, REJETE with multi-dash reason, RESERVE without reason, bold id glued to the colon, plain prose (out of format), accented reason text, leading spaces.

## Findings

- **Exact counts everywhere.** Every run reproduced the expected 6/8 valid and 2/8 out-of-format split; no label was lost, invented, or mis-assigned.
- **Concurrency-safe.** The 8-worker run produced identical counts. On a single CPU no throughput gain is expected; the test primarily validates parser safety under concurrent callers (no shared-state drift).
- **Fail-closed confirmed at scale.** Out-of-format lines are ignored, never guessed.
- Throughput is consistent with the previous stress test (200 000 lines / 35.5 s).
- Known tolerance gap (candidate for a future v4.6 amendment): bold id glued to the colon ("**ia_archiviste**: LABEL") decodes the id but not the label; correctly counted out of format.

## Hygiene

Temporary test file, test binary, and logs were deleted after the run. No commit of the harness; repository merges remain a pilot decision.
