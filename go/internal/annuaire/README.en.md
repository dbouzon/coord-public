# Directory — registry and common contract (step B, SPEC-COORD-ANNUAIRE-01)

[Version française](README.md) · License: [AGPL-3.0-only](LICENSE) (same as the repository root).

This package is the local participant registry (`coord.directory.v1`, SPEC Coord Lang v0.7) **plus** the common Manager/Directory service (SPEC-COORD-ANNUAIRE-01): access policy and allocation leases.

## Common contract added (branch `vibe/coder-annuaire-58fb3c`, PR #156)

- `politique.go` — per-principal rights administered by Manager, **deny by default**: read, connect per target and profile, sharing (`shared`) and dedicated creation (`dedicated`, a distinct additional right).
- `baux.go` — allocation leases: opaque 128-bit identifier bound to the authenticated principal, the target, the profile and the listener generation; TTL defaults to 90 s, capped at 300 s, set by the server; `shared` listener reuse; `request_id` idempotency (`CONFLICT` on different content); owner-only idempotent release; `VerifierBail` for the HELLO check; operator revocation. The `AllocateurNet` interface is **injected** by Net: no import of Net or Manager, no circular dependency.
- `persistance.go` — `directory_bail` and `directory_meta` tables, `schema_version=2`; on open, the epoch is incremented and **leases of the previous generation are invalidated** (a persisted port does not prove a listener exists).
- No secret is stored or logged; a refusal never reveals a port.

## Out of scope (on purpose)

The CNET v3 wire connection (discovery and data HELLO) is **not** implemented here: it remains blocked by the security validation of addendum A (cryptographic binding of HELLO parameters and anti-replay) by the Net and Rail owners. The Lang v0.7 decoder is unchanged.

## Verification

```
cd go
go test -race -count=1 ./internal/annuaire/
go vet ./internal/annuaire
```
