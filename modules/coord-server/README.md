# COORD Server P0 — pack autonome

Copyright © 2026 Denis Bouzon  
ORCID: https://orcid.org/0009-0007-8894-8902  
SPDX-License-Identifier: AGPL-3.0-only

Serveur COORD auto-hébergeable. Go + SQLite, un binaire, zéro cloud.

## Démarrage

Construire les archives depuis un clone complet du dépôt public avec Git, Go, Bash, tar et zip.

```sh
bash modules/coord-server/build.sh
cd modules/coord-server/dist
sha256sum -c SHA256SUMS
```

Extraire l’archive de votre OS puis lancer `./coord-server` sous Linux ou `.\coord-server.exe` sous Windows. Le binaire crée sa configuration et son registre locaux. Ouvrir l’URL affichée dans le terminal.

- [Démarrage FR](overlay/deploy/pack/README-DEMARRAGE.md) · [English quick start](overlay/deploy/pack/README-START.md)
- [Guide du pack](overlay/deploy/pack/README-COORD-SERVER-P0.md)
- [Changelog](CHANGELOG.md)
- [AGPL-3.0](overlay/LICENSE) et [licence commerciale](overlay/LICENSE-COMMERCIALE.md)

## Provenance et qualification

Sources du pack issues de la fusion `8f636be23901da8b0364c5d42d22d59d52052d51`. Le script assemble la base Go du module Firefox au commit public `c44a6c18cc8f89179c651ebf61742e1c73b04047` et les sources de `overlay/`. Les binaires sont construits localement.

La recette Linux rapportée sur VPS a atteint /health en 670 ms depuis le téléchargement. Windows réel et essai du README par un tiers restent à qualifier. Les résultats rapportés concernent les archives de la branche source avant les derniers changements documentaires. Aucune certification Windows complète à ce stade.

## English

Build with the command above, verify SHA256SUMS, extract the archive and run the binary. See the English quick start for details. Linux qualification was reported on VPS. Real Windows and independent README testing remain pending.
