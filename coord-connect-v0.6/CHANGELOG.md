# Changelog — coord-connect v0.6

## 0.6.6 — 2026-12-18 : réparation de fichiers corrompus et CI dédiée

### Corrigé
- 25 fichiers du module (sources `.go`, `go.sum`) portaient un suffixe binaire parasite (4 octets `7B 18 CD BF`) les rendant non compilables (`malformed go.sum`, `invalid character U+0018`). Suppression du suffixe uniquement ; contenu vérifié octet pour octet identique au commit d'origine `36299b7`.

### Ajouté
- CI : job dédié `coord-connect-v06` dans `coord-go-ci.yml` (vet + race), paths `coord-connect/**` et `coord-commun/**` (replace local v0.3).
- Navigation FR ⇄ EN et liens changelog/licence en tête des deux README ; contact projet (ORCID, coordbycoord@gmail.com) dans la licence.

### Qualification
- REEL sur VPS (Go 1.27.5) : `go vet` OK, `go build` OK, `go test -race -count=1` OK (`cmd/coord-connect` 1,0 s, `coordconnect` 5,4 s).

## 0.6.5 — 2026-12-17 : adoption du provisionnement (M-COORD-COMMUN-01, ordre pilote)

### Adoptions

- `cmd/coord-connect provision` : nom d'application via `coordcommun.NomInstanceValide` (injectif), jeton client via `coordcommun.GenererJeton(32)` (hexadécimal, 32 octets), layout via `coordcommun.ProvisionnerPlan` — répertoires 0700 (chmod désormais forcé), fichiers 0600, plan ENTIER refusé si un fichier cible existe (lien symbolique compris), umask ignorée.
- Nuances documentées : un fichier du plan peut être écrit avant refus de l'ensemble (aucun écrasement jamais) ; la génération du jeton précède la vérification d'existence (génération pure).
- `go.mod` inchangé (dépendance socle déjà déclarée en v0.6.4).

### Recettes

- `cmd/coord-connect/main_test.go` : R-PROV-1..R-PROV-3 — nominal (config 0600, jeton 0600 hexadécimal 32 octets, dossier journal 0700, configuration déclarative complète), double provision refusé sans écrasement, nom injectif. **39/39 PASS** `go test -race -count=1 ./...` (36 coordconnect + 3 cmd), `go vet` 0, gofmt propre, aucun test sauté.
- Mesures batteries alternées : paquet coordconnect 3,86 s → 3,76 s (**−2,6 %** à périmètre constant ; seuil +25 %). Rapport : [ADOPTION-COMMUN.md](ADOPTION-COMMUN.md).

## 0.6.4 — 2026-12-17 : adoption coord-commun v0.3.1 (T5, M-COORD-COMMUN-01)

### Adoptions

- `verrou.go` : délégation à `coordcommun.AcquerirVerrou` (noyau flock EX|NB prouvé identique, MATRICE-FRONTIERES v0.2 §4). Sentinelles locales conservées (`ErrVerrouOccupe`, `ErrConfig`), titulaire « depart\nhost » inchangé, libération idempotente.
- `ValiderAdresseAPI` : délégation à `coordcommun.ValiderAdresseLoopback` (extrait de cette fonction en T4 ; fail-closed, erreurs du module commun).
- `deporte.go` : comparaison du jeton client via `coordcommun.JetonValide` (temps constant ; durcissement : un jeton vide refuse TOUT).
- `adaptateur_communs.go` : `AdaptateurReprise` expose le contrat commun `coordcommun.Reprise` sur le journal d'appels SANS changement de stockage (B2) — conflit d'empreinte refusé, passage unique RESERVE→EMIS, terminal jamais quitté, opérations sérialisées (au plus une première émission par clé).
- `go.mod` : dépendance `github.com/dbouzon/coord/coord-commun v0.3.0` (replace local monorepo, sans réseau). Nécessite le correctif socle v0.3.1 : un suffixe de version `/v0.3` est illégal pour une dépendance Go, le chemin de module devient `github.com/dbouzon/coord/coord-commun` (pré-v1).

### Recettes

- `adaptateur_communs_test.go` : R-ADO-1..6 — réservation/conflit d'empreinte, passage unique EMIS, terminal jamais quitté, EnAttente + échéance dépassée, fail-closed identifiants vides, concurrence 8 goroutines (au plus une émission). **36/36 PASS** `go test -race -count=1 ./...`, `go vet` 0, gofmt propre, aucun test sauté.
- Mesures avant/après aux seuils du plan v2 (démarrage +20 %/+200 ms ; mémoire +15 %/+32 Mio ; p95 +10 % ; batteries +25 %) : démarrage **+0,6 %**, p95 /etat **−14 %**, mémoire **+2,0 %** (+364 kio), batteries **±1 %** — conformes. Résultats bruts et méthode : [ADOPTION-COMMUN.md](ADOPTION-COMMUN.md).
- Preuve R7 : journaux écrits par la v0.6.3 lus par la v0.6.4 et réciproquement (retour arrière possible, aucune migration automatique).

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

Première livraison du module autonome `github.com/dbouzon/coord-public/coord-connect-v0.6`.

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
