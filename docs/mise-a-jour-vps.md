# Mise à jour du VPS COORD — méthode automatique

Copyright 2026 Denis Bouzon — ORCID 0009-0007-8894-8902 — SPDX-License-Identifier: AGPL-3.0-only

Le site https://coord.anhydra.fr se met à jour **automatiquement** après chaque
fusion dans `main` **du VPS** : le pilote n'a aucune commande à exécuter.

## La chaîne de mise à jour

1. **Fusion dans `main` du repo de référence du VPS** (`~/repos/coord.git`,
   bare ; travail dans le worktree `~/work/coord`) — seule étape humaine
   (fusion réservée au pilote, souvent déléguée à l'assistant sur ordre écrit).
2. **`coord-veille.timer`** (systemd, toutes les 2 minutes) : compare le
   `main` du **bare local** à la release en service (`release-actuelle.txt`).
   Silence total si rien à faire. **Aucun accès réseau, aucune clé :**
   GitHub n'est plus lu par la chaîne de déploiement.
3. Si `main` a bougé : `coord-veille` déclenche **`coord-deploy --build <sha>`**,
   qui enchaîne tout seul :
   - fetch depuis le bare local, `go vet` + `go test ./cmd/coord-front/` (bloquants),
   - build reproductible CGO_ENABLED=0, sync du front,
   - bascule de l'unit `coord-front.service` (backups horodatés avant écriture),
   - contrôles santé bloquants (is-active, `/api/sante`, `/api/console/etat`, public),
   - **rollback automatique** si un contrôle échoue,
   - mise à jour de `release-actuelle.txt`, rétention 5 + archive
   (aucune suppression automatique).
4. Le site sert la nouvelle release ; le bandeau affiche la version et sa date
   via `GET /api/version` (lecture du `release-actuelle.txt`).

En pratique : site à jour **2 à 5 minutes** après la fusion, sans intervention.

## GitHub : backup manuel, jamais requis pour déployer

- Le repo `dbouzon/coord` (privé) est un **miroir de backup**, sens unique
  VPS → GitHub (`~/repos/backup-vers-github.sh`).
- Le push GitHub est **décision du pilote uniquement** ; il ne fait pas partie
  de la chaîne de déploiement et n'a jamais à être exécuté pour déployer.

## Pour le pilote

- Méthode : demander à l'assistant « fusionne et déploie ». La veille fait le
  reste ; l'assistant vérifie ensuite la santé (`coord-deploy --sante`) et la
  version servie.
- Déclenchement immédiat (sans attendre le timer) : `sudo coord-veille`
  sur le VPS.
- Codes d'erreur et opérations manuelles (rollback, rétention, build) : voir
  [`ops/README-deploy.md`](../ops/README-deploy.md).

## Garanties de sécurité (invariants conservés)

- Aucun secret dans le repo, les journaux ou `release-actuelle.txt`
  (grep anti-fuite avant écriture).
- Étape 0 : aucun déploiement si l'état en service est dégradé ; le rollback
  revient donc toujours vers un état vérifié sain.
- `state/` (données clients, sessions, clés) n'est jamais touché par un
  déploiement.
- Mise en service et fusions réservées au pilote (invariant I7).
