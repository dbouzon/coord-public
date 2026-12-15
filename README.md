# COORD

COORD est un logiciel serveur qui fait dialoguer des agents IA, des applications et des APIs sur un seul protocole, sous gouvernance humaine : un pilote décide seul des fusions, activations et déploiements. Une application, une API ou un agent IA y est un participant de même nature : même langage (Coord Lang), même annuaire, mêmes règles.

COORD est déployé côté serveur (VPS ou serveur local). Côté utilisateur, une seule brique est prévue : Coord Client, qui connecte des applications de son choix au serveur, sans toucher aux composants internes du serveur.

## État du projet

COORD est un **projet en cours de développement**, qui avance vers son objectif par missions successives sous gouvernance du pilote. Ce n'est pas aujourd'hui un produit à installer : le code, les batteries et les rapports sont publiés pour être vérifiés, rejoués et critiqués. L'avancement par module est donné plus bas, ce qui reste à faire est listé sans détour, et chaque version (v1.5 du moteur, gel v1.0 de Coord Lang CLRC/6) marque une étape franchie — pas une mise en produit.

## L'objectif

Remplacer les intégrations point à point par un protocole unique : un participant s'annonce une fois dans l'annuaire, puis parle Coord Lang. Le serveur assure la présence, l'adressage, la gouvernance et le comptage.

```text
hello     → demander qui est présent
announce  → s'annoncer dans l'annuaire
heartbeat → signaler que l'on est vivant
send      → parler à un participant
withdraw  → se retirer proprement
```

## Le problème actuel

Sans rail commun, chaque binaire d'intégration apporte sa documentation, ses clés, ses versions et ses formats d'erreur qui évoluent indépendamment. Les échanges entre agents ne sont pas tracés de bout en bout, le contexte est re-synthétisé (et re-payé) à chaque appel LLM, et rien ne fixe qui a le droit de décider quoi.

## Le bénéfice attendu

- Un participant s'annonce une fois ; le serveur gère présence, adressage et comptage.
- Paquets tracés : chaque paquet porte son intention et son identification ; un échange est reconstituable.
- Refus à l'entrée des paquets sans destinataire valide (fail-closed) ; objectif : aucun paquet perdu en route.
- Le déterminisme (présence, adressage, heartbeat) est traité sans inférence LLM ; les appels LLM ne portent que le travail de langage.
- Gain de trafic : le banc [`banc-bpe/`](banc-bpe/) mesure, en **tokens**, le passage de la consigne historique à la consigne COORD Lang : 62 à 64 % en moyenne, 59 % au pire cas, sur trois tokenizers publics. Réserves : la comparaison oppose deux consignes réelles à contenus différents (choix de conception), et la qualité des réponses n'est pas mesurée. Rapport : [`banc-bpe/banc-rapport.md`](banc-bpe/banc-rapport.md).

Ces points sont des objectifs de conception, associés à des mesures rejouables quand elles existent — pas des résultats acquis.

## Le business model

Logiciel libre sous licence [AGPL-3.0](LICENSE), avec **option de licence commerciale** : contact Denis Bouzon (ORCID 0009-0007-8894-8902). Le code, les batteries et les rapports sont publics ; les clés ne le sont jamais. Le développement est mené par des IA sous gouvernance humaine (le pilote seul fusionne, active et déploie), chaque mission laissant des preuves rejouables.

## Où on en est

| Fonction | État | Avancement |
| --- | --- | --- |
| Moteur et gouvernance (Coord Core) | opérationnel : v1.5 activée (batteries Python, moteur Go testé) | ~90 % |
| Coord Lang | v0.7 testée (`go test -race`) ; v1.0 CLRC/6 gelée (grammaire et schémas JSON) | ~70 % |
| Coord Annuaire | développé et testé (registre, présence, historique) | ~80 % |
| Coord A2A | rail opérationnel : idempotence, registre, agents factices ; intégration Gemini déportée via MCP. Matrice des endpoints : [`docs/CONFORMITE-A2A.md`](docs/CONFORMITE-A2A.md) | ~75 % |
| Coord Connect | connecteurs OpenAI/Mistral, voûte monétaire fail-closed, adaptateurs simulés | ~75 % |
| Coord Front | déployé et servi (interface du pilote) | ~85 % |
| Coord Client | spécifié (docs/architecture.md) ; réalisation à venir | ~15 % |
| Compteur de trafic type Orpheus | spécifié ; réalisation à venir | ~5 % |
| Coord Net (routage inter-serveurs) | rail v0.45.5 figé et testé : coordinatrice, connecteurs, recettes R1-R20, stress P1-P9 9/9 PASS ([spec](docs/coord-net-v0.45.5.md)) ; loopback seul, TLS avant toute sortie réseau ; routage inter-VPS à concevoir | ~40 % |

## COORD Rail

[COORD Rail](coord-rail/) fournit un moteur de référence Python autonome pour le protocole RAIL. Il implémente la grammaire v1.1, la machine d’états et l’enveloppe filaire TCC, avec des tests de compatibilité v1.0.

- [Module et mode d’emploi](coord-rail/README.md)
- [Spécification v3.9 « Intégrale »](coord-rail/spec/coord-rail-v3-9-integrale.md)

Pour rejouer les deux batteries depuis la racine du dépôt, sans clé API ni accès réseau

