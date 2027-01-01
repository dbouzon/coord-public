# Changelog

## 0.4.2 — compteur par serveur

- Sélection des serveurs mémorisés et compteurs entrants/sortants du serveur actif.
- Budget serveur distinct du budget de mission ; réponses périmées ignorées.
- Permissions inchangées.

## 0.4.1 — reprise de livraison

- États de livraison et identifiants séparés, journal local borné.
- Exclusion entre onglets, suivi des téléchargements et accusé conservé avant envoi.
- Reprises réseau bornées, Retry-After respecté, aucun nouveau lancement LLM pour réparer une livraison.
- Permissions Firefox inchangées.

## 0.4.0 — candidate

- Validation structurelle séparée des manifestes documentaire et Mission A v2.
- Transport des messages et règles de chemins locaux isolés.
- Livraison v2 bloquée si le manifeste est invalide ou concerne une autre instance.
- Packaging reproductible et permissions Firefox inchangées.

## 0.3.1 — archive et session v2

- Inclut `livraison.js` dans le ZIP et refuse une archive dont un script HTML ou background manque.
- Ajoute des tests de construction et de session du jeton v2.
- Conserve le jeton v2 dans la session Firefox, lié à son origine, et supprime l’ancienne copie locale.
- Actualise les guides français et anglais pour distinguer la lecture v1 et la livraison v2.
- Recette Firefox réelle et signature AMO à qualifier séparément.

## 0.2.1 — correctifs suivi des téléchargements et consentement (issue #256)

- `downloads.download()` rejeté : distinction ANNULE (annulation explicite) vs ERREUR (rejet technique, fail-closed) via `CoordDocs.downloadRejectionState` — la regex est dépendante de la langue Firefox (hors anglais, une annulation est classée ERREUR, sûr).
- Delta `onChanged` avec `interrupted` sans détail d'erreur : relecture de l'état complet via `downloads.search()` (`CoordDocs.inspectDownload`).
- Changement de `extraitpiece`, `producteur` ou saisie `extraittexte` : consentement décoché, saisie conservée (`resetConsent`).
- Tests : 34/34 (`node --test tests/*.test.js`, +3 scénarios correctifs-021).

## 0.2.0 — proposition

- Réseau déplacé dans l'arrière-plan : seul `background.js` contacte le serveur COORD, `client.js` passe par messages internes.
- Bouton GitHub (lot 1a, spec v0.4) : permission `https://github.com/*` à la demande, content script enregistré/retiré avec la permission, validation stricte de l'expéditeur et de l'URL.
- Mission documentaire mode A (issue #250) : manifeste `coord-manifest.json` schema 0.4 avec JSON Schema 2020-12 versionné (`schemas/coord-manifest.schema.json`), pièces avec SHA-256 incrémental en Web Worker, extraits avec `extrait_sha256` vérifié sur les octets UTF-8 exacts et consentement explicite, relecture et recalcul SHA-256 des sources avant tout export, effacement et restauration par mission, stockage local namespacé, export du livrable avec nom horodaté UTC et `conflictAction: "uniquify"`.
- `apiPath()` restreint aux routes COORD (`/api/client/v1/…`, `/.well-known/coord.json`), traversées décodées refusées.
- Nouveaux modules : `github-content.js`, `documents.js`, `hash-worker.js` ; tests étendus incl. recette mode A simulée (9 scénarios).

## 0.1.1 — proposition

- Rafraîchissement du budget toutes les cinq secondes pendant le suivi visible et à la reprise.
- Connexions limitées à 127.0.0.1. Aucune authentification distante.

## 0.1.0 — prototype

- Extension Firefox en lecture seule sur le contrat client v1.
- Missions, budget, compteurs entrants/sortants et flux avec curseur.
- Permissions d’origine à la demande et suivi suspendu quand la vue est masquée.

