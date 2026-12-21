# Coord Lang v0.7 — Annuaire live

**Coord Lang v0.7 « Annuaire live »** — [Français](README.fr.md) · [Changelog](CHANGELOG.md) · [Licence](LICENSE.md)

**Coord Lang v0.7 "Annuaire live"** — the live participant directory of the
COORD multi-agent orchestration rail. This repository publishes the frozen
SPEC, the reference Go implementation, the full acceptance test suite and
the stress-test report for this release.

> Status: SPEC **frozen** (v0.3, by pilot decision); release **registered frozen** in the version registry (section 14 of the v0.6 SPEC, 2026-12-11). Production activation of v0.7 packets is a separate pilot decision: runtime registries admit v0.7 in workshop mode only for now. License: GNU AGPL-3.0.
> Reference implementation provenance: merge commit
> `28aae6f6b871138916697019abbcf0a42234c4ff`, stress harness
> `bc716fc25ad5d0866758033adac2f58c2dbcda90`.

---

## Why v0.7

Before v0.7, a developer connecting an application to COORD had no way to
ask: *who is on this rail, and who is actually reachable right now?*
Version 0.7 answers this with a live directory: applications and AI
connectors publish a profile, maintain authenticated presence, and any
rail member can consult a consistent, permission-filtered map of the rail.

Everything is fail-closed: unknown operations, unknown fields, unknown
filters and unknown event types are rejected; error payloads never leak
addresses, hidden records or system internals; no secrets, no mission
payloads, no LLM calls, ever.

## Operations (profile `coord.directory.v1`)

| Operation | Purpose | Highlights |
|---|---|---|
| `hello` | Map of the rail | Filters, include options, snapshot-stable pagination (5-min cursors bound to the requester) |
| `heartbeat` | Periodic presence | Server clock authoritative, min quarter-interval, 10/min per address |
| `announce` | Create/update own profile | Pre-provisioned addresses only, server-assigned `participant_id` and revisions |
| `profile.update` | Modify profile | Optimistic locking via `expected_profile_revision` |
| `withdraw` | Voluntary withdrawal | `disabled`, challenges stop, history preserved, operator-only reactivation |
| `presence.response` | Answer a challenge | Lightweight, local, never billable |
| `history` | Event journal | Period / participant / event-type filters, paginated |

Example request (any `DEMANDE` packet carrying the directory payload):

```json
{
  "extension": "coord.directory.v1",
  "operation": "hello",
  "request_id": "p-0042",
  "filters": { "participant_type": ["ai_connector"], "rail_status": ["connected"] },
  "page_size": 100
}
```

Example reply (abridged):

```json
{
  "extension": "coord.directory.v1",
  "operation": "hello.result",
  "request_id": "p-0042",
  "code": "OK",
  "snapshot_id": "snap-00000001",
  "generated_at": "2026-12-11T12:00:00Z",
  "effective_presence_policy": { "interval_seconds": 30, "ttl_seconds": 90 },
  "participants": [
    {
      "participant_id": "inv-000001",
      "participant_type": "ai_connector",
      "coord_address": "redacteur@process-01",
      "profile_revision": 2,
      "presence": {
        "rail_status": "connected",
        "status_source": "heartbeat",
        "status_reason": "HEARTBEAT_VALID",
        "last_seen_at": "2026-12-11T12:00:03Z"
      },
      "access_for_requester": { "can_address": true, "allowed_actions": ["send"] }
    }
  ],
  "page": { "page_size": 100, "next_cursor": null, "complete": true }
}
```

Functional codes: `OK`, `PARTIAL`, `INVALID_REQUEST`, `NOT_AUTHORIZED`,
`RATE_LIMITED`, `CURSOR_EXPIRED`, `PROFILE_REJECTED`,
`STALE_PROFILE_REVISION`, `CHALLENGE_EXPIRED`, `NOT_FOUND`.

