# coord-bridge — répertoire module de la passerelle LLM

[English](README.en.md) · [Changelog](CHANGELOG.md) · [Licence](LICENSE.md)

**coord-bridge** (héritier de `llmbridge`) est la passerelle LLM locale de COORD : pont HTTP/JSON multi-fournisseurs via LiteLLM Core (contrat `coord.llm.v1`), raccordé au moteur Go par simple baseURL, avec mesures, registre et recette VPS. Mission d'origine : M-COORD-LLMBRIDGE-01 (issue #62).

Ce répertoire est le **répertoire module unique** sur `main` du dépôt privé : **chaque version du module vit dans son sous-répertoire** `v<version>/`.

## Versions

- **[v1.0/](v1.0/)** (16/12/2026) — première version publiée sous ce nom : code du pont (Python), contrat JSON Schema `coord.llm.v1`, recette VPS, tests (60 unittest), rapports de mission FR/EN.

## Convention

Chaque nouvelle version du module coord-bridge est publiée dans un sous-répertoire `v<version>/` (code, contrat, recettes, rapports). Les clés API passent exclusivement par variables d'environnement ou fichiers locaux ignorés par git (`v1.0/config.exemple.json` montre la convention) ; aucun secret en dépôt. L'édition publique (`coord-public`) reçoit la même arborescence par propagation, après fusion privée, sur décision du pilote.

## Licence

**AGPL-3.0-only + option commerciale** (détenteur des droits : Denis Bouzon, ORCID 0009-0007-8894-8902). Voir [v1.0/README.md](v1.0/README.md).
