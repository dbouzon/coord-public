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

Candidat expérimental. Les 15 tests Python (dont les régressions livraisons/ACK et lecture HTTP) ont été exécutés localement ; la qualification croisée Go/Python, le contrôle Go `-race` et la qualification VPS sont conformes (mission M-COORD-CI-PY-CORRECTIFS-01, source `1214fd1`). Le domaine de tour est limité à 0..2^53−1. Les sessions et la déduplication sont perdues au redémarrage ; l’application conserve l’idempotence métier si nécessaire. Voir le code pour la configuration du serveur et les limites.

Le plafond `capacite` borne les identifiants acceptés depuis le démarrage. À saturation, un nouvel identifiant est refusé avec `REGISTRE_MEMOIRE_PLEIN`, même si les messages précédents ont été acquittés. Les ACK libèrent uniquement les places de `max_livraisons` ; aucun identifiant accepté n'est évincé avant l'arrêt du bus.

Le code de ce candidat porte la licence Apache-2.0. Les autres composants du dépôt conservent leurs licences propres. Denis Bouzon · [ORCID](https://orcid.org/0009-0007-8894-8902).
