# Coord Lang v0.7 — Release Notes (draft)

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

Draft. Production activation, immatriculation in the version registry and
frozen/candidate promotion remain pilot decisions gated on the full
acceptance recipes (SPEC section 11), COORD Net compatibility validation
and this publication.

### Sources

Reference implementation and SPEC frozen at merge commit
`28aae6f6b871138916697019abbcf0a42234c4ff`; stress harness added at
`bc716fc25ad5d0866758033adac2f58c2dbcda90`. License: GNU AGPL-3.0.
