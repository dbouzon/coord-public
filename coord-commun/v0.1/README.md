# coord-commun — services communs COORD

Version 0.1.0 — lot T2 (raccordements). Module de référence pour les
services communs au-dessus des modules COORD (SPEC-COORD-COMMUN-01,
arbitrages A2/B2/C2/D2 actés le 17/12/2026, issue #146).

## Objet

Petite bibliothèque Go versionnée (option A2) portant les contrats minimaux
partagés par Connect, Bridge et A2A. Elle ne modifie aucun protocole figé,
n'impose aucun codec ni mécanisme d'authentification, et ne gère aucun
stockage (option B2) : ces éléments restent propres à chaque module.

## Contenu (T2)

- `coordcommun/` : paquet Go stdlib uniquement.
  - `Profil`, `Identite`, `Limites`, `AdmettreProfil` : admission fail-closed
    (identités bornées, référence de jeton obligatoire — jamais le secret).
  - `Demande`, `Empreinte256`, `AdmettreDemande`, `Correler` : corrélation
    identifiant + empreinte, limites de taille.
  - `ErreurTransport` (protocole + code propres au protocole), sentinelles
    `ErrProfilInvalide`, `ErrJetonInvalide`, `ErrIdentifiantVide`,
    `ErrEmpreinteVide`, `ErrLimiteTaille`, `ErrReponsePerdue`,
    `ErrConflitIdentifiant`, `ErrDemandeurVide`.
  - `Raccord` : contrat minimal à étapes distinctes (Admettre / Envoyer /
    Recevoir / Fermer). La consultation ne ré-exécute jamais implicitement ;
    la reconnexion au même identifiant ne crée aucun nouvel effet.
  - `ServiceAppel` : sémantique du mode service (demandeur obligatoire).
- `MATRICE-FRONTIERES.md` : matrice des frontières Connect / Bridge / A2A,
  sémantiques concordantes, éléments propres à chaque protocole, composants
  réutilisables pour J2–J4.
- `coordcommun/coordcommun_test.go` : recette T2 factice (R-T2-1..R-T2-10).

## Recette (banc factice, 0 €)

```
cd coord-commun/v0.1
go vet ./...
gofmt -l .
go test -race -count=1 ./coordcommun/
```

Attendu en v0.1.0 : 10/10 PASS. Tests sautés : aucun (banc factice
autonome, pas de dépendance externe).

## Limites (périmètre v0.1.0)

- T2 uniquement : pas de contrat de journal/reprise (T3, jalon J2), pas de
  contrat de cycle de vie (T4, jalon J3), pas d'adoption par les modules
  (T5, jalon J4). Bridge et A2A seront qualifiés séparément (option D2).
- Les garanties exactes de chaque module (fsync, WAL, durabilité) ne sont
  pas reprises ici : la matrice documente la correspondance.
- Empreinte SHA-256 : la charge est opaque ; le hachage n'est PAS une
  garantie d'intégrité contre un distant malveillant (rôle de corrélation).
- Registre des tests sautés : voir « Recette » ; en exécution réelle
  (multi-OS, clés), tout saut sera consigné avec raison et porte de reprise.

## Suite (jalons sur ordre du pilote)

- J2 (T3) : contrat `Reprise` commun + harnais d'invariants.
- J3 (T4) : contrat `Instance` (provisionner/démarrer/arrêter/superviser).
- J4 (T5) : adoption Connect avec comparaison avant/après + mesures
  (seuils : démarrage +20 %/+200 ms, mémoire +15 %/+32 Mio, p95 +10 %,
  batteries +25 %).

## Licence

Ce module est soumis à la licence du dépôt (AGPL-3.0 ou option commerciale),
voir `LICENCE.md` et les fichiers LICENSE racine.
