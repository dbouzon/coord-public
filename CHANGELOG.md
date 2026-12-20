# Changelog

## Spike public Rail / Net / TCC — 20/12/2026

- [Banc Rail](spikes/rail/README.md) et mesures historiques publiés avec un lanceur local.
- Comparaison HTTP/JSON/TCP, contrôles de corrélation et limites de mesure documentés.
- Index enrichi des liens vers le banc et des éléments de robustesse des échanges multi-IA.

## Rapport de stress Lang C et Rail — 20/12/2026

- Ajout du [rapport comparatif](rapport-stress-coord-lang-c-rail.md) des essais sur VPS à 1 vCPU, en boucle locale.
- Rail natif à 5 710 octets : 2 186 conversations/s contre 763 pour le témoin HTTP/JSON/TCP du banc.
- Lang C, lot 8 à 5 710 octets : 1 526 messages/s contre 1 178 pour le témoin du banc. Un autre témoin HTTP indépendant obtient de meilleurs résultats sur plusieurs cellules.
- Les garanties et les limites des comparaisons sont détaillées dans le rapport. Les bancs privés ne sont pas inclus dans cette édition.
- Rapport sous AGPL-3.0 avec option commerciale selon [LICENSE-COMMERCIALE.md](LICENSE-COMMERCIALE.md).

## Correctifs livraisons Lang et admission Net — 20/12/2026

- Lang 0.8 candidat : ACK libère les livraisons, saturation explicite sans éviction, JSON strict, lecture HTTP durcie, IPv6 loopback. 15/15 tests Python. [Détails](coord-lang/python-v0.8-candidate/CHANGELOG.md).
- Net Python : `MSG_PEEK` remplace `select`, admission avec descripteurs ≥ 1100. 51/51 tests Python. [Détails](coord-net/python/CHANGELOG.md).
- Source : dépôt de développement main `1214fd1` (mission M-COORD-CI-PY-CORRECTIFS-01, qualification VPS conforme).

## Correctif Coord Net Python — 20/12/2026

JSON strict, cartes sans clés dupliquées et bornes CBOR à l’encodage. 50/50 tests Python locaux. [Détails](coord-net/python/CHANGELOG.md).

## Candidats Python Net/TCC et Lang — 20/12/2026

- Net/TCC Python : CNET v2 et TCC v0.2, 47 tests Python ; qualification croisée rapportée sur VPS ; réception finale ACCEPTEE_AVEC_RESERVES_NON_BLOQUANTES (réserve corrigée), source fusionnée au SHA 9fc730b. [Module](coord-net/python/README.md).
- Lang Python mémoire 0.8 : 12 tests Python et quatre cellules smoke locales ; qualification Go/VPS en attente. [Candidat](coord-lang/python-v0.8-candidate/README.md).
- Aucune activation opérationnelle de ces candidats.

Suivi des versions du dépôt public `dbouzon/coord-public`. Les numéros de PR sont ceux de ce dépôt.

## État des versions publiques — 18/12/2026


## Renommage public des répertoires modules (M-COORD-RENOMMAGE-01 privé + M-COORD-PUBLIC-RENOMMAGE-01, #61) — 18/12/2026

