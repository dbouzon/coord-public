# coord-commun — COORD common services

*[French version](README.md) · [Changelog](CHANGELOG.md) · [Licence](LICENCE.md).*

Version 0.3.0 — T4 (life cycle), including T2 (hook-ups) and T3
(journal and resume) carried over unchanged. Reference module for the
services shared by Connect, Bridge and A2A (SPEC-COORD-COMMUN-01,
arbitrations A2/B2/C2/D2 enacted 2026-12-17, issue #146).

## Purpose

Small versioned Go library (option A2) carrying the minimal shared
contracts. It modifies no frozen protocol, mandates no codec or
authentication mechanism, and mandates no module storage (option B2):
these remain each module's own. `JournalReprise` and `InstanceMemoire`
are reference implementations of the common contracts, not imposed
mechanisms.

## Contents (T2 + T3 + T4)

- `coordcommun/`: Go package, standard library only.
  - T2 — fail-closed admission (`Profil`, `Identite`, `Limites`,
    `AdmettreProfil`), correlation (`Demande`, `Empreinte256`,
    `AdmettreDemande`, `Correler`), `ErreurTransport` (protocol-specific
    code), `Raccord` contract with distinct steps (Admit / Send /
    Receive / Close: polling never re-executes), `ServiceAppel`
    semantics (requester mandatory).
  - T3 — `Reprise` contract: durable reservation of a key with its
    payload fingerprint BEFORE any emission, conflict refused, at most
    one first emission per key (single RESERVE -> EMIS transition),
    observable states `RESERVE` / `EMIS` / `RESOLU` / `ECHEC` /
    `INCERTAIN` aligned with the Connect T3 call journal, NO renaming
    in the modules; `JournalReprise` (append-only fsynced JSONL,
    fail-closed, atomic compaction); common `Verrou` (flock EX|NB;
    Windows: explicit refusal) extracted after a proven A2 similarity.
  - T4 — `Instance` contract: supervised life cycle (arbitration C2:
    the Manager supervises, the pilot decides), DISTINCT and atomic
    transitions `Provisionner` / `Demarrer` / `Arreter` / `Etat`,
    observable states `ABSENTE` / `PRETE` / `DEMARREE` / `ARRETEE` /
    `DEFAILLANTE`; DEFAILLANTE NEVER restarts automatically; declarative
    provisioning `PlanProvision` (0700 directories, 0600 private files,
    NO overwriting); `NomInstanceValide` (injective); `GenererJeton`
    (crypto/rand, 16 bytes minimum); `ValiderAdresseLoopback` (a local
    API listens ONLY on loopback); `JetonValide` (constant time, empty
    expected token refuses EVERYTHING); `InstanceMemoire` (reference
    implementation, injected procedures).
- `MATRICE-FRONTIERES.md`: Connect / Bridge / A2A boundary matrix
  (T2, T3, T4), lock similarity proof, reusable components for J4.
- Fictitious test recipes: `coordcommun/coordcommun_test.go`
  (R-T2-1..R-T2-10), `coordcommun/reprise_test.go` (R-T3-1..R-T3-12),
  `coordcommun/cycledevie_test.go` (R-T4-1..R-T4-12).

## Test bench (fictitious, no cost)

```
cd coord-commun/v0.3
go vet ./...
gofmt -l .
go test -race -count=1 ./coordcommun/
```

## License

[LICENCE.md](LICENCE.md) — AGPL-3.0 + commercial option, see the
repository [LICENSE](../../LICENSE).

No secrets, no personal data, no customer data in this module.
