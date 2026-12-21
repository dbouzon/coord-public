# Changelog — coord-commun

## 0.3.2 — 17/12/2026 — noyau VerrouillerFichier (adoption verrou A2A)

Adoption du verrou A2A (qualification J5 de la mission M-COORD-COMMUN-01,
issue #146) : coord-a2a v1.1.0-raccord délègue son verrou POSIX au socle.

### Ajouté

- Noyau `VerrouillerFichier` / `DeverrouillerFichier` : flock EXCLUSIF
  NON BLOQUANT sur un fichier DÉJÀ OUVERT (POSIX). Windows : refus
  explicite `ErrVerrouNonSupporte` (LockFileEx d'A2A reste un
  sur-ensemble documenté).
- Recette R-VF-1..R-VF-3 : verrou déjà tenu = refus fail-closed, reprise
  après libération, cohérence avec le contrat `AcquerirVerrou`.

### Modifié

- `AcquerirVerrou` / `Liberer` réutilisent le noyau (sémantique
  inchangée, import `syscall` retiré du paquet).
- Adoption A2A : `coord-a2a/v1.1.0-raccord/claudecode/verrou_posix.go`
  délègue à `coordcommun.VerrouillerFichier` / `DeverrouillerFichier` ;
  `go.mod` du module requiert `github.com/dbouzon/coord/coord-commun`
  (replace monorepo local).

### Validé

- `go vet ./...` : 0 signalement. `gofmt -l .` : vide.
- Socle : `go test -race -count=1 ./coordcommun/` 37/37 PASS (T2 : 10,
  T3 : 12, T4 : 12, noyau : 3).
- A2A : `go test -race -count=1 ./...` tous packages PASS ; mesures
  avant/après alternées (claudecode) : 11,89 s -> 11,74 s (-1,2 %),
  wall 24,2 s -> 24,8 s (+2,6 %), seuil batteries +25 % non approché.
- Registre des sauts : aucun.

## 0.3.1 — 17/12/2026 — correctif chemin de module (adoption T5)

Découvert à l'adoption par coord-connect v0.6 (M-COORD-COMMUN-01 J4/T5) :
un chemin de module Go ne peut porter un suffixe de version qu'à partir
de /v2 ; « github.com/dbouzon/coord/coord-commun/v0.3 » est illégal pour
toute dépendance (standalone, le module compilait ; en dépendance,
« malformed module path »).

### Corrigé

- `go.mod` : `module github.com/dbouzon/coord/coord-commun` (chemin
  pré-v1 sans suffixe, conforme). Le répertoire `coord-commun/v0.3`
  reste le domicile de la série 0.3 ; l'import devient
  `github.com/dbouzon/coord/coord-commun/coordcommun`. Aucun changement
  de code ni de comportement ; batteries T2/T3/T4 rejouées 34/34 PASS
  `-race` après correctif (chaîne de vérification inchangée).

## 0.3.0 — 17/12/2026 — T4 cycle de vie

Jalon J3 de la mission M-COORD-COMMUN-01 (issue #146). Version 0.3
versionnée à part (option A2) : les contenus T2 et T3 de la v0.2 sont
repris à l'identique, sans aucune modification.

### Ajouté

- Contrat `Instance` (stdlib uniquement) : cycle de vie supervisable par
  COORD Manager (arbitrage C2 : le Manager supervise, le pilote décide) —
  transitions DISTINCTES et atomiques `Provisionner` / `Demarrer` /
  `Arreter` / `Etat`. État observable, AUCUN secret dans l'état rendu.
- États observables d'instance : `ABSENTE`, `PRETE`, `DEMARREE`,
  `ARRETEE`, `DEFAILLANTE`. DEFAILLANTE ne redémarre JAMAIS
  automatiquement : rangement explicite vers ARRETEE par Arreter
  (arbitrage superviseur ou pilote).
- Provisionnement déclaratif `PlanProvision` / `ProvisionnerPlan`
  (extraction du provisionnement Connect T4 `cmd/coord-connect
  provision`) : répertoires 0700, fichiers privés 0600 (chmod forcé,
  umask ignorée), AUCUN écrasement (un fichier cible existant, lien
  symbolique compris, refuse le plan ENTIER), plan vide refusé.
- `NomInstanceValide` : nom injectif (aucun séparateur de chemin, ni
  `.`, ni `..`, ni vide).
- `GenererJeton` : jeton hexadécimal crypto/rand, 16 octets minimum.
- `ValiderAdresseLoopback` (extraction de Connect T5
  `ValiderAdresseAPI`) : une API locale n'écoute QUE le loopback
  (127.0.0.1, ::1, localhost), jamais une adresse publique,
  fail-closed (adresse sans port refusée).
- `JetonValide` (extraction de la façade Connect T5) : comparaison en
  temps constant ; un jeton attendu VIDE refuse TOUT (jamais d'accès
  sans secret).
- `InstanceMemoire` : implémentation de référence du contrat Instance
  (procédés de démarrage/arrêt injectés par le module), transitions
  atomiques sous mutex : sous concurrence, un seul démarrage et un seul
  arrêt effectifs.
- Recette T4 factice : R-T4-1..R-T4-12 (harnais aligné sur le
  provisionnement Connect T4 et la façade T5) : permissions 0700/0600,
  aucun écrasement, nom injectif, jeton, loopback, jeton temps constant,
  cycle nominal, transitions invalides, DEFAILLANTE sans redémarrage
  automatique, échec d'arrêt (état cohérent), concurrence 8 goroutines,
  état sans secret.
- `MATRICE-FRONTIERES.md` v0.3 : section T4 (correspondance cycle de
  vie Connect/Bridge/A2A, composants extraits).

### Validé

- `go vet ./...` : 0 signalement. `gofmt -l .` : vide.
- `go test -race -count=1 ./coordcommun/` : voir README (attendu 34/34,
  T2 : 10 + T3 : 12 + T4 : 12).
- Registre des tests sautés : **1 saut conditionnel** — R-T4-1
  (permissions POSIX 0700/0600) est sauté sur Windows uniquement, avec
  raison affichée et porte de reprise (validation CI multi-OS par les
  modules). Sur le VPS Linux : 0 saut.

### Non livré (jalons suivants)

- T5 adoption Connect avec comparaison avant/après + mesures aux
  seuils (J4), qualifications Bridge et A2A séparées (J5).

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
- `go test -race -count=1 ./coordcommun/` : 22/22 PASS (T2 : 10, T3 : 12).
- Registre des tests sautés : aucun (banc factice autonome, le test
  verrou teste le refus explicite sur chaque plateforme, aucun saut).
- Fidélité : 11/11 blob SHA identiques VPS <-> GitHub (PR #148, commit
  `cb60c425`). Réception OpenAI RECEPTION_CONFORME tour 1. Fusionnée
  (merge `ae5b47d8`).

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

## v0.3 — Documentation du module et CI dédiée — 18/12/2026

### Ajouté
- `README.en.md` : présentation anglaise du module, liens croisés FR ⇄ EN.
- Navigation changelog/licence en tête des deux README ; contact projet (ORCID, coordbycoord@gmail.com) dans la licence.
- CI : job dédié `coord-commun-v03` dans `coord-go-ci.yml` (vet + race, module autonome stdlib, aucune dépendance).

### Qualification
- REEL sur VPS (Go 1.27.5) : `go vet` OK, `go test -race -count=1` OK (paquet `coordcommun`, 1,2 s).
