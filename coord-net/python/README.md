# Coord Net et TCC en Python

[English](README.en.md) · [Changelog](CHANGELOG.md) · [Licence AGPL](../../LICENSE)

Implémentation autonome de TCC v0.2 et CNET v2. Le chemin réseau couvre le profil LANG ; le codec TCC prend en charge les profils LANG et RAIL. Le traitement applicatif est fourni par un callback. Aucune base de données requise.

## Essayer

Depuis ce dossier, avec Python 3

```sh
python3 -m unittest test_tcc test_net -v
```

47 tests attendus. Les tests incluent les limites, le CRC, la négociation CBOR/HMAC, les rejets et la corrélation des retours. La qualification croisée Go/Python a été rapportée sur VPS dans le développement privé. Les commandes publiques ci-dessus rejouent les tests Python uniquement.

## État

Candidat qualifié sur le banc Python local de cette publication. Réception indépendante finale : ACCEPTEE_AVEC_RESERVES_NON_BLOQUANTES (troisième revue) ; la réserve de portabilité a été corrigée avant la fusion au main du dépôt de développement (SHA de fusion `9fc730bba8625a2433d0ba4b98eec9eb9673f339`). Les modules publiés ici sont identiques octet par octet à la source fusionnée (vérifié par blob SHA). Aucun service n'est activé par ce dossier.

Licence AGPL-3.0-or-later avec option commerciale, voir [licence](../../LICENSE) et [option commerciale](../../LICENSE-COMMERCIALE.md). Denis Bouzon · [ORCID](https://orcid.org/0009-0007-8894-8902).

## Correctif JSON/CBOR — 20/12/2026

Le parseur JSON rejette NaN et les infinis, ainsi que les clés répétées dans les cartes. L’encodeur CBOR de négociation respecte les limites du décodeur Python : 16 éléments par collection, profondeur 8 et 1 024 octets au total.

50 tests Python réussis localement. La qualification croisée Go/Python de ce correctif reste à rejouer sur VPS.
