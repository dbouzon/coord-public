<!--
Copyright © 2026 Denis Bouzon | ORCID https://orcid.org/0009-0007-8894-8902 | SPDX-License-Identifier: AGPL-3.0-only
-->

# SPEC — Architecture du dépôt COORD — v0.2 (figée)

> Figure au lot documentaire de M-COORD-ARCHI-DEPOT-01 (issue #241). Source : SPEC Drive « Architecture du dépôt COORD — v0.2 », figée à l'identique. Base : main 5286b07. Aucun déplacement de source dans ce lot.

SPEC — Architecture du dépôt COORD
v0.2 — Candidate à contre-lecture et décision du pilote
Mission M-COORD-ARCHI-DEPOT-01 · Issue https://github.com/dbouzon/coord/issues/241
Base inventoriée : dbouzon/coord, main 5286b078656ff54efaa9e2ee774193bbee57cd0c. Relever un nouveau SHA au démarrage de chaque lot. Aucun déplacement de source n’est autorisé par cette spécification.
1. Finalité
Rendre COORD immédiatement lisible depuis la racine. Le serveur coordonne les missions sous l’autorité du pilote. Les protocoles sont autonomes, les applications serveur assurent les services et les interfaces raccordent les participants.
2. Arborescence cible
coord/
├── index.html              Présentation statique
├── README.md               Guide français
├── README.en.md            Guide anglais
├── CHANGELOG.md
├── LICENSE                 GNU AGPL-3.0
├── LICENSE-COMMERCIALE.md
├── NOTICE.md
├── PROVENANCE.md
├── SECURITY.md
├── CONTRIBUTING.md
├── protocols/
│   ├── coord-rail/         Python, spec, vectors
│   ├── coord-lang/         Python, spec, vectors
│   └── coord-net/          Python, spec, vectors
├── go/
│   ├── cmd/                Manager, Mission, Front, Connect…
│   └── internal/           Annuaire, missions, protocoles, services
├── interfaces/
│   ├── ai/                 Guides et contrats par fournisseur
│   │   ├── openai/
│   │   ├── mistral/
│   │   ├── anthropic/
│   │   ├── gemini/
│   │   └── local/
│   ├── web/
│   ├── firefox/
│   └── pilot/
├── docs/
├── tests/
├── demo/
└── ops/
Cette arborescence décrit la cible documentaire. Les sources Go exécutables restent dans le module Go et respectent les règles de visibilité internal. Les guides sous interfaces/ai/ pointent vers les adaptateurs exécutables ; leur déplacement hors du module Go n’est pas prévu. Les fichiers historiques nécessaires peuvent rester à la racine.
3. Responsabilités
protocols/ — Contrats, implémentations Python autonomes, schémas et vecteurs versionnés de Rail, Lang et Net. Utilisation sans serveur, SQLite ni processus permanent. Signaler les lacunes existantes sans développer de nouveaux protocoles dans ce lot.
go/ — Moteur et applications serveur. Coord Manager administre les modules, Coord Annuaire gère découverte et enregistrement, Coord Mission porte les états et décisions. SQLite appartient aux services qui persistent des données. Net transporte les trames, Lang structure les messages et Rail reste facultatif.
interfaces/ — Documentation et configuration des raccordements IA, interface web, Firefox en lecture seule et poste pilote. Secrets des fournisseurs côté serveur. Les adaptateurs exécutables restent dans go/ lorsqu’ils sont écrits en Go. MCP reste une interface facultative de consultation.
4. Correspondances proposées
coord-rail/, coord-lang/, coord-net/ → protocols/ par protocole après inventaire fichier par fichier. Les implémentations Go restent dans go/internal. Conserver les versions et les ressources nécessaires aux batteries.
coord-core/, coord06*.py, tests_*.py et run*.sh → conservation au lot 1. Tout déplacement ultérieur exige la vérification des manifestes historiques et des chemins codés en dur.
coord-connect/ → documentation du SDK autonome dans docs/ ou interfaces/ai/ selon son usage, et sources Go dans le module existant. Préserver son go.mod autonome et sa version embarquée. La destination précise sera proposée au lot 1.
coord-bridge/, connecteur/ → guides et configurations fournisseurs sous interfaces/ai/ ; code Go sous go/ en conservant ses imports. coord-commun/ → consommateurs Go à inventorier avant tout choix entre bibliothèque autonome et paquet interne.
coord-a2a/ et a2a/ → comparer les usages et dépendances ; conserver l’ancien arbre jusqu’à décision d’archivage. coord-pivot/ → inventorier les consommateurs avant classement historique.
mcp/ → documentation d’interface facultative, code du serveur dans son module actuel jusqu’à vérification des usages. front/, coord-plugin-firefoxe/, pilot/ → interfaces/web/, firefox/, pilot/ après contrôle des chemins et ressources embarquées.
docs/, schemas/, specs/ → docs/ et répertoires de protocoles selon propriété des contrats. Une seule source de référence par artefact, avec liens depuis les guides. Bancs et expérimentations → tests/ ou conservation documentée selon leurs usages.
deploy/, ops/, tools/ → ops/ pour l’exploitation et outillage adapté à sa fonction. Préserver les procédures existantes. implementations/ vide → suppression proposée après vérification des références. Les fichiers racine, notices et index restent visibles.
5. Règles de migration
R1 — Un lot réversible par PR. Chaque lot possède un SHA de départ, une liste de changements et une procédure de retour arrière.
R2 — Préserver le module Go coordengine, ses imports, les règles internal et les modules autonomes. Vérifier go:embed, chemins relatifs et fichiers de configuration.
R3 — Recenser au lot 1 les chemins codés en dur dans tous les lanceurs, tests, workflows, scripts, manifestes, liens Markdown et HTML. Livrer chemin source, référence, destination et adaptation prévue.
R4 — Descendre au niveau fichier pour Rail, Lang, Net et schemas. Classer chaque fichier en Python, spécification, vecteur, test, documentation ou ressource. Donner une destination unique ou une exception justifiée.
R5 — Préserver les commandes historiques depuis la racine et les empreintes des fichiers protégés par les manifestes. Adapter les contrôles d’intégrité uniquement sur décision explicite et conserver les preuves historiques.
R6 — Préserver AGPL-3.0-only et l’option commerciale pour les artefacts propres à COORD. Conserver les notices tierces et les exceptions AGPL-3.0-or-later existantes.
R7 — Séparer contrats, implémentations et services persistants. Éviter les copies concurrentes de spécifications.
R8 — Qualifier chaque lot sur VPS au SHA soumis. Consigner commandes, sorties, codes de retour et exclusions décidées par le pilote. GitHub sert de registre et de revue.
R9 — Signaler les lacunes d’autonomie et les défauts préexistants dans des issues séparées. Toute extension fonctionnelle exige une décision distincte.
R10 — Rapprocher les 22 vecteurs annoncés dans la spécification et les 25 du banc. Documenter les périmètres et conserver les résultats observés sans modifier silencieusement la norme.
6. Décisions proposées au pilote
D1 — Coord Connect : préserver le SDK autonome et sa version ; documenter son raccordement dans interfaces/ et garder ses sources Go dans un module compilable.
D2 — MCP : interface facultative de lecture seule. Documenter son contrat et ses usages avant tout déplacement.
D3 — Ancien a2a/ : conserver jusqu’à vérification des références et des différences avec coord-a2a/.
D4 — index.html à la racine, présentation statique avec parcours Essayer COORD et Implémenter les protocoles.
D5 — Versions Python historiques et lanceurs inchangés au lot 1.
D6 — Supprimer implementations/ vide si aucune référence ne l’utilise.
D7 — Conserver les décomptes contextualisés jusqu’au rapprochement des vecteurs.
7. Lots et réception
Lot 1 documentaire — Produire la matrice complète R3/R4, les décisions D1–D7 et le plan de lecture README FR/EN et index. Figer la spécification dans docs/ sur une branche de mission, puis soumettre une PR documentaire. Aucun déplacement de source.
Lots suivants — Après autorisation du pilote, déplacer progressivement selon la matrice validée. Une PR par lot, avec vérification des imports, des ressources, des liens, des licences et des batteries VPS. Fusion et activation réservées au pilote.
Réception OpenAI — Vérifier l’exhaustivité des correspondances, l’absence de conflits de chemins, les risques et les preuves au SHA soumis. Aucun PASS sans contrôle exécuté.
8. Sources et limites
Base d’inventaire : https://github.com/dbouzon/coord/tree/5286b078656ff54efaa9e2ee774193bbee57cd0c
La v0.2 enrichit la candidate v0.1. La matrice au niveau répertoire reste une proposition. L’inventaire détaillé R3/R4 et les résultats VPS seront produits dans le lot documentaire. Cette version ne déclenche aucune fusion ni publication.