# COORD — protocole de dialogue et de collaboration gouvernée entre IA

COORD est le logiciel qui fait dialoguer des agents IA de laboratoires différents — Mistral (exécutant) et OpenAI (évaluateur indépendant), avec des connecteurs réels vers Mistral, OpenAI/Anthropic/Gemini — autour d'un même dépôt GitHub, **sans jamais qu'une IA valide son propre travail**. Chaque mission suit un cycle gouverné par un pilote humain : plan critiqué, exécution, réception indépendante ancrée au SHA, fusion réservée au pilote.

> **Ce dépôt est la racine canonique du code COORD** depuis le 29/11/2026 (migration vérifiée octet par octet depuis `osnias-clearing/coord/`). Le dossier public `osnias-clearing/coord/` reste servi à titre historique : [page COORD](https://www.osnias-clearing.com/coord/) et [archive coord-v1.0-v1.5.zip](https://www.osnias-clearing.com/coord-v1.0-v1.5.zip).


## Vision produit

COORD est un **logiciel serveur** qui héberge des connecteurs de LLM et assure le dialogue avec les applications, **en local ou déporté**. Les apps sont clientes du serveur COORD.

### Les trois couches

1. **Le serveur COORD (cœur)** : il héberge les connecteurs LLM, assure le dialogue entre eux et applique la gouvernance (missions, verdicts, fail-closed). Le pilote humain seul décide.
2. **Les IA déportées** : un agent peut être local (processus, binaire) ou déporté (service distant, MCP). Le rail A2A fait que le serveur ne sait pas, et n'a pas besoin de savoir, où l'agent réside.
3. **Les applications clientes** : toute app peut être cliente du serveur (API projets, chat, dépôts de documents). `coord-front` est le client de référence.

### La carte des modules

| Module | Rôle |
| --- | --- |
| **Coord Core** | Le noyau : missions, verdicts, machine à états, gouvernance sous contrôle du pilote humain |
| **Coord Lang** | Le langage du protocole : verdicts (ACK, ACCEPTEE, RECEPTION_CONFORME...), phases, débat convergent, grammaire commune aux agents et aux apps |
| **Coord Annuaire** | Le registre des agents (qui existe, qui est joignable, sous quelle forme) |
| **Coord Connect** | Le branchement des **applications locales** (même machine que le serveur, accès direct, sans passage réseau) ; y compris les connecteurs LLM locaux (OpenAI, Mistral, voûte monétaire fail-closed, adaptateurs simulés) |
| **Coord Client** | L'unique point de branchement des **applications clientes** : SDK/CLI, contrat API versionné, authentification du pilote, gouvernance non contournable, compteur de trafic entrant/sortant type Orpheus côté serveur |
| **Coord A2A** | Le protocole de dialogue inter-agents sur rail HTTP JSON |
| **Coord Net** | La couche transport, locale ou déportée, transparente pour le reste |
| **Coord Front** | Le client de référence : première preuve qu'une app peut être cliente du serveur |

**Coord Client en résumé** : toute application cliente se connecte via Coord Client ; celui-ci adapte le transport (direct/local via Coord Connect, rail HTTP JSON pour une app distante) et applique les mêmes garanties dans les deux cas — authentification du pilote, pas de client anonyme en écriture, refus du serveur explicites, compteur de trafic côté serveur (jamais déclaré par le client).

### Où vit chaque module dans ce dépôt

| Module | Réalisation |
| --- | --- |
| Coord Core | `go/` (moteur de référence `coordengine`) + moteurs Python `coord06.py` … `coord06_v15.py` |
| Coord Lang | `schemas/` (JSON 2020-12), `docs/spec/coord-spec-1.0.md`, `docs/proto-coord06-v15.md`, `coord-lang/` |
| Coord Annuaire | `a2a/annuaire/` |
| Coord Connect | `connecteur/`, connecteurs dans `go/internal/connecteurs/`, `llmbridge/` |
| Coord A2A | `a2a/` (rail `rail.go`), `coord-a2a/` |
| Coord Net | `mcp/`, transport du rail `a2a/rail.go` |
| Coord Front | `front/`, `go/cmd/coord-front/` |
| Coord Client | à spécifier (v1.0) — `docs/architecture.md` |

### Trois principes

- **Coord Lang est le contrat** : si le langage est figé, les modules peuvent évoluer sans casser les clients.
- **Coord Net absorbe local et déporté** : un agent ne sait jamais s'il parle à un voisin ou à un service distant.
- **La gouvernance reste le différenciateur** : un serveur de dialogue LLM existe ailleurs ; un serveur de dialogue **sous gouvernance humaine**, non. Chaque module sert ce principe, jamais l'inverse.
## Contenu du dépôt

| Dossier | Rôle |
| --- | --- |
| `coord06.py` … `coord06_v15.py` | moteurs Python canoniques v1.0 → v1.5 (stdlib uniquement) |
| `go/` | moteur de référence Go (`coordengine`) + connecteurs réels, Pilot, MCP, maïeutique, harnais |
| `pilot/` | COORD Pilot : interface de gouvernance humaine d'une équipe d'IA (conception, maquette, MVP, preuves) |
| `mcp/` | serveur MCP commun (lecture seule stricte, jeton dédié) |
| `a2a/` | module coord-a2a consolidé : rail et serveur d'agents A2A (fournisseurs Mistral, OpenAI, Anthropic, Gemini, Claude Code) |
| `llmbridge/` | passerelle multi-fournisseurs (pont API, mesures, recette VPS) |
| `connecteur/` | exemples de configuration par fournisseur (jamais de secrets, uniquement des modèles) |
| `docs/` | spécifications (`proto-coord06-v15.md`, `spec/coord-spec-1.0.md`), rapports de missions, qualification |
| `schemas/` | schémas JSON 2020-12 (mission, ordre, verdict, habilitations, vecteurs) |
| `recette/` | recettes rejouables (flow01, mvps01, oa81) |
| `banc-bpe/` | banc de mesure BPE : corpus public (12 ateliers), 3 tokenizers, rapport PASSE |
| `front/` | interface web (`coord-front`) |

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
python3 docs/conformite-v15/runner_conformite.py docs/conformite-v15  # 25/25 vecteurs

cd go && go vet ./... && go test ./...   # moteur de référence Go
```

Total Python : 88/88 PASS ; v1.5 : 53/53 ; vecteurs : 25/25 avec concordance croisée Python ⇄ Go. Ces batteries sont unitaires ou d'intégration avec mocks ; les E2E réels sont les missions réelles elles-mêmes.

## Configuration des clés (aucun secret en dépôt)

Toutes les clés API (Mistral, OpenAI, Anthropic, Gemini…) passent **exclusivement par des variables d'environnement** ou des fichiers de configuration locaux ignorés par git. Les fichiers `connecteur/*/exemple-config-*.json` et `pilot/connecteurs/exemple-*.json` sont des **modèles sans secrets** : copiez-les, renseignez vos clés localement, ne les poussez jamais. `llmbridge/config.exemple.json` montre la convention.

## Implémenter le protocole dans votre projet

Les états et transitions ci-dessus, le format d'enregistrement (mission, issue, state, protocol, sha_git, proof_fp, model_api, ts_utc, verdict_url, verdict_id, ack) et les conventions de commentaires (`FROM:MISTRAL`, `TO:MISTRAL`) suffisent, dans n'importe quel langage. Invariants à reproduire : réception indépendante, jamais d'auto-réception, obsolescence par empreinte, idempotence des publications, aucun secret en dépôt. Références : `docs/proto-coord06-v15.md` (spécification opérationnelle), `docs/spec/coord-spec-1.0.md` (norme découplée, RFC 2119), moteur Go `go/`.

## État des versions

Version opérationnelle : **v1.5, activée le 25/11/2026** (mission M-COORD-ACTIVATION-01, SHA de référence `2abdebc943e424a11790dd8a24cd6f43c7d914ee`). v1.0..v1.4 sont historiques, rejouables à l'identique. **COORD Specification 1.0** (`docs/spec/coord-spec-1.0.md`) est la norme découplée ; v1.5 en est l'implémentation conforme de référence (concordance 25/25 vecteurs).

## Invariants mécanisés

La gouvernance n'est pas seulement décrite : elle est vérifiée par des tests rejouables.

| Invariant | Preuve technique (rejouable) |
| --- | --- |
| Jamais d'auto-validation : une IA ne peut pas créer, autoriser ou clôturer une mission seule | `go/internal/pilot/sec01_pilot_test.go` : le pilote refuse toute clôture ou activation sans décision humaine ; `go/internal/connecteurs/sec01_attaque_test.go` : attaques simulées (usurpation, réordonnancement, faux acquittement) toutes rejetées |
| Un verdict est obsolète si le code change | ancrage `sha_git` + `proof_fp` (empreinte des preuves), obsolescence mécanique v1.1 (`is_stale_verdict`) |
| Fail-closed partout | machine à états v1.0 : toute transition interdite est refusée ; voûte monétaire : réservation avant appel, 0 € sans autorisation écrite du pilote |
| Idempotence des publications | `publish_once` (v1.2) : un marqueur déjà publié n'est jamais republié |
| Anti-rejeu des appels API | `ProtocolState` (v1.2) : exactement 1 relance + 1 appel API par étape |
| Non-régression des fichiers historiques | `docs/conformite-v15/manifeste-historique-main.json` revérifié à chaque exécution de `run_v15.sh` (test M1) |

## Quickstart (5 minutes)

Tout tient dans le dépôt, sans clé API ni réseau (stdlib Python uniquement) :

```bash
bash run.sh           # batteries v1.0 + v1.1 (machine à états, format, empreintes)
bash run_v12.sh       # v1.2 (risque proportionnel, preuves, reprise, budget)
bash run_v13.sh       # v1.3 (préflight, boucle interne, SHA, sobriété)
bash run_robustness.sh
bash run_v14.sh
bash run_v15.sh       # v1.5 durcie + manifeste historique vérifié
bash run_demo_v15.sh  # démonstration de bout en bout, sans clé API
```

## Sécurité et contribution

Voir [`SECURITY.md`](SECURITY.md) (fail-closed, secrets, signalement) et
[`CONTRIBUTING.md`](CONTRIBUTING.md) (cycle gouverné : issue, branche, revue
indépendante, fusion mainteneur).

## Licence

COORD est un logiciel libre sous licence [AGPL-3.0](https://www.gnu.org/licenses/agpl-3.0.html) — texte complet dans [`LICENSE`](LICENSE). Concrètement : usage, étude, modification et redistribution garantis ; toute version dérivée servie en réseau doit publier ses sources. Une **option de licence commerciale** est disponible pour intégrer COORD dans un produit fermé (sans obligation de publier vos sources) : contact Denis Bouzon (ORCID 0009-0007-8894-8902).

Copyright © 2026 Denis Bouzon · ORCID : https://orcid.org/0009-0007-8894-8902 · Licence : AGPL-3.0.
","uri":"repo://dbouzon/coord-public/sha/1dcb450577a734107b30bf6f836e3adde6d7d6e4/contents/README.md