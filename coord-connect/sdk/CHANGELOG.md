# Changelog — coord-connect v0.6

## 0.6.4

- Reprise locale durable et refus des jetons vides.
- Module public déplacé vers `coord-connect/sdk` avec un chemin Go propre au dépôt public.
- Vérification d’installation depuis un projet externe.

## 0.6.3 — 2026-12-16 : T5, portage de coord-connectd

### Ajouts

- `coordconnect/facade.go` : portage de la façade MCP (PR #82, M-COORD-CONNECT-MCP-01, spec v0.2) sur la pile CNET/TCC/LANG. `NouvelleFaçadeMCP(session, adresse, jeton, delai)` wrappe la Session T3 (dépôt sortant journalisé, identité unique servie, isolation des identités) et expose `Service()` à brancher comme `ServiceAppel` du connecteur servant l'adresse MCP (mode service, option 1 du CR T1). Chaque DEMANDE admise est mise en file et BLOQUE jusqu'à la décision de l'agent : jamais deux appels présentés à la fois, aucune ré-exécution côté appelant (registre d'appels). API de compatibilité v0.2 conservée sur loopback TCP dédié : `/etat`, `/paquets`, `/deposer`, `/repondre`, `/signal` ; codes `LLM_TIMEOUT`, `LLM_RATE_LIMIT`, `LLM_INVALID_RESPONSE`, `AUTRE` ; jeton façade local 0600 distinct du jeton machine ; 401 comptés ; JSON strict borné (1 Mio, `DisallowUnknownFields`) ; délai dépassé → `LLM_TIMEOUT` rendu au demandeur, file vidée ; arrêt propre (`Arreter`) : appels en attente rendus `AUTRE`.
- `cmd/coord-connectd` : démon `run -config <mcp>.json` (session T3 + façade HTTP loopback + SIGTERM propre), configuration déclarative JSON complète exigée, jeton façade 0600 exact. Un démon par serveur MCP : interface de pilotage attendue par COORD Manager.
- `MIGRATION-coord-connectd.md` : correspondances, conservations et ruptures du portage (journal v0.5 incompatible, annuaire live non repris, réception entrante standalone non livrée).

### Recettes

- `facade_test.go` : banc réel in-process (coordinatrice, connecteurs « coord » et « atelier », façade branchée en mode service, client app@coord). Régression PR #82 + R8 : Repondre (SUCCEEDED + résultat exact), Signal (FAILED + code, file vidée), JetonEt404 (401 comptés, 404, code inconnu), Deposer (id + empreinte, JSON strict), Delai (LLM_TIMEOUT), RepondreDouble (404/400), Secrets (aucune fuite). 27/27 PASS `go test -race -count=1 ./coordconnect/`, `go vet` et gofmt propres.

## 0.6.2 — 2026-12-16 : T4, démon déporté

### Ajouts

- `protocole.go` : interface locale du mode déporté, cadrée avant implémentation (SPEC v0.6.2 §4). Un objet JSON par ligne, 65 535 octets max (`E_LIMITE`, connexion fermée). Authentification obligatoire en premier : jeton client (fichier 0600, fail-closed, comparaison en temps constant) et identité servie — une identité applicative ne peut jamais émettre pour une autre. Opérations `auth`, `appel`, `info`, `etat`, `reprendre`, `en_attente`, `fermer`. Codes locaux `E_AUTH`, `E_IDENTITE`, `E_REQUETE`, `E_LIMITE`, `E_TRANSPORT`, `E_INCERTAIN` : aucun nouveau code filaire ; le jeton n'apparaît jamais dans une réponse (R6).
- `deporte.go` : `OuvrirServeurDeporte` et `ServeurDeporte` (`Servir` / `Arreter`), démon sur socket Unix réutilisant EXACTEMENT la Session T3 (journal fsync, reprise idempotente, verrou d'instance). Le chemin de la socket est attribué par le mécanisme standard du système (activation socket : `LISTEN_PID`/`LISTEN_FDS`, FD 3) ; à défaut, socket créée au chemin configuré, permissions 0600. Une socket vivante d'un autre processus n'est jamais supprimée (refus `ErrSocketOccupee` par sonde) ; une socket morte est nettoyée ; le chemin détenu est retiré à l'arrêt, inode vérifié. L'arrêt ferme l'écoute ET les connexions servies : un client silencieux ne peut pas bloquer l'arrêt, une requête en vol perdue relève de la reprise journalisée.
- `cmd/coord-connect` : CLI du mode déporté. `run -config <app>.json` (démon jusqu'à SIGTERM/SIGINT, arrêt propre) et `provision -app <nom> [...]` (configuration déclarative JSON 0600, jeton client généré 0600, dossier journal 0700, AUCUN écrasement, fail-closed). Interface de pilotage attendue par COORD Manager : autant de démons que d'applications raccordées.
- `systemd/coord-connect@.service` et `coord-connect@.socket` : gabarit d'instance `coord-connect@<app>`, socket Unix attribuée et permissionnée par le système (0600, dossier 0700), service durci (NoNewPrivileges, ProtectSystem=strict, RestrictAddressFamilies…).

### Recettes (banc réel in-process, `go test -race -count=1`)

20/20 PASS : 14/14 T2+T3 inchangés, plus T4 — R6 contrôle d'accès (requête avant auth, jeton invalide, identité non servie : refus ET fermeture) ; jeton client 0644 refusé à l'ouverture (fail-closed) ; socket créée en 0600 ; requête au-delà de 65 535 octets refusée `E_LIMITE` puis connexion fermée ; aucune fuite de secret dans les réponses ; équivalence embarqué/déporté (même statut, même résultat, même journal, le verrou suit l'arrêt propre) ; propriété du chemin (socket vivante d'autrui jamais supprimée, socket morte nettoyée, redémarrage après arrêt propre, chemin non-socket refusé `ErrConfig`) ; interface locale complète (appel, etat, en_attente, reprendre, op inconnue refusée sans fermeture).

### Qualification REEL

Go 1.27.5 (VPS) : `go vet` 0 signalement, gofmt vide, `go test -race -count=1` 20/20 ; CLI `provision` exécuté (configuration 0600, jeton client 0600, dossier journal 0700, sortie systemd conforme).

### Non livré (lots suivants)

- T5 : portage de `coord-connectd` (PR #82) sur la pile CNET/TCC/LANG, tests de régression, PR au pilote pour réception indépendante.
- L'activation socket systemd réelle en production (FD hérité) est qualifiée par gabarit ; sa mise en service relève d'une qualification de déploiement du pilote.

## 0.6.1 — 2026-12-17 : T3, journal et reprise

### Ajouts

- `journal.go` : journal d'appels client append-only JSONL, fsync après chaque écriture, compaction atomique, fail-closed (journal non conforme = ouverture refusée ; seule exception : dernière ligne partielle sans \n, jamais fsyncée). Comportements repris du journal d'idempotence du SDK v0.5 (`go/pkg/coordclient` §5.3), adaptés au contrat d'appel SPEC-COORD-LANG-APPEL-01. États : RESERVE (fsync avant émission), EMIS (admission acquise, résultat inconnu), RESOLU / ECHEC / INCERTAIN (terminaux).
- `session.go` : `OuvrirSession` / `Session.Appel` (réservation fsync AVANT émission, `ErreurIncertaine` explicite avec request_id et charge exacte) / `Session.Reprendre` (rejeu de la même clé, SANS double effet côté service : réponse enregistrée ; UNKNOWN au-delà de l'échéance → INCERTAIN terminal, jamais rejoué automatiquement) / `Session.EnAttente` / `Session.Fermer`.
- `verrou.go` + `verrou_windows.go` : verrou d'instance inter-processus flock sur `<journal>.lock` (POSIX ; refus explicite sur Windows).
- `erreurs.go` : sentinelles testables `ErrJournalInvalide`, `ErrJournalInviable`, `ErrVerrouOccupe`, `ErrConfig` ; `ErreurIncertaine` ; `RésultatAppel`.

### Recettes (banc réel in-process, `go test -race -count=1`)

14/14 PASS : R1-R4 (T2) + R5a appel journalisé de bout en bout ; R5b coupure AVANT émission (RESERVE orphelin, reprise, exactement 1 exécution) ; R5c coupure APRÈS admission (EMIS rejoué, réponse enregistrée, 0 ré-exécution) ; R5d UNKNOWN après échéance (RUNNING côté service → INCERTAIN, 0 ré-exécution) ; R5e REQUEST_CONFLICT (même clé, empreinte divergente → ECHEC terminal) ; échec applicatif (ECHEC) ; verrou occupé ; journal invalide ; dernière ligne tronquée ; 4 appels concurrents.

### Non livré (lots suivants)

- T4 : démon déporté (socket Unix, jeton 0600, équivalence embarqué/déporté, pilotage COORD Manager).
- T5 : portage de `coord-connectd` (PR #82) sur la pile CNET/TCC/LANG.

## 0.6.0 — 2026-12-17

Première livraison du module autonome `github.com/dbouzon/coord-public/coord-connect/sdk`.

### Ajouts

- Pile figée embarquée : copies conformes de `coordrail` (CoordNet v0.47 / CNET v2 / TCC v0.2), `coordlang` (v0.7 figée), `annuaire`, `jcs`.
- Façade publique `coordconnect` : `Config` (jeton 0600 fail-closed), `DemanderCarte`, `Ouvrir`, `Info`, `Appel` (`request_id` UUID généré), `État`, `Fermer`.
- Recettes sur banc réel in-process : R1 INFO admission corrélée, R2 DEMANDE SUCCEEDED + résultat, R3 état corrélé, R4 jeton 0644 refusé.

### Validation

`go build` / `go vet` (0 signalement) / gofmt (vide) / `go test -race -count=1` : OK (VPS, Go 1.27).

### Constats figés

- Le bus admet les paquets en Lang v0.6 ; v0.7 est rejetée `VERSION_LANG_NON_FIGEE` (activation = décision pilote).
- Identifiants de paquet et `request_id` : UUID obligatoires.
- Charge d'état à poser avant l'empreinte.

### Non livré (lots suivants)

- T3 : journal/reprise idempotence (états, fsync, verrou, reprise sans réexécution).
- T4 : démon déporté (socket Unix, jeton 0600, équivalence embarqué/déporté, pilotage COORD Manager).
- T5 : portage de `coord-connectd` (PR #82) sur la pile CNET/TCC/LANG.
