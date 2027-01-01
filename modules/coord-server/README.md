# COORD Server Pack

Copyright © 2026 Denis Bouzon  
ORCID: https://orcid.org/0009-0007-8894-8902  
SPDX-License-Identifier: AGPL-3.0-only

Publication du pack de la fusion source `a7244e652c5425d5fc9c333334f3a1db7378156c`.

## Construire

Depuis la racine du dépôt public, avec Git, Go 1.27, Bash, tar et zip :

```sh
bash modules/coord-server/build.sh
cd modules/coord-server/dist
sha256sum -c SHA256SUMS
```

Le script assemble la base Go du module Firefox au commit public `c44a6c18cc8f89179c651ebf61742e1c73b04047` et les sources du pack dans `overlay/`. Un clone avec cet historique est nécessaire. Les archives sont produites localement.

- [Installation française](overlay/deploy/pack/README-pack.md)
- [English installation guide](overlay/deploy/pack/README-pack.en.md)
- [Changelog](CHANGELOG.md)
- [Licence AGPL-3.0](overlay/LICENSE) et [licence commerciale](overlay/LICENSE-COMMERCIALE.md)

## Qualification

Le rapport de la branche source mentionne la CI du SHA `8365281` et le succès de COORD Server Pack. La fusion et la documentation ont suivi. La qualification VPS complète reste à documenter. L’arrêt du processus Manager Windows est forcé. Vérifier les travaux en cours avant arrêt. Aucune clé privée ni base de production n’est incluse.

## English

Build the Linux and Windows archives using the command above. The package uses the published Firefox Go source snapshot and the Server overlay. See the English installation guide for configuration and service requirements. Full reference VPS qualification remains outstanding.
