# Coord Net

[English](README.en.md) · [Changelog](CHANGELOG.md) · [Licence](LICENSE.md)

**Coord Net** est le rail réseau de COORD : il transporte les trames Coord Lang (et TCC) entre la coordinatrice et les connecteurs, en TCP/IP, avec un HELLO vérifié par secret dérivé et un comportement fail-closed.

Ce répertoire est le **répertoire module unique** de Coord Net sur `main` du dépôt privé : chaque nouvelle version du module y est publiée (spécification, recettes, rapports). L'implémentation de référence vit dans `go/internal/coordrail` (module Go du dépôt) ; les sources font foi, ce répertoire rassemble et versionne les documents du module.

## Versions

### v0.47 — capacité de service (16/12/2026)

- [v0.47/coord-net-v0.47.md](spec/coord-net-v0.47.md) — recette et commandes : CNET v2 et TCC v0.2, HELLO sans repli vers v1, corrélation des reçus et reprise avec le même identifiant et la même empreinte ; limite de 32 connexions en phase HELLO et de 50 sessions servies par port de connecteur (la 51e session est fermée sans accord). Fusion dans `main` au merge `efc5c554` (PR #121, M-COORD-NET-STRESS-02).

### Jalon Lang–TCC / CNET v2 (16/12/2026)

- Négociation CNET v2 pour la découverte et les connexions de données ; le premier profil transporte TCC v0.2 avec un plafond de 65 535 octets par trame complète ; adaptateur Go Lang–TCC pour `INFO`, reçu d'admission corrélé à l'identifiant et à l'empreinte du paquet Lang, reprise après perte du reçu. Fusion dans `main` au commit `08f7c7a` (PR #118). Spécification Lang–TCC v1.0 figée (dossier Drive du projet).

### v0.45.5 — rail TCP/IP (figée le 13/12/2026)

- [v0.45.5/coord-net-v0.45.5.md](spec/coord-net-v0.45.5.md) — spécification **figée** : la coordinatrice sert la carte sur le port fixe 49152, les connecteurs écoutent dans la plage 49153-49280 (tirage + bind), le client parle ensuite en direct au connecteur ; HELLO vérifié par secret dérivé HMAC-SHA-256 ; réponses longues en PARTIAL puis OK (max 16 Mio) ; keepalive TCP ; loopback seul. Filiation complète (v0.44 → v0.45.5, dont une proposition v0.46 écartée dans cette filiation) dans la spec.
- [v0.45.5/rapports/coord-net-stress-p1-p9.md](../../docs/rapports/coord-net/coord-net-stress-p1-p9.md) — recettes de conformité R1-R20 et stress P1-P9 : **9/9 PASS** (200 cartes, mutations concurrentes, 24 Mio exacts en parallèle, 150 HELLO invalides, saturation backlog, 30 itérations sans fuite de goroutines).

## Convention

Chaque nouvelle version du module Coord Net est publiée dans ce répertoire : spécification au figeage, recette et rapports à la qualification. L'édition publique (`coord-public`) reçoit la même structure par propagation, après fusion privée, sur décision du pilote.

## Licence

**AGPL-3.0-only + option commerciale** (détenteur des droits : Denis Bouzon, ORCID 0009-0007-8894-8902). Tout usage hors AGPL requiert une licence commerciale écrite préalable (coordbycoord@gmail.com). Droit applicable : droit français, tribunaux de Montpellier.
