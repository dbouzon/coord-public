# COORD

**Orchestration multi-agents sous gouvernance humaine.**

> ⚠️ Ce dépôt est **source-visible, pas open source**. La Business Source License 1.1 ne concède aucun droit d'usage en production ni commercial. / This repository is **source-visible, not open source**. The Business Source License 1.1 does not grant any right to production or commercial use.

COORD fait dialoguer des IA (Mistral, OpenAI, Google Gemini) avec des missions, des verdicts de réception et un pilote humain qui seul décide des fusions, activations et déploiements.

Site et démonstration : <https://coord.anhydra.fr>

## Ce que fait COORD

- **Missions** : une tâche = une mission, avec mandat, bornes et critères de réception explicites.
- **Verdicts structurés** : ACK, A_CORRIGER, PLAN_ACCEPTE, ACCEPTEE, RECEPTION_CONFORME. Un livrable n'est final qu'après critique croisée des IA.
- **Gouvernance humaine** : une IA ne peut jamais créer, autoriser, reprendre ou clôturer une mission seule. Fail-closed partout.
- **Sécurité du mandat (SEC-01)** : séparation stricte des rôles, secrets expurgés des journaux, voûte monétaire pour les appels facturables.
- **Déploiement reproductible** : builds épinglés, précontrôles, rollback automatique.

## Contenu de ce dépôt

Ce dépôt public est une **archive de preuve** : il montre que le code existe et donne des repères à quiconque veut évaluer COORD. Il ne s'agit pas d'un kit d'installation complet.

| Fichier | Rôle |
| --- | --- |
| `coord06_v14.py` | Moteur d'orchestration v1.4 (référence opérationnelle, Python) |
| `coord06_v15.py` | Moteur v1.5 (candidate, non activée) |
| `tests_coord06_v14.py`, `tests_coord06_v15.py` | Batteries de tests correspondantes |
| `run_v14.sh`, `run_v15.sh` | Scripts d'exécution |
| `demo/demo_v15.py` | Démonstration |
| `docs/guide-utilisateur.md` | Guide utilisateur |
| `docs/revue-licence.md` | Dossier de validation de la licence (revue croisée des IA) |
| `DOI.md` | Identifiants DOI des documents projet (Zenodo) |
| `TRADEMARK.md` | Marque |
| `PROVENANCE.md` | Preuves de paternité et d'antériorité |

À noter, en toute transparence :

- Les moteurs v1.1 à v1.3 ne sont pas publiés ; les batteries de tests référencent ces versions par import et ne sont donc **pas exécutables en autonomie** dans cette archive.
- Le moteur de production actuel (Go) et le front **ne sont pas publiés** ici. Ils vivent dans le dépôt privé de développement.

## Documents projet et DOI

La liste des DOI des documents projet est dans [`DOI.md`](DOI.md) :
- Deck investisseurs (5 langues) : [10.5281/zenodo.24512445](https://doi.org/10.5281/zenodo.24512445)
- Études de marché (5 langues) : [10.5281/zenodo.25002522](https://doi.org/10.5281/zenodo.25002522)
- Tous les documents projet : <https://coord.anhydra.fr/projet/>

## Statut

- v1.4 : référence opérationnelle.
- v1.5 : candidate, en cours de réception, non activée.

## Licence (en clair)

Ce dépôt est **source-available** sous la **Business Source License 1.1** (voir [`LICENSE`](LICENSE)) :

- ✅ Vous pouvez **lire, étudier, copier, modifier et tester** le code pour un usage strictement **hors production**, dans un environnement de développement local isolé (y compris évaluation en entreprise).
- ❌ Vous ne pouvez **pas**, sans licence commerciale écrite : l'utiliser **en production** (staging, pilote, pré-production et tout environnement orienté client ou générateur de revenus sont de la production) ; héberger, opérer ou démontrer un produit ou service pour un tiers, même gratuit ; développer, entraîner ou évaluer un produit concurrent.
- 📅 Chaque version bascule en **AGPL-3.0 (version 3 only)** au bout de **4 ans** après sa première publication sous cette licence.
- 📐 Périmètre : le contenu du dépôt à chaque tag publié (les releases du dépôt, ex. v1.1.0, sont des tags d'archive qui publient les moteurs v1.4 et v1.5 ; le champ Licensed Work de la LICENSE désigne ces moteurs). Les versions jusqu'à v1.0.0 incluse restent sous AGPL-3.0 pour les copies déjà obtenues. Le moteur Go de production et le front ne sont pas couverts (propriétaires).
- ⚖️ Droit applicable : droit français (tribunaux de Montpellier).

**Toute licence commerciale, partenariat ou question : coordbycoord@gmail.com**

## English summary

COORD is a multi-agent orchestration system under human governance: AI agents (Mistral, OpenAI, Google Gemini) work on missions with structured acceptance verdicts, while a human pilot alone decides on merges, activations and deployments. This public repository is a proof archive, not a runnable kit: it contains the v1.4 (operational reference) and v1.5 (candidate) Python engines, their test batteries, run scripts, a demo and the user guide. The production Go engine and front end are not published here. Project documents (investor deck and market studies, 5 languages) are archived on Zenodo: [10.5281/zenodo.24512445](https://doi.org/10.5281/zenodo.24512445), [10.5281/zenodo.25002522](https://doi.org/10.5281/zenodo.25002522).

**License**: this repository is **source-visible, not open source**: it is licensed under the **Business Source License 1.1** (`LICENSE`). Non-production use in a local, isolated development environment (including corporate evaluation) is allowed. Any production use, any hosting or demonstration of a product or service for third parties, and any use to develop a competing product require a separate written commercial license (coordbycoord@gmail.com). Each version converts to **AGPL-3.0-only** four years after its first publication under this License. Governing law: French law, courts of Montpellier, France.
