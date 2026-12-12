# COORD — le rail de confiance entre les IA, les apps et les APIs

## Le projet

COORD est un **logiciel serveur** qui fait dialoguer des agents IA, des applications et des APIs **sur un seul rail**, sous **gouvernance humaine**. Une app, une API ou un agent IA y sont traités comme des **participants** de même nature : même langue (Coord Lang), même annuaire, même présence, mêmes règles.

COORD est déployé côté serveur, sur une machine dédiée (VPS ou serveur local). Côté utilisateur, une seule brique suffit : **Coord Client**, installé en local, qui permet de **connecter des applications de son choix** au serveur — une app métier, une API tierce, un agent IA — sans toucher aux composants internes du serveur.

Le principe : plutôt que de maintenir un système d'intégrations multiples (docs, clés, versions, formats d'erreur qui évoluent indépendamment), un participant s'annonce une fois dans l'annuaire et parle Coord Lang. Le reste — présence, adressage, gouvernance, comptage — est assuré par le rail.

```text
hello     → demander qui est présent
announce  → s'annoncer dans l'annuaire
heartbeat → signaler que l'on est vivant
send      → parler à un participant
withdraw  → se retirer proprement
```

## Ce COORD, pas un autre

Ce dépôt (`dbouzon/coord-public`, Denis Bouzon, AGPL-3.0 + option commerciale) n'a **aucun lien** avec des projets homonymes : le paquet PyPI [coord-server](https://pypi.org/project/coord-server/) et le dépôt [amittell/coord](https://github.com/amittell/coord), ni [coord-mcp-server](https://pypi.org/project/coord-mcp-server/), tous étrangers à ce projet. **Aucun paquet PyPI n'est publié pour COORD** : la seule source est ce dépôt, et le serveur de production coord.anhydra.fr.

## Coord by Coord

COORD est une **vision humaine** mise en œuvre par **COORD lui-même** : cinq IA en coordination — exécution, critique, réception indépendante — dirigées par un pilote humain qui seul décide des fusions et des activations. Le logiciel est son propre premier cas d'usage : le rail a été conçu, écrit, testé et vérifié par les agents qu'il est censé coordonner.

De là son nom : **Coord by Coord**, le premier logiciel serveur **développé par des IA, pour des IA**. Le développement initial a été mené en **15 jours**, chaque mission laissant des preuves rejouables (batteries, vecteurs de conformité, CI).

## L'objectif : l'efficacité du flux LLM

Le protocole COORD poursuit quatre objectifs mesurables sur le flux des paquets entre agents, apps et LLM :

1. **Des paquets tracés** : chaque paquet COORD porte son **intention** (verdict, réponse, dépôt, présence) et son identification ; le parcours complet d'un échange est reconstituable — rien ne circule sans être attribuable.
2. **~30 % de trafic LLM en moins** : le protocole élimine les échanges redondants (re-lectures de contexte, re-demandes, relances non nécessaires) en fixant l'état et l'intention dans chaque paquet plutôt qu'en les re-synthétisant à chaque appel.
3. **Zéro paquet perdu ou non adressé** : l'adressage passe par l'annuaire et l'horloge du coordinateur ; un paquet sans destinataire valide est refusé à l'entrée (fail-closed), jamais perdu en route.
4. **Latence réduite** : le déterministe (présence, adressage, heartbeat) est traité sans inférence LLM ; les appels LLM ne portent que le travail de langage, ce qui raccourcit le chemin critique.

Ces objectifs sont de conception : chacun est associé à des mesures rejouables (banc de mesure `banc-bpe/`, batteries, CI) et non à des promesses. Le point 2 est **mesuré** : le banc [`banc-bpe/`](banc-bpe/) (rejouable hors ligne, corpus sha256-épinglé, seed figé, aucun LLM appelé) compte le gain en **tokens** de la consigne sur trois tokenizers publics — 62 à 64 % en moyenne, 59 % au pire cas ; le « ~30 % » affiché ci-dessus est le plancher conservateur. Rapport complet : [`banc-bpe/banc-rapport.md`](banc-bpe/banc-rapport.md).

## Les fonctions prévues

