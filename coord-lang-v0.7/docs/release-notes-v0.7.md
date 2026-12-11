# Coord Lang v0.7 — Release Notes

## Coord Lang v0.7 — live directory (annuaire)

Version 0.7 adds the live participant directory to the COORD rail
(profile `coord.directory.v1`).

### Added

- `hello`: paginated rail map with filters, include options and
  snapshot-stable cursors (5-minute expiry, requester-bound);
- `heartbeat`: authenticated presence, coordinator clock authoritative,
  quarter-interval minimum, per-address quota;
- `announce` / `profile.update` / `withdraw`: profile lifecycle for
  pre-provisioned addresses; optimistic locking via
  `expected_profile_revision`; system fields immutable by announcers;
- `presence.challenge` / `presence.response`: lightweight, non-billable
  presence challenges (5 s answer window, single retry after 30 s,
  max 2 attempts, then `unreachable`; challenges stop after 24 h);
- `history`: bounded, paginated event journal (period, participant and
  event-type filters);
- SQLite persistence (`directory_*` tables), idempotent migrations,
  write-through durability, restart-safe;
- functional error codes: OK, PARTIAL, INVALID_REQUEST, NOT_AUTHORIZED,
  RATE_LIMITED, CURSOR_EXPIRED, PROFILE_REJECTED, STALE_PROFILE_REVISION,
  CHALLENGE_EXPIRED, NOT_FOUND — fail-closed, no information leakage.

### Semantics (normative highlights)

- `unreachable` is a presence observation, never an authorization decision;
  a participant stays addressable and its profile operations stay allowed;
- direct restoration from `unreachable` to `connected` on any valid
  authenticated signal (heartbeat or successful challenge), without
  transiting through `stale`;
- a valid heartbeat supersedes an in-flight challenge; operator actions
  always supersede heartbeats;
- `RATE_LIMITED` never refreshes presence and never counts as a signal.

### Status

Released 2026-12-11. v0.7 is registered in the version registry (section 14 of
the v0.6 SPEC) with status `frozen`, by pilot decision, after: the full
acceptance recipes (SPEC section 11, recipes 1-24, including the release
harness covering revocation, rail/upstream state separation,
confidentiality, non-billable challenges, observability and error
leak-proofing), concurrent stress runs, and cross reviews by OpenAI and
Gemini. Production activation of v0.7 packets remains a separate pilot
decision: each deployment's runtime registry still admits v0.7 in workshop
mode only.

### Sources

Reference implementation and SPEC frozen at merge commit
`28aae6f6b871138916697019abbcf0a42234c4ff`; stress harness added at
`bc716fc25ad5d0866758033adac2f58c2dbcda90`; release harness (recipes 7, 8,
12, 13, 17, 23) at `4bde18b`. License: GNU AGPL-3.0.
