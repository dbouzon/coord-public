# Provenance et preuves de paternité

Ce fichier rassemble les éléments de preuve de paternité et d'antériorité du projet COORD, à destination de toute due diligence.

## Auteur

- **Denis Bouzon** — ORCID [0009-0007-8894-8902](https://orcid.org/0009-0007-8894-8902)
- Contact : coordbycoord@gmail.com — https://coord.anhydra.fr

## Chaîne de preuve publique

| Élément | Référence |
| --- | --- |
| Dépôt public d'archive | https://github.com/dbouzon/coord-public |
| Deck investisseurs (5 langues), Zenodo | DOI 10.5281/zenodo.24512445 |
| Études de marché (5 langues), Zenodo | DOI 10.5281/zenodo.25002522 |
| Documents projet (site) | https://coord.anhydra.fr/projet/ |
| Déploiements tracés | https://coord.anhydra.fr (historique de releases sur le dépôt privé de développement) |

## Déclarations

- Denis Bouzon est l’auteur et le responsable du projet. Le développement utilise aussi des assistants IA sous sa direction. Les contributions externes éventuelles restent identifiées dans l’historique Git.
- Tout le code publié dans ce dépôt est distribué sous double licence : GNU AGPL-3.0 (`LICENSE`) avec option commerciale (`LICENSE-COMMERCIALE.md`). Les versions jusqu'à v1.0.0 incluse avaient été publiées sous AGPL-3.0 seul ; la mention Business Source License 1.1 est obsolète.
- L'infrastructure de production (déploiement VPS, secrets, builds épinglés, historique complet de développement) reste privée ; seul le contenu publié dans ce dépôt est couvert par la double licence.
- Versions publiées : COORD v1.5 (activée le 25/11/2026), COORD-RAIL moteur v1.2.2 (dictionnaire v1.1, spécification v3.9 figée ; voir `coord-rail/CHANGELOG.md`).
- Artefacts clients publiés dans ce dépôt (empreintes SHA-256 dans les fichiers `.sha256` voisins) : COORD Client Firefox 0.4.2 (`coord-plugin-firefoxe/releases/`), coord-vscode 0.8.0 VSIX + ZIP (`interfaces/coord-vscode/releases/`, 45 fichiers, arbre source `009a8b7` du dépôt privé).

## Cliché historique du code racine

Le code et les batteries présents à la racine du dépôt (moteurs `coord06*.py` et `clrc6.py`, `go/`, `front/`, `pilot/`, `mcp/`, `a2a/`, `llmbridge/`, `deploy/`, `connecteur/`, `demo/`, `exp/`, `implementations/`, `docs/`, `schemas/`, `specs/`, `tools/`, `banc-bpe/`, `rapports/`, `recette/`, `index.html`, scripts `run*.sh`, tests `tests*.py`) constituent un **cliché figé** au 15/12/2026, à l'état du commit `b248c575` de la branche `main`. Le développement continue dans le dépôt privé de développement `dbouzon/coord` (source de développement) ; il n'y a **aucune synchronisation automatique** entre les deux dépôts. Ce cliché décrit la migration historique, et non l’intégralité de la version actuelle. Pour une vérification publique, utiliser le SHA de la révision consultée et les versions publiées dans chaque dossier. Les publications versionnées de ce dépôt sont les dossiers versionnés (`coord-lang/`, `coord-lang-v0.7/`, `coord-pivot/`, `coord-a2a/`, `coord-rail/`, `docs/catalogue/`) et le README vitrine ; toute republication de code passe par un dossier versionné ou un nouveau cliché daté.

## Preuves complémentaires (privées)

- Dépôt privé de développement (source de vérité) avec historique Git complet et builds épinglés par empreintes sha256.
- Enveloppe Soleau (INPI) couvrant les éléments non publiés : planifiée.
- Dépôt de marque INPI « COORD by COORD » : planifié.

---

# Provenance and evidence of authorship (English summary)

Denis Bouzon is the project author and lead (ORCID 0009-0007-8894-8902). Development also uses AI assistance under his direction. External contributions, if any, are recorded in Git history. All code published in this repository is dual-licensed: GNU AGPL-3.0 (`LICENSE`) with a commercial option (`LICENSE-COMMERCIALE.md`); the earlier Business Source License 1.1 mention is obsolete. Published versions: COORD v1.5 (activated 2026-11-25) and the COORD-RAIL v1.2.2 engine (frozen v3.9 specification). Public evidence chain: this repository, Zenodo DOIs 10.5281/zenodo.24512445 and 10.5281/zenodo.25002522, and https://coord.anhydra.fr. The production infrastructure (VPS deployment, secrets, pinned builds) remains private; private evidence (development repository with full Git history) is retained by the author. Soleau envelope (INPI) and INPI trademark registration are planned.
