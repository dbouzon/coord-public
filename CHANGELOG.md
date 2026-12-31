# CHANGELOG — COORD

## Coord VS Code et mission-vscode — synchronisation du lot Python, 31/12/2026

- Connecteur stdio Python et définition scellée mission-vscode v1.0.0 ajoutés au dépôt public, avec routes du Manager et harnais.
- Qualification VPS rapportée au lot de référence : 48 PASS Python, 11 PASS harnais d’appel Go, 13 PASS API Manager. Les bancs Go et API sont distincts.
- Transport TypeScript conservé par défaut. Intégration du connecteur Python dans VS Code réel, TLS hors loopback et arrêt métier restent à qualifier. Les jobs de l’API mission-vscode restent en mémoire.


## Coord Linear et mission-linear — qualification #107

- Connecteur Python et mission type Manager v1.0.0 documentés dans les guides FR/EN.
- Banc intégré rapporté à 12/12 PASS avec Linear simulé. La batterie Python rapporte 43 PASS et 1 BLOCKED couvert par le banc.
- Packaging public et CI ciblée corrigés dans la [PR #107](https://github.com/dbouzon/coord-public/pull/107). La suite Go globale du rapport VPS privé conserve deux échecs documentés, dont un timeout en charge et un HTTP 403 externe. Aucun appel Linear réel qualifié.


## Présentation publique — 28/12/2026

- README FR/EN et index HTML : coordination basse couche des IA et applications, livrables issus de propositions, critiques et révisions.
- Débit Rail sur Net/TCC : rapport historique de 2,14 à 2,87× face au témoin HTTP/JSON/TCP sur VPS en boucle locale. Conditions et limites liées au rapport ; temps de génération des modèles exclu.
- Guides Coord Lang FR/EN : terminologie de messagerie basse couche.


## COORD Client Firefox 0.3.0 — 27/12/2026

- Livraison locale v2 (M-COORD-MISSIONS-LIVRAISON-01, PR #267 fusionnée, merge `4915338`) : passerelle `/api/client/v2` avec catalogue, lancement idempotent, statut, manifeste SHA-256, téléchargement, accusé et purge.
- Client Firefox : `livraison.js` suit les téléchargements v2, vérifie l'état courant après abonnement (`downloads.search`), libère l'URL objet, aucun accusé avant succès vérifié.
- 39/39 tests Node (`node --test`), `go test -race` OK sur `internal/pilot` et `cmd/coord-manager`, STRIKE adversarial 6 axes PASS (SHA `9698aa1`).

## COORD Client Firefox 0.2.1 — 24/12/2026

- Suivi des téléchargements : distinction ANNULE (annulation explicite) vs ERREUR (rejet technique, fail-closed) et relecture de l'état complet via `downloads.search()` quand le delta `onChanged` porte `interrupted` sans détail d'erreur.
- Consentement : décoché au changement de pièce, de producteur ou de la saisie, texte conservé.
- 34/34 tests (`node --test`), build ZIP OK ; recette Firefox réelle validée (texte conservé, consentement décoché). Recette native des téléchargements à confirmer avant fusion globale.

## coord-vscode 0.6.2 — 24/12/2026

- Publication des sources de l'extension VS Code `coord-vscode` 0.6.2 (`interfaces/coord-vscode/`) : consultation et ouverture de mission natives (CNET v2 / TCC / Lang v0.6 sur TLS avec pinning), 6 commandes (`coord.openMission`, `coord.resumeMission`, `coord.refresh`, `coord.missionDetail`, `coord.consultState`, `coord.setSecret`), secrets scopés par identité serveur, détails A0 chargés à la demande.
- Recette : 54 tests OK (`tsc` + suite node), qualification sur banc VPS (VS Code 1.151.1 headless) distincte de celle de 0.6.1.
- Artefact VSIX 0.6.2 (44 fichiers), SHA-256 `8770b862faeca79b2c8a4886d372d092ffee89459d50904f37731af4325ba88e` (rebuild VPS au contenu identique : `a00ee6a11edd0615c35c9771320eb9e6346eca55ed64f37eb2d91f9923ae4cb1`). Tag `coord-vscode-v0.6.2`. Licence AGPL-3.0-only. Aucune publication Marketplace.

## COORD Client Firefox 0.1.1 — 22/12/2026

- Publication des sources du client Firefox en lecture seule pour la passerelle client v1.
- Reprise du budget après erreur et rafraîchissement périodique pendant le suivi visible.
- Connexions limitées à 127.0.0.1. Installation temporaire documentée, signature Mozilla et publication AMO restant à qualifier.

## Présentation publique — 21/12/2026

- Harmonisation des guides français et anglais et de la provenance.
- Index HTML simplifié avec architecture, démonstration et preuves.
- Mesures historiques Rail / Lang C reliées au rapport, avec périmètre et limites de reproduction.

Historique des versions et intégrations COORD.
Format inspiré de « Keep a Changelog » ; versions datées à l'ordre Jour/Mois/Année.


## Spike Net-TCC Python : traduction de référence Go ⇄ Python — 20/12/2026

### Ajouté
- [PR #199](https://github.com/dbouzon/coord/pull/199), branche `mission/ci-net-tcc-python-01`, issue #197 (M-COORD-CI-NET-TCC-PY-01) — `spikes/net-tcc-python-01/` : traduction Python stdlib uniquement (module autonome, aucune dépendance) des codecs `coord_tcc.py` (TCC v0.2, en-tête 45 octets, CRC-32) et `coord_net.py` (CNET v2, négociation, HMAC, sessions, `appeler` fail-closed miroir de `lireRetourAppelVerrouillé` Go), 47 tests, vecteurs croisés Go ⇄ Python octet par octet, 2 sessions réseau réelles sur TCP local, harnais `qualifier.sh` (mktemp + trap EXIT, chemins exportés, délais bornés).
- `go/internal/spike/nettccpy/` : harnais Go consommant les vecteurs (Fatalf si absents, jamais de saut silencieux), repli relatif au dépôt, délais bornés (acceptation 10 s, attente 30 s, SetDeadline 30 s).
- Licence du spike : AGPL-3.0-or-later + option commerciale (décision pilote).

### Qualification (VPS, Go 1.27.4, SHA 14b8a30)
- `bash qualifier.sh` : 47/47 tests Python ; 4/4 tests Go (vecteurs 7/7 + 2 sessions réseau) ; verifier 5/5 ; non-régression `go test ./internal/coordrail/` OK ; gofmt/vet propres ; répertoire mktemp nettoyé.
- Tests Go relancés sans variables d'environnement : chemin de repli vérifié.
- Trois revues indépendantes OpenAI : deux A_CORRIGER traités (retour opcode 99, rm -rf, chemins codés en dur, délais non bornés), verdict final ACCEPTEE_AVEC_RESERVES_NON_BLOQUANTES dont la réserve de portabilité (chemin de repli) est corrigée au SHA 14b8a30.
- Aucune modification des codecs Go de production (`go/internal/coordrail/`). PR non fusionnée : réception et fusion réservées au pilote.

## CI coord-lang v0.7 : correction et activation — 18/12/2026

## coord-a2a : positionnement du module et old release — 18/12/2026

### Décidé
- Décision pilote : `coord-a2a/v1.1.0-raccord` (module autonome `github.com/dbouzon/coord-a2a`) devient la **version courante du serveur agent A2A** ; `a2a/` (racine) devient une **old release archivée** (bannières OLD RELEASE dans ses README FR/EN, job CI renommé en conséquence, maintenu pour la non-régression).
- Le mode REEL Gemini (M-COORD-A2A-GEMINI-01, #77) reste un héritage de l old release : il dépend du connecteur moteur, incompatible avec l autonomie du module ; portage éventuel = mission dédiée.

### Ajouté
- `coord-a2a/v1.1.0-raccord` : `README.en.md`, `CHANGELOG.md` (v1.0 → v1.1.1), `LICENCE.md`, navigation FR ⇄ EN, position en tête du README FR.
- CI : job dédié `coord-a2a-v110` (vet, build, tests, démonstration locale).

### Qualification (banc MCP/VPS de référence, Go 1.27.5)
- coord-a2a : vet OK, build OK, 8 paquets de tests OK, `coord-agent -demo-local` OK (cycle factice complet, 0 EUR).


## coord-commun v0.3 : documentation et CI dédiée — 18/12/2026

### Ajouté
- `coord-commun/v0.3` : README anglais, navigation FR et EN, contact projet dans la licence, entrée changelog du module.
- CI : job dédié `coord-commun-v03` dans `coord-go-ci.yml` (vet + race ; module autonome, stdlib uniquement, aucune dépendance externe).

### Qualification
- REEL sur VPS (Go 1.27.5) : `go vet` OK, `go test -race -count=1` OK (paquet `coordcommun`, 1,2 s).


### Corrigé
- [PR #160](https://github.com/dbouzon/coord/pull/160), branche `mission/ci-coord-lang-01` — le job `coord-lang-v07` de `ci.yml` pointait sur `working-directory: coord-lang-v0.7`, dossier inexistant (chemin réel `coord-lang/v0.7/`) : échec depuis la création du job.

### Ajouté
- `coord-go-ci.yml` : `coord-lang/**` dans les paths (push main et pull_request) et job dédié `coord-lang-v07` (`go vet` + `go test -race -count=1`, Go 1.27, ubuntu).

### Qualification
- REEL sur VPS au main `d3046b6` : `go vet ./...` OK, `go build ./...` OK, `go test -race -count=1 ./...` OK (paquet `annuaire`, 30 s). Syntaxe YAML des deux workflows validée.
- CI GitHub Actions en échec avant exécution sur tous les jobs (panne préexistante et systémique du repo, hors périmètre de cette PR).
- Réserve non bloquante : le `go.mod` du module déclare `github.com/dbouzon/coord-public/...` (ancien repo public) ; renommage laissé à un arbitrage ultérieur.
## coord-connect v0.6 : réparation de fichiers corrompus — 18/12/2026

### Corrigé
- 25 fichiers du module `coord-connect/v0.6` portaient un suffixe binaire parasite (4 octets `7B 18 CD BF`) collé à la fin (`.go`, `go.sum`), introduit au commit `f3f456b` et rendant le module non compilable (`malformed go.sum`, `invalid character U+0018`). Réparation : suppression du suffixe uniquement, contenu vérifié **octet pour octet identique** au commit d'origine propre `36299b7`.

### Qualification
- REEL sur VPS : `go vet ./...` OK, `go build ./...` OK, `go test -race -count=1 ./...` OK (`cmd/coord-connect` 1,0 s, `coordconnect` 6,0 s, Go 1.27.5, replace local `coord-commun v0.3` sans réseau).

### Ajouté
- CI : job dédié `coord-connect-v06` dans `coord-go-ci.yml` (vet + race), paths `coord-connect/**` et `coord-commun/**` ajoutés (replace local v0.3).


## COORD Manager — console latérale et COORD OpenAPI — 18/12/2026

### Ajouté
- [PR #159](https://github.com/dbouzon/coord/pull/159), branche `ui/coord-manager-raccord-01` — `go/cmd/coord-manager` : console latérale (inventaire local, synchronisation GitHub, contrôle TCP loopback) et fiche COORD OpenAPI lisant le catalogue public local `docs/catalogue/api.json` via `GET /api/openapi/catalogue`, protégé par le jeton de session. Aucun appel fournisseur, aucune mutation.
- Licence AGPL-3.0 du composant, README bilingue FR/EN, CHANGELOG dédié.

### Qualification
- Recette VPS au SHA de tête : `node --check`, `go vet`, `go test -race -count=1`, `go build`, fumée et stress loopback (17 000 requêtes, 0 erreur, 401 sans jeton) OK. Rapport dans la PR.
- Échecs préexistants non liés documentés (`cmd/coord-front`, `internal/connecteurs`), identiques sur la base.


## Annuaire : politique et baux du contrat commun (étape B) — 17/12/2026

### Ajouté
- [PR #156](https://github.com/dbouzon/coord/pull/156), branche `vibe/coder-annuaire-58fb3c` — `go/internal/annuaire` : politique d'accès par principal (refus par défaut, droits de lecture/connexion/partage/création dédiée distincts) et baux d'allocation (ID opaque 128 bits, TTL 90 s plafonné à 300 s, réutilisation du listener `shared`, idempotence de `request_id`, libération idempotente par le propriétaire, vérification au HELLO, révocation opérateur). Interface `AllocateurNet` injectée : aucune dépendance circulaire. Persistance `directory_bail`/`directory_meta` (`schema_version=2`) avec invalidation des baux de l'ancienne génération au redémarrage. Décodeur Lang v0.7 inchangé ; aucun raccord filaire CNET v3 (bloqué par la validation sécurité de l'addendum A, responsables Net et Rail).

### Qualification
- `go test -race -count=1 ./internal/annuaire/` et `go vet` réussis localement (Go 1.27.4) ; régression `coordlang`/`coordrail`/`coordnet` OK.
- CI GitHub Actions en failure sur l'ensemble des jobs — panne préexistante et systémique (identique sur `main @ e98ebb9` et toutes les PR récentes ; jobs « échoués avant exécution »). Rapport : `rapports/ci-pr-156-annuaire-2026-12-17.md`.

## COORD Net v0.47 et Lang–TCC — 16/12/2026

### Intégré
- CNET v2 et TCC v0.2, plafond de 65 535 octets par trame complète.
- [PR #120](https://github.com/dbouzon/coord/pull/120), fusion `0f4aee3` — contrat d’appel et reprise Lang v0.1, registre durable et contrôle de concurrence.
- [PR #121](https://github.com/dbouzon/coord/pull/121), fusion `efc5c55` — 32 connexions HELLO en cours et 50 sessions servies par port de connecteur. La 51e session est refusée sans accord.

### Qualification
- Tests ciblés `go test -race -count=1 ./internal/coordrail ./internal/coordlang` et `go vet` réussis sur le candidat #121.
- P10 vérifie les 50 sessions, le refus suivant et la libération des créneaux. La campagne VPS documentée dans #121 rapporte 50/50 sessions, 8 670 INFO/s et un p95 de 14,02 ms. Des refus transitoires sont possibles lors d’une ouverture en rafale.
- Les jobs GitHub Actions ont échoué avant exécution. Le rapprochement du bare VPS reste nécessaire avant déploiement.

## Moteur v1.1.1 — 15/12/2026

### Corrigé
- `coord-rail/coord_rail11.py` : validation PATCH séquentielle sur copie de
  travail (`work = list(target.body)`), empêchant de faire passer le check sur
  les corps d'origine quand un PATCH multi-opérateurs échoue (`RailReject
  E_REF` lors de `apply_patch` après décapsulation des lignes).
- Ajout du test de régression `test_patch_validation_sequentielle`
  (`tests/coord-rail/test_rail11.py`).

### Intégration
- Branche `mission/coord-rail-p11-01` (commits `988a9ed`, `b96f406`), fusion
  `main` `cb0ce7c` → `347a16a` (verdict pilote : ACK).
- Suites de tests : moteur 59/59 (incluant régression), TCC 23/23,
  stress 7/7, batterie Gemini 5 axes 36/36.
- Empreintes : moteur v1.1 MD5 `71c78069…`, moteur v1.1.1 MD5 `c7711abb…`.

## Moteur v1.1 — 12/2026

- Trame filaire stabilisée : bornes strictes `RAIL_MAX = 5710` octets,
  `PRES_MAX = 11420` octets, TCC en-tête 45 octets + CRC-32.
- Validation/édition, machine d'états fail-closed, batteries initiales
  (moteur, TCC, stress).

## Moteur v1.0 — 12/2026

- Première version : protocole de coordination inter-IA déterministe,
  dérivation à secret partagé (Régime 2), en-tête HELLO, négociation de
  session et d'identifiant de langage, application séquentielle d'opérateurs.

## Spécification

- v3.9 (figée) : `docs/coord-rail/coord-rail-v3-9-integrale.md`,
  61 250 octets, SHA-256
  `596f058286520c046117d8fc91fef7a4913f6cc6f154cfd3f5e998d30056adce`.
- Stress indépendant : `docs/coord-rail/stress-independant/`
  (12 unittest verts, 600/600 rejets bit-flip, 1 accepté / 999 E_REPLAY).
