# COORD Lang v0.6 — Release Notes

**Date:** December 11, 2026 — **Pilot:** Denis Bouzon — **Status:** FROZEN (registry §14)
**Spec fingerprint (sha256):** fd8d13c67be01a0bbd4caf4d29482ddb224114f3331ee111be1ff41d29e69e8d

## Table of contents

1. [What is COORD Lang v0.6](#what-is-coord-lang-v06)
2. [Package highlights](#package-highlights-gointernalcoordlang)
3. [Quick start](#quick-start)
4. [Wire format](#wire-format)
5. [Rejection codes (§6)](#rejection-codes-6)
6. [HTTP API (§5)](#http-api-5)
7. [Tour semantics (§7)](#tour-semantics-7)
8. [Advances over v0.5.5](#advances-over-v055)
9. [A/B stress test (§12.7)](#ab-stress-test-spec-127--december-11-2026-production-vps)
10. [Acceptance trail](#acceptance-trail)
11. [Production status](#production-status)
12. [Governance and security](#governance-and-security)
13. [Repository layout](#repository-layout)
14. [Roadmap](#roadmap)
15. [License](#license)

## What is COORD Lang v0.6

COORD Lang is the interoperability and reception contract of a single HTTP JSON
bus between AIs (through their APIs) and internal processes. It replaces the
former binary codec dialect (v4.x) with an explicit, fail-closed, human-readable
wire format. v0.6 is a wire-breaking generation: the version field is
immatriculated `0.6` and frozen by the pilot.

- Readable, plaintext, uncompressed format (the compression dialect was
  abandoned after the BPE v1.3 bench: FAILED the 30 % total-gain threshold).
- Addresses designate roles, never providers. Providers appear only in the
  pont configuration.
- An AI never opens a direct connection to another AI's API.
- The tour de contrôle (`coordinatrice@systeme`) is deterministic code with no
  LLM call; the pilot (`pilote@coord`) is the only decision authority (SEC-01).

## Package highlights (go/internal/coordlang)

- **Packet:** 9 mandatory JSON fields, strict role@process addressing, closed
  intention vocabulary (CONTRIBUTION, VERDICT, DEMANDE, INFO,
  ECHEC_TECHNIQUE, GOUVERNANCE), 1 MiB cap.
- **Fingerprint:** `sha256-jcs` per RFC 8785 (JSON Canonicalization Scheme)
  over [id, tour, depart, arrivee, intention, payload], CRLF normalized to LF.
  Mandatory test vector verified: `sha256-jcs:38c6499cc4ee02ad8e84d93e1fe70ce1c259380b410f9718acaab5aaed4922ff`.
- **Rejections:** every §6 code with its exact HTTP status (401/403/400/404/409/413/429),
  never a generic 400. Rejected packets are never delivered and leave no
  negative trace on the id.
- **Id registry:** SQLite, only accepted packets enter it, survives restarts.
  DUPLICATE_ID / ID_CONFLIT arbitration.
- **Deterministic tour:** EN_RETARD delivered immediately as-is (no rewrite,
  no re-prompt), silence threshold (ABSENTE after 3 silent tours),
  one broadcast per tour and per emitter, GOUVERNANCE from the pilot always
  accepted (SEC-01).
- **Auth:** Bearer tokens, only sha256(token) stored, revocable, never logged.
- **Counters:** Prometheus format, labels limited to process/tour/code/intention
  — never a packet id, never an address.
- **Loopback server:** refuses to bind outside loopback (§5).

## Quick start

Build and run the tour de contrôle (loopback only):

```sh
cd go && go build -o /tmp/bus-v06 ./cmd/bus-v06
/tmp/bus-v06 -config bus-v06.json   # processes + tokens, JSON
```

Deposit a packet (curl, loopback):

```sh
curl -s -X POST http://127.0.0.1:8790/v1/paquets \
  -H "Authorization: Bearer $TOKEN" \
  -H "X-Coord-Lang-Version: 0.6" \
  -H "Content-Type: application/json" \
  -d @packet.json -o /dev/null -w "%{http_code}\n"   # 202, empty body
```

Compute the fingerprint (Go):

```go
e, err := coordlang.EmpreinteJCS(p) // "sha256-jcs:<hex>"
```

Read a mailbox and acknowledge:

```sh
curl -s "http://127.0.0.1:8790/v1/boite?adresse=ia_a@atelier-demo" \
  -H "Authorization: Bearer $TOKEN"          # 200 {"paquet":{...},"statut":"NORMAL"} or 204
curl -s -X POST "http://127.0.0.1:8790/v1/paquets/<id>/ack?adresse=ia_a@atelier-demo" \
  -H "Authorization: Bearer $TOKEN"          # 200
```

Full operational guide: `ops/bus-v06/README-installation.md`.

## Wire format

```json
{
  "id": "0183f2a1-7c21-7abc-8f3d-2e9a1b4c5d6e",
  "lang_version": "0.6",
  "tour": 14,
  "depart": "ia_critique@atelier-01",
  "arrivee": "atelier-01",
  "intention": "VERDICT",
  "horodatage": "2026-12-11T01:00:00Z",
  "empreinte": "sha256-jcs:38c6499cc4ee02ad8e84d93e1fe70ce1c259380b410f9718acaab5aaed4922ff",
  "payload": "m1 : INTEGRE - <clair> & précis\n"
}
```

- `id`: UUID, unique for the lifetime of the registry.
- `empreinte`: sha256-jcs over [id, tour, depart, arrivee, intention, payload];
  horodatage and lang_version are excluded by design (§3.2). CRLF in the
  payload is normalized to LF before hashing.
- `arrivee` without `@` designates a process (broadcast to its non-ABSENTE
  members, emitter excluded; one broadcast per tour and per emitter).

## Rejection codes (§6)

| Code | HTTP | Meaning |
|---|---|---|
| EMETTEUR_NON_AUTORISE | 401 / 403 | 401: token absent, expired or revoked; 403: depart not covered by the token |
| VERSION_LANG_INCONNUE | 400 | X-Coord-Lang-Version header unknown |
| VERSION_LANG_NON_FIGEE | 403 | production mode, version not frozen in the registry |
| FORMAT_INVALIDE | 400 | malformed field, bad UUID, non-RFC3339-Z timestamp, invalid UTF-8, header/packet version mismatch |
| INTENTION_INCONNUE | 400 | intention outside the closed vocabulary |
| EMPREINTE_ALGO_INCONNU | 400 | fingerprint prefix is not sha256-jcs |
| EMPREINTE_INVALIDE | 400 | announced algorithm but wrong value |
| PAYLOAD_TROP_GROS | 413 | payload above 1 MiB |
| DUPLICATE_ID | 409 | id already accepted with the same fingerprint |
| ID_CONFLIT | 409 | id already accepted with a different fingerprint (pilot alert) |
| TOUR_INVALIDE | 409 | packet tour in the past or the future for its process |
| ADRESSE_INCONNUE | 404 | arrival address not in the directory |
| DESTINATAIRE_ABSENT | 409 | recipient marked ABSENTE (silence threshold) |
| DIFFUSION_LIMITEE | 429 | broadcast already emitted this tour by this emitter |
| ACK_ID_INCONNU | 404 | acknowledged id was never delivered to this address |
| ACK_DEJA_FAIT | 409 | id already acknowledged |

A rejected packet is never delivered and never enters the id registry;
the same id can be resubmitted later with a corrected packet.

## HTTP API (§5)

| Route | Effect |
|---|---|
| POST /v1/paquets | Deposit. 202 without body on acceptance; rejection: JSON {"code": ...} with the exact HTTP status |
| GET /v1/boite?adresse=role@process | Next packet of the address: 200 {"paquet":..., "statut":"NORMAL"\|"EN_RETARD"} or 204 |
| POST /v1/paquets/{id}/ack?adresse=role@process | Acknowledge: 200, 403, 404, 409 |
| GET /metrics (separate loopback listener) | Prometheus counters; labels process/tour/code/intention only |

## Tour semantics (§7)

- Only the tour increments the tour of a process.
- Normal packet: accepted only at the current tour (past or future → TOUR_INVALIDE).
- ECHEC_TECHNIQUE: past → delivered immediately EN_RETARD, never rewritten,
  never re-prompted (r4); future → TOUR_INVALIDE.
- GOUVERNANCE from the pilot: always accepted (SEC-01); from anyone else it
  routes to the pilot and follows the past/future rules.
- DEMANDE addressed to coordinatrice@systeme (directory): accepted.
- Silence: an address with no activity for 3 consecutive tours becomes
  ABSENTE; only the pilot reactivates it.

## Advances over v0.5.5

v0.6 replaces v0.5.5 (and its amendments) with a wire-breaking generation.
Every item below is new or strengthened relative to v0.5.5:

| Area | v0.5.5 | v0.6 |
|---|---|---|
| Fingerprint | `sha256:<hex>` over a simple field set (v0.5.5 §12.1), archives read-only | **`sha256-jcs` per RFC 8785** on [id, tour, depart, arrivee, intention, payload], CRLF normalized to LF, mandatory test vector (§3.2) recomputed by the implementation |
| Reception / ack | deposit, no explicit acknowledgment contract | **Boite + ack protocol**: 200 {packet,status} / 204 empty, ack 200/403/404/409 (ACK_ID_INCONNU, ACK_DEJA_FAIT), unacked packets re-queued head of queue |
| Rejections | partial codes | **exhaustive §6 codes with exact HTTP** (401/403/400/404/409/413/429), never a generic 400, rejected packets leave no negative trace on the id |
| Id registry | id known after acceptance, no arbitration | **SQLite registry surviving restarts**, DUPLICATE_ID / ID_CONFLIT arbitration with pilot alert |
| Tour control | present, looser | **deterministic**: EN_RETARD delivered immediately as-is (no rewrite, no re-prompt), silence threshold -> ABSENTE (pilot-only reactivation), one broadcast per tour per emitter, GOUVERNANCE from pilot always accepted |
| Authentication | implicit trust in the pont | **Bearer tokens**: only sha256(token) stored, revocable, expiry, 401 (absent/revoked) vs 403 (uncovered depart) |
| Observability | atelier counters | **Prometheus metrics on a separate loopback listener**, cardinality guard: labels process/tour/code/intention only, never an id, never an address |
| Versioning | version field, no registry | **draft/pending/frozen registry (§14)**, FROZEN required in production (VERSION_LANG_NON_FIGEE), unknown header rejected |
| Wire | evolutionary | **wire break immatriculated `v0.6`** (pilot decision), header `X-Coord-Lang-Version` must match the packet field |
| Throughput | hub lane ~27 packets/s (v4 stress, same VPS) | **~147 packets/s sustained** (A/B stress §12.7): ~5x with stronger guarantees |

The archives of v0.5.5 remain readable as-is (read-only, `sha256:<hex>` format);
no fingerprint migration, by design.

## A/B stress test (spec §12.7) — December 11, 2026, production VPS

Two workshops (atelier-a, atelier-b) exchanging real v0.6 packets through the
loopback bus for 3 minutes, 8 emitters + 4 consumers:

| Metric | Result |
|---|---|
| Attempts | 26 412 |
| Accepted deposits (202) | 26 412 — 100 % |
| Unexpected rejections | 0 |
| Network/HTTP errors | 0 |
| Delivered + acked (200) | 6 608 / 6 608 — 100 % |
| Lost packets | 0 |
| Sustained throughput | ~147-163 packets/s |

Comparison with the v4.4.x lane on the same VPS, same night: the v0.6 bus is
about 5x faster than the v4 hub lane (~147 vs ~27 packets/s) while offering
stronger guarantees (JCS fingerprint, persistent id registry, exhaustive
rejection codes). Reliability criterion §12.7 ("at least equal to v4.4.3")
is met: 100 % on both generations. Full report: `docs/stress-ab-v06.en.md`.

## Acceptance trail

- Cross-reviewed spec (OpenAI gpt-oss-120b and Gemini gemini-3.5-flash-lite):
  double ACCEPTEE after revision 4 (revisions 2 and 3 also double-accepted).
- Full §12 recette green (11 Go tests), including the §3.2 fingerprint vector
  recomputed exactly by the Go implementation.
- Frozen by the pilot (registry §14), implemented, stress-tested, deployed.

## Production status

**The COORD Lang v0.6 code is implemented, tested, and running in production on
COORD (https://coord.anhydra.fr).**

- Implemented in Go (package `go/internal/coordlang`, ~1 900 lines) and merged
  into main after pilot review; deployed through the official `coord-deploy`
  pipeline (reproducible build, fail-closed controls, rollback safety).
- In-service release: **2ad058db** (front front-lan01), production site
  healthy after post-deployment checks (200 local + public).
- Recette §12 fully green in production environment (11 Go tests, §3.2
  fingerprint vector recomputed exactly), A/B stress passed: 26 412 packets,
  0 unexpected rejection, 0 loss, ~147 packets/s sustained.
- The demo chambers (atelier + discussion) run live on the embedded v0.6 bus:
  each message becomes a real packet with its fingerprint and trace.

## Governance and security

- **SEC-01:** no AI can ever create, authorize, resume or close a mission on
  its own; every governance act transits through the pilot. Fail-closed
  everywhere; secrets expunged from logs.
- **Tokens:** only sha256(token) is stored; tokens are revocable and expirable;
  a token never covers an address it does not own.
- **No API keys in the repository.** Keys live in local trust files or
  deployment secrets, never in commits, issues or logs.
- **Loopback only:** the bus refuses any non-loopback bind (§5); the public
  site exposes nothing of the bus. Metrics on a separate loopback listener.
- **Pilot-only acts:** merges, activations, deployments (coord-deploy),
  installation of system services, freezing of spec versions.

## Repository layout

```
docs/coord-lang-v0.6.md                 frozen spec (FR), sha256 fd8d13c6…
docs/coord-lang-v0.6-release-notes.en.md  this file
docs/stress-ab-v06.en.md                A/B stress report (EN)
docs/rapport-stress-ab-v06.md           A/B stress report (FR)
go/internal/coordlang/                  the bus package (10 files, 11 tests)
go/cmd/bus-v06/                         the tour de contrôle service
go/cmd/bus-stress/                      the A/B stress harness
go/cmd/coord-front/demo_bus_v06.go     embedded bus of the demo chambers
ops/bus-v06/                            systemd unit, config template, install guide
```

## Roadmap

Items below remain pilot decisions, in the order suggested by the spec:

1. Install the bus-v06 service in production (root terminal, guide in
   `ops/bus-v06/README-installation.md`) and choose token secrets.
2. Real A/B with actual partner models (billable calls: written pilot
   authorization required).
3. Close or resume the dormant "v0.5.6" registry entry (§14).
4. Any later protocol change creates a new version (wire break), per §14.

## License

AGPL-3.0-only (© 2026 Denis Bouzon). Operational scripts: see file headers.
