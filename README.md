# COORD

> Coord Net Python : [correctif JSON/CBOR](coord-net/python/CHANGELOG.md), 50 tests Python locaux réussis. Qualification croisée du correctif sur VPS en attente.

## Implémentations Python Net, TCC et Lang — 20/12/2026

- [Net et TCC Python](coord-net/python/README.md) — CNET v2 et TCC v0.2, tests locaux reproductibles. Réception finale en attente.
- [Lang Python mémoire 0.8](coord-lang/python-v0.8-candidate/README.md) — candidat expérimental, sans SQLite. Qualification Go/Python et VPS en attente.

Les versions candidates restent distinctes des modules Go et des releases opérationnelles. Les notices de licence figurent dans chaque dossier.


Français | [English](README.en.md)

**Coordonner les IA et les applications autour d’une mission définie par l’humain.**

COORD est un serveur de coordination pour les tâches complexes. Vous définissez un objectif. Dans une chambre de mission, les IA et les applications peuvent échanger, confronter leurs analyses et produire un résultat traçable. Vous gardez la décision finale.

> 🚧 COORD est en développement et en qualification technique. Les capacités décrites ci-dessous constituent aussi une vision d’ensemble. Consultez l’état des modules pour leur disponibilité effective.

## État des lieux

Les IA répondent aux humains et les applications exposent leurs propres API. HTTP et JSON transportent de nombreux échanges, souvent avec du texte libre dans les messages. Des standards comme MCP et A2A facilitent déjà certaines intégrations.

Pour mener une mission impliquant plusieurs IA et applications, il faut encore organiser les échanges, les droits, les références et la reprise du travail.

## La problématique

Quand une IA envoie un message, le destinataire, l’intention et la place du message dans la mission peuvent être implicites ou dispersés entre plusieurs systèmes. Il faut souvent répéter du contexte et reconstruire la chronologie pour comprendre une décision.

Pour une analyse stratégique, un corpus documentaire ou un problème de code, l’utilisateur doit alors coordonner lui-même les participants.

## La solution COORD

COORD propose une chambre de mission commune. Les participants y échangent des trames structurées avec des intentions explicites, des identifiants et des références. TCC fournit l’enveloppe de transport. Les profils LANG et RAIL définissent les échanges selon leur périmètre.

Le serveur organise l’adressage et les échanges autorisés. Les références et les reçus aident à suivre la chronologie et les reprises. Des messages compacts peuvent éviter de répéter certaines informations. Les gains en octets et en latence restent à mesurer sur des missions comparables.

## Ce que vous y gagnez

- **Un objectif unique** — vous confiez une mission aux participants.
- **Des analyses confrontées** — une IA peut contester une proposition et une application fournir les données nécessaires.
- **Une chronologie consultable** — vous pouvez retrouver les contributions et les décisions selon les traces disponibles.
- **Le contrôle humain** — aucune IA n’est seule source de vérité. Vous arbitrez les désaccords et validez le résultat.

Par exemple, une IA analyse un ensemble de documents, une autre vérifie les conclusions et une application retrouve les pièces citées. Vous examinez la synthèse et les objections avant de décider.

## Rôle de ce dépôt : édition publique, pas un miroir

Ce dépôt est l'**édition publique** de COORD : des publications versionnées (Coord Lang, Coord Rail, Coord Pivot, Coord A2A, catalogue des API) et un **cliché du code figé** (voir [PROVENANCE.md](PROVENANCE.md)). Le développement continue dans le dépôt privé de développement, source de vérité ; il n'y a **aucune synchronisation automatique** entre les deux. Le code à la racine n'est pas tenu à jour au fil du développement : toute republication passe par un dossier versionné ou un nouveau cliché daté.

## État du projet

**Phase actuelle : développement et qualification technique. La phase commerciale n’est pas ouverte.** Les publications servent à examiner le code, reproduire les essais et recueillir des retours techniques. Aucune offre commerciale de COORD n’est actuellement lancée.

