# Changelog

## Documentation après 0.6.1

- README FR/EN : rapport de qualification VPS de `main`, 40 tests réussis,
  comparaison des 43 fichiers du VSIX et commandes de rejeu CI.
- Correction du nom du VSIX dans les exemples d'installation.
- Option commerciale précisée pour le module `coord-vscode`.

## 0.6.1 — 2026-12-24

- Correction d'intégration (verdict PR #249) :
  - nouvelle commande `coord.setSecret` : provisionnement du jeton pour
    l'identité serveur courante (saisie masquée, validation 32 octets) ;
  - le port configuré `coord.server.port` est désormais utilisé pour la
    découverte CNET (au lieu d'un port fixe 49152) ;
  - la clé d'identité serveur inclut les ports (`port`, `gatewayPort`) en
    plus d'adresse/nom TLS/empreinte : un changement de port déclenche la
    confirmation de transfert. Test `testServerIdentityKeyIncludesPorts`.

## 0.6.0 — 2026-12-24

- P6 empaquetage : icône PNG 128×128 (`media/icon.png`), version 0.6.0,
  métadonnées (`repository`, `keywords`), build VSIX via `vsce package`
  (42 fichiers, ~55 Ko).
- Empreinte SHA-256 du VSIX construit publiée (artefact exact qualifié au
  jalon P7 sur le VPS) ; les builds vsce ne sont pas bit à bit
  reproductibles (horodatages zip), documenté dans les README.
- Documentation FR/EN : commandes, configuration (portée utilisateur
  uniquement), limites et procédure de construction/installation du VSIX.

## 0.5.0 — 2026-12-24

- P5 webview facultative « Détail de la mission » : projection read-only de
  l'état (A0), `enableScripts: false`, `localResourceRoots: []`, CSP
  `default-src 'none'`, HTML entièrement échappé, aucun réseau ni initiative
  Mission depuis la webview. Commande `coord.missionDetail` (palette + menu
  contextuel des missions).

## 0.4.0 — 2026-12-24

- P4 fiabilité/sécurité : délais bornés de négociation (10 s) et de lecture (30 s,
  paramètres `delaiNegociationMs`/`delaiLectureMs`), aucun `error` non écouté ;
  pagination A0 avec plafond signalé « historique incomplet » (jamais fabriqué),
  curseur répété refusé ; tests négatifs (serveur muet, négociation TLS bloquée,
  trame à SOURCE_ID invalide, troncature, curseur en boucle).

## 0.3.0 — 2026-12-24

- P3 ouverture de mission native : DEMANDE (0x03) + `coord.lang.call.v1`
  (`operation: "mission.open"`), reçu d'admission corrélé puis trame
  CONTRIBUTION/ECHEC corrélée ; opcodes vérifiés avant interprétation.
- Résolution des résultats inconnus : requestId conservé, `UNKNOWN`/
  `indetermine` si coupure avant/après le reçu ou si la consultation
  `call.state.v1` échoue ; aucun renvoi automatique ; rejeu idempotent
  (même request_id + mêmes params) uniquement, `REQUEST_CONFLICT` sinon.
- Preuve d'interop vs serveur Go de référence (`go/cmd/harnais-vscode-interop`).

## 0.2.0 — 2026-12-24

- P2 consultation native CNET v2 / TCC v0.2 / Lang v0.6 (INFO +
  `call.state.v1`), mode brut anti-coalescence, session_id serveur.
- Rechargement config/jeton à chaque refresh ; jeton strictement lié au
  snapshot de configuration de connexion (`getSecretFor`).
- Passerelle A0 en lecture seule : missions paginées + détails dans l'arbre.

## 0.1.0 — 2026-12-23

- P1 skeleton: TypeScript structure under `interfaces/coord-vscode/`
- Activity bar container, mission tree view, status bar and commands
- Protocol layer (types, frame codec, validation) independent of VS Code
- TCP/TLS transport skeleton (`node:net`, `node:tls`)
- Host layer: configuration, secret storage, lifecycle
- Pinned dev dependencies; FR/EN READMEs; AGPL-3.0-only + commercial option
