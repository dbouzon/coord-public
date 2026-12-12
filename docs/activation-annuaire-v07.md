# Activation de l'annuaire v0.7 en production (M-COORD-HUB-T3-01, issue #87)

Spéc SPEC-ARCH-HUB-01 v0.6 §9 T3 : la v0.7 reste en atelier tant que
l'acte d'activation n'est pas posé par le pilote.

## Ce qui est en place dans le repo

- `bus-v06` : section de config `annuaire: {chemin: <sqlite>}` ; montage
  fail-closed (`monterAnnuaire`) : persistance `annuaire.Ouvrir`
  (SQLite write-through, migrations idempotentes, §6 incrément 5) EXIGÉE
  dès que `versions["0.7"]` sort de `draft` ou que `production: true` ;
  sans chemin, seul l'annuaire en mémoire du mode draft est admis ;
- `validerVersions07` : états admis draft|pending|frozen ; en production
  la v0.7 doit être `frozen` (le bus refuse sinon, §14) ;
- recettes (`wiring_test.go`) : fiche survivant au redémarrage, refus
  hors-draft/production sans persistance, états incohérents refusés.

## Procédure d'activation (PILOTE, terminal root)

1. Sauvegarde : copie de la base de l'annuaire (et vérification de
   restauration sur un chemin de test) AVANT toute activation.
2. Config bus : `"annuaire": {"chemin": "/var/lib/coord/annuaire.db"}`,
   `"versions": {"0.6": "frozen", "0.7": "frozen"}`,
   `"production": true`.
3. Redémarrage du bus ; vérifications :
   - preuve de version : `/ping` ou équivalent rend les versions actives ;
   - fiches présentes après redémarrage (recette de restauration) ;
   - heartbeats et statuts amont mesurés sur le bus réel.
4. Recevoir la réception indépendante (§13.9 : évaluateur d'une autre
   famille de modèles, ou le pilote avec limite consignée).
5. Consigner l'acte d'activation dans le Drive
   (02-Missions-et-decisions) : date, SHA livré, verdict, autorisation.

Sans cet acte, v0.7 reste en atelier (mode draft).
