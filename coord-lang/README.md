# Coord Lang

**Coord Lang** est le langage d'orchestration du bus des IA de COORD by COORD : des paquets adressés (role@process), une intention à vocabulaire fermé (CONTRIBUTION, VERDICT, DEMANDE, INFO, ECHEC_TECHNIQUE, GOUVERNANCE), une empreinte canonique sha256-jcs anti-replay, une monotonie du tour — et une gouvernance humaine obligatoire par architecture (SEC-01). Voir le README racine.

## Référence courante

- [coord-lang-v0.6.md](coord-lang-v0.6.md) — spécification **v0.6**, **figée le 11/12/2026** (FROZEN §14, sha256 fd8d13c6…) après critiques croisées (OpenAI : ACCEPTEE ; Gemini : ACCEPTEE). Implémentée en Go (go/internal/coordlang), testée (11 tests verts), **en production sur coord.anhydra.fr** (release 2ad058db). C'est la version normative de référence.
- [coord-lang-v0.6-release-notes.en.md](coord-lang-v0.6-release-notes.en.md) — notes de release v0.6 (EN) : quick start, wire format, codes de rejet, API HTTP, sémantique des tours, avances vs v0.5.5, stress A/B, gouvernance, roadmap.
- [rapports/rapport-stress-ab-v0.6-2026-12-11.md](rapports/rapport-stress-ab-v0.6-2026-12-11.md) — stress A/B v0.6 vs v4.4.x : 26 412 paquets en 3 min, 100 % acceptés, 0 rejet, 0 perte, ~147 dépôts/s (~5x la voie hub v4) ; critère §12.7 tenu.
- [comparaison-coord-lang-v0.6-vs-a2a.md](comparaison-coord-lang-v0.6-vs-a2a.md) — position de COORD Lang v0.6 face au standard A2A (Agent2Agent) : deux périmètres distincts, longueur d'avance pragmatique pour l'orchestration pilotée fail-closed.

## Historique

- [coord-lang-v0.5.5.md](coord-lang-v0.5.5.md) : spécification v0.5.5, figée le 10/12/2026 (critiques croisées OpenAI/Gemini ACCEPTEE). Référence normative avant la v0.6.
- [rapports/rapport-stress-v0.5.5-2026-12-10.md](rapports/rapport-stress-v0.5.5-2026-12-10.md) : stress de conformité v0.5.5 du 10/12/2026 : **PASS**.
- specs/coord-lang-v0.5.3.md : spécification v0.5.4 (amendements 0.5.1 à 0.5.4 inclus).
- specs/patch-coord-lang-v44.md : consigne d'étiquetage compacte v4.4, parse tolérant.
- rapports/ : stress du parse (v4.4.3), test de charge (2026-12-10).

## Licence

**AGPL-3.0-only + option commerciale** (détenteur des droits : Denis Bouzon, ORCID 0009-0007-8894-8902). Tout usage hors AGPL — exploitation commerciale, redistribution propriétaire, embarquement dans un produit fermé — requiert une licence commerciale écrite préalable (coordbycoord@gmail.com). Aucune licence de marque, logo ou brevet n'est concédée. Droit applicable : droit français, tribunaux de Montpellier.
