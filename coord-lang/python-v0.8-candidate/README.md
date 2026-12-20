# Coord Lang Python mémoire — candidat 0.8

[English](README.en.md) · [Changelog](CHANGELOG.md) · [Licence Apache-2.0](LICENSE)

Bus autonome Python sans SQLite, à état volatil borné. Six intentions, tours pilotés par l’hôte, présence, diffusion, ACK et reproposition. Les identifiants sont protégés jusqu’au redémarrage ; les réservations de livraison sont cumulées. Les clients doivent demander explicitement la version 0.8. Les jetons du serveur autonome sont renouvelés à chaque démarrage.

## Essayer

Depuis ce dossier

```sh
python3 -m unittest test_coord_lang -v
python3 bench.py --workers 1,4 --tailles 64,512 --nombre 3 --repetitions 1
```

Les tests couvrent notamment les rejets, la saturation et le redémarrage. Le banc mesure le serveur local en HTTP. Aucune clé API n’est nécessaire.

## Statut et limites

Candidat expérimental. Les 12 tests Python et quatre cellules du banc ont été exécutés localement. La qualification croisée Go/Python, le contrôle Go `-race` et la qualification VPS restent à effectuer. Le domaine de tour est limité à 0..2^53−1. Les sessions et la déduplication sont perdues au redémarrage ; l’application conserve l’idempotence métier si nécessaire. Voir le code pour la configuration du serveur et les limites.

Le code de ce candidat porte la licence Apache-2.0. Les autres composants du dépôt conservent leurs licences propres. Denis Bouzon · [ORCID](https://orcid.org/0009-0007-8894-8902).
