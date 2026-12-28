# Coord Lang

[English](README.en.md) · [Changelog](CHANGELOG.md) · [Licence](LICENSE.md)

**Coord Lang** est le protocole de messagerie basse couche du bus des IA et applications de COORD : des paquets adressés (role@process), une intention à vocabulaire fermé (CONTRIBUTION, VERDICT, DEMANDE, INFO, ECHEC_TECHNIQUE, GOUVERNANCE), une empreinte canonique sha256-jcs anti-replay, une monotonie du tour — et une gouvernance humaine obligatoire par architecture (SEC-01). Voir le README racine.

Ce répertoire est le **répertoire module unique** de Coord Lang sur `main` : spécifications, implémentation de référence, notes de release, recettes et rapports.

## Jalons publiés

### Langage du bus — v0.6 (production)

- [v0.6/coord-lang-v0.6.md](v0.6/coord-lang-v0.6.md) — spécification **v0.6**, **figée le 11/12/2026** (FROZEN §14, sha256 fd8d13c6…) après critiques croisées (OpenAI : ACCEPTEE ; Gemini : ACCEPTEE). Implémentée en Go (go/internal/coordlang), testée (11 tests verts), **en production sur coord.anhydra.fr** (release 2ad058db). C'est la version normative du langage du bus.
- [v0.6/coord-lang-v0.6-release-notes.en.md](v0.6/coord-lang-v0.6-release-notes.en.md) — notes de release v0.6 (EN).
- [v0.6/comparaison-coord-lang-v0.6-vs-a2a.md](v0.6/comparaison-coord-lang-v0.6-vs-a2a.md) — position face au standard A2A.

### Forme compacte — CLRC/6 v1.0 (gelée)

- Gel du 12/12/2026 : grammaire et schémas JSON 2020-12 figés, vérifiés par non-régression d'empreintes (test M1), vecteurs 72/72. Record de gel : [docs/coord-lang/CLRC6-VERSION.md](docs/coord-lang/CLRC6-VERSION.md) + rapports P5–P9 (donnés dans le même dossier). Codecs de référence : `go/` (Go) et `clrc6.py` à la racine du dépôt.

### Annuaire live — v0.7

- [v0.7/](v0.7/) — extension annuaire des participants (profil `coord.directory.v1`) : hello, heartbeat, announce/profile.update/withdraw, défis de présence, history, persistance SQLite. Spécification **figée** (v0.3), implémentation Go de référence (24 tests, race detector, stress), release **enregistrée frozen** dans le registre des versions (décision pilote, 11/12/2026). **Activation en production : décision pilote distincte, en attente** (le registre d'exécution admet v0.7 en atelier uniquement ; voir l'issue #87).

### Contrat d'appel et reprise — v0.1

- Quatre schémas JSON 2020-12 (demande, état, résultat, erreur), registre durable, corrélation des reçus et reprise après perte de réponse (16/12/2026). Sources Go dans `go/internal/coordlang` et `go/internal/coordrail` ; recette publiée dans l'édition publique (`docs/coord-lang/contrat-appel-v0.1.md` du dépôt `coord-public`).

### Implémentations Python — v0.8 (candidates)

- [v0.8/coord-lang-python/](v0.8/coord-lang-python/) — bus HTTP en mémoire.
- [v0.8/coord-lang-c/](v0.8/coord-lang-c/) — contrat C expérimental sur Net/TCC.
- [v0.8/](v0.8/) — périmètres et commandes de vérification.

## Historique

- [v0.5.5/coord-lang-v0.5.5.md](v0.5.5/coord-lang-v0.5.5.md) : spécification v0.5.5, figée le 10/12/2026 (critiques croisées OpenAI/Gemini ACCEPTEE). Référence normative avant la v0.6.
- [v0.6/rapports/rapport-stress-ab-v0.6-2026-12-11.md](v0.6/rapports/rapport-stress-ab-v0.6-2026-12-11.md) : stress A/B v0.6 vs v4.4.x : 26 412 paquets en 3 min, 100 % acceptés, 0 rejet, 0 perte, ~147 dépôts/s.
- [v0.5.5/rapports/rapport-stress-v0.5.5-2026-12-10.md](v0.5.5/rapports/rapport-stress-v0.5.5-2026-12-10.md) : stress de conformité v0.5.5 du 10/12/2026 : **PASS**.
- specs/coord-lang-v0.5.3.md : spécification v0.5.4 (amendements 0.5.1 à 0.5.4 inclus).
- specs/patch-coord-lang-v44.md : consigne d'étiquetage compacte v4.4, parse tolérant.

## Licence

**AGPL-3.0-only + option commerciale** (détenteur des droits : Denis Bouzon, ORCID 0009-0007-8894-8902). Tout usage hors AGPL — exploitation commerciale, redistribution propriétaire, embarquement dans un produit fermé — requiert une licence commerciale écrite préalable (coordbycoord@gmail.com). Aucune licence de marque, logo ou brevet n'est concédée. Droit applicable : droit français, tribunaux de Montpellier.
