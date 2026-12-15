# COORD

**Installation Linux et catalogue COORD Manager** — [Guide de distribution](packaging/README.md) · [Manifestes](packaging/modules/)

COORD est un logiciel serveur qui fait dialoguer des agents IA, des applications et des APIs sur un seul protocole, sous gouvernance humaine : un pilote décide seul des fusions, activations et déploiements. Une application, une API ou un agent IA y est un participant de même nature : même langage (Coord Lang), même annuaire, mêmes règles.

COORD est déployé côté serveur (VPS ou serveur local). Côté utilisateur, une seule brique est prévue : Coord Client, qui connecte des applications de son choix au serveur, sans toucher aux composants internes du serveur.

## État du projet

COORD est un **projet en cours de développement**, qui avance vers son objectif par missions successives sous gouvernance du pilote. Le pack Linux de cette branche est en recette. Le code, les batteries et les rapports sont publiés pour être vérifiés, rejoués et critiqués. L'avancement par module est donné plus bas, ce qui reste à faire est listé sans détour, et chaque version (v1.5 du moteur, gel v1.0 de Coord Lang CLRC/6) marque une étape franchie — pas une mise en produit.

## Pack serveur COORD

Le pack serveur regroupe les composants COORD et leurs prérequis pour un
serveur Linux. Le catalogue et les commandes de recette sont disponibles dans
cette branche. COORD Manager reste une proposition d’interface d’administration.

| Élément | Rôle | État dans cette livraison |
| --- | --- | --- |
| Moteur COORD, Pilot, Front, MCP, A2A, Connect, LLMBridge | Gouvernance, interface et raccordements | Construction ou installation de recette selon le composant |
| COORD Net, Lang et Pivot | Adressage, langage et adaptateurs | Bibliothèques Go intégrées, sans service autonome dans ce pack |
| COORD Rail | Moteur Python de référence | Bibliothèque installable |
| Git, curl, tar, GCC, Python 3, Go | Sources, archives et compilation | Prérequis système à détecter sur le serveur |
| Glances | Surveillance du serveur | Outil proposé, mode Web local à configurer séparément |
| Nginx | Serveur web et reverse proxy | Outil proposé, configuration et activation à valider |
| Pare-feu, dont UFW | Filtrage réseau | Inventaire préalable et activation sur décision de l’administrateur |

### Installation de recette Linux

Go et Python 3 sont nécessaires à la construction. La version minimale de Go
est indiquée dans les go.mod. Make est facultatif.

    make doctor
    make catalog
    make build MODULE=coord-front
    make test MODULE=coord-a2a
    make install MODULE=coord-front DESTDIR=/tmp/coord-stage
    make status MODULE=coord-front DESTDIR=/tmp/coord-stage
    make ports MODULE=coord-net

Le préfixe par défaut est /usr/local. DESTDIR prépare une installation
isolée. Le modèle systemd du front est livré dans le répertoire de partage ;
son activation et la configuration du serveur restent manuelles. Aucun
service ni pare-feu n’est activé par ces commandes.

Voir le [guide de distribution](packaging/README.md) et les
[manifestes JSON](packaging/modules/).

### COORD Manager, administration envisagée

L’interface prévue présentera les versions disponibles et installées, les
paramètres, les dépendances, les ports et les actions autorisées. Elle
proposera les outils système manquants à la carte après examen du plan.
Pour le pare-feu, elle recherchera d’abord les mécanismes existants. Une
activation UFW devra préserver l’accès SSH, vérifier les règles et prévoir
une récupération. Les ports 80 et 443 seront proposés uniquement si un accès
web public est demandé. Les ports internes resteront locaux par défaut.

Le catalogue fournit aujourd’hui les données de recette. L’interface
d’administration, l’auxiliaire privilégié et les opérations système
restent à réaliser et à qualifier. Les commandes de ce dépôt n’installent
aucun paquet APT.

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

## Le positionnement : descendre l'intelligence dans le protocole

