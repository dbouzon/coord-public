# Coord Lang

**Coord Lang** est le langage d'orchestration du bus des IA de COORD by COORD : des paquets adressés (role@process), une intention à vocabulaire fermé (CONTRIBUTION, VERDICT, DEMANDE, INFO, ECHEC_TECHNIQUE, GOUVERNANCE), une empreinte canonique sha256 anti-replay, une monotonie du tour — et une gouvernance humaine obligatoire par architecture (SEC-01). Voir le README racine.

## Référence courante

- [coord-lang-v0.5.5.md](coord-lang-v0.5.5.md) — spécification **v0.5.5**, **figée le 10/12/2026** après critiques croisées (OpenAI : ACCEPTEE ; Gemini : ACCEPTEE sans réserve). C'est la version normative de référence.
- [rapports/rapport-stress-v0.5.5-2026-12-10.md](rapports/rapport-stress-v0.5.5-2026-12-10.md) — stress de conformité v0.5.5 du 10/12/2026 : 50 000 paquets (empreinte, DUPLICATE_ID, horodatage hors empreinte) et 10 000 paquets (monotonie du tour) : **PASS**.

## Historique

- specs/coord-lang-v0.5.3.md : spécification v0.5.4 (amendements 0.5.1 à 0.5.4 inclus).
- specs/patch-coord-lang-v44.md : consigne d'étiquetage compacte v4.4, parse tolérant.
- rapports/ : stress du parse (v4.4.3), test de charge (2026-12-10).

## Licence

**AGPL-3.0-only + option commerciale** (détenteur des droits : Denis Bouzon, ORCID 0009-0007-8894-8902). Tout usage hors AGPL — exploitation commerciale, redistribution propriétaire, embarquement dans un produit fermé — requiert une licence commerciale écrite préalable (coordbycoord@gmail.com). Aucune licence de marque, logo ou brevet n'est concédée. Droit applicable : droit français, tribunaux de Montpellier.
