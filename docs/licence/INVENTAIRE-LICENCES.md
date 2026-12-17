# Inventaire des licences

Hypothèses juridiques à valider par le juriste. Base main 639cdd3e9f6c6061b4ae6d8f8c74c5a7cd74165d.

INVENTAIRE-FICHIERS.tsv recense les 1 066 fichiers suivis au SHA de base, avec empreinte SHA-256, type indicatif, SPDX et mentions dans les 25 premières lignes, auteurs Git observés sur ce chemin. Une absence de mention ne tranche pas la licence. Les renommages ne sont pas suivis dans cette extraction. Les binaires ne sont pas analysés comme du texte. Les mentions peuvent être historiques ou décrire une autre œuvre.

La licence effective ci-dessous est une hypothèse de lecture, conditionnée par la titularité, les notices propres aux fichiers et les droits des tiers. La présence d'un LICENSE racine ne suffit pas à résoudre les contradictions.

| Périmètre | Déclaration et constat | Lecture effective provisoire | Core / Commun et réserve | Proposition |
|---|---|---|---|---|
| racine, moteurs coord06*, clrc6*, tests*, run*, Makefile | LICENSE AGPL v3 ; NOTICE et option commerciale ; PROVENANCE déclare double licence | AGPL v3 présumée, version exacte à confirmer si absence de « only » | moteur de référence public, correspondance avec Core à confirmer | isoler serveur et référence avant décision |
| coord-rail/ | LICENSE AGPL, LICENSE.md AGPL-3.0-only + option commerciale | AGPL-3.0-only déclaré | partiel possible, origine à vérifier | Apache pour protocole et tests indépendants |
| coord-lang/ | v0.7/docs/LICENSING.md AGPL + commercial | AGPL déclaré ; portée du module à confirmer | partiel possible | séparer protocole, bibliothèque et serveur |
| coord-net/ | pas de LICENSE dédié détecté ; voir TSV | racine présumée, en-têtes à confronter | partiel possible | Apache pour fil et clients |
| coord-connect/sdk/ | LICENCE.md AGPL + commercial ; en-têtes AGPL et Apache, notamment internal/jcs/vectors_test.go | conflit à résoudre fichier par fichier | annuaire et coordlang internes présents, identité avec Commun inconnue | Apache si droits établis ; séparer service |
| coord-pivot/ | README AGPL + commercial, go/internal/pivothub | AGPL présumée | hub serveur public, ne pas assimiler à Core privé | conserver historique, examiner périmètre futur |
| coord-a2a/ | v1.1.0-raccord/LICENSE AGPL, go.mod dépend a2a-go | AGPL déclarée, tiers distincts | code d'adaptation et annuaire présents | Apache pour adaptateurs détachables après audit |
| a2a/ | go.mod avec replace vers ../go | racine AGPL présumée | couplage direct au moteur | découpler avant reclassement |
| coord-bridge/ | v1.0 Python AGPL ; rapports marqués Apache | AGPL code présumé, rapport à qualifier | registre local public, identité Commun inconnue | bibliothèque Apache envisageable |
| go/ | go.mod coordengine, code interne moteur | AGPL racine présumée | moteur public ; internal/connecteurs/commun.go est un nom de fichier, identité avec module Commun non démontrée | garder serveur AGPL ou différer extraction |
| front/, index.html, assets/, logo.jpg | racine et en-têtes variables ; logos et PDF tiers possibles | code et œuvres à distinguer | frontal déjà public, statut commercial à confirmer | isoler client, notices et visuels |
| specs/, docs/, schemas/ | notices variables ; documents historiques et schémas | racine présumée sauf exceptions ; CC BY annoncée dans DOI.md pour documents projet | spécifications publiques | CC BY pour prose propre ; Apache pour schémas exécutables |
| mcp/, connecteur/, exp/ | code et expériences, exp/go.mod | racine présumée, dépendances tierces séparées | fonctions serveur possibles | classifier avant changement |
| pilot/, deploy/, packaging/, scripts/, tools/ | code, configuration et automatisation | racine présumée | présence de fonctions de déploiement, statut serveur à confirmer | conserver côté serveur sauf outils autonomes |
| banc-bpe/, demo/, implementations/, recette/, rapports/ | tests, exemples, rapports | racine présumée avec exceptions par en-tête | pas d'identité Core/Commun établie | Apache pour tests indépendants, CC BY pour prose |
| .github/, .gitignore et fichiers racine de gouvernance | règles et workflows | racine présumée pour contenu propre | aucun module serveur identifié | conserver règles existantes ou définir portée |
| NOTICE, PROVENANCE, TRADEMARK, DOI, LICENSE-COMMERCIALE | AGPL + commercial, mentions BSL résiduelles et affirmations de titularité | déclarations à vérifier | pas de preuve autonome de titularité | corriger ultérieurement après décision |

Le nom d'un fichier commun ne prouve pas l'existence du module privé Commun. Aucun dossier explicitement nommé Core ou Commun n'a été identifié. Aucun accès au code privé n'est nécessaire pour cette analyse. Le pilote doit confirmer l'identité des portions concernées.

## Contradictions prioritaires

- LICENSE contient le texte AGPL v3. NOTICE et PROVENANCE annoncent une option commerciale. LICENSE-COMMERCIALE.md décrit une option mais ne prouve ni mandat ni contrat signé.
- TRADEMARK.md cite BSL 1.1 et exige une autorisation générale pour tout usage du nom. DOI.md annonce encore BSL et une conversion datée. docs/revue-licence.md décrit une ancienne BSL. Conserver ce dernier comme historique daté.
- Le SDK coord-connect contient des mentions Apache dans des tests et AGPL dans d'autres sources. Sa notice LICENCE.md renvoie à la racine AGPL. Les tests ne suffisent pas à établir une licence Apache pour tout le module.
- Les modules Go n'ont pas de champ de licence normatif dans go.mod. Les chemins de module, replace locaux et notices de distribution doivent être examinés ensemble.
- PROVENANCE affirme l'absence de contribution externe. Le journal contient 376 commits Osnias-clearing et un commit vibemcp portant sur des binaires. Un compte Git ne prouve pas l'identité du titulaire. Examiner les droits sur les images importées.

## Versions et archives

Les quatre releases retournées par l'API GitHub sont v1.0.0, V1.0.1, V1.2.0 et 1.3.0. Le tag supplémentaire coord-connect/sdk/v0.6.4 est présent localement sans release correspondante dans cette liste. À chaque tag, le LICENSE racine est AGPL sauf V1.0.1 qui contient BSL 1.1. Les SHA des commits figurent ci-dessous. Le contenu exact de chaque archive et les notices locales restent à vérifier avant toute conclusion sur une copie déterminée.

| Tag | SHA commit | LICENSE racine |
|---|---|---|
| v1.0.0 | c4b01f5f6fb51266e496e881966af4a730103b3b | AGPL v3 |
| V1.0.1 | 6f8bf5fab3465689e8acf79fa28185ee91c0744c | BSL 1.1 |
| V1.2.0 | 58e6e0f0ca746790b5a24a932b5d23442abcece0 | AGPL v3 |
| 1.3.0 | 403987fa8e86ef754e3779c362078f4fb917e62d | AGPL v3 |
| coord-connect/sdk/v0.6.4 | 66974a44648ababeaffb6d551290fef37f992f86 | AGPL v3 |

Les deux DOI mentionnés dans DOI.md concernent le deck et les études de marché selon ce fichier. L'API Zenodo a refusé la consultation HTTP 403. Ni leur licence enregistrée ni l'existence d'archives logicielles Zenodo n'ont été vérifiées. Vérification humaine des notices et des fichiers déposés requise.

## Dépendances

DEPENDANCES-GO.tsv relève les versions déclarées dans les go.mod et les fichiers de licence racine des archives du proxy Go avec leur empreinte. Les deux modules remplacés localement sont signalés en 404 et doivent être traités comme code du dépôt. Les catégories BSD demandent une vérification des clauses et des notices imbriquées. Le LICENSE de modernc.org/sqlite ne couvre pas à lui seul tous les éléments de SQLite et du code généré. Un inventaire des licences embarquées et des actifs tiers reste requis avant distribution. Les modules déclarés ne constituent pas une preuve de l'ensemble des dépendances effectivement livrées.

## Reproduction

Depuis la racine du dépôt, relever `git rev-parse HEAD`, puis `git ls-files`, `git log --all --format='%an <%ae>'` et `git tag -l`. Pour une version, utiliser `git show TAG:LICENSE`. L'extraction du TSV de fichiers porte sur le SHA de base, avant ajout de ce dossier. Le proxy est https://proxy.golang.org/ et les URL exactes des archives figurent dans le TSV des dépendances. Les déclarations de droit et leur portée restent à valider par le juriste.