### Décidé
- `coord-lang/` : contenu v0.7 à la racine, anciennes éditions et index en `archive/` (identité Go stabilisée `github.com/dbouzon/coord-public/coord-lang`, tags historiques non réécrits, voir MIGRATION.md).
- `coord-connect/` : v0.5 et index en `archive/`, `sdk/` conservé  ; le moteur v0.6 est déplacé à la racine de `coord-connect/` (identité Go stabilisée, `sdk/` inchangé).
- Manifestes packaging : `source` mis à jour (`coord-lang`, `coord-a2a`) — répare la construction packaging qui pointait vers `coord-a2a/v1.1.0-raccord/` disparu (aplatissement PR #59).
- `coord-commun-v0.3/` → `coord-commun/` (identité Go stabilisée, tags historiques non réécrits).

### Qualification (VPS, Go 1.27.5)
- coord-lang, coord-commun, coord-connect, coord-a2a : build + vet + tests OK (VPS, Go 1.27.5). Tests d import consommateur externe ajoutés à la CI.

| Module | Version publiée | État |
| --- | --- | --- |
| Coord Core | v1.5 | Gouvernance activée, moteur de référence Python et Go |
| Coord Lang | v0.7 ; CLRC/6 v1.0 ; contrat d’appel v0.1 | Grammaire et schémas gelés pour CLRC/6, reprise documentée |
| Coord Rail | moteur v1.2.1 ; spécification v3.9 ; dictionnaire v1.1 ; TCC v0.2 | Corrections du moteur et validation PATCH séquentielle |
| Coord Net | v0.47 | CNET v2, transport loopback |
| Coord A2A | v1.1.1 | Module public, raccord et dépendance au socle commun |
| Coord Commun | v0.3.1 | Socle partagé publié |
| Coord Connect | v0.6.6 | Module Go publié avec commandes et documentation |

COORD reste en développement et en qualification technique. COORD Manager est envisagé. Les commandes et résultats de qualification figurent dans les changelogs des modules et les guides de distribution.



## coord-connect-v0.6, coord-commun-v0.3, coord-lang v0.7 (docs) — 18/12/2026

## coord-a2a v1.1.1 (chemin public go get-able) + coord-commun v0.3 (docs) — 18/12/2026

### Mise à jour
- `coord-a2a/` (a plat) : synchronisé sur le privé `0f80f70` — adoption du verrou coord-commun v0.3.2 (import réécrit vers le chemin public `coord-commun-v0.3`), positionnement « version courante du serveur agent A2A », `README.en.md`, `CHANGELOG.md` (v1.0 → v1.1.1), `LICENCE.md` (contact projet), navigation FR et EN.
- `coord-commun-v0.3/` : `README.en.md`, `CHANGELOG.md`, contact projet (ORCID, coordbycoord@gmail.com) dans `LICENCE.md`, navigation FR et EN.
- Adaptation publique : chemin de module `github.com/dbouzon/coord-public/coord-a2a` (sous-chemin du repo, go get-able via proxy, tag `coord-a2a/v1.1.1`, module a plat dans `coord-a2a/` (convention publique, un seul niveau)) ; `require github.com/dbouzon/coord-public/coord-commun-v0.3 v0.3.1` (replace relatif `../coord-commun-v0.3`, sans réseau).

### Qualification (VPS, Go 1.27.5, après adaptation)
- coord-commun-v0.3 : vet + tests race OK. coord-a2a : vet, build, 8 paquets de tests OK, `coord-agent -demo-local` OK (cycle factice complet, 0 EUR).


### Ajouté
- coord-connect-v0.6/ : module complet publié (façade coordconnect, cmd/coord-connect et cmd/coord-connectd, pile figée embarquée internal/, go.sum, systemd, docs FR/EN). Chemin de module public : github.com/dbouzon/coord-public/coord-connect (forme tiret go get-able, précédent coord-lang-v0.7) ; tag `coord-connect-v0.6/v0.6.6`.
- coord-commun-v0.3/ : socle commun publié (v0.3.1) (dépendance locale de coord-connect via replace relatif, sans réseau). Chemin de module public : github.com/dbouzon/coord-public/coord-commun-v0.3 ; tag `coord-commun-v0.3/v0.3.1`.

### Mis à jour
- coord-lang/v0.7/ : documentation du module — README français, LICENSE (AGPL-3.0 + option commerciale, contact projet), CHANGELOG, liens croisés FR et EN.

### Qualification (VPS, Go 1.27.5)
- coord-commun v0.3 : go vet + tests OK. coord-connect v0.6 : go vet, go build, go test -race -count=1 OK (cmd/coord-connect, coordconnect).
- Provenance : synchronisation depuis le dépôt privé dbouzon/coord main 0c5ebd4 (réparation de fichiers corrompus, PR privée #161 fusionnée le 18/12/2026) ; chemins de module adaptés à la convention publique (forme tiret pour la résolution go get via proxy, arbitrage pilote du 18/12/2026).

Le dictionnaire filaire reste en v1.1, la TCC en v0.2, la spécification en v3.9 : la v1.2.1 désigne le moteur seul. Publication du module : [coord-rail/](coord-rail/), détails dans [le CHANGELOG du module](coord-rail/CHANGELOG.md).

- Reprise après rejet : le passage en `skipping` après un rejet `E_INTENTION` est restreint aux verbes reconnus de l'autre dictionnaire. Un rejet isolé n'absorbe plus la trame valide qui suit ; les en-têtes reconnus mais mal formés conservent leur traitement.
- Références collées : un token invalide en position de référence obligatoire (ANS/ADD/PATCH/VOTE, ex. `ANS #12abc`) est rejeté `E_REF` fail-closed, token consigné.
- Plafond filaire : commentaire `RAIL_MAX` corrigé — la spécification fixe `RAIL_MAX` à 5 710 octets.
- 5 nouveaux tests de régression ; batteries moteur (68) et filaire (23) au vert, vecteurs byte-exact inchangés.

## coord-rail-v1.2.1 — moteur COORD Rail (16/12/2026)

## COORD Lang — contrat d’appel et reprise v0.1 (16/12/2026)

- Publication des quatre schémas JSON de demande, état, résultat et erreur.
- Documentation du registre durable, de la corrélation et de la reprise après perte de réponse.
- Qualification locale des quatre schémas JSON 2020-12 et des tests Go coordlang/coordrail sous `-race` et `go vet`. Un timeout du test de descripteurs au premier passage a disparu au rejeu.
- Les sources Go et leurs tests sont disponibles dans `go/internal/coordlang/` et `go/internal/coordrail/`. Voir [la recette](docs/coord-lang/contrat-appel-v0.1.md).

## coordnet-v0.47 — capacité de service (16/12/2026)

- CNET v2 et TCC v0.2, HELLO sans repli vers v1, corrélation des reçus et reprise avec le même identifiant et la même empreinte.
- Limite de 32 connexions en phase HELLO et de 50 sessions servies par port de connecteur. La 51e session est fermée sans accord. Une ouverture en rafale peut rencontrer des refus transitoires.
- Sources Go et tests de référence dans `go/internal/coordrail`, avec les dépendances Coord Lang nécessaires. Recette et commandes dans [COORD Net v0.47](docs/coord-net-v0.47.md).

## coord-rail-v1.1.1 — correctif moteur COORD-RAIL (15/12/2026)

Validation PATCH séquentielle sur copie de travail (`work = list(target.body)`), empêchant de faire passer le check sur les corps d'origine quand un PATCH multi-opérateurs échoue ; ajout du test de régression `test_patch_validation_sequentielle`. Fusion `main` `cb0ce7c` → `347a16a` (verdict pilote : ACK). Suites de tests : moteur 59/59 (incluant régression), TCC 23/23, stress 7/7, batterie 5 axes 36/36. Reproduction indépendante (Grok, environnement propre) : 59/59 en 0,009 s, 23/23 en 0,003 s, aucun warning. Stress indépendant : [`docs/coord-rail/stress-independant/`](docs/coord-rail/stress-independant/) — 12 unittest verts, 600/600 rejets bit-flip, 1 accepté / 999 E_REPLAY. Documentation : [`docs/coord-rail/README.md`](docs/coord-rail/README.md), spécification v3.9 Intégrale (figée, SHA-256 `596f0582…`). Double licence : [`LICENSE`](LICENSE) (AGPL-3.0) + [`LICENSE-COMMERCIALE.md`](LICENSE-COMMERCIALE.md).

## coordnet-v0.45.5 — rail réseau COORD Net (13/12/2026)

Spécification figée : [`docs/coord-net-v0.45.5.md`](docs/coord-net-v0.45.5.md). Implémentation de référence : `go/internal/coordrail`.

- Rail TCP/IP des trames Coord Lang : la coordinatrice sert la carte sur le port fixe 49152, les connecteurs écoutent dans la plage 49153-49280 (tirage + bind), le client parle ensuite en direct au connecteur.
- HELLO vérifié par secret dérivé HMAC-SHA-256 ; numéro d'échange non réutilisable avant OK/KO ; réponses longues en PARTIAL puis OK (max 16 Mio) ; keepalive TCP ; loopback seul en v0.45.5.
- Recettes de conformité R1-R20 et stress P1-P9 : verdict 9/9 PASS ([`docs/coord-net-stress-p1-p9.md`](docs/coord-net-stress-p1-p9.md)) — 200 cartes, mutations concurrentes, 24 Mio exacts en parallèle, 150 HELLO invalides, saturation backlog, 30 itérations sans fuite de goroutines.
- Borne anti-déni-de-service : 32 connexions simultanées par port (créneau tenu toute la vie de la connexion), arbitrage pilote.

## clrc6-v1.0 — gel de COORD LANG CLRC/6 (12/12/2026)

Grammaire et schémas JSON figés, vérifiés par non-régression d'empreintes (test M1). Record du gel : [`docs/coord-lang/CLRC6-VERSION.md`](docs/coord-lang/CLRC6-VERSION.md).

- Publication du dossier de gel : `CLRC6-VERSION.md` + rapports P5-P8, octet-identiques à l'archive privée (PR #14).
- CI : toolchain Go 1.27.4 → 1.27.5, corrigeant 6 CVE de la bibliothèque standard détectées par govulncheck (GO-2026-7052/7051/7049/7039/7038/7037) (PR #13).
- Alignement canonique : en-têtes SPDX AGPL-3.0-only (8 fichiers), statut « v1.5 activée » consigné (l'identifiant `PROTOCOL_VERSION_V15` reste inchangé pour compatibilité avec les enregistrements réels), `save_record` v1.1 rendu réellement atomique (PR #12).
- Lot CLRC/6 complet (phases P1 à P9) : langage, moteur Go, vecteurs 72/72, schémas JSON 2020-12 + job CI, rapports de conformité (PR #9 à #11 et fusions de mission).
- Pages « limitations connues » ([`LIMITATIONS.md`](LIMITATIONS.md)) et matrice de conformité A2A ([`docs/CONFORMITE-A2A.md`](docs/CONFORMITE-A2A.md)).
- Corrections d'après la critique externe du 12/12/2026 : nettoyage de déchets JSON en fin de README, bilan de la batterie v1.5 aligné sur l'état activé, réserves du banc BPE explicitées (consigne historique réelle, qualité des réponses non mesurée), formules « premier logiciel » et « zéro paquet perdu » reformulées en termes vérifiables.
- README réécrit sans superlatif (avis externe) : structure objectif / problème / bénéfice attendu / business model / état / tests / reste à faire.

## Avant le dépôt public

- **v1.5 du moteur activée le 25/11/2026** (mission M-COORD-ACTIVATION-01) : batteries 53/53, vecteurs de conformité 25/25.
- v1.0 à v1.4 du moteur Python, moteur de référence Go, Coord Lang v0.7 (`go test -race`), rail A2A, connecteurs OpenAI/Mistral, voûte monétaire fail-closed : historique détaillé dans les rapports du dépôt (`docs/`, `pilot/`).