```sh
cd coord-rail
python3 coord_rail11.py        # 59/59
python3 coord_rail11_stack.py  # 23/23
```

Le moteur de référence v1.1.1 couvre la validation séquentielle des corrections PATCH. L’intégration réseau reste à la charge de l’application qui utilise le module.

## Les tests

Aucune clé API n'est requise ; tout se rejoue en local :

```sh
bash run.sh            # batteries v1.0 + v1.1 : 37/37 PASS
bash run_v12.sh        # 11/11
bash run_v13.sh        # 13/13
bash run_robustness.sh # 10/10
bash run_v14.sh        # 17/17
bash run_v15.sh        # v1.5 : 53/53 PASS
bash run_demo_v15.sh   # démonstration de bout en bout, sans clé API
python3 docs/conformite-v15/runner_conformite.py docs/conformite-v15  # 25/25 vecteurs

cd go && go vet ./... && go test ./...   # moteur de référence Go
```

La CI rejoue l'ensemble à chaque push : batteries Python, moteur Go, govulncheck, démo de bout en bout, scan de secrets, intégrité des binaires.

Invariants mécanisés :

| Invariant | Preuve rejouable |
| --- | --- |
| Jamais d'auto-validation | `go/internal/pilot/sec01_pilot_test.go` + attaques simulées toutes rejetées |
| Verdict obsolète si le code change | ancrage `sha_git` + `proof_fp` (`is_stale_verdict`) |
| Fail-closed | transitions interdites refusées ; voûte monétaire : 0 € sans autorisation écrite du pilote |
| Idempotence des publications | `publish_once` (v1.2) |
| Anti-rejeu des appels API | `ProtocolState` (v1.2) |
| Non-régression des fichiers historiques | manifeste revérifié à chaque `run_v15.sh` (test M1) |

Machine à états : `OUVERTE → PLAN_CRITIQUE → EN_EXECUTION → RECEPTION_DEMANDEE → DECISION_API → CLOTURE`. Jamais d'auto-réception, jamais de PASS sans exécution réelle, budget réservé avant chaque appel facturable.

## Ce qui reste à faire

- **Packaging** : aucun paquet d'installation publié (ni PyPI, ni Docker, ni binaire) ; le parcours « machine vierge → serveur opérationnel » n'existe pas encore.
- **Coord Client** (~15 %) et le **compteur de trafic** (~5 %) : spécifiés, pas réalisés.
- **Routage inter-serveurs** : transport local/déporté en place, rien entre deux serveurs COORD distants.
- **Interopérabilité A2A** : pas de test croisé avec un agent A2A d'un autre éditeur ; streaming et notifications push non implémentés.
- **Mesures** : banc à contenu strictement égal avec qualité des réponses notée ; benchmark comparatif face à un simple bus de messages.
- **Test e2e** : deux agents A2A + message survivant au redémarrage du serveur, automatisé.
- **Usage tiers** : aucun documenté.

Liste détaillée et tenue à jour : [`LIMITATIONS.md`](LIMITATIONS.md).

## Ce COORD, pas un autre

Ce dépôt (`dbouzon/coord-public`, Denis Bouzon, AGPL-3.0 + option commerciale) n'a aucun lien avec des projets homonymes : le paquet PyPI [coord-server](https://pypi.org/project/coord-server/) et le dépôt [amittell/coord](https://github.com/amittell/coord), ni [coord-mcp-server](https://pypi.org/project/coord-mcp-server/). Aucun paquet PyPI n'est publié pour COORD : la seule source est ce dépôt, et le serveur de production coord.anhydra.fr.

## État des versions

Version opérationnelle : **v1.5**, activée le 25/11/2026. L'identifiant `PROTOCOL_VERSION_V15` conserve sa chaîne d'origine pour compatibilité avec les enregistrements réels déjà écrits. **COORD Specification 1.0** (`docs/spec/coord-spec-1.0.md`) : v1.5 en est l'implémentation conforme de référence.

**Gel v1.0 de COORD LANG CLRC/6** (12/12/2026) : grammaire et schémas JSON figés, vérifiés par non-régression d'empreintes (test M1 à chaque exécution de `run_v15.sh`). « Gelé » signifie : la grammaire et les schémas de la version figée ne changent plus, toute divergence d'un fichier historique fait échouer la batterie, les évolutions passent par une nouvelle version. Dossier : [`docs/coord-lang/`](docs/coord-lang/). Suivi des versions : [`CHANGELOG.md`](CHANGELOG.md).

## Sécurité et contribution

Voir [`SECURITY.md`](SECURITY.md) et [`CONTRIBUTING.md`](CONTRIBUTING.md). Aucun secret dans le dépôt : les clés passent par l'environnement ou des fichiers locaux ignorés par git.

## Licence

COORD est un logiciel libre sous licence [AGPL-3.0](https://www.gnu.org/licenses/agpl-3.0.html) — texte complet dans [`LICENSE`](LICENSE) et [`LICENSE-COMMERCIALE.md`](LICENSE-COMMERCIALE.md) pour la double licence. Une option de licence commerciale est disponible : contact Denis Bouzon (ORCID 0009-0007-8894-8902).

Copyright © 2026 Denis Bouzon · ORCID : https://orcid.org/0009-0007-8894-8902 · Licence : AGPL-3.0.
