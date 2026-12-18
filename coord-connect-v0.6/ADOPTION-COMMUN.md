# Adoption coord-commun v0.3 par coord-connect v0.6 — rapport J4/T5

Mission M-COORD-COMMUN-01 (issue #146), jalon J4, lot T5 « adoption ».
Arbitrages applicables : A2 (petites bibliothèques versionnées,
adaptateurs locaux), B2 (contrat de reprise commun, stockages propres),
D2 (Connect d'abord). Spécification : SPEC-COORD-COMMUN-01 v0.2 §4 T5,
critères R1-R10 §5.

## Décisions d'adoption

| Mécanisme | Avant (v0.6.3) | Après (v0.6.4) | Preuve de similitude |
| --- | --- | --- | --- |
| Verrou d'instance (POSIX) | `coordconnect/verrou.go` (flock EX\|NB local) | délégation à `coordcommun.AcquerirVerrou` | MATRICE-FRONTIERES v0.2 §4 : noyau prouvé identique |
| Validation d'adresse API | `ValiderAdresseAPI` local | délégation à `coordcommun.ValiderAdresseLoopback` (extrait de cette fonction en T4) | extraction fondée, sémantique identique |
| Comparaison de jeton (déporté) | `subtle.ConstantTimeCompare` local | `coordcommun.JetonValide` (durcissement : jeton vide refuse TOUT) | extraction T4 |
| Contrat de reprise | journal d'appels spécifique | `AdaptateurReprise` : le journal d'appels EXPOSE `coordcommun.Reprise` sans changement de stockage | alignement T3 (états identiques RESERVE/EMIS/RESOLU/ECHEC/INCERTAIN) |

Conservés propres au module (B2) : le journal d'appels JSONL (schéma
`entreeAppel`, aucune migration automatique des journaux existants),
l'admission/décodage Lang, la façade MCP. Le provisionnement du démon
(candidat `coordcommun.ProvisionnerPlan`) est reporté à une adoption
ultérieure : aucun bénéfice démontré à déplacer le code du CLI dans ce
lot, décision pilote requise avant bascule.

## Correctif socle découvert par l'adoption : coord-commun v0.3.1

Le chemin de module `github.com/dbouzon/coord/coord-commun/v0.3` est un
suffixe de version ILLÉGAL pour une dépendance Go (seuls les suffixes
/v2 et suivants sont admis ; une série pré-v1 s'importe sans suffixe).
Standalone, le module compilait ; en tant que dépendance, `go vet` le
rejette (`malformed module path`). Correctif v0.3.1 (sans changement de
code) : `module github.com/dbouzon/coord/coord-commun`. Le répertoire
`coord-commun/v0.3` reste le domicile de la série 0.3 ; les imports
deviennent `github.com/dbouzon/coord/coord-commun/coordcommun`. La
résolution de dépendance est locale au monorepo
(`replace github.com/dbouzon/coord/coord-commun =>
../../coord-commun/v0.3`), sans réseau.

## Compatibilité et retour arrière (R1, R7)

- Suites existantes rejouées SANS modification : 30/30 PASS
  `go test -race -count=1 ./...` (v0.6.3 inchangées) + 6 tests
  d'adoption R-ADO-1..6 = 36/36 PASS. `go vet` 0 signalement, gofmt
  propre. Aucun test sauté (Linux, VPS ; registre des sauts : 0).
- Stockage inchangé : un journal écrit par la v0.6.3 est lu par la
  v0.6.4 et réciproquement (preuve R7 exécutée dans les deux sens :
  écrire AVANT → lire APRÈS : PASS ; écrire APRÈS → lire AVANT :
  PASS). Le retour arrière = restitution de la version précédente
  (aucune donnée à migrer, aucune clé non résolue perdue).

## Mesures avant/après (R8, R9)

Environnement : VPS coord.anhydra.fr, Ubuntu 24.04, 1,9 Go RAM,
Go 1.27.5. Avant = commit `80ca49d` (v0.6.3 durcie), après = adoption
(même arbre + coord-commun v0.3.1). Harnais identique des deux côtés
(fichier de mesure `mesure_banc_test.go`, tag `mesure`, jamais livré),
exécutions alternées AVANT/APRÈS pour neutraliser la dérive de charge.

### Démarrage (proxy : `OuvrirSession`+`Fermer`, 30 essais, médiane par exécution)

| Exécution | Avant (ms) | Après (ms) |
| --- | --- | --- |
| 1 | 8,508 | 8,392 |
| 2 | 9,040 | 7,667 |
| 3 | 8,194 | 8,408 |
| 4 | 8,173 | 8,419 |
| Médiane groupée | ≈ 8,35 | ≈ 8,40 |

Écart : **+0,6 %** (seuil : +20 % ou +200 ms) — conforme.

### Latence p95 — GET /etat sur le banc façade réel (300 requêtes par exécution)

| Exécution | Avant p95 (ms) | Après p95 (ms) |
| --- | --- | --- |
| 1 | 0,153 | 0,133 |
| 2 | 0,177 | 0,169 |
| 3 | 0,156 | 0,117 |
| 4 | 0,214 | 0,161 |
| 5 | 0,148 | 0,132 |
| 6 | 0,128 | 0,124 |
| Médiane groupée | ≈ 0,155 | ≈ 0,133 |

Écart p95 : **−14 %** (seuil : +10 %) — conforme (bruit de charge du VPS
dominé par l'alternance ; p50 groupés 0,073 → 0,070 ms).

### Mémoire (VmHWM du binaire de test après mesures)

Avant : 17 912 kio ; après : 18 276 kio. Écart : **+2,0 % / +364 kio**
(seuils : +15 % ou +32 Mio) — conforme.

### Batteries (wall clock, `go test -count=1 ./...`, cache chaud)

Avant : 3,725 s / 3,842 s ; après : 3,749 s. Écart : **±1 %**
(seuil : +25 %) — conforme. `-race` après : 5,792 s, 36/36 PASS.

## Commandes de recette

```sh
cd coord-connect/v0.6
go vet ./... && gofmt -l coordconnect/
go test -race -count=1 ./...
cd ../coord-commun/v0.3
go test -race -count=1 ./...
```

## Décision

Les quatre seuils sont respectés ; aucune bascule n'est déclenchée
automatiquement. Fusion et activation relèvent du pilote (D3) après
réception indépendante ancrée au SHA (R10).

## Deuxième adoption (v0.6.5) — provisionnement du CLI (17/12/2026)

Suite de M-COORD-COMMUN-01, ordre du pilote « 1,2,3,4 ok » (point 2b) :
`cmd/coord-connect provision` adopte le provisionnement déclaratif du
socle (candidat reporté en J4, décision pilote reçue).

| Mécanisme | Avant (v0.6.4, local) | Après (v0.6.5, délégation) |
| --- | --- | --- |
| Nom d'application | contrôle `filepath.Base` ad hoc | `coordcommun.NomInstanceValide` (injectif : séparateur, `.`, `..`, vide refusés) |
| Jeton client | `crypto/rand` + `hex` locaux (32 octets) | `coordcommun.GenererJeton(32)` (hex, 16 octets minimum) |
| Layout (répertoires 0700, fichiers 0600, aucun écrasement) | code du CLI | `coordcommun.ProvisionnerPlan` (chmod forcé, umask ignorée ; le plan ENTIER est refusé si un fichier cible existe, lien symbolique compris) |

Nuances documentées : le plan peut écrire un fichier avant de refuser
l'ensemble (ordre de parcours non déterminé) — aucun écrasement jamais ;
la génération du jeton précède désormais la vérification d'existence
(génération pure, sans effet de bord). Permissions légèrement durcies :
chmod 0700 forcé sur les répertoires (l'ancien code ne forçait pas).

### Validation (VPS, Go 1.27.5, worktree, branche coord-connect-adopt)

- `go vet ./...` 0 signalement, `gofmt -l` vide.
- `go test -race -count=1 ./...` : 39/39 PASS — coordconnect 36/36
  (inchangées) + recette d'adoption R-PROV-1..R-PROV-3 dans
  `cmd/coord-connect/main_test.go` : nominal (config 0600, jeton 0600
  hexadécimal 32 octets, dossier journal 0700, configuration déclarative
  complète), double provision refusé sans écrasement, nom injectif.
- Registre des sauts : aucun.
- Mesures batteries alternées (seuil +25 %) : paquet coordconnect
  3,86 s (avant) → 3,76 s (après), −2,6 % ; wall `./...` 5,56 → 5,90 s
  (+6 %, incluant la compilation et l'exécution du NOUVEAU paquet de
  recette cmd ; à périmètre constant : −2,6 %). Conforme.

### Décision

Aucune bascule automatique. Fusion et activation relèvent du pilote
après réception indépendante ancrée au SHA.
