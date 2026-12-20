# Spike Rail sur Net/TCC et témoin HTTP/JSON/TCP

Ce banc local compare une conversation RAIL REQ/ANS sur Net/TCC à la même conversation transportée par HTTP/JSON/TCP. Le moteur RAIL et la vérification de corrélation sont présents des deux côtés. Les garanties des transports diffèrent.

## Essayer

Depuis la racine du dépôt, avec Python 3.10 ou plus récent et sans dépendance tierce

```sh
python3 spikes/rail/banc.py --tailles 64,5710 --workers 1,4 --quota 8 --repetitions 2 --sortie /tmp/rail-essai.jsonl
```

La commande ouvre des sockets sur 127.0.0.1. Elle doit afficher OK pour les huit cellules et sortir avec le code 0. Le fichier contient l’échauffement et les répétitions. Les débits varieront selon la machine.

Grille étendue

```sh
python3 spikes/rail/banc.py --tailles 64,512,4096,5709,5710 --workers 1,4,16,50 --quota 120 --repetitions 5 --sortie /tmp/rail-grille.jsonl
```

Le banc renvoie un code non nul si une cellule échoue. Une saturation du témoin HTTP à forte concurrence est possible. Les erreurs et blocages doivent rester visibles dans le journal.

## Lecture des résultats historiques

`mesures-historiques.jsonl` contient les 80 cellules extraites du banc historique Rail et HTTP, y compris les échecs. Elles proviennent du fichier vitesse.jsonl de la révision de développement `79c414962e70cf44eb692229dbbf20514131ce45`. Le nouveau lanceur reprend les chemins de conversation mais simplifie la grille, l’ordre et la sortie. Les chiffres historiques ne sont donc pas une mesure du nouveau lanceur.

Sur le VPS historique à un vCPU, en boucle locale et à un travailleur, les médianes à 5 710 octets étaient de 2 186 conversations/s pour Rail natif et 763 pour le témoin HTTP. Le rapport de 2,87 dépend de ce banc et de ses garanties. Les résultats d’établissement sont séparés dans les données historiques. La limite 5 710 octets porte sur la charge du profil RAIL, avant l’en-tête et le CRC TCC.

## Robustesse et périmètre

Les deux chemins vérifient la réponse ANS et sa référence avec le moteur Rail. Le transport Net/TCC ajoute négociation, cadrage, contrôle CRC et fermeture en cas d’erreur. Le témoin HTTP ne fournit pas ces garanties. Rail structure les échanges entre agents, avec des rôles et références explicites. Le banc simule les agents et ne mesure aucune API de modèle.

Le code `historique/coord_net.py` conserve le profil de transport utilisé par la mesure historique. Il est isolé pour le rejeu de ce spike. Pour un déploiement, consulter les modules maintenus et leur qualification. Le jeton fixe du banc est réservé à la boucle locale.

## Sources et licences

Le moteur est importé depuis `coord-rail/` et le codec TCC depuis `coord-net/python/`. Le lanceur et la liaison transport dérivent de sources historiques de Denis Bouzon initialement publiées sous Apache-2.0. Les notices correspondantes sont conservées. Voir les en-têtes de chaque fichier, [LICENSE](../../LICENSE) et [l’option commerciale](../../LICENSE-COMMERCIALE.md). Copyright © 2026 Denis Bouzon · [ORCID](https://orcid.org/0009-0007-8894-8902).

[Rapport comparatif](../../rapport-stress-coord-lang-c-rail.md)