## Semantics (normative highlights)

- **Deterministic presence machine**: `registered → connected → stale →
  unreachable`, plus operator-only `disabled` / `revoked`. Direct
  restoration from `unreachable` to `connected` on any valid authenticated
  signal — `stale` is never a quarantine.
- **`unreachable` is an observation, not an authorization**: the participant
  stays addressable and its profile operations remain allowed; challenges
  stop after 24 h.
- **Challenges are lightweight**: 5 s answer window, one retry after 30 s,
  max 2 attempts; no LLM inference, no business action, no billable call.
- **Heartbeat supersedes an in-flight challenge**; operator actions always
  supersede heartbeats.
- **`RATE_LIMITED` has no state effect**: a throttled heartbeat never
  refreshes presence.
- **Snapshot-stable `hello`**: the first page freezes the ordered list and
  profiles; presence is served fresh per page; revoked participants are
  omitted without existence disclosure; cursors are requester-bound and
  expire after 5 minutes.
- **Coordinator clock only**: every transition and timestamp uses the
  coordinator clock; clock injection is reserved for tests and enforced by
  a non-regression test.

## Quick start

```bash
git clone https://github.com/dbouzon/coord.git
cd coord-lang/v0.7
go test ./...     # 24 tests: unit + SPEC acceptance recipes + stress (offline)
```

The module is standalone: a single dependency (`modernc.org/sqlite`), no
network access, no LLM calls, no configuration required to run the suite.

Entry points (package `annuaire`):

- `annuaire.Nouveau()` — in-memory registry;
- `annuaire.Ouvrir(path)` — persistent registry (SQLite, `directory_*`
  tables, idempotent migrations, write-through durability);
- `(a *Annuaire).TraiterDemande(payload, requestID, requester)` — the
  handler entry point: non-directory payloads are returned untouched so the
  v0.6 bus keeps its behavior;
- `(a *Annuaire).DefisEnAttente()` — drains outgoing challenges for the
  coordinator runtime.

## Contents

| Path | Description |
|---|---|
| `docs/coord-lang-v0.7.md` | Frozen SPEC (v0.3, French normative text, validated by two independent AI reviews) |
| `annuaire/` | Reference implementation + tests (acceptance recipes of SPEC section 11, stress tests) |
| `docs/stress-test-report.md` | Stress test report (concurrency, persistence, race detector, bus load) |
| `docs/implementation.md` | Implementation notes: provenance, scope, how to verify the suite |
| `docs/release-notes-v0.7.md` | Release notes |

## Test evidence

- `go test -race` over the full package: **24 tests, zero data races**;
- stress: 16 concurrent workers x 400 mixed operations over 300 participants,
  concurrent SQLite persistence with clean restart, 8 parallel paginators —
  all green (details in the stress report);
- v0.6 bus regression: 30 s load, 4,767 deposits, 0 rejections, 0 errors,
  ~160 deposits/s — no regression.

## Governance

COORD runs under human governance: an AI never creates, approves or closes
a mission alone; merges, immatriculation in the version registry and
production activation are pilot decisions. This v0.7 release is **frozen** and registered in the version registry
(section 14 of the v0.6 SPEC) by pilot decision, after the complete acceptance
recipes (SPEC section 11), concurrent stress runs and cross reviews by OpenAI
and Gemini. Production activation of v0.7 packets remains a separate pilot
decision (SPEC sections 13–14): each deployment's runtime registry still admits
v0.7 in workshop mode only.

## License

Dual-licensing: **GNU AGPL-3.0** (`LICENSE`) — use, study, modify,
redistribute; any derivative served over a network must publish its
sources — plus a **commercial license option** for closed-source
integration without the source-publication obligation. Details in
`docs/LICENSING.md`; contact Denis Bouzon (ORCID 0009-0007-8894-8902) · coordbycoord@gmail.com.

No secrets, no personal data, no customer data in this repository.
