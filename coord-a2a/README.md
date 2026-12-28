# coord-a2a — répertoire module du rail A2A

[English](README.en.md) · [Changelog](CHANGELOG.md) · [Licence](LICENSE.md)

**coord-a2a** est le module autonome du rail A2A de COORD : un client rail (délégation, suivi, idempotence, résolution réservée au pilote), un socle serveur A2A mutualisable, un superviseur de sous-processus, des agents d'inférence fournisseurs (Mistral, Anthropic, OpenAI, Gemini), le CLI `coord-agent` et le client annuaire live Coord Lang v0.7.

Ce répertoire est le **répertoire module unique** sur `main` du dépôt privé : **chaque version du module vit dans son sous-répertoire** `v<version>/`.

## Versions

- **[v1.1.0-raccord/](v1.1.0-raccord/)** (15/12/2026) — raccord durci (SPEC-COORD-A2A-RACCORD-01 v0.6, arbitrages pilote) : module Go autonome complet, `VERSION`, [RELEASE-NOTES-v1.1-raccord.md](v1.1.0-raccord/RELEASE-NOTES-v1.1-raccord.md). Contient aussi les notes de la v1.0 ([RELEASE-NOTES-v1.0.md](v1.1.0-raccord/RELEASE-NOTES-v1.0.md), socle initial consolidé, spec `docs/spec-coord-a2a-v1.0.md` figée).

## Convention

Chaque nouvelle version du module coord-a2a est publiée dans un sous-répertoire `v<version>/` (code autonome du module Go, `VERSION`, `RELEASE-NOTES-<version>.md`, recettes). La relation avec la source de développement du monorepo (`a2a/`) est documentée dans [v1.1.0-raccord/PROVENANCE.md](v1.1.0-raccord/PROVENANCE.md). L'édition publique (`coord-public`) reçoit la même arborescence par propagation, après fusion privée, sur décision du pilote.

## Licence

**AGPL-3.0-only + option commerciale** (détenteur des droits : Denis Bouzon, ORCID 0009-0007-8894-8902). Voir [v1.1.0-raccord/LICENSE](v1.1.0-raccord/LICENSE).

## État de la consolidation

Le développement COORD utilise désormais `coord-a2a/` comme arbre vivant et a retiré l’ancien arbre `a2a/` de son monorepo. Le dossier `a2a/` de cette édition publique reste une archive historique. Les versions publiques figées restent inchangées.

La consolidation du monorepo ne constitue pas une nouvelle release autonome. Le code vivant utilise le moteur COORD ; la qualification hors monorepo et la résolution de `coord-commun` restent nécessaires. Voir [la provenance](PROVENANCE.md).
