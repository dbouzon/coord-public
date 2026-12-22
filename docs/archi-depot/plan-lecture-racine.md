<!--
Copyright © 2026 Denis Bouzon | ORCID https://orcid.org/0009-0007-8894-8902 | SPDX-License-Identifier: AGPL-3.0-only
-->

# Plan de lecture racine — README FR/EN et index.html (proposition lot 1)

Mission M-COORD-ARCHI-DEPOT-01 (issue #241). Proposition de structure pour l'écran d'accueil, conforme à la SPEC v0.2 (objectif : trois ensembles lisibles — protocols/, go/, interfaces/ ; parcours « Essayer COORD » et « Implémenter les protocoles »). La rédaction effective des fichiers racine fera l'objet d'un lot dédié ; ce document fixe le plan.

## index.html (racine, statique — décision D4)
1. Présentation : COORD, orchestration sous gouvernance humaine.
2. Parcours A — Essayer COORD : `sh run_demo_v15.sh` (aucune clé, code de sortie 0 attendu, résultats attendus explicités).
3. Parcours B — Implémenter les protocoles : docs/spec/coord-spec-1.0.md, vecteurs, batteries ; décomptes de vecteurs contextualisés (D7) : ne pas afficher de total unique avant rapprochement 22/22 vs 25/25.
4. Plan des modules avec statuts de qualification rattachés aux commandes.

## README.md (FR) — sections
1. Coordination serveur en premier écran (gouvernance, missions, verdicts, pilote).
2. Trois ensembles : protocols/ (autonomes, sans serveur ni SQLite), go/ (moteur, applications, persistance), interfaces/ (IA, web, Firefox lecture seule, pilote ; MCP facultatif).
3. Licences : AGPL-3.0 + option commerciale ; notices tierces.
4. Commandes testées avec leurs SHA de qualification.
README.en.md : traduction, la version française prévaut.

## Statuts
Les capacités annoncées doivent être rattachées à leurs commandes et à leur état de qualification (SPEC PLAN v0.3, section 2.1).
