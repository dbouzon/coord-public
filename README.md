# COORD

**Orchestration multi-agents sous gouvernance humaine.**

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
| `DOI.md` | Identifiants DOI des documents projet (Zenodo) |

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

- ✅ Vous pouvez **lire, étudier, copier, modifier et tester** le code pour tout usage **hors production** (y compris évaluation en entreprise).
- ❌ Vous ne pouvez **pas** l'utiliser **en production** sans une **licence commerciale écrite** de l'auteur (coordbycoord@gmail.com).
- 📐 Le périmètre couvert est le **contenu du dépôt à chaque tag publié** (les versions v1.0.0 et antérieures déjà obtenues sous AGPL-3.0 conservent leurs droits).
- 📅 Le **31 décembre 2030**, ce code se convertit automatiquement en **AGPL-3.0 (version 3 only)**.

**Toute licence commerciale, partenariat ou question : coordbycoord@gmail.com**

## English summary

COORD is a multi-agent orchestration system under human governance: AI agents (Mistral, OpenAI, Google Gemini) work on missions with structured acceptance verdicts, while a human pilot alone decides on merges, activations and deployments. This public repository is a proof archive, not a runnable kit: it contains the v1.4 (operational reference) and v1.5 (candidate) Python engines, their test batteries, run scripts, a demo and the user guide. The production Go engine and front end are not published here. Project documents (investor deck and market studies, 5 languages) are archived on Zenodo: [10.5281/zenodo.24512445](https://doi.org/10.5281/zenodo.24512445), [10.5281/zenodo.25002522](https://doi.org/10.5281/zenodo.25002522).

**License**: this repository is source-available under the **Business Source License 1.1** (`LICENSE`): non-production use (including corporate evaluation) is allowed, but any **production use requires a separate written commercial license** (coordbycoord@gmail.com). The covered scope is the repository content at each published release tag. On **2030-12-31** the code automatically converts to **AGPL-3.0-only**.
