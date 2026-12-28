# COORD pour VS Code (coord-vscode)

Extension VS Code autonome permettant d'ouvrir une mission sur un serveur
COORD, de retrouver une mission et de suivre les échanges des IA depuis
VS Code. COORD reste responsable de la coordination, des droits, des états,
des décisions et de la persistance. MCP reste facultatif.

## Version 0.7.0

La commande « COORD : Ouvrir une mission VS Code » (`coord.openMissionVscode`) transmet `mission-vscode.open` via CNET/TCC et Coord Lang. La tâche est obligatoire ; dépôt, branche et consigne sont facultatifs. Une confirmation précède l’envoi. Coord Rail reste côté serveur.

La matrice est disponible dans Manager en brouillon. Son exécution métier reste désactivée et renvoie `503 EXECUTION_NON_CONFIGUREE`. Le rejeu VPS a qualifié le client TypeScript avec le harnais Go. Au palier 50, 972/1000 appels ont réussi et 28 connexions ont été refusées. Voir le [rapport de strike](https://github.com/dbouzon/coord/pull/276#issuecomment-8147580631).

## État

Les lots P0 à P5 de M-COORD-VSCODE-01 (#246) sont implémentés et reçus
conformes : dépendances verrouillées, transport natif CNET v2 / TCC v0.2 /
Lang v0.6 sur TLS, vue passerelle A0 en lecture seule, commandes
ouverture/reprise/actualisation, webview facultative de détail en lecture
seule, délais bornés et stockage des secrets par identité de serveur. P6
empaquette le VSIX ; P7 a qualifié l'artefact 0.6.0 sur le VPS. La version
0.6.1 corrige le provisionnement du secret et l'identité serveur.

## Organisation

- `src/protocol/` — types, codec et validation, indépendants de VS Code
- `src/transport/` — connexion TCP/TLS et cycle réseau (`node:net`, `node:tls`)
- `src/mission/` — client Mission, contrôleur et état affiché
- `src/views/` — arbre de la barre d'activité et barre d'état
- `src/commands/` — commandes d'ouverture, reprise et actualisation
- `src/host/` — configuration, secrets et cycle de vie
- `tests/` — tests unitaires, `demo/` — scénario avec serveur simulé

## Compilation

```sh
npm install
npm run compile
node out/tests/extension.test.js
npm run package
```

Nécessite un hôte compatible VS Code (Node.js embarqué de VS Code). Aucune
installation Python, Go, SQLite ni serveur local permanent n'est requise sur
le poste du développeur.

## Commandes

- « COORD: Open mission » (`coord.openMission`)
- « COORD: Resume mission » (`coord.resumeMission`)
- « COORD: Refresh » (`coord.refresh`)
- « COORD: Mission detail » (`coord.missionDetail`, palette de commandes et
  menu contextuel des nœuds mission)
- « COORD: Définir le secret serveur » (`coord.setSecret`, provisionne le
  jeton pour l'identité serveur courante ; la clé d'identité couvre adresse,
  les deux ports, nom TLS et empreinte)

## Configuration

Tous les réglages vivent sous `COORD` et sont lus uniquement dans la portée
utilisateur ; les surcharges workspace des réglages sensibles sont ignorées.

| Réglage | Défaut | Rôle |
| --- | --- | --- |
| `coord.server.address` | `127.0.0.1` | Hôte ou IP du serveur COORD (portée utilisateur uniquement) |
| `coord.server.port` | `7700` | Port TCP du serveur COORD (découverte native CNET) |
| `coord.server.gatewayPort` | `8090` | Port de la passerelle A0 (lecture seule) sur le même hôte (portée utilisateur uniquement) |
| `coord.server.tlsName` | `""` | Nom d'hôte TLS attendu hors loopback |
| `coord.server.trustFingerprint` | `""` | Empreinte SHA-256 de confiance du certificat serveur |

Le secret de connexion est provisionné via `coord.setSecret` et stocké dans
le SecretStorage de VS Code sous une clé dérivée de l'identité complète du
serveur (`sha256(adresse|port|portA0|nomTLS|empreinte)`) ; une confirmation
modale est affichée avant tout transfert lors d'un changement d'identité.

## Limites

- Le TCP en clair est refusé hors loopback ; TLS avec nom de serveur est
  exigé.
- La passerelle A0 est strictement en lecture seule ; les écritures Mission
  passent exclusivement par le transport natif CNET/TCC/Lang.
- Une coupure avant ou après le reçu d'admission est signalée
  `UNKNOWN`/`indetermine` avec le `requestId` et les paramètres d'origine
  conservés et affichés. Aucun renvoi automatique ; le rejeu explicite reste
  désactivé tant que le contrat serveur ne garantit pas l'idempotence métier
  (Lang v0.6 clause r2 ne garantit que l'identité id/empreinte/payload) :
  la consultation de l'état (`coord.lang.call.state.v1`) est privilégiée.
- Le dernier appel métier et la dernière consultation d'état sont suivis
  séparément ; un refresh n'écrase jamais l'appel métier.
- On changement d'identité, un transfert de secret n'est proposé que si
  l'identité de destination n'a pas encore de secret ; la destination est
  revérifiée immédiatement avant l'écriture et son secret est toujours
  conservé, comme ceux des autres identités.
- Les détails au-delà des 20 premières missions sont chargés à la demande via
  A0 (`coord.missionDetail`, palette et menu contextuel) ; un détail en échec
  est isolé par mission et signalé indisponible sans perdre la liste ; une
  panne de liste est distinguée d'une liste réellement vide.
- L'indication de troncature est conservée même en présence de preuves.
- Les réglages serveur sont de portée `application` ; les surcharges
  workspace sont ignorées à la lecture même si d'anciens réglages y existent.
- Passerelle A0 : HTTP(S) strictement en lecture seule sur
  `coord.server.gatewayPort` (défaut 8090, même hôte). L'extension n'envoie
  aucun credential applicatif ; hors loopback, TLS avec nom de serveur est
  exigé **et le pinning d'empreinte est obligatoire** (une empreinte vide est
  refusée par le client A0). Les réponses sont plafonnées à 1 MiB et
  les erreurs/aborts de flux sont remontés.
- `coord.consultState` consulte explicitement l'état d'un appel via son
  véritable `request_id` (dernier appel métier par défaut) — sans rejeu.
- La webview de détail est en lecture seule : scripts désactivés, CSP
  `default-src 'none'`, HTML échappé.
- vsce ne produit pas de fichiers VSIX bit à bit identiques d'une build à
  l'autre (horodatages des entrées zip) ; l'empreinte SHA-256 publiée
  identifie l'artefact exact construit une fois et qualifié sur le VPS (P7).

## VSIX

```sh
npm run package        # vsce package -> coord-vscode-0.6.1.vsix
sha256sum coord-vscode-0.6.1.vsix
code --install-extension coord-vscode-0.6.1.vsix
```

L'empreinte SHA-256 du VSIX 0.6.1 qualifié est
`dffe504e395cbf2600133c7c9298032f2c2673fe39b84ee11504e4d3e3badeed`
(voir PR #249 et issue #246). Le rapport de qualification VPS de `main` après la fusion `92144cb`
indique une compilation réussie et 40 tests réussis. Une reconstruction depuis
`main` a donné 43 fichiers sur 43 identiques octet par octet au VSIX qualifié ;
le SHA du ZIP diffère en raison des horodatages. Cette comparaison précède
les corrections documentaires décrites dans le changelog.

Pour rejouer les contrôles CI après installation des dépendances :

```sh
npx tsc -p ./
node out/tests/extension.test.js
```

La sortie attendue contient `ALL TESTS PASS`. La saisie interactive du secret
reste à vérifier par le pilote dans l'éditeur réel, la qualification ayant été
réalisée en mode headless.

## Licence

AGPL-3.0-only pour les œuvres COORD (`LICENSE`), avec l'option commerciale
décrite dans `LICENSE-COMMERCIALE.md`.