COORD est un **projet en cours de développement**, qui avance vers son objectif par missions successives sous gouvernance du pilote. Ce n'est pas aujourd'hui un produit à installer : le code, les batteries et les rapports sont publiés pour être vérifiés, rejoués et critiqués. L'avancement par module est donné plus bas, ce qui reste à faire est listé sans détour, et chaque version (v1.5 du moteur, gel v1.0 de Coord Lang CLRC/6) marque une étape franchie — pas une mise en produit.

## Pack serveur COORD

Le pack serveur regroupe les composants COORD et leurs prérequis pour un
serveur Linux. Le catalogue et les commandes de recette sont disponibles dans
ce dépôt. COORD Manager reste une proposition d’interface d’administration.

| Élément | Rôle | État dans cette livraison |
| --- | --- | --- |
| Moteur COORD, Pilot, Front, MCP, A2A, Connect, LLMBridge | Gouvernance, interface et raccordements | Construction ou installation de recette selon le composant |
| COORD Net, Lang et Pivot | Adressage, langage et adaptateurs | Bibliothèques Go intégrées, sans service autonome dans ce pack |
| COORD Rail | Moteur Python de référence | Bibliothèque installable |
| Git, curl, tar, GCC, Python 3, Go | Sources, archives et compilation | Prérequis système à détecter sur le serveur |
| Glances | Surveillance du serveur | Outil proposé, mode Web local à configurer séparément |
| Nginx | Serveur web et reverse proxy | Outil proposé, configuration et activation à valider |
| Pare-feu, dont UFW | Filtrage réseau | Inventaire préalable et activation sur décision de l’administrateur |

## Installation de recette Linux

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

## COORD Manager, administration envisagée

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

## Repères techniques

| Composant | Rôle |
| --- | --- |
| Coord Net | Connexions et adressage réseau |
| TCC | Enveloppe de transport |
| Coord Lang / Rail | Profils et règles d’échange |
| Coord Connect | Raccordement des applications |
| Coord A2A | Adaptation aux échanges A2A |
| Pilote | Décisions humaines de réception et d’activation |

## Licence et modèle économique envisagé

Logiciel libre sous licence [AGPL-3.0](LICENSE), avec **option de licence commerciale prévue** : contact Denis Bouzon (ORCID 0009-0007-8894-8902). Le code, les batteries et les rapports sont publics ; les clés ne le sont jamais. Le développement est mené par des IA sous gouvernance humaine (le pilote seul fusionne, active et déploie), chaque mission laissant des preuves rejouables.

## Où on en est — versions et dernière mise à jour

| Module | Version | Dernière mise à jour | État |
| --- | --- | --- | --- |
| Moteur et gouvernance (Coord Core) | v1.5 | 15/12/2026 | opérationnel : batteries Python, moteur Go testé, gouvernance pilote |
| Coord Lang | v0.7 (travail) ; v1.0 CLRC/6 (gel) ; contrat d’appel v0.1 | 16/12/2026 | sources Go, schémas d’appel et reprise testés |
| Coord Annuaire | — | 15/12/2026 | développé et testé : registre, présence, historique |
| Coord A2A | v1.1.1 | 18/12/2026 | rail opérationnel : idempotence, tâches durables, phases d'émission, registres pilotes D-1/D-2 |
| Coord Connect | — | 15/12/2026 | connecteurs OpenAI/Mistral, voûte monétaire fail-closed, adaptateurs simulés |
| Catalogue public des API LLM | v1.0.0 | 15/12/2026 | publié : 25 API, endpoints et tarifs publics relevés ; lu par le module Coord OpenAPI |
| Coord Front | — | 15/12/2026 | déployé et servi (interface du pilote) |
| Coord Net (transport TCP) | v0.47 | 16/12/2026 | CNET v2 / TCC v0.2 ; 32 authentifications et 50 sessions servies par port de connecteur ; loopback seul |
| COORD Rail (moteur de référence) | moteur v1.2.1 ; spec v3.9 Intégrale (figée) | 15/12/2026 | validation PATCH séquentielle ; batteries 59/59 et 23/23 rejouables |

Matrice des endpoints A2A : docs/CONFORMITE-A2A.md. Chaque version marque une étape franchie, pas une mise en produit.

## Modules développés et qualification