L'IA actuelle vit presque entièrement au sommet de la pile ISO : tout passe
par HTTP + JSON + TLS (couches 6-7), avec la sémantique — qui parle, à qui,
quoi, pourquoi — reconstruite en texte à chaque échange, puis re-payée en
tokens à un LLM. Entre le flux de données et le protocole réseau, il n'existe
rien : ni session sémantique, ni présence, ni adressage métier, ni comptage.
C'est un désert protocolaire, et chaque intégration le rebouche en point à
point — d'où la prolifération des frameworks qui compensent en bibliothèque
ce qui manque en protocole.

COORD redescend l'intelligence dans la pile :

| Étage | État de l'art IA | COORD |
| --- | --- | --- |
| L7 sémantique | tout y vit (JSON, prompts, re-synthèse) | artefacts et verdicts seulement |
| L5-6 session/présentation | TLS et rien d'autre | Coord Lang : grammaire compacte, intentions, empreintes |
| L4 transport | HTTP/JSON générique | Coord Net : TCP, HELLO HMAC, sessions, trames TCC binaires |
| L3 adressage | URLs et clés d'API | annuaire : annonce, présence, heartbeat, gouvernance |
| Comptage | facturation LLM à l'aveugle | comptage par participant, voûte fail-closed |

Trois effets, mesurables ou déjà mesurés :

- **Compaction** : 62 à 64 % de tokens en moins sur le banc public rejouable
  (banc-bpe/) — la charge utile se compresse au niveau du protocole, pas
  seulement par la générosité d'un modèle.
- **Accélération** : trames binaires TCC au lieu de verbosités JSON
  re-sérialisées à chaque saut ; présence, adressage et heartbeat traités en
  déterminisme pur, sans inférence LLM.
- **Interopérabilité** : la porte d'entrée reste standard (A2A natif pour
  les tiers), le couloir interne est compact ; une application qui se
  raccorde devient un participant de même nature qu'une IA — c'est-à-dire
  un agent à part entière.

En une phrase : l'écosystème IA a tout poussé en haut de la pile ; COORD est
le premier à redescendre l'intelligence dans le protocole.

## Le bénéfice attendu

- Un participant s'annonce une fois ; le serveur gère présence, adressage et comptage.
- Paquets tracés : chaque paquet porte son intention et son identification ; un échange est reconstituable.
- Refus à l'entrée des paquets sans destinataire valide (fail-closed) ; objectif : aucun paquet perdu en route.
- Le déterminisme (présence, adressage, heartbeat) est traité sans inférence LLM ; les appels LLM ne portent que le travail de langage.
- Gain de trafic : le banc [`banc-bpe/`](banc-bpe/) mesure, en **tokens**, le passage de la consigne historique à la consigne COORD Lang : 62 à 64 % en moyenne, 59 % au pire cas, sur trois tokenizers publics. Réserves : la comparaison oppose deux consignes réelles à contenus différents (choix de conception), et la qualité des réponses n'est pas mesurée. Rapport : [`banc-bpe/banc-rapport.md`](banc-bpe/banc-rapport.md).

Ces points sont des objectifs de conception, associés à des mesures rejouables quand elles existent — pas des résultats acquis.

## Le business model

Logiciel libre sous licence [AGPL-3.0](LICENSE), avec **option de licence commerciale** : contact Denis Bouzon (ORCID 0009-0007-8894-8902). Le code, les batteries et les rapports sont publics ; les clés ne le sont jamais. Le développement est mené par des IA sous gouvernance humaine (le pilote seul fusionne, active et déploie), chaque mission laissant des preuves rejouables.

## Où on en est — versions et dernière mise à jour

