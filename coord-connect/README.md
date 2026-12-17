# Coord Connect

[English](README.en.md) · [Changelog](CHANGELOG.md) · [License](LICENSE.md)

Point d’entrée du module de raccordement des applications au bus COORD.

## Versions

- [SDK Go v0.5](v0.5/README.md)
- [SDK Go v0.6 (module autonome)](v0.6/) : pile figée embarquée (CoordNet v0.47 / CNET v2 / TCC v0.2, CoordLang v0.7 embarquée, annuaire, JCS), façade `coordconnect` ; journal/reprise (T3) et démon déporté (T4) à suivre.

La façade HTTP `coord-connectd` dispose de son [contrat et de sa recette](../docs/facade-coord-connectd.md). Elle utilise le SDK et possède son propre périmètre.

Les sources restent dans l’arborescence Go du dépôt pour conserver les chemins d’import et de compilation.