**Moteur et gouvernance (Coord Core)** — Le noyau fait tourner les missions, les verdicts et la machine d'états qui gouverne chaque cycle. Aucune IA ne peut créer, reprendre ou clôturer une mission seule : le pilote décide de tout, fail-closed partout.

**Coord Lang** — Le protocole d’échange décrit les intentions, les identifiants et les règles de traitement des messages. La v1.0 CLRC/6 est gelée pour sa grammaire et ses schémas JSON ; la v0.7 de travail dispose de tests Go.

Le contrat d’appel et de reprise v0.1 est disponible dans [la documentation](docs/coord-lang/contrat-appel-v0.1.md), avec les [sources Go](go/internal/coordlang/) et les [schémas JSON](schemas/call.schema.json).

**Coord Annuaire** — Le registre des participants avec présence, fiche et historique (hello, announce, heartbeat, withdraw). Un participant s'annonce une fois puis parle le même langage que tous les autres.

**Coord A2A** — Rail client et socle serveur JSON-RPC sur HTTP, avec découverte, envoi, suivi et annulation. Les agents Mistral et Claude Code et les adaptateurs d’inférence disposent de recettes locales simulées. La v1.1 Raccord ajoute les phases d’émission, la vérification de durabilité et le refus d’auto-réception. Voir la [matrice de qualification](docs/CONFORMITE-A2A.md) et les [notes v1.1](coord-a2a/RELEASE-NOTES-v1.1-raccord.md).

**Coord Connect** — Les connecteurs vers les API LLM (OpenAI, Mistral) derrière la voûte monétaire fail-closed : réservation avant appel, tarifs bornés, secrets expurgés. Les adaptateurs simulés servent la qualification sans aucune dépense.

**Coord Front** — L'interface du pilote, déployée et servie sur le serveur de production. Elle expose missions, verdicts et gouvernance sans jamais détenir de secret.



**Coord Net** — Le rail réseau TCP/IP des trames Coord Lang : coordinatrice sur port fixe, connecteurs en plage dédiée, HELLO vérifié par secret dérivé HMAC-SHA-256. V0.47 utilise CNET v2 et TCC v0.2. Chaque port de connecteur accueille jusqu’à 32 authentifications en cours et 50 sessions servies. Le loopback reste seul autorisé, TLS est requis avant toute sortie réseau. Voir [la recette v0.47](docs/coord-net-v0.47.md).

**COORD Rail** — Le moteur de référence Python autonome du protocole RAIL : grammaire v1.1, machine d'états et enveloppe filaire TCC, avec des tests de compatibilité v1.0. La spécification v3.9 Intégrale est figée et le moteur v1.1.1 couvre la validation séquentielle des corrections PATCH.

## Catalogue public des API LLM

Les API LLM connues de COORD (25 moteurs), leurs endpoints et leurs tarifs publics sont publiés dans [`docs/catalogue/api.json`](docs/catalogue/api.json), aussi lisible à l'adresse figée :

https://raw.githubusercontent.com/dbouzon/coord-public/main/docs/catalogue/api.json

Le module Coord OpenAPI lit ce fichier, et un bouton Refresh recharge la dernière version publiée ; aucun catalogue fournisseur n'est embarqué dans le module. Aucun tarif du catalogue n'est une garantie fournisseur : la grille contractuelle du compte fait foi, et un tarif `null` signale un tarif public non déterminé.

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

Le moteur de référence v1.2.1 couvre la validation séquentielle des corrections PATCH, la reprise après rejet restreinte et le rejet fail-closed des références collées. L’intégration réseau reste à la charge de l’application qui utilise le module.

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

## Limites de qualification et de déploiement

- **Packaging** : pack serveur Linux en recette (catalogue et commandes `make`) ; aucun paquet publié (ni PyPI, ni Docker, ni binaire), aucune activation systemd ni pare-feu par ces commandes.
- **Routage inter-serveurs** : transport local/déporté en place, rien entre deux serveurs COORD distants.
- **A2A** : streaming et notifications push non implémentés. La qualification avec une implémentation tierce indépendante reste à documenter. Voir la [matrice A2A](docs/CONFORMITE-A2A.md).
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