| Module | Fonction |
| --- | --- |
| **Coord Core** | Le noyau : missions, verdicts, machine à états, gouvernance sous contrôle du pilote humain |
| **Coord Lang** | Le langage du protocole : verdicts, phases, débat convergent, annuaire et présence |
| **Coord Annuaire** | Le registre des participants : qui existe, qui est joignable, sous quelle forme |
| **Coord Connect** | Le branchement des applications locales et des connecteurs LLM directs (OpenAI, Mistral, voûte monétaire) |
| **Coord Client** | La seule brique installée côté utilisateur : elle connecte, en local, des applications de son choix au serveur. Contrat API versionné, authentification du pilote, compteur de trafic entrant/sortant type Orpheus côté serveur |
| **Coord A2A** | Le dialogue inter-agents sur rail HTTP JSON (interopérable avec le protocole A2A) |
| **Coord Net** | La couche transport, locale ou déportée (MCP), routage inter-serveurs à terme |
| **Coord Front** | Le client de référence : interface web du pilote |

## Où en est le développement

Les pourcentages indiquent l'avancement vérifié par les batteries rejouables et la CI.

| Fonction | État | Avancement |
| --- | --- | --- |
| Moteur et gouvernance (Coord Core) | opérationnel : v1.5 activée (batteries Python 88/88, moteur Go testé) | ~90 % |
| Coord Lang | v0.7 testée (24 tests, `go test -race` sans data race) ; grammaire et schémas JSON figés pour la v1.0 | ~70 % |
| Coord Annuaire | développé et testé (registre, présence, historique) | ~80 % |
| Coord A2A | rail opérationnel : idempotence, registre, agents factices ; intégration Gemini déportée via MCP | ~75 % |
| Coord Connect | connecteurs réels OpenAI/Mistral direct, voûte monétaire fail-closed, adaptateurs simulés | ~75 % |
| Coord Front | déployé et servi (interface du pilote) | ~85 % |
| Coord Client | spécifié (voir docs/architecture.md) ; réalisation à venir | ~15 % |
| Compteur de trafic type Orpheus | spécifié dans la vision ; réalisation à venir | ~5 % |
| Coord Net (routage inter-serveurs) | transport local/déporté en place ; routage inter-VPS à concevoir | ~30 % |

## Les règles du projet

1. **Fail-closed partout** : l'inconnu est rejeté, sans fuite d'information dans les erreurs.
2. **Gouvernance humaine** : jamais une IA seule ne crée, approuve ou ferme une mission.
3. **Horloge du coordinateur seule** : pas d'horloge client.
4. **`unreachable` est une observation, pas une punition** : le participant reste adressable.
5. **Pas d'inférence là où du déterministe suffit**.
6. **Aucune clé requise pour vérifier** : toutes les batteries et la démonstration de bout en bout s'exécutent en local, sans clé API ni facturation.

## Vérifier par soi-même

Le projet se vérifie en exécutant ses batteries : aucun élément de la table ci-dessus n'est déclaré sans test rejouable.

```bash
git clone https://github.com/dbouzon/coord-public.git
cd coord-public
bash run.sh && bash run_v12.sh && bash run_v13.sh && bash run_robustness.sh && bash run_v14.sh && bash run_v15.sh
cd coord-lang-v0.7 && go test -race ./...
```

La CI rejoue l'ensemble à chaque push : batteries Python, moteur Go, Coord Lang v0.7 (avec détection de courses), govulncheck, démonstration de bout en bout, scan de secrets, intégrité des binaires.

---

**L'architecture est invisible pour l'utilisateur final.** Modules, agents, LLM, protocole, gouvernance : tout cela est affaire du rail. Un utilisateur final n'installe pas « COORD », ne choisit pas de modèle, ne configure pas d'agent — il utilise simplement son application, qui devient autonome parce qu'elle est connectée.

Une application cliente n'a **pas besoin d'embarquer d'IA** : connectée à COORD, elle accède aux agents, aux LLM et au langage du protocole, et **devient autonome** — elle comprend, dialogue, décide selon les règles du rail — sans dépendre d'un fournisseur unique ni d'une IA figée dans son code.

L'ambition : au fil des versions, les IA agissent comme des applications à part entière, sur un rail qui reste gouverné par des humains. **A2A parle, COORD gouverne.**


---

# Pour les développeurs (la preuve, en commandes)

## Machine à états

```
OUVERTE → PLAN_CRITIQUE → EN_EXECUTION → RECEPTION_DEMANDEE → DECISION_API → CLOTURE
```

Jamais d'auto-réception, jamais de PASS sans exécution réelle, obsolescence d'un verdict dès que SHA ou empreinte de preuve changent, budget réservé avant chaque appel facturable (voûte monétaire fail-closed).

## Installation et tests (aucune clé API requise)

