# Changelog — coord-commun

## 0.2.0 — 17/12/2026 — T3 journal et reprise

Jalon J2 de la mission M-COORD-COMMUN-01 (issue #146). Version 0.2
versionnée à part (option A2) : le contenu T2 de la v0.1 est repris à
l'identique, sans aucune modification.

### Ajouté

- Contrat `Reprise` (stdlib uniquement) : réservation durable d'une clé
  avec l'empreinte de sa charge AVANT toute émission (fsync), conflit
  refusé (même clé, empreinte divergente = `ErrConflitIdentifiant`),
  passage unique RESERVE -> EMIS (`MarquerEmis` arme la première émission,
  au plus une émission par clé), états observables `RESERVE`, `EMIS`,
  `RESOLU`, `ECHEC`, `INCERTAIN` alignés sur le journal d'appels Connect
  T3, AUCUN renommage dans les modules.
- `EntreeReprise` (append-only, dernière ligne d'une clé fait foi),
  `EcheanceDepassee` (échéance illisible = dépassée, fail-closed),
  sentinelles `ErrJournalInvalide`, `ErrJournalInviable`,
  `ErrVerrouOccupe`, `ErrVerrouNonSupporte`, `ErrEntreeInconnue`,
  `ErrEntreeTerminale`, `ErrTransitionInvalide`.
- `JournalReprise` : implémentation de référence JSONL append-only, fsync
  après chaque écriture, ligne tronquée finale ignorée (crash avant
  fsync), toute ligne complète non conforme = ouverture refusée
  fail-closed, compaction atomique (plafond + rétention, terminales
  seules purgées, tmp + rename + fsync répertoire).
- `Verrou` commun (`AcquerirVerrou`/`Liberer`) : flock EXCLUSIF NON
  BLOQUANT, déjà tenu = `ErrVerrouOccupe`, jamais d'attente
  indéterminée. Noyau extrait après preuve de similitude (arbitrage A2)
  entre Connect `verrou.go` et A2A `claudecode/verrou_posix.go` ; sur
  Windows le refus est explicite (`ErrVerrouNonSupporte`, stdlib
  uniquement) — A2A conserve son verrou LockFileEx local (sur-ensemble
  documenté), l'adoption relève de J4.
- Recette T3 factice : R-T3-1..R-T3-12 (harnais d'invariants repris des
  recettes Connect `session_test.go` R5a-e) : réservation durable,
  idempotence, conflit refusé, terminaux immuables, chemin nominal,
  RESERVE orphelin rejoué octet pour octet sans double exécution,
  INCERTAIN après échéance, journal invalide refusé, ligne tronquée
  ignorée, verrou occupé, concurrence 8 goroutines (exactement une
  émission), compaction.
- `MATRICE-FRONTIERES.md` v0.2 : section T3 (correspondance
  Connect/Bridge/A2A) et preuve de similitude des verrous.

### Validé

- `go vet ./...` : 0 signalement. `gofmt -l .` : vide.
- `go test -race -count=1 ./coordcommun/` : voir README (attendu 22/22,
  T2 10 + T3 12).
- Registre des tests sautés : aucun (banc factice autonome, le test
  verrou teste le refus explicite sur chaque plateforme, aucun saut).

### Non livré (jalons suivants)

- T4 cycle de vie (J3), T5 adoption Connect avec comparaison
  avant/après et mesures aux seuils (J4), qualifications Bridge et A2A
  séparées (J5).

## 0.1.0 — 17/12/2026 — T2 raccordements

Première version (jalon J1 de la mission M-COORD-COMMUN-01, issue #146).

### Ajouté

- Paquet `coordcommun` (stdlib uniquement) : admission fail-closed
  (`Profil`, `Identite`, `Limites`, `AdmettreProfil`), corrélation
  (`Demande`, `Empreinte256`, `AdmettreDemande`, `Correler`), erreurs
  typées (`ErreurTransport` + 8 sentinelles), contrat `Raccord` à étapes
  distinctes (Admettre / Envoyer / Recevoir / Fermer) et sémantique
  `ServiceAppel` (demandeur obligatoire).
- Recette T2 factice : R-T2-1..R-T2-10 (profils/jetons invalides, limites,
  corrélation, erreurs de transport, réponse perdue, reconnexion sans
  nouvel effet, au plus une émission sous concurrence, mode service).
- `MATRICE-FRONTIERES.md` : frontières Connect (CNET/TCC/LANG), Bridge
  (HTTP/JSON coord.llm.v1), A2A ; sémantiques concordantes, éléments
  propres à chaque protocole, composants réutilisables J2–J4.
- `README.md`, `LICENCE.md`.

### Validé

- `go vet ./...` : 0 signalement. `gofmt -l .` : vide.
- `go test -race -count=1 ./coordcommun/` : 10/10 PASS.
- Registre des tests sautés : aucun (banc factice autonome).
- Fidélité : 7/7 blob SHA identiques VPS <-> GitHub (PR #147, commit
  `cb411ef`). Réception OpenAI RECEPTION_CONFORME tour 1.

### Non livré (jalons suivants)

- T3 journal/reprise (J2), T4 cycle de vie (J3), T5 adoption (J4),
  qualifications Bridge et A2A (J5). Arbitrages A2/B2/C2/D2.
