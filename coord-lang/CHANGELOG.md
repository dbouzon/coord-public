# Changelog — coord-lang v0.7

## Documentation du module et CI — 18/12/2026

### Ajouté
- README bilingue : lien croisé FR ⇄ EN en tête des deux readmes.
- `README.fr.md` : présentation française du module (opération, sémantique, démarrage, preuves, gouvernance).
- `LICENSE.md` : notice de licence AGPL-3.0 + option commerciale, alignée sur le module `coord-lang`.
- `CHANGELOG.md` du sous-module.
- CI : job dédié `coord-lang-v07` dans `coord-go-ci.yml` et correction du path du job `coord-lang-v07` de `ci.yml` ([PR #160](https://github.com/dbouzon/coord/pull/160)).

### Corrigé
- Chemin de démarrage rapide du README anglais (`coord-public/coord-lang-v0.7` → `coord-lang/v0.7`, repo `dbouzon/coord`).

## Annuaire live v0.7 — release frozen — 11/12/2026

- SPEC figée (v0.3) après revues croisées OpenAI et Gemini ; release enregistrée frozen au registre des versions (§14 de la SPEC v0.6), décision pilote.
- Implémentation Go de référence : 24 tests (recettes d'acceptation SPEC §11, stress), race detector vert ; persistance SQLite idempotente.
- Activation en production : décision pilote distincte, en attente (registre d'exécution en mode atelier uniquement ; issue #87).
