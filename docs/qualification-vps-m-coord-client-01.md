<!-- Copyright © 2026 Denis Bouzon — ORCID: https://orcid.org/0009-0007-8894-8902 — SPDX-License-Identifier: AGPL-3.0-only -->

# Qualification du déploiement VPS — gestion client (M-COORD-QUALIF-VPS-01, étape 3 de la spec v0.2, issue #9)

Pilote : Denis Bouzon. Exécutant : Mistral (Vibe). Critique/réception : OpenAI. Base de qualification : `main` incluant les PR #6 (`6dcf9d0a`) et #8 (`b76a1edd`). Cette procédure est exécutée PAR LE PILOTE sur le VPS de recette : aucun accès VPS depuis la mission.

## 1. Prérequis

- Binaire `coord-front` construit depuis `main` (`b76a1edd`+) : `cd go && go build -o coord-front ./cmd/coord-front/` (Go 1.27) puis dépôt sur le VPS ; ou build direct sur le VPS.
- Domaine public avec TLS en place (le cookie de session est `Secure` : sans TLS, la connexion ne fonctionne pas).
- `gateway.json` sur le VPS, chmod 600, hors dépôt, `secret_session` ≥ 16 caractères.
- Portée Google Cloud et OAuth App GitHub à jour ; redirect exacts : `https://<domaine>/api/auth/google/callback` et `https://<domaine>/api/auth/github/callback`.

## 2. Activation dans gateway.json (VPS de recette)

Sections à activer (aucune ne l'est par défaut : fail-closed) :

- `google` : `activer: true`, `client_id`, `client_secret`, `redirect` (si non déduit), `compte_nouveau` (compte COORD des nouveaux arrivants).
- `github` : `activer: true`, `client_id`, `client_secret`.
- `clients` (nouveau, M-COORD-CLIENT-01) : `activer: true`, `essai: true` (les nouveaux clients démarrent en essai 7 jours / 20 missions), tarifs strictement positifs en centimes par million de jetons (ex. de recette : entrée 30, sortie 60, requête 1) ; `fichier` par défaut `clients.db` à côté de `gateway.json` (créé au premier démarrage, permissions 0600).

Redémarrer `coord-front` : le démarrage échoue (fatal) si `clients.activer` est vrai sans tarifs — comportement attendu.

**Migration des personnes existantes (automatique, idempotente)** : au démarrage avec base active, les personnes déjà présentes dans `utilisateurs.json` reçoivent une ligne clients (statut `actif` : personne préexistante, pas un essai) ; leurs secrets (refresh Drive, tokens GitHub, partages chiffrés) et leur drapeau admin restent dans `utilisateurs.json`, qui **continue d'être écrit** à chaque modification (le JSON est le magasin des secrets, la base celui des données client). Après le premier démarrage qualifié, vérifier : ligne présente en console pour chaque personne existante, connexions Drive et GitHub des personnes existantes toujours fonctionnelles.

**Permissions de la base (V0, avant toute autre vérification)** : `stat -c '%a %U' clients.db` → `600` + propriétaire du service uniquement ; idem `gateway.json` et `utilisateurs.json`. Toute autre valeur : no-go immédiat.

## 3. Vérifications fonctionnelles (navigateur + curl, domaine public)

| # | Point | Critère |
|---|---|---|
| V1 | `GET /api/sante` | 200 `{"etat":"ok"}` |
| V2 | `GET /api/auth/google/etat` et `/api/auth/github/etat` | 200, actif (boutons Google/GitHub visibles sur la page de connexion) |
| V3 | Connexion Google réelle sur le domaine public | provisioning automatique, session posée, `/api/moi` renvoie solde, statut, missions |
| V4 | Connexion GitHub réelle (flux primaire `gh:`) | idem V3 ; `derniere_connexion` visible en console |
| V5 | Création d'une mission (POST /api/projets) en mode démo | 201 ; console admin : missions_creees incrémenté |
| V6 | Bornage d'essai : 21e mission | 409 ESSAI_MISSIONS_EPUISEES (ou essai expiré après 7 j) ; corps invalide ou doublon : aucune mission consommée |
| V7 | Suspension via console (`POST /api/console/clients/action`) puis POST /api/projets | 403 CLIENT_SUSPENDU |
| V8 | Solde après appels moteurs | console : solde_centimes > 0, plafond d'essai borné à 15 appels |
| V9 | `/api/console/clients` en non-admin | 403 (fail-closed console) |
| V10 | TLS et cookie de session | schéma `https` seul (redirection HTTP → TLS si prévue), et cookie `coord_session` avec `HttpOnly`, `Secure`, `SameSite=Strict` (devtools) ; sans TLS, la session ne peut pas fonctionner |

## 4. Recette de charge (spec §4.5 : 100 clients simulés, p95 < 50 ms, RSS gateway < 300 Mo)

Sur le VPS (binaire statique du harnais, aucun appel externe, 0 €) :

```
harnais-clients -base /tmp/recette/clients.db -clients 100
harnais-clients -base /tmp/recette/clients500.db -clients 500 -soldes 40   # recette majorée
```

Le harnais crée les clients, applique des soldes concurrents, mesure la latence p95 des lookups, vérifie le fail-closed de l'essai et imprime le verdict. Le RSS imprimé est celui du harnais (mêmes chemins SQLite que le gateway, sans la pile HTTP) ; le RSS du gateway se relève pendant la recette : `ps -o rss= -p $(pidof coord-front)` (Ko) pendant le trafic.

### Relevés du bac à sable de développement (29/11/2026, matériel ≠ VPS, valeurs indicatives)

| Profil | p95 lookup | RSS harnais | Verdict spec |
|---|---|---|---|
| 100 clients × 20 soldes | 46 µs | 11,7 Mo | p95 < 50 ms ✓, RSS < 300 Mo ✓ |
| 500 clients × 40 soldes (majoré) | 18 µs | 13,8 Mo | ✓ |

Les valeurs définitives sont relevées sur le VPS par le pilote et consignées dans le compte rendu de mission.

## 5. Go / No-go

Go si : V1-V9 conformes, p95 < 50 ms et RSS gateway < 300 Mo sur le VPS, fail-closed essai vérifié, aucun secret dans les fichiers inspectés. No-go sinon : consigner l'écart, corriger en mission dédiée avant ouverture.

## 6. Rollback

`clients.activer` à `false` dans `gateway.json` et redémarrage : repli immédiat sur la persistance JSON (`utilisateurs.json` inchangée pendant la période SQLite : la base n'a jamais écrasé le JSON). Les données clients restent dans `clients.db` (réactivables à froid).
