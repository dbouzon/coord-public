# COORD Rail — rapport de stress filaire

## Verdict

**Essais indépendants de la spécification réussis. Réception du moteur en attente.**

Le miroir privé GitHub `dbouzon/coord` présentait `main` à
`fe2fbbec550d338479326b20640658461202da3d` lors de la lecture. Le commit
`cb0ce7c` annoncé pour la fusion VPS n'était pas disponible sur GitHub.
Le code de la mission fusionnée n'a donc pas été exécuté. Aucun dépôt distant
n'a été modifié.

La spécification v3.9 Intégrale a été récupérée depuis ce SHA. Son fichier
estampillé de 61 250 octets a pour SHA-256
`596f058286520c046117d8fc91fef7a4913f6cc6f154cfd3f5e998d30056adce`,
conforme à l'empreinte annoncée dans le dépôt.

## Essais exécutés

Banc Python indépendant, sans réseau ni clé API. Il implémente uniquement
l'enveloppe TCC et un récepteur de test. Il ne valide pas toute la grammaire,
la machine d'états, la négociation HELLO ni le transfert DATA.

| Essai | Résultat observé |
|---|---|
| Vecteurs TCC V1, V1b, V2, V3 | 4/4 CRC et longueurs conformes |
| Exemples de présentation #1 à #7 | 7/7 longueurs et CRC conformes |
| Inversion d'un bit sur chaque position d'une trame de 75 octets | 600/600 rejets |
| Troncature à chaque position d'une trame | Toutes rejetées |
| Rejeu concurrent, 1 000 tentatives sur 32 threads | 1 acceptation, 999 E_REPLAY dans le récepteur de test |
| Session incorrecte et trame CRC invalide | Rejet, identifiant non consommé |
| Charges RAIL 5 710 et 5 711 octets | Acceptation à 5 710, E_TAILLE à 5 711 |
| Charges LANG 60 000 et 65 535 octets | Acceptées par l'enveloppe de test |
| Longueur annoncée 0xffffffff | Rejet après les 45 octets d'en-tête |
| 1 000 trames fragmentées avec tailles aléatoires | Restitution identique |
| 100 000 identifiants distincts | Acceptés par le récepteur de test |
| 10 000 entrées aléatoires | Rejetées |

Les 12 méthodes unittest ont réussi. Les tests de rejeu et de limites
vérifient le banc indépendant contre les règles qu'il implémente. Ils
n'établissent pas que le moteur réel respecte ces règles.

## Mesures indicatives

Sur l'environnement local Python 3.12.16, le banc a chronométré uniquement
l'acceptation de trames déjà construites. Les mesures exactes figurent dans
`results.json`. Elles excluent génération, réseau, stockage, TLS et LLM.
Les débits du banc ne permettent pas de dimensionner le serveur COORD.

## Points restant à vérifier sur le moteur fusionné

- Exécuter les batteries de référence (58 et 23 tests annoncés) au SHA complet
  de la fusion, puis rejouer les cas filaires du banc contre le moteur réel.
- Couvrir les scénarios S1–S6 et S8–S12 de la spécification, notamment les
  courses END, la chaîne PATCH, les délais et les refus DATA.
- Vérifier l'identité issue de HELLO, le rejeu multi-acteurs, les limites
  mémoire de l'historique de rejeu et l'absence de fuite sous charge prolongée.
- Mesurer sur un vrai transport TCP les débits, latences et consommations.
  Le nombre de segments dépend du réseau et de la segmentation TCP.

Le CRC-32 détecte des altérations accidentelles. Il ne fournit aucune
authentification. La protection de l'identité dépend de la session et du
transport. Le récepteur de test conserve tous les identifiants en mémoire
et ne constitue pas un serveur de production.

## Reproduction

Dans le dossier contenant le script, lancer :

```bash
python3 stress_wire.py > results.json
```

Le script inclut les vecteurs utilisés. Les tests aléatoires ont une graine
fixe. Les temps dépendent de la machine. `test-log.txt` contient le journal
de l'exécution livrée.
