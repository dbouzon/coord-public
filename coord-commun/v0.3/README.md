# coord-commun — services communs COORD

*[Version anglaise](README.en.md) · [Changelog](CHANGELOG.md) · [Licence](LICENCE.md).*

Version 0.3.0 — lot T4 (cycle de vie), incluant les lots T2
(raccordements) et T3 (journal et reprise) repris à l'identique. Module
de référence pour les services communs au-dessus des modules COORD
(SPEC-COORD-COMMUN-01, arbitrages A2/B2/C2/D2 actés le 17/12/2026,
issue #146).

## Objet

Petite bibliothèque Go versionnée (option A2) portant les contrats minimaux
partagés par Connect, Bridge et A2A. Elle ne modifie aucun protocole figé,
n'impose aucun codec ni mécanisme d'authentification, et n'impose aucun
stockage des modules (option B2) : ces éléments restent propres à chaque
module. `JournalReprise` et `InstanceMemoire` sont des implémentations de
référence des contrats communs, pas des mécanismes imposés.

## Contenu (T2 + T3 + T4)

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
    modules ; `JournalReprise` (JSONL append-only fsync, fail-closed,
    compaction atomique) ; `Verrou` commun (flock EX|NB ; Windows : refus
    explicite) extrait après preuve de similitude A2.
  - T4 — contrat `Instance` : cycle de vie supervisable (arbitrage C2 :
    le Manager supervise, le pilote décide), transitions DISTINCTES et
    atomiques `Provisionner` / `Demarrer` / `Arreter` / `Etat`, états
    observables `ABSENTE` / `PRETE` / `DEMARREE` / `ARRETEE` /
    `DEFAILLANTE` ; DEFAILLANTE ne redémarre JAMAIS automatiquement ;
    provisionnement déclaratif `PlanProvision` (répertoires 0700,
    fichiers privés 0600, AUCUN écrasement) ; `NomInstanceValide`
    (injectif) ; `GenererJeton` (crypto/rand, 16 octets minimum) ;
    `ValiderAdresseLoopback` (une API locale n'écoute QUE le loopback) ;
    `JetonValide` (temps constant, jeton attendu vide refuse TOUT) ;
    `InstanceMemoire` (implémentation de référence, procédés injectés).
- `MATRICE-FRONTIERES.md` : matrice des frontières Connect / Bridge / A2A
  (T2, T3, T4), preuve de similitude des verrous, composants
  réutilisables pour J4.
- Recettes factices : `coordcommun/coordcommun_test.go` (R-T2-1..R-T2-10),
  `coordcommun/reprise_test.go` (R-T3-1..R-T3-12),
  `coordcommun/cycledevie_test.go` (R-T4-1..R-T4-12).

## Recette (banc factice, 0 €)

```
cd coord-commun/v0.3
go vet ./...
gofmt -l .
go test -race -count=1 ./coordcommun/
```

Attendu en v0.3.0 : 34/34 PASS (T2 : 10, T3 : 12, T4 : 12).

Registre des tests sautés :
- **R-T4-1** (permissions POSIX 0700/0600) : sauté sur Windows UNIQUEMENT
  (permissions non applicables), raison affichée dans la sortie du test ;
  porte de reprise : validation multi-OS par la CI des modules lors de
  l'adoption (J4). Sur Linux : exécuté, aucun saut.
- Aucun autre saut (banc factice autonome, pas de dépendance externe ; le
  test verrou teste le refus explicite sur chaque plateforme).

## Limites (périmètre v0.3.0)

- T2 + T3 + T4 uniquement : pas d'adoption par les modules (T5, jalon J4).
  Bridge et A2A seront qualifiés séparément (option D2).
- `InstanceMemoire` ne lance aucun procédé : les modules branchent leurs
  procédés propres (systemd, démon Python, rail A2A) AU-DESSUS du
  contrat ; `ProvisionnerPlan` ne gère ni socket Unix ni gabarit systemd
  (propres à Connect, adoption J4 sur décision pilote).
- AUCUN redémarrage automatique d'une instance DEFAILLANTE : la reprise
  d'un procédé est une décision du superviseur ou du pilote, jamais un
  réflexe de cette bibliothèque.
- Le verrou Windows n'est pas supporté (refus explicite fail-closed) :
  A2A claudecode conserve son verrou LockFileEx local (sur-ensemble),
  l'adoption éventuelle relève de J4, décision pilote.
- En exécution réelle (multi-OS, clés), tout saut sera consigné avec
  raison et porte de reprise.

## Suite (jalons sur ordre du pilote)

- J4 (T5) : adoption Connect avec comparaison avant/après + mesures
  (seuils : démarrage +20 %/+200 ms, mémoire +15 %/+32 Mio, p95 +10 %,
  batteries +25 %).
- J5 : qualifications séparées Bridge puis A2A.

## Licence

Ce module est soumis à la licence du dépôt (AGPL-3.0 ou option commerciale),
voir `LICENCE.md` et les fichiers LICENSE racine.
