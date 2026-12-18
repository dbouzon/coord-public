# Coord Lang v0.7 — Implementation Notes

This document explains where the published code comes from, what it does and
does not do, and how to verify it independently. It is aimed at developers
who want to study, run or reuse the v0.7 directory module.

## 1. Provenance

- The reference implementation of Coord Lang v0.7 lives in the private COORD
  repository (the coordination rail of a multi-agent orchestration system
  under human governance).
- This folder is an **autonomous extraction** of that implementation,
  published for study and reuse. It is self-contained: it does not import
  any package from the private repository.
- Source provenance: the directory module was merged in the reference
  repository at merge commit `28aae6f6b871138916697019abbcf0a42234c4ff`;
  the stress-test harness was added at
  `bc716fc25ad5d0866758033adac2f58c2dbcda90`.
- The frozen SPEC (`docs/coord-lang-v0.7.md`, normative text in French) was
  not altered in any way. The code is a faithful implementation of that
  SPEC; where the SPEC is silent, the implementation defaults to fail-closed
  (rejecting unknown fields, filters and operations with `INVALID_REQUEST`).
- Integrity: every published file was verified byte-for-byte (SHA-256)
  against the reference extraction before publication.

## 2. What this module is — and is not

It **is**:

- the live participant directory (profile `coord.directory.v1`): an
  in-memory registry (`annuaire.Nouveau()`) with an optional SQLite
  persistence layer (`annuaire.Ouvrir(path)`), implementing `hello`
  (snapshot-stable pagination), `heartbeat` (TTL-driven presence), presence
  challenges, `announce` / `profile.update` / `withdraw` (profile lifecycle
  with optimistic locking), `history` (bounded event journal), and
  per-address rate limiting;
- a **library package**. Its single entry point for a host runtime is
  `(a *Annuaire).TraiterDemande(payload, requestID, requester)`: it decodes
  a directory payload, applies authorization and returns the reply payload.
  Outgoing challenges are drained by the host through
  `(a *Annuaire).DefisEnAttente()`.

It is **not**:

- a server. There is no HTTP, no socket, no process: attaching the
  directory to the v0.6 bus (envelopes, routes, authentication) is the
  responsibility of the coordinator runtime in the reference repository;
- a complete Coord implementation. Only the directory extension is
  published here;
- an LLM integration. No network call, no provider request, nothing
  billable: challenges are local and lightweight by design (SPEC §4.3).

Key presence semantics implemented (SPEC §3.5, §5):

- `unreachable` is an observation, never an authorization decision: the
  participant stays addressable and its profile operations remain allowed;
- restoration from `unreachable` to `connected` is direct, without
  passing through `stale` (acceptance recipe 18);
- a valid heartbeat supersedes an in-flight challenge; operator actions
  always supersede heartbeats;
- `RATE_LIMITED` has no state effect and never refreshes presence. Rate
  counters are in-memory only (SPEC §7): they are not persisted across
  restarts.

Security posture (SPEC §7, §8): unknown operations, fields, filters and
event types are rejected (`INVALID_REQUEST`); error payloads never leak
addresses, hidden records or system internals; no secrets, mission
payloads or personal data are stored, logged or published.

## 3. Verifying the test suite

Requirements: Go toolchain 1.27 or later. No network access, no
configuration, no LLM keys: the single dependency is
`modernc.org/sqlite` (pure Go, no CGO, no external binaries).

```bash
go test ./...        # 24 tests: unit + SPEC acceptance recipes + stress (offline)
go test -race ./...  # same suite under the race detector, zero data races
go vet ./...
```

The test files encode the acceptance recipes of SPEC §11 (numbered 1 to 24),
each with an explicit reference in its header comment: direct restoration
from `unreachable` (recipe 18), snapshot semantics (recipe 21), `RATE_LIMITED`
without state effect (recipe 20), restart-safe persistence (recipe 14),
concurrent `expected_profile_revision` (recipe 16), and so on.

Every timestamp decision uses the coordinator clock (SPEC §5): clock
injection is restricted to tests, enforced by a non-regression test that
fails if any production source file injects an alternative clock.

### Stress test evidence

Real-run stress results (race detector enabled, production toolchain) are
summarized in [`docs/stress-test-report.md`](./stress-test-report.md).

## 4. Naming conventions

Public and internal identifiers use French words
(`Requete`, `Reponse`, `TraiterDemande`, `DefisEnAttente`), matching the
normative French SPEC and the reference repository. This is deliberate:
the SPEC is the contract, and the code mirrors its vocabulary so that each
implementation choice can be traced back to a SPEC clause. Comments mix
French and English. Please do not "translate" the API: a rename would
break the traceability to the SPEC.

## 5. Governance, status, license

COORD runs under human governance: an AI never creates, approves or closes
a mission alone; merges, registry immatriculation and production activation
are pilot decisions.

The normative SPEC text published here is **frozen** (v0.3, frozen by pilot
decision, reviewed by two independent AI systems). The release status,
however, is **draft**: promotion to candidate/frozen release requires the
complete acceptance recipes (SPEC §11), COORD Net compatibility validation
and an explicit pilot decision (SPEC §13, §14).

License: GNU AGPL-3.0 (see [`LICENSE`](../../LICENSE)) with a commercial
licensing option — details in [`docs/LICENSING.md`](./LICENSING.md).
