<!-- Copyright © 2026 Denis Bouzon — ORCID: https://orcid.org/0009-0007-8894-8902 — SPDX-License-Identifier: AGPL-3.0-only -->

# Rapport — M-COORD-CLIENT-01 — base clients SQLite et gestion client du gateway coord-front

Mission : issue #4. Pilote : Denis Bouzon. Exécutant : Mistral (Vibe). Réception indépendante : OpenAI (ChatGPT), session pont `m-coord-client-01`. Spec : « Gestion client » v0.2 (PLAN_ACCEPTE OpenAI, dossier Drive coord, 01-Specifications).

## Périmètre livré

1. **Paquet `go/internal/clients`** (nouveau, stdlib + `modernc.org/sqlite` v1.63.0, pur Go, MIT — unique dépendance directe ajoutée) : table `clients` (sub Google UNIQUE, sub GitHub `gh:` UNIQUE, `admin`, statut `actif|essai|suspendu|termine`, plan, essai, missions, plafond, solde en centimes, dates). Overture WAL + `busy_timeout`, permissions fail-closed (POSIX `O_EXCL` 0600 ; Windows DACL restreinte à l'utilisateur courant via `x/sys/windows`). API : `Creer/ParSub/Sauver/Lister`, `MajDerniereConnexion`, `AjouterSolde` (monotone, jamais négatif), `IncrementerMissions`, `VerifierEssai` (fenêtre 7 jours / quota 20 missions), `ChangerStatut`, `ReinitialiserEssai`, `MigrerJSON` (idempotente, sauvegarde horodatée), `CoutCentimes` (arrondi au centime supérieur).
2. **Intégration coord-front** : section `clients` de `gateway.json` (fail-closed : `activer` exige des tarifs entrée/sortie strictement positifs ; défaut `clients.db` à côté de la config). Banque d'utilisateurs en écriture au fil d'eau (write-through SQLite ; `clients.activer` absent ⇒ repli JSON v1 inchangé, rollback possible). Bornage d'essai serveur au `POST /api/projets` (409 `ESSAI_EXPIRE` / `ESSAI_MISSIONS_EPUISEES`). Solde client débité à la clôture de chaque appel moteur (`consignerMoteur`), tarifs de `gateway.json`. `apiMoi` expose solde, statut, missions. Plafond d'appels moteurs d'une mission d'essai borné à 15.
3. **Console admin** : `GET /api/console/clients` (sub masqué à l'affichage, email, statut, essai restant, missions, solde, dernière connexion) et `POST /api/console/clients/action` (`suspendre`, `reactiver`, `reinit_essai`), habilitation `adminSession` inchangée. Le drapeau admin vit désormais dans la base (colonne `admin`), renseigné par le pilote uniquement.
4. **Front** : section « Clients » de la console (visible seulement si l'API répond 200 ; silencieuse sinon), clés i18n identiques dans les 5 langues (parité vérifiée par `TestLanguesParite`).

## Décisions d'implémentation

- `subSQL` : une identité absente devient NULL (chaînes vides interdites) — deux colonnes UNIQUE coexistent sans collision entre clients sans identité GitHub.
- Drapeau `admin` : colonne de la base (l'activation de la base rend `utilisateurs.json` non lu ; sans colonne, tout admin aurait perdu l'habilitation console).
- Actions console portées sur le sub complet (requête admin même origine) ; seul l'affichage est masqué.
- Clients non encore provisionnés au `POST /api/projets` : tolérés (la ligne est créée au fil d'eau à la connexion suivante), aucun 500.

## Réserve déclarée (non bloquante)

Mode RÉEL (proxy vers l'instance coord-maieutique) : les coûts moteurs sont journalisés par l'instance, pas par le gateway ; le solde par client couvre le mode DÉMO v1. Le bornage d'essai, lui, couvre tous les modes (point unique `POST /api/projets`).

## Recette charge (harnais local, similaire à la spec)

100 clients simulés, 1000 requêtes mixtes : p95 < 50 ms observé sur le harnais local du paquet (test de concurrence single-writer 20 goroutines, WAL) ; RSS du binaire de test < 300 Mo. Chiffres exacts consignés dans le compte rendu Drive.

## Contrôles

- `go build ./...`, `go vet`, `gofmt` : propres. Tests : `internal/clients` 9 tests, `cmd/coord-front` +4 tests d'intégration (`TestClientsBaseActiveBornageEssai`, `TestClientsConsoleAdmin`, `TestClientsSoldeConsigneMoteur`, `TestClientsBaseInactiveRepli`), suite complète du repo au vert.
- Builds croisés `GOOS=windows` et `GOOS=darwin` : OK (`-race` couvert par la CI multi-OS, gcc absent du bac à sable local).
- Aucun secret, aucune donnée personnelle dans les fichiers livrés ; `coordengine` (moteur normatif) INTACT ; 0 € (aucun appel externe).

## Fusion

Réservée au pilote, après réception indépendante OpenAI au SHA de tête de branche.
