# COORD-RAIL

Protocole de coordination inter-IA déterministe, compact et autonome (Régime 2), accompagné de son moteur d'exécution de référence (`coord_rail11.py`), de son enveloppe filaire TCC et de ses suites de validation/stress.

## 1. Vocation

COORD-RAIL a vocation à servir de couche d'échange structurée, sobre et déterministe entre agents/modèles IA dans des contextes où l'orchestration générique par prompts verbeux ou par harnesses lourds (HTTP/JSON/MCP) introduit du bruit, de l'ambiguïté d'état ou du surcoût :

- **Régime 2 strict** : fonctionnement inter-IA interne, autonome et isolé si nécessaire des couches supérieures, via un contrat d'initialisation explicite (HELLO / négociation de session et d'identifiant de langage).
- **Sobriété et densité** : grammaire compacte, verbes explicites, séparation nette entre flux filaire, rendu de présentation et machine d'états.
- **Déterminisme et fail-closed** : rejet explicite des trames hors bornes, des transitions invalides, des rejeux et des mutations ambiguës sans effet de bord silencieux sur l'état accepté.

## 2. Objectif technique

Garantir l'intégrité, l'ordre et la reproductibilité des échanges et mutations d'état entre pairs :

1. **Encadrement filaire et bornes strictes** :
   - Contrôle des tailles en octets (pas en caractères) : seuil filaire `RAIL_MAX = 5 710` octets (5 711 -> rejet `E_TAILLE`), seuil de présentation `PRES_MAX = 11 420` octets avec découpage numéroté (`[piece 1]`, `[piece 2]`, ...) lorsque le rendu dépasse la limite.
   - Enveloppe TCC (en-tête 45 octets + contrôle d'intégrité CRC-32 sur les altérations accidentelles ; détection de troncature, inversion de bit et longueurs aberrantes type `0xffffffff`).
2. **Séparation présentation vs fil** :
   - Préfixage `n|` appliqué uniquement aux lignes de corps (et aux lignes de PATCH traitées comme corps), jamais aux en-têtes ou intentions.
   - Retrait via `^\d+\|` avant tout calcul de taille ou CRC-32.
   - Gestion déterministe de la ligne `.` isolée et de l'échappement `..` en une seule passe, garantissant l'identité byte-exacte sur les allers-retours fil <-> présentation.
3. **Machine d'états et garde-fous** :
   - Séparation explicite de l'anti-rejeu (clé `(SOURCE_ID, MESSAGE_ID)`) et de l'ordonnancement/séquençage (`SEQUENCE`).
   - Gestion des réponses tardives (`ANS_TARDIF` sans réouverture illicite de `REQ`), interdiction de l'auto-acceptation / auto-confirmation (SEC-01 -> `E_DROIT`), plafonnement des relances (`RAPPEL_MAX`), et rejet post-clôture (`E_CLOS`).
4. **Édition chirurgicale (PATCH)** :
   - Application séquentielle des opérateurs (`=`, `+`, `-`, `~`) sur une copie de travail reflétant l'état muté pas à pas, avec protection par dry-run / non-mutation de la cible en cas d'échec (`E_REF`, `E_DROIT`, ambiguïté ou opérateur malformé).

## 3. Versioning

Le dépôt distingue la version du protocole/spécification et celle du moteur de référence :

- **Spécification du protocole** : v3.9 (figée ; empreinte SHA-256 de référence du document v3.9 Intégrale : `596f058286520c046117d8fc91fef7a4913f6cc6f154cfd3f5e998d30056adce`, 61 250 octets).
- **Version de trame / compatibilité filaire** : v1.1 (maintenue pour la compatibilité des vecteurs byte-exact et NACK cross-version).
- **Moteur d'exécution** (`coord-rail/coord_rail11.py`) : v1.1.1 (correctif de validation PATCH séquentielle sur copie de travail ; MD5 moteur v1.1 : `71c78069643d2562cfd1efb632042ad9` ; MD5 moteur v1.1.1 : `c7711abb210bdf68e8d40f8661054518`).

## 4. État des lieux

### Avancement et validation (15/12/2026)

- **Spécification v3.9** : gelée ; aucune modification de spécification requise par les essais en cours.
- **Mission M-COORD-RAIL-P11-01** (`coord_rail11.py` -> v1.1.1) :
  - Correction de `_check_patch` pour exécuter la validation de manière séquentielle sur une copie de travail (`work = list(target.body)`), éliminant le cas où un PATCH multi-opérateurs passait le check sur le corps d'origine mais échouait (`RailReject E_REF`) lors de `apply_patch` après décalage des lignes.
  - Branche dédiée sur le bare local VPS (`~/repos/coord.git`) : `mission/coord-rail-p11-01` (commits `988a9ed` pour le correctif v1.1.1 et `b96f406` pour le test de régression `test_patch_validation_sequentielle`).
  - **Fusion effectuée** : `main` avance `cb0ce7c` -> `347a16a` (merge `--no-ff`), miroir GitHub synchronisé via `backup-vers-github.sh` (BACKUP OK). Verdict pilote : ACK.
  - Suivi d'intégration : patch-candidat publié sur Google Drive (13-coord,-rail) et issue GitHub #108 (dbouzon/coord).
- **Suites de tests exécutées** :
  - Batterie moteur : 59/59 (incluant le test de régression séquentiel).
  - Batterie filaire TCC : 23/23.
  - Stress v1 : 7/7.
  - Batterie « Gemini 5 axes » (`coord_rail11_stress2.py`) : 36/36 (bornes octets/UTF-8/PRES_MAX, présentation/échappement, machine d'états/E_CLOS/SEC-01/ANS_TARDIF, PATCH séquentiel et cas d'erreur, rafale 300 trames / 780 695 octets en 10 ms, HELLO CBOR / Régime 2).
- **Stress indépendant** : rapport de stress filaire externe et banc associé archivés dans `docs/coord-rail/stress-independant/` (12 unittest verts, 600/600 rejets bit-flip, rejeu concurrent 1 accepté / 999 E_REPLAY).

### Points ouverts et limites connues

- **Verdicts IA** : les verdicts Gemini (via MCP) et OpenAI (via pont) sur le patch-candidat v1.1.1 restent à consigner dans le journal de la spec Drive ; la fusion a été décidée par le pilote (ACK).
- **Sécurité transport** : le CRC-32 détecte les altérations accidentelles, mais n'assure pas l'authentification ou la confidentialité ; celles-ci relèvent de la session (HELLO), de l'identité des pairs et de la couche transport/TLS.
- **Mesures système complémentaires** : les benchmarks de charge en atelier ne remplacent pas les mesures prolongées sur transport TCP réel, l'évaluation fine de la rétention mémoire de l'historique de rejeu ou le dimensionnement de production.

## 5. Organisation du dépôt et reproduction

- `coord-rail/coord_rail11.py` : moteur d'exécution de référence (v1.1.1).
- Suites de tests et harnais de stress : tests unitaires moteur, tests filaires TCC, stress v1 et batterie 5 axes (`coord_rail11_stress2.py`).
- Documentation et traçabilité : spécification COORD-RAIL v3.9 (`docs/coord-rail/coord-rail-v3-9-integrale.md`), rapports de tests et de missions (`docs/coord-rail/`), stress indépendant (`docs/coord-rail/stress-independant/`), journaux d'exécution.
- Les commandes exactes de lancement des suites unitaires et des scripts de stress sont regroupées dans le répertoire de tests / d'atelier selon l'environnement (local ou VPS).

## 6. Licence (AGPL-3.0 + Commerciale)

COORD-RAIL est distribué sous un modèle de double licence :

1. **Licence Open Source — GNU AGPL v3.0** :
   Le code source sous licence open source est mis à disposition sous les termes de la GNU Affero General Public License version 3.0 (voir le fichier `LICENSE` à la racine du dépôt). Toute utilisation, modification ou mise à disposition réseau/service sous ce régime doit respecter intégralement les obligations de l'AGPL-3.0.
2. **Licence Commerciale** :
   Pour les organisations ou projets souhaitant intégrer COORD-RAIL dans des produits propriétaires, des services fermés ou des environnements incompatibles avec les obligations de l'AGPL-3.0, une licence commerciale est disponible sur accord direct avec l'auteur / titulaire des droits.

### Notes de périmètre de licence

- **Titularité** : la double licence commerciale s'applique aux composants dont l'auteur détient les droits ; toute contribution externe doit être soumise dans un cadre compatible avec la double licence (ex. accord de contribution / DCO / CLA défini par le mainteneur).
- **Frontière code vs spécification** : la licence du code (AGPL-3.0 / commerciale) couvre l'implémentation logicielle et les outils associés ; le statut normatif de la spécification COORD-RAIL v3.9 reste rattaché aux règles de gouvernance et de version du protocole.
- **Contact licence commerciale** : voir les coordonnées de maintenance indiquées dans le dépôt ou l'issue de référence (dbouzon/coord).
