# coord-deploy — guide de déploiement COORD (M-COORD-DEPLOY-01, spec v0.2, actualisé bare-local 03/12/2026)

Copyright 2026 Denis Bouzon — ORCID 0009-0007-8894-8902 — SPDX-License-Identifier: AGPL-3.0-only

**Source de référence : le bare local du VPS** (`/home/ubuntu/repos/coord.git`), jamais GitHub.
GitHub `dbouzon/coord` est un miroir de backup, poussé par `backup-vers-github.sh` (sens unique
VPS → GitHub, clé deploy). Le déploiement ne lit QUE le bare local : aucun réseau, aucun secret requis.

`coord-deploy.sh` est déployé sur le VPS en `/usr/local/bin/coord-deploy` (755 root).
Il met à jour https://coord.anhydra.fr en une commande, avec : pré-contrôles santé avant
toute écriture, verrou, seuils disque/RAM, backups horodatés, contrôles bloquants,
rollback automatique, journalisation en whitelist stricte, mise à jour de
release-actuelle.txt, rétention 5 + archive (aucune suppression automatique).

## Modes

| Commande | Effet |
|---|---|
| `sudo coord-deploy <sha8> --front <nom> [--notes "..."]` | bascule vers une release déjà déposée (binaire `/srv/coord/private/releases/<sha8>/coord-front`, front `fronts/<sha8>/<nom>/`) |
| `sudo coord-deploy --build <sha40> --front <nom>` | fetch depuis le bare local, `go vet`, `go test ./cmd/coord-front/`, build reproductible, puis bascule |
| `sudo coord-deploy --sante` | contrôles seuls (exit 0 sain, sinon `PRECONTROLE_ETAT_DEGRADE`) |
| `sudo coord-deploy --retention [--dry-run]` | archive au-delà des 5 dernières releases/fronts (jamais de suppression) |
| `sudo coord-deploy --rollback` | liste les blocs rollback disponibles |

## Codes d'erreur stables

`[CODE] message — remédiation` :

- `PRECONTROLE_ETAT_DEGRADE` : état courant non sain, déploiement refusé, décision pilote.
- `VERROU_OCCUPE` : déploiement en cours (`/run/coord-deploy.lock`).
- `DISQUE_INSUFFISANT` : libre < 1 Go (1,5 Go en mode build) ou RAM dispo < 700 Mo.
- `MANIFESTE_INVALIDE` : binaire/front/index manquant, ou unit réécrite incohérente.
- `BUILD_SHA_INTROUVABLE`, `BUILD_TEST_ECHEC`, `BUILD_OUTIL_ABSENT` : échec du mode --build.
- `SANTE_ECHEC_ROLLBACK` : contrôles post-bascule échoués ; rollback exécuté ; si l'état restauré n'est pas sain : urgence pilote.
- `JOURNAL_FUITE_POTENTIEL` : bloc de journal rejeté par le filtre anti-fuite.

## Sécurité

- Étape 0 : aucun déploiement si l'état en service est dégradé (le rollback automatique
  est donc toujours un retour vers un état vérifié sain).
- Aucun secret dans le script, les journaux ou `release-actuelle.txt` ; grep anti-fuite
  avant toute écriture de journal. Les empreintes sha256 sont journalisées, jamais les contenus.
- `set -euo pipefail` ; toutes les expansions sont quotées ; opérations limitées à
  `/srv/coord/private`, l'unit `coord-front.service` et `/run/coord-deploy.lock`.
- Aucun secret réseau : le fetch --build lit le bare local
  (`/home/ubuntu/repos/coord.git`). `state/` n'est jamais touché.
- Mise en service et fusions réservées au pilote (invariant I7).

## Fichiers

- Journal : `/srv/coord/private/recette/deploys.log` (whitelist : date, verdict, sha, front, durée, empreinte, détail court).
- `release-actuelle.txt` régénéré à chaque déploiement, précédent sauvegardé `.avant-<date>`.
- Backups unit/config : `coord-front.service.avant-<date>`, `gateway.json.avant-<date>`.
- Archive : `/srv/coord/private/archive/<date>/`.

## Prérequis du mode --build

1. Toolchain Go officielle linux/amd64 dans `/usr/local/go` (~500 Mo, décision pilote).
2. Accès en lecture au bare local `/home/ubuntu/repos/coord.git` (droits ubuntu).
