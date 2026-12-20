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

- Tout le code de ce dépôt a été écrit par Denis Bouzon. Aucun contributeur externe n'a participé à ce dépôt.
- Tout le code publié dans ce dépôt est distribué sous double licence : GNU AGPL-3.0 (`LICENSE`) avec option commerciale (`LICENSE-COMMERCIALE.md`). Les versions jusqu'à v1.0.0 incluse avaient été publiées sous AGPL-3.0 seul ; la mention Business Source License 1.1 est obsolète.
- L'infrastructure de production (déploiement VPS, secrets, builds épinglés, historique complet de développement) reste privée ; seul le contenu publié dans ce dépôt est couvert par la double licence.
- Versions publiées : COORD v1.5 (activée le 25/11/2026), COORD-RAIL moteur v1.1.1 (spécification v3.9 figée, `docs/coord-rail/`).

## Cliché du code racine (figé)

Le code et les batteries présents à la racine du dépôt (moteurs `coord06*.py` et `clrc6.py`, `go/`, `front/`, `pilot/`, `mcp/`, `a2a/`, `llmbridge/`, `deploy/`, `connecteur/`, `demo/`, `exp/`, `implementations/`, `docs/`, `schemas/`, `specs/`, `tools/`, `banc-bpe/`, `rapports/`, `recette/`, `index.html`, scripts `run*.sh`, tests `tests*.py`) constituent un **cliché figé** au 15/12/2026, à l'état du commit `b248c575` de la branche `main`. Le développement continue dans le dépôt privé de développement (source de vérité) ; il n'y a **aucune synchronisation automatique** entre les deux dépôts. Les publications vivantes de ce dépôt sont les dossiers versionnés (`coord-lang/`, `coord-lang-v0.7/`, `coord-pivot/`, `coord-a2a/`, `coord-rail/`, `docs/catalogue/`) et le README vitrine ; toute republication de code passe par un dossier versionné ou un nouveau cliché daté.

## Preuves complémentaires (privées)

- Dépôt privé de développement (source de vérité) avec historique Git complet et builds épinglés par empreintes sha256.
- Enveloppe Soleau (INPI) couvrant les éléments non publiés : planifiée.
- Dépôt de marque INPI « COORD by COORD » : planifié.

---

# Provenance and evidence of authorship (English summary)

All code in this repository was written by Denis Bouzon (ORCID 0009-0007-8894-8902); no external contributor took part. All code published in this repository is dual-licensed: GNU AGPL-3.0 (`LICENSE`) with a commercial option (`LICENSE-COMMERCIALE.md`); the earlier Business Source License 1.1 mention is obsolete. Published versions: COORD v1.5 (activated 2026-11-25) and the COORD-RAIL v1.1.1 engine (frozen v3.9 specification). Public evidence chain: this repository, Zenodo DOIs 10.5281/zenodo.24512445 and 10.5281/zenodo.25002522, and https://coord.anhydra.fr. The production infrastructure (VPS deployment, secrets, pinned builds) remains private; private evidence (development repository with full Git history) is retained by the author. Soleau envelope (INPI) and INPI trademark registration are planned.

## Candidats Python publiés le 20/12/2026

- Net/TCC : source du dépôt de développement au SHA de fusion `9fc730bba8625a2433d0ba4b98eec9eb9673f339` (mission M-COORD-CI-NET-TCC-PY-01, réception finale ACCEPTEE_AVEC_RESERVES_NON_BLOQUANTES, modules inchangés depuis le candidat). Notices AGPL-3.0-or-later conservées, option commerciale du projet.
- Lang mémoire : source au SHA `1214fd1bff92ec6bf4ddf786ee7622a3bebe1fda` (missions M-COORD-LANG-PYMEM-01 et M-COORD-CI-PY-CORRECTIFS-01), qualification VPS conforme. Ce candidat porte Apache-2.0, avec licence locale dans son dossier.

### Correctif Net Python du 20/12/2026

Source du dépôt de développement fusionnée au SHA `4a6a18c5f2ea55b14d27393f810bb71185ea092d` (PR #201). Les sources Python sont reprises à l’identique. Qualification croisée VPS du correctif conforme (51/51 tests Python, interop Go/Python, non-régression coordrail), puis fusion au main privé `9fa61d44e2c843918c969796191a682331ff0493` le 20/12/2026 : le privé et le public sont alignés octet par octet sur `coord_net.py` (`a8a6c24d`).

### Correctifs livraisons Lang et admission Net du 20/12/2026

Source : dépôt de développement, main `1214fd1bff92ec6bf4ddf786ee7622a3bebe1fda` (mission M-COORD-CI-PY-CORRECTIFS-01, issue #204, qualification VPS conforme). Le module Lang est repris à l'identique du privé fusionné. Pour Net, le correctif `MSG_PEEK` (descripteurs ≥ `FD_SETSIZE`) est appliqué sur la base publique du correctif JSON/CBOR (`4a6a18c5`, PR #201), conservé intégralement. 15/15 tests Python Lang et 51/51 tests Python Net exécutés localement sur VPS.
