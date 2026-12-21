# coord-commun — services communs COORD

Version 0.2.0 — lot T3 (journal et reprise), incluant le lot T2
(raccordements) repris à l'identique. Module de référence pour les
services communs au-dessus des modules COORD (SPEC-COORD-COMMUN-01,
arbitrages A2/B2/C2/D2 actés le 17/12/2026, issue #146).

## Objet

Petite bibliothèque Go versionnée (option A2) portant les contrats minimaux
partagés par Connect, Bridge et A2A. Elle ne modifie aucun protocole figé,
n'impose aucun codec ni mécanisme d'authentification, et ne gère aucun
stockage des modules (option B2) : ces éléments restent propres à chaque
module. `JournalReprise` est une implémentation de référence du contrat
commun, pas un stockage imposé.

## Contenu (T2 + T3)

- `coordcommun/` : paquet Go stdlib uniquement.
  - T2 — admission fail-closed (`Profil`, `Identite`, `Limites`,
    `AdmettreProfil`), corrélation (`Demande`, `Empreinte256`,
    `AdmettreDemande`, `Correler`), `ErreurTransport` (code propre au
    protocole), contrat `Raccord` à étapes distinctes (Admettre / Envoyer
    / Recevoir / Fermer : la consultation ne ré-exécute jamais), sémantique
    `ServiceAppel` (demandeur obligatoire).
  - T3 — contrat `Reprise` : réservation durable d'une clé avec
    l'empreinte de sa charge AVANT toute émission, conflit refusé, au plus
    une première émission par clé (passage unique RESERVE -> EMIS), états
    observables `RESERVE` / `EMIS` / `RESOLU` / `ECHEC` / `INCERTAIN`
    alignés sur le journal d'appels Connect T3, AUCUN renommage dans les
    modules ; entrée `EntreeReprise` (octets exacts rejoués à l'identique) ;
    `EcheanceDepassee` (fail-closed).
  - `JournalReprise` : implémentation de référence JSONL append-only,
    fsync après chaque écriture, ouverture refusée sur journal non conforme
    (aucune réparation automatique), dernière ligne tronquée ignorée
    (crash avant fsync), compaction atomique des terminales (plafond +
    rétention).
  - `Verrou` commun : flock EXCLUSIF NON BLOQUANT (déjà tenu =
    `ErrVerrouOccupe`, jamais d'attente indéterminée) ; Windows : refus
    explicite `ErrVerrouNonSupporte` (stdlib uniquement). Noyau extrait
    après preuve de similitude entre Connect et A2A (arbitrage A2).
- `MATRICE-FRONTIERES.md` : matrice des frontières Connect / Bridge / A2A
  (T2 et T3), preuve de similitude des verrous, composants réutilisables
  pour J3–J4.
- `coordcommun/coordcommun_test.go` : recette T2 factice (R-T2-1..R-T2-10).
- `coordcommun/reprise_test.go` : recette T3 factice (R-T3-1..R-T3-12),
  harnais d'invariants repris des recettes Connect `session_test.go`
  (R5a-e).

## Recette (banc factice, 0 €)

```
cd coord-commun/v0.2
go vet ./...
gofmt -l .
go test -race -count=1 ./coordcommun/
```

Attendu en v0.2.0 : 22/22 PASS (T2 : 10, T3 : 12). Tests sautés : aucun
(banc factice autonome, pas de dépendance externe ; le test verrou teste
le refus explicite sur chaque plateforme, aucun saut).

## Limites (périmètre v0.2.0)

- T2 + T3 uniquement : pas de contrat de cycle de vie (T4, jalon J3), pas
  d'adoption par les modules (T5, jalon J4). Bridge et A2A seront
  qualifiés séparément (option D2).
- `JournalReprise` n'émet jamais rien : les modules branchent leur
  mécanisme d'émission propre AU-DESSUS du journal ; la ré-émission d'une
  entrée EMIS (reprise d'un effet incertain) rejoue la clé exacte, la
  déduplication côté service est garantie par le protocole, pas ici.
- INCERTAIN est terminal : l'arbitrage (renvoi, abandon, décision humaine)
  appartient à l'application ou au pilote, jamais à ce module.
- Le verrou Windows n'est pas supporté (refus explicite fail-closed) :
  A2A claudecode conserve son verrou LockFileEx local (sur-ensemble),
  l'adoption éventuelle relève de J4, décision pilote.
- Registre des tests sautés : voir « Recette » ; en exécution réelle
  (multi-OS, clés), tout saut sera consigné avec raison et porte de reprise.

## Suite (jalons sur ordre du pilote)

- J3 (T4) : contrat `Instance` (provisionner/démarrer/arrêter/superviser).
- J4 (T5) : adoption Connect avec comparaison avant/après + mesures
  (seuils : démarrage +20 %/+200 ms, mémoire +15 %/+32 Mio, p95 +10 %,
  batteries +25 %).
- J5 : qualifications séparées Bridge puis A2A.

## Licence

Ce module est soumis à la licence du dépôt (AGPL-3.0 ou option commerciale),
voir `LICENCE.md` et les fichiers LICENSE racine.
