# Changelog

## 0.8.0 — 2026-12-28 (correctifs ticket de relecture, PR #280, audit #279)

- Journalisation du `request_id` avant l'envoi, persistée (`globalState` `coord.dernierAppel`) et restaurée au démarrage ; si la journalisation échoue, rien n'est envoyé (`src/mission/client.ts`, `src/extension.ts`).
- Toute erreur postérieure à l'envoi (JSON illisible, trame inattendue) devient une issue indéterminée résolue par `call.state.v1`, sans rejeu.
- `mission_id` repris depuis `call.state.v1` quand le succès est retrouvé après coupure (`ChargeEtatAppel.mission_id`).
- Un succès sans `missionId` n'efface plus la mission active (`src/mission/controller.ts`).
- `AppelNonConfirme` : avertissement « ne relancez pas » au lieu d'une erreur (`src/commands/openMission*.ts`).
- Description corrigée : « suivre son état » (package.json, README EN/FR).
- Tests : 5 nouveaux (`tests/coupure.test.ts`), 74 tests exécutés en node, tous PASS. Audit sécurité #279 : PASS (rapport #8149222754).

## 0.7.0 — 2026-12-28 (code source, #275)

- Nouvelle commande `coord.openMissionVscode` (« COORD : Ouvrir une mission VS Code ») : saisie des paramètres `tache` (obligatoire), `depot`, `branche`, `consigne` (optionnels), confirmation explicite, appel Lang `mission-vscode.open` avec `params.type = "mission-vscode"` (`src/commands/openMissionVscode.ts`, `src/mission/client.ts`, `src/mission/controller.ts`, `src/protocol/types.ts`, `src/protocol/validation.ts`).
- Validation stricte de la demande côté client (`validateOpenMissionVscodeRequest`) : champs inconnus refusés, aucune valeur par défaut silencieuse.
- Règle de coupure inchangée : aucun rejeu automatique, résolution par `call.state.v1` (`resoudreInconnu` réutilisé via `appeler`).
- Tests : validation, commande (déclenchement/annulation), interop natif avec serveur mock (58 tests au total).
- Recette : `npm ci` OK, `npx tsc -p ./` OK, `node out/tests/extension.test.js` → ALL TESTS PASS.

- Rejeu VPS rapporté sur #276/#277 avec le client TypeScript et le harnais Go. Au palier 50, 972/1000 appels réussis et 28 refus de connexion. Le plafond de sessions est de 50 par port. L’exécution métier Manager reste désactivée (503).

## 0.6.2 — 2026-12-24 (release `coord-vscode-v0.6.2`)

- Fusion de la PR #254 (issue #253, SHA `7812cfae1a4447735976428b5b6183926063ea38`, commit de fusion `f31e4c7415eca03e95d9f9c014ce68af72d2283f`).
- Artefact : `coord-vscode-0.6.2.vsix` (44 fichiers), SHA-256 `8770b862faeca79b2c8a4886d372d092ffee89459d50904f37731af4325ba88e` — qualification VPS distincte de celle de 0.6.1.
- Recette : `npm ci` OK, `npx tsc -p ./` OK, `node out/tests/extension.test.js` → ALL TESTS PASS (54 tests).


- Correctifs de session et de suivi (issue #253, contre-revue) :
  - **Secrets par identité** (`host/session.ts`) : un transfert de secret
    n'est proposé que si l'identité de destination n'a pas encore de secret ;
    la destination est revérifiée immédiatement avant l'écriture (changement
    de configuration pendant la confirmation modale inclus) ; le secret de la
    destination et ceux des autres identités sont toujours conservés.
  - **Appel indéterminé** (`mission/controller.ts`, `mission/state.ts`) : le
    dernier appel métier (`request_id` + paramètres conservés) et la dernière
    consultation `call.state.v1` sont suivis séparément — un refresh n'écrase
    plus l'appel métier. Aucun rejeu automatique ; le rejeu explicite reste
    désactivé tant que le contrat serveur ne garantit pas l'idempotence métier
    (Lang v0.6 r2) — la consultation de l'état est privilégiée et la limite
    affichée.
  - **Détail A0 en erreur** : isolé par mission (liste conservée, détail marqué
    indisponible) ; une panne de liste est distinguée d'une liste réellement
    vide. Détails au-delà des 20 préchargés chargés à la demande via A0
    (`coord.missionDetail`, palette + menu contextuel).
  - **Réglages serveur** : portée `application` déclarée dans `package.json` ;
    les valeurs workspace sont ignorées à la lecture même si des réglages
    anciens y existent.
  - **A0** : réponses plafonnées à 1 MiB, erreurs/aborts de flux remontés ;
    documentation FR/EN de la passerelle (port 8090, lecture seule, aucun
    credential applicatif côté extension, TLS + pinning hors loopback).
  - **Affichage** : l'indication de troncature est conservée même en présence
    de preuves.
  - **Métadonnées** : `repository` pointé vers le dépôt public
    (`dbouzon/coord-public`), en cohérence avec PROVENANCE.
  - Nouvelle commande `coord.consultState` : consultation explicite de
    l'état d'un appel via son véritable `request_id` (dernier appel métier
    par défaut, ou id passé en argument) — sans rejeu automatique.
  - Cache des détails : invalidé à chaque actualisation pour les missions
    hors des 20 préchargées (`assurerDetail(id, forcer)` pour un rechargement
    explicite) : aucun état périmé après plusieurs refresh.
  - Sécurité A0 : pinning d'empreinte TLS désormais exigé dès que TLS est
    utilisé (hors loopback), comme documenté — une empreinte vide est refusée.
  - Cache invalidé aussi en cas de panne de la liste A0 (aucun détail périmé).
  - 14 tests de régression déterministes (`tests/fix01.test.ts`).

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