| Module | Version | Dernière mise à jour | État |
| --- | --- | --- | --- |
| Moteur et gouvernance (Coord Core) | v1.5 | 15/12/2026 | opérationnel : batteries Python, moteur Go testé, gouvernance pilote |
| Coord Lang | v0.7 (travail) ; v1.0 CLRC/6 (gel) | 12/12/2026 | grammaire et schémas JSON gelés ; v0.7 testée avec race detector |
| Coord Annuaire | — | 15/12/2026 | développé et testé : registre, présence, historique |
| Coord A2A | v1.1.0-raccord | 15/12/2026 | rail opérationnel : idempotence, tâches durables, phases d'émission, registres pilotes D-1/D-2 |
| Coord Connect | — | 15/12/2026 | connecteurs OpenAI/Mistral, voûte monétaire fail-closed, adaptateurs simulés |
| Coord Front | — | 15/12/2026 | déployé et servi (interface du pilote) |
| Coord Client | spécifié | 15/12/2026 | spécification docs/architecture.md ; réalisation à venir |
| Compteur de trafic type Orpheus | spécifié | 15/12/2026 | spécifié ; réalisation à venir |
| Coord Net (routage inter-serveurs) | v0.45.5 | 13/12/2026 | rail réseau figé et testé : recettes R1-R20, stress P1-P9 9/9 PASS ; loopback seul, TLS avant toute sortie réseau |
| COORD Rail (moteur de référence) | moteur v1.1.1 ; spec v3.9 Intégrale (figée) | 15/12/2026 | validation PATCH séquentielle ; batteries 59/59 et 23/23 rejouables |

Matrice des endpoints A2A : docs/CONFORMITE-A2A.md. Chaque version marque une étape franchie, pas une mise en produit.

## Les modules en deux phrases

**Moteur et gouvernance (Coord Core)** — Le noyau fait tourner les missions, les verdicts et la machine d'états qui gouverne chaque cycle. Aucune IA ne peut créer, reprendre ou clôturer une mission seule : le pilote décide de tout, fail-closed partout.

**Coord Lang** — La grammaire compacte des consignes envoyées aux LLM, dont le gain en tokens est mesuré sur un banc public rejouable. La v1.0 CLRC/6 est gelée (grammaire et schémas JSON), la v0.7 de travail reste testée en continu.

**Coord Annuaire** — Le registre des participants avec présence, fiche et historique (hello, announce, heartbeat, withdraw). Un participant s'annonce une fois puis parle le même langage que tous les autres.

**Coord A2A** — Le connecteur HTTP JSON-RPC qui parle A2A natif (SendMessage, GetTask, CancelTask) avec idempotence par clé, tâches durables exigées et agents factices de qualification. La v1.1 Raccord ajoute les phases d'émission, la durabilité vérifiée avant toute projection, l'auto-réception refusée et les registres pilotes D-1/D-2.

**Coord Connect** — Les connecteurs vers les API LLM (OpenAI, Mistral) derrière la voûte monétaire fail-closed : réservation avant appel, tarifs bornés, secrets expurgés. Les adaptateurs simulés servent la qualification sans aucune dépense.

**Coord Front** — L'interface du pilote, déployée et servie sur le serveur de production. Elle expose missions, verdicts et gouvernance sans jamais détenir de secret.

**Coord Client** — La brique future côté utilisateur qui connecte des applications de son choix au serveur, sans toucher aux composants internes. Spécifiée dans docs/architecture.md, la réalisation reste à venir.

**Compteur de trafic type Orpheus** — Le comptage des échanges pour tracer et facturer l'usage de chaque participant. Spécifié, pas encore réalisé.

**Coord Net** — Le rail réseau TCP/IP des trames Coord Lang : coordinatrice sur port fixe, connecteurs en plage dédiée, HELLO vérifié par secret dérivé HMAC-SHA-256. V0.45.5 figée et éprouvée, loopback seul, TLS exigé avant toute sortie réseau.

**COORD Rail** — Le moteur de référence Python autonome du protocole RAIL : grammaire v1.1, machine d'états et enveloppe filaire TCC, avec tests de compatibilité v1.0. La spécification v3.9 Intégrale est figée et le moteur v1.1.1 couvre la validation séquentielle des corrections PATCH.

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

- **Packaging serveur** : les commandes de recette et les manifestes sont disponibles dans cette branche. Le déploiement complet et le COORD Manager restent à qualifier.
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
