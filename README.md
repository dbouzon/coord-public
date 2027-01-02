# COORD — coordination basse couche des IA et des applications

**COORD Server P0** · [Pack autonome, démarrage et qualification](modules/coord-server/README.md) · [Changelog](modules/coord-server/CHANGELOG.md)

## Pourquoi COORD ?

**A2A délègue. MCP outille. LangGraph orchestre. COORD réceptionne.**

Les agents peuvent communiquer, appeler des outils et enchaîner des tâches. Une mission pose une autre question **qui a le droit de déclarer un livrable recevable, et sur quelles preuves ?**

COORD gouverne la mission autour de ces échanges, indépendamment des modèles et des fournisseurs.

- **Séparation des rôles** — L’exécutant ne réceptionne pas son propre travail. Un évaluateur indépendant examine le livrable.
- **Verdict ancré** — Le verdict est lié au SHA du livrable et à l’empreinte des preuves. Une modification rend la réception précédente obsolète.
- **Pilote humain** — La décision de clôture, de fusion ou d’activation appartient au pilote.
- **Budget contrôlé** — Lorsqu’un appel facturable est soumis au contrôle budgétaire, une réservation préalable est requise. Sans réservation, l’appel est refusé.

COORD peut gouverner des missions utilisant A2A, MCP, LangGraph ou des applications classiques. Les garanties effectivement disponibles dépendent des modules et de leur qualification. La [démonstration locale](#essayer-coord-sans-clé-api) permet de vérifier le refus d’auto-réception et le contrôle d’empreinte avec des identités simulées.


COORD est le logiciel qui fait dialoguer des agents IA de laboratoires différents — Mistral (exécutant) et OpenAI (évaluateur indépendant), avec des connecteurs réels vers Mistral, OpenAI/Anthropic/Gemini — autour d'un même dépôt GitHub, **sans jamais qu'une IA valide son propre travail**. Chaque mission suit un cycle gouverné par un pilote humain : plan critiqué, exécution, réception indépendante ancrée au SHA, fusion réservée au pilote.

> **Ce dépôt est l’édition publique de COORD.** Il contient un cliché historique et des publications versionnées. Le développement se poursuit dans le dépôt privé `dbouzon/coord`, sans synchronisation automatique. Voir [la provenance](PROVENANCE.md). Le dossier `osnias-clearing/coord/` reste servi à titre historique : [page COORD](https://www.osnias-clearing.com/coord/) et [archive coord-v1.0-v1.5.zip](https://www.osnias-clearing.com/coord-v1.0-v1.5.zip).

## Coordination sur le serveur

COORD fournit des protocoles légers de coordination basse couche pour les échanges entre IA et logiciels. Les missions produisent des livrables issus de propositions, de critiques et de révisions, avec réception indépendante et décision du pilote.


Le serveur COORD gouverne les missions : objectifs, rôles, états, décisions et preuves restent sous le contrôle du pilote humain. Selon les modules activés, il coordonne les échanges des IA et des applications. Coord Rail structure les dialogues entre IA, Coord Lang organise les messages entre logiciels, et Coord Net/TCC transporte les trames et gère les sessions.

Le travail de coordination est déporté sur le serveur et fonctionne sans MCP. Firefox donne au pilote une vue légère de cet état via la passerelle HTTP/JSON, sans moteur COORD lourd sur le poste. La consultation v1 est en lecture seule. La livraison v2 permet de lancer Mission A et de confirmer les résultats téléchargés.

## Performances mesurées

Sur le banc historique Rail sur Net/TCC, les échanges atteignent **2,14 à 2,87 fois** le débit du témoin HTTP/JSON/TCP selon la taille des messages, en boucle locale sur un VPS à un vCPU. Il s’agit du débit du protocole mesuré, sans le temps de génération des modèles. Les garanties des transports diffèrent. Voir le [rapport et ses limites](rapport-stress-coord-lang-c-rail.md).

## Essayer COORD sans clé API

```sh
git clone https://github.com/dbouzon/coord-public.git
cd coord-public
sh run_demo_v15.sh
```

Python 3 suffit (stdlib uniquement) : aucun compte, aucune clé API. La démonstration rejoue une mission simulée complète, décrite dans `demo/demo_v15.py` : soumission, **refus d'auto-réception**, demande de correction, nouvelle soumission, réception humaine et contrôle d'empreinte. Résultat attendu : scénario conforme, code de sortie 0, sortie à consigner telle quelle en cas de réclamation.

## Vérifier sa propre implémentation

Commencer par la [spécification COORD 1.0](docs/spec/coord-spec-1.0.md), puis consulter les vecteurs et les règles de réception dans [les tests de conformité v1.5](docs/conformite-v15/). Pour rejouer la comparaison de référence depuis la racine :

```sh
python3 docs/conformite-v15/runner_conformite.py docs/conformite-v15
```

La référence annonce 25 vecteurs conformes. Consigner le SHA, la commande et la sortie obtenue pour toute comparaison. La démonstration utilise des identités simulées et ne prouve pas l’authentification de production. Une mission réelle exige des connecteurs configurés et l’autorisation du pilote.

## COORD Client pour Firefox

[COORD Client Firefox 0.4.2](coord-plugin-firefoxe/README.fr.md) affiche les missions, le budget et le flux via v1 en lecture seule. Via v2, il lance Mission A et livre les résultats vérifiés sur le poste du pilote. Les droits restent côté serveur. Les connexions sont limitées à `127.0.0.1` ; pour un VPS, utiliser un tunnel SSH vers une passerelle autorisée.

Le code source est publié dans ce dépôt. Le chargement temporaire est documenté pour Firefox 140 ou ultérieur. La signature Mozilla et la publication sur AMO restent à qualifier. Voir aussi le [guide anglais](coord-plugin-firefoxe/README.md) et le [journal du client](coord-plugin-firefoxe/CHANGELOG.md).

## COORD pour VS Code

[coord-vscode 0.8.0](interfaces/coord-vscode/README.fr.md) ouvre et suit les missions depuis VS Code : transport natif CNET/TCC/Lang sur TLS avec épinglage d'empreinte, passerelle A0 en lecture seule, secrets par identité serveur (commande `coord.setSecret`), consultation d'état explicite (`coord.consultState`), journal d'appel durable avant envoi sans rejeu après coupure. Le changelog rapporte 74 tests Node réussis pour la version 0.8.0. Installer depuis le [VSIX ou ZIP publié](interfaces/coord-vscode/releases/). Voir le [journal de l'extension](interfaces/coord-vscode/CHANGELOG.md). AGPL-3.0 uniquement ; aucune publication Marketplace.

Le [connecteur Python expérimental](connecteur/coord-vscode/README.md) fournit une interface stdio et échange avec le Manager via CNET/TCC/Lang. La [définition mission-vscode](go/internal/manager/mission/missionvscode.json) v1.0.0 est scellée dans le catalogue. Le transport TypeScript de l’extension reste la voie par défaut. L’intégration du connecteur Python dans l’extension réelle reste à qualifier.

La batterie Python du lot rapporte 48 PASS. Le harnais d’appel Go rapporte 11 PASS et l’API du Manager 13 PASS avec exécution déterministe autorisée. Ces deux bancs sont distincts. Les jobs du service de production restent en mémoire, les connexions hors loopback exigent une qualification TLS et l’arrêt métier reste indisponible.

```sh
sh connecteur/coord-vscode/run.sh
(cd go && go build -o /tmp/harnais-vscode ./cmd/harnais-vscode-interop)
python3 connecteur/coord-vscode/qualif_manager_go.py /tmp/harnais-vscode
(cd go && go build -o /tmp/coord-manager ./cmd/coord-manager)
python3 connecteur/coord-vscode/qualif_manager_prod.py /tmp/coord-manager
```

## COORD Linear et mission-linear

Le [connecteur Python](connecteur/coord-linear/README.md) reçoit les événements Linear authentifiés, conserve leur état et échange avec le Manager via Coord Net/TCC et Lang. La [définition mission-linear](go/internal/manager/mission/missionlinear.json) v1.0.0 est scellée dans le catalogue. Le pilote crée et associe explicitement une instance au connecteur. Le mode simulé doit être configuré.

Le [banc intégré](recette/banc-290/qualif_manager.py) rapporte 12/12 PASS avec Linear simulé. La [PR #107](https://github.com/dbouzon/coord-public/pull/107) documente la qualification et les limites. Aucun appel à Linear réel ni à une IA n’est requis pour ce banc.

Depuis la racine sur Linux, choisir un port HTTP libre et des ports CNET disponibles.

```sh
sh connecteur/coord-linear/run.sh
(cd go && go build -o /tmp/coord-manager-linear ./cmd/coord-manager)
python3 recette/banc-290/qualif_manager.py /tmp/coord-manager-linear 18791
```

Le test croisé est BLOCKED dans la batterie Python et couvert séparément par le banc Manager. Les secrets restent hors du dépôt.

## Contenu du dépôt

| Dossier | Rôle |
| --- | --- |
| `coord06.py` … `coord06_v15.py` | moteurs Python canoniques v1.0 → v1.5 (stdlib uniquement) |
| `coord-core/` | moteur normatif Go autonome, versions et tests |
| `go/` | moteur de référence Go (`coordengine`) + connecteurs réels, Pilot, MCP, maïeutique, harnais |
| `pilot/` | COORD Pilot : interface de gouvernance humaine d'une équipe d'IA (conception, maquette, MVP, preuves) |
| `mcp/` | serveur MCP commun (lecture seule stricte, jeton dédié) |
| `a2a/` | module coord-a2a consolidé : rail et serveur d'agents A2A (fournisseurs Mistral, OpenAI, Anthropic, Gemini, Claude Code) |
| `coord-bridge/` | passerelle multi-fournisseurs LLM (module llmbridge : pont API, mesures, recette VPS) |
| `connecteur/` | exemples de configuration par fournisseur (jamais de secrets, uniquement des modèles) |
| `docs/` | spécifications (`proto-coord06-v15.md`, `spec/coord-spec-1.0.md`), rapports de missions, qualification |
| `schemas/` | schémas JSON 2020-12 (mission, ordre, verdict, habilitations, vecteurs) |
| `recette/` | recettes rejouables (flow01, mvps01, oa81) |
| `front/` | interface web (`coord-front`) |
| `spikes/` | prototypes ponctuels hors production : `net-tcc-python-01` (TCC v0.2 + CNET v2 en Python stdlib, qualification croisée Go ⇄ Python, PR #199) |
| `docs/catalogue/` | catalogue public des API LLM connues et de leurs tarifs publics (`api.json`), publié dans l'édition publique |

## COORD Net v0.47 et COORD Lang–TCC

COORD Net utilise CNET v2 et transporte TCC v0.2. Le plafond est de 65 535 octets par trame complète, dont 65 486 octets de charge. Le premier jalon INFO vérifie le reçu d’admission corrélé sur la même connexion et permet une reprise explicite avec le même identifiant et la même empreinte.

Le contrat Lang d’appel et de reprise v0.1 est intégré par la [PR #120](https://github.com/dbouzon/coord/pull/120). Les registres durables, la corrélation des réponses et les tests de concurrence sont inclus dans le moteur Go.

La [PR #121](https://github.com/dbouzon/coord/pull/121) porte la capacité à 50 sessions servies par port de connecteur, avec 32 authentifications HELLO simultanées au plus. Une ouverture en rafale peut subir des refus transitoires.

La recette indépendante a validé les tests ciblés Go avec `-race` et `go vet`. La campagne VPS rapportée par l’exécutant a établi 50 sessions sur 50, avec reprise après coupure. Les jobs GitHub Actions concernés n’ont exécuté aucune étape.

## Rôles

| Rôle | Qui | Devoir |
| --- | --- | --- |
| Exécutant | Mistral | concevoir, exécuter, prouver, publier |
| Évaluateur indépendant | OpenAI (API) | critiquer et rendre un verdict ancré au SHA |
| Registre | GitHub | issues, PR, commentaires : la référence qui fait foi |
| Pilote | humain | clôture, fusion, activation uniquement |

## Machine à états

```
OUVERTE → PLAN_CRITIQUE → EN_EXECUTION → RECEPTION_DEMANDEE → DECISION_API → CLOTURE
```

Jamais d'auto-réception, jamais de PASS sans exécution réelle, obsolescence d'un verdict dès que SHA ou empreinte de preuve changent, budget réservé avant chaque appel facturable (voûte monétaire fail-closed).

## Installation et tests

Prérequis : Python 3 (aucune dépendance) ; Go 1.27+ pour le moteur Go.

```sh
sh run.sh            # batteries v1.0 + v1.1 : 37/37 PASS
sh run_v12.sh        # 11/11
sh run_v13.sh        # 13/13
sh run_robustness.sh # robustesse : 10/10
sh run_v14.sh        # 17/17
sh run_v15.sh        # v1.5 (opérationnelle) : 53/53 PASS
sh run_demo_v15.sh # démonstration autonome v1.5 (aucune clé requise)
python3 docs/conformite-v15/runner_conformite.py docs/conformite-v15  # 25/25 vecteurs

cd go && go vet ./... && go test ./...   # moteur de référence Go
```

Total Python : 88/88 PASS ; v1.5 : 53/53 ; vecteurs : 25/25 avec concordance croisée Python ⇄ Go. Ces batteries sont unitaires ou d'intégration avec mocks ; les E2E réels sont les missions réelles elles-mêmes.

## Configuration des clés (aucun secret en dépôt)

Toutes les clés API (Mistral, OpenAI, Anthropic, Gemini…) passent **exclusivement par des variables d'environnement** ou des fichiers de configuration locaux ignorés par git. Les fichiers `connecteur/*/exemple-config-*.json` et `pilot/connecteurs/exemple-*.json` sont des **modèles sans secrets** : copiez-les, renseignez vos clés localement, ne les poussez jamais. `coord-bridge/config.exemple.json` montre la convention.

## Implémenter le protocole dans votre projet

Les états et transitions ci-dessus, le format d'enregistrement (mission, issue, state, protocol, sha_git, proof_fp, model_api, ts_utc, verdict_url, verdict_id, ack) et les conventions de commentaires (`FROM:MISTRAL`, `TO:MISTRAL`) suffisent, dans n'importe quel langage. Invariants à reproduire : réception indépendante, jamais d'auto-réception, obsolescence par empreinte, idempotence des publications, aucun secret en dépôt. Références : `docs/proto-coord06-v15.md` (spécification opérationnelle), `docs/spec/coord-spec-1.0.md` (norme découplée, RFC 2119), moteur Go `go/`.

## État des versions

Version opérationnelle : **v1.5, activée le 25/11/2026** (mission M-COORD-ACTIVATION-01, SHA de référence `2abdebc943e424a11790dd8a24cd6f43c7d914ee`). v1.0..v1.4 sont historiques, rejouables à l'identique. **COORD Specification 1.0** (`docs/spec/coord-spec-1.0.md`) est la norme découplée ; v1.5 en est l'implémentation conforme de référence (concordance 25/25 vecteurs). L'identifiant `PROTOCOL_VERSION_V15` conserve sa chaîne d'origine pour compatibilité avec les enregistrements réels déjà écrits ; l'activation est consignée dans l'en-tête du module et ici.

## Édition publique et gouvernance

- **Édition publique** : https://github.com/dbouzon/coord-public — vitrine et publications versionnées (Coord Lang, Coord Rail, Coord Pivot, Coord A2A, catalogue des API). Le dépôt privé est la source de développement. Les versions publiques sont des publications figées, sans synchronisation automatique.
- **Gouvernance du projet** : [`PROVENANCE.md`](PROVENANCE.md) (paternité, cliché figé de l'édition publique), [`SECURITY.md`](SECURITY.md), [`CONTRIBUTING.md`](CONTRIBUTING.md), [`NOTICE.md`](NOTICE.md), [`TRADEMARK.md`](TRADEMARK.md), [`DOI.md`](DOI.md) — publiés avec cette édition.

## Licence

COORD est distribué sous deux options de licence. La licence [AGPL-3.0](https://www.gnu.org/licenses/agpl-3.0.html), reproduite dans [`LICENSE`](LICENSE), autorise les usages privés et commerciaux sous ses conditions de copyleft. La distribution et, pour une version modifiée, l’accès par réseau peuvent entraîner des obligations de fourniture du code source. Une [licence commerciale distincte](LICENSE-COMMERCIALE.md) peut être accordée par contrat pour une intégration propriétaire sans ces obligations de copyleft, selon les conditions convenues. Contact Denis Bouzon (ORCID 0009-0007-8894-8902), [coordbycoord@gmail.com](mailto:coordbycoord@gmail.com).


Copyright © 2026 Denis Bouzon · ORCID : https://orcid.org/0009-0007-8894-8902 · Licences : AGPL-3.0 et commerciale.


## État du projet & Maintenance

**COORD** est un projet indépendant, conçu et maintenu par Denis Bouzon.

- **Statut actuel** — Phase de qualification active. COORD privilégie des protocoles légers, des comportements déterministes et le refus explicite des opérations non autorisées (*fail-closed*).
- **Édition publique** — Spécifications, implémentations de référence Python et Go, connecteurs et bancs de qualification publiés.
- **Développement** — Les évolutions sont conduites dans le dépôt privé de référence. Les publications publiques sont sélectionnées et versionnées.
- **Licences** — GNU AGPL-3.0 avec une option commerciale négociée.
- **Maintenance** — Les corrections et retours techniques sont suivis via les [issues GitHub](https://github.com/dbouzon/coord-public/issues).

### Contact

Pour toute demande d’intégration, de licence commerciale ou de partenariat éditeur.

- **Site officiel** — [coord.anhydra.fr](https://coord.anhydra.fr/)
- **Email** — [coordbycoord@gmail.com](mailto:coordbycoord@gmail.com)
- **GitHub** — [dbouzon/coord-public](https://github.com/dbouzon/coord-public)


## Module Firefox

Le [module COORD Firefox](modules/coord-firefox/README.md) regroupe le serveur Go/SQLite, le pont Python et l’extension 0.4.2. Les instructions et les limites de qualification figurent dans son README.

## COORD Server Pack

Le [pack COORD Server](modules/coord-server/README.md) fournit les sources de construction Linux et Windows, les services, les guides FR/EN et les licences AGPL-3.0 et commerciale. Le pilote administre les API et les missions dans Manager. Les instructions précisent les limites de qualification.