```sh
bash run.sh            # batteries v1.0 + v1.1 : 37/37 PASS
bash run_v12.sh        # 11/11
bash run_v13.sh        # 13/13
bash run_robustness.sh # 10/10
bash run_v14.sh        # 17/17
bash run_v15.sh        # v1.5 (opérationnelle) : 53/53 PASS
bash run_demo_v15.sh   # démonstration de bout en bout, sans clé API
python3 docs/conformite-v15/runner_conformite.py docs/conformite-v15  # 25/25 vecteurs

cd go && go vet ./... && go test ./...   # moteur de référence Go
```

Total Python : 88/88 PASS ; v1.5 : 53/53 ; vecteurs : 25/25 avec concordance croisée Python ⇄ Go. La CI GitHub rejoue tout à chaque push : batteries, moteur Go, govulncheck, démo end-to-end, gitleaks, intégrité des binaires (SHA256SUMS-binaires).

## Invariants mécanisés

| Invariant | Preuve rejouable |
| --- | --- |
| Jamais d'auto-validation | `go/internal/pilot/sec01_pilot_test.go` + attaques simulées toutes rejetées (`sec01_attaque_test.go`) |
| Verdict obsolète si le code change | ancrage `sha_git` + `proof_fp` (`is_stale_verdict`) |
| Fail-closed | transitions interdites refusées ; voûte monétaire : 0 € sans autorisation écrite du pilote |
| Idempotence des publications | `publish_once` (v1.2) |
| Anti-rejeu des appels API | `ProtocolState` (v1.2) |
| Non-régression des fichiers historiques | manifeste revérifié à chaque `run_v15.sh` (test M1) |

## Sécurité et contribution

Voir [`SECURITY.md`](SECURITY.md) et [`CONTRIBUTING.md`](CONTRIBUTING.md). Aucun secret dans le dépôt : toutes les clés passent par l'environnement ou des fichiers locaux ignorés par git.

## État des versions

Version opérationnelle : **v1.5**, activée le 25/11/2026. L'identifiant `PROTOCOL_VERSION_V15` conserve sa chaîne d'origine pour compatibilité avec les enregistrements réels déjà écrits ; l'activation est consignée dans l'en-tête du module et ici. **COORD Specification 1.0** (`docs/spec/coord-spec-1.0.md`) : v1.5 en est l'implémentation conforme de référence.

**Gel v1.0 de COORD LANG CLRC/6** (12/12/2026) : grammaire et schémas JSON figés, vérifiés par non-régression d'empreintes (test M1 à chaque exécution de `run_v15.sh`). Concrètement, « gelé » signifie : la grammaire et les schémas de la version figée ne changent plus, toute divergence d'un fichier historique fait échouer la batterie, et les évolutions passent par une nouvelle version. Dossier de gel : [`docs/coord-lang/`](docs/coord-lang/). Suivi des versions du dépôt : [`CHANGELOG.md`](CHANGELOG.md). Limitations connues, honnêtement listées : [`LIMITATIONS.md`](LIMITATIONS.md). Matrice de conformité A2A : [`docs/CONFORMITE-A2A.md`](docs/CONFORMITE-A2A.md).

## Licence

COORD est un logiciel libre sous licence [AGPL-3.0](https://www.gnu.org/licenses/agpl-3.0.html) — texte complet dans [`LICENSE`](LICENSE). Une **option de licence commerciale** est disponible : contact Denis Bouzon (ORCID 0009-0007-8894-8902).

Copyright © 2026 Denis Bouzon · ORCID : https://orcid.org/0009-0007-8894-8902 · Licence : AGPL-3.0.
","uri":"repo://dbouzon/coord-public/sha/9bd7657d1ee1e28946cea48c66aedb1be2289afc/contents/README.md","uri":"repo://dbouzon/coord-public/sha/79842ce9a4486753ea1b0c03f4a591adc99d9e34/contents/README.md","uri":"repo://dbouzon/coord-public/sha/a153e5cc6ce88a8598d3f8418dfd6d58c78567db/contents/README.md","uri":"repo://dbouzon/coord-public/sha/c9296eb2a135ad9897611ecd6e087f37f79f0847/contents/README.md","uri":"repo://dbouzon/coord-public/sha/9d43b7c36e0998925e4b1883daf998825ccccee0/contents/README.md","uri":"repo://dbouzon/coord-public/sha/5b4c0e6ddd674b16bfa05e920c734a6823a75311/contents/README.md","uri":"repo://dbouzon/coord-public/sha/a26a5dde716b2aadf99ce4773ad4b241b3eb1a25/contents/README.md