# Plan de migration proposé

Aucune modification de licence n'est exécutée dans cette mission. Toutes les mesures sont conditionnées aux décisions L1 à L6, à la validation juridique et à un inventaire de titularité. Le pilote autorise séparément l'application et la publication.

| Chemin | Fichiers à créer ou modifier lors d'une mission ultérieure |
|---|---|
| racine | LICENSE, NOTICE.md, LICENSE-COMMERCIALE.md, PROVENANCE.md, README.md, README.en.md, DOI.md, TRADEMARK.md, CONTRIBUTING.md et matrice des périmètres ; conserver le texte AGPL pour les parties concernées |
| coord-rail/ | LICENSE, LICENSE.md, LICENSE-COMMERCIALE.md, README ; séparer moteur et vecteurs avant de proposer Apache aux fichiers éligibles |
| coord-lang/ | v0.7/docs/LICENSING.md, v0.7/README.md si présent, v0.7/LICENSE à créer ; distinguer serveur annuaire et protocole |
| coord-net/ | LICENSE et notice de périmètre à créer, README existant à vérifier ; Apache pour fil et clients éligibles |
| coord-connect/sdk/ | LICENSE à créer, LICENCE.md, README.md, README.en.md, en-têtes et notices de internal/ et cmd/ ; isoler le service avant tout passage à Apache |
| coord-a2a/v1.1.0-raccord/ | LICENSE, PROVENANCE.md, README.md, NOTICE à créer si nécessaire ; examiner socle/, annuaire/, internal/ et go.mod |
| a2a/ | LICENSE et README à vérifier ou créer, go.mod et imports ; découpler replace vers ../go avant reclassement |
| coord-pivot/ | LICENSE et NOTICE à créer si nécessaire, README.md, go/internal/pivothub/ ; hub serveur à classifier |
| coord-bridge/ | v1.0/LICENSE à créer, README.md, README.en.md, en-têtes Python et contract/ ; distinguer adaptateur et registre |
| go/, racine Python, pilot/ | LICENSE et NOTICE locaux si distribués séparément ; conserver AGPL des moteurs publics ; Core/Commun à identifier dans le registre privé |
| front/, index.html, assets/ | LICENSE local à créer pour code éligible, notices des logos et images, README ; distinguer visuels, code client et serveur |
| mcp/, connecteur/, exp/ | LICENSE et NOTICE selon distribution, README, go.mod ; vérifier couplage et dépendances avant choix |
| specs/, docs/spec/, docs/coord-rail/, docs/coord-lang/ | notice de licence par document et attribution CC BY proposée ; conserver les historiques datés |
| schemas/, vectors dans les modules, docs/conformite-v15/ | LICENSE Apache et NOTICE à créer si éligibles ; en-têtes pour code, fichier de périmètre adjacent pour JSON |
| deploy/, packaging/, scripts/, tools/, .github/ | notices selon fichiers, README et règles de CI ; déploiement serveur à classifier |
| banc-bpe/, demo/, implementations/, recette/, rapports/ | notices par type, tests et code Apache si autonomes, prose CC BY si originale |
| actifs tiers | conserver notices et licences originales, obtenir autorisation ou retirer les éléments sans preuve |

## Ordre

1. Confirmer périmètres et droits par fichier. Identifier les versions déjà distribuées et leurs notices. Conserver les anciens tags et archives.
2. Faire valider CLA, engagement de brevets, marque et règles de frontière. Mettre en place la signature privée avant contributions serveur.
3. Créer une branche de migration distincte. Séparer les dépendances entre modules. Appliquer les textes et en-têtes uniquement aux fichiers approuvés. Utiliser SPDX-License-Identifier avec identifiant précis et préserver les notices tierces et shebang.
4. Vérifier les fichiers LICENSE accessibles depuis chaque module Go, les archives autonomes, les imports, les notices, les tests et les README FR/EN. Réconcilier DOI.md et TRADEMARK.md avec les faits vérifiés.
5. Préparer les métadonnées CITATION.cff ou .zenodo.json pour la prochaine version. Zenodo privilégie .zenodo.json si les deux existent. Vérifier les licences réellement présentes dans l'archive et les métadonnées. Le pilote décide du tag, de la release et du dépôt.

Une nouvelle licence ne retire pas les droits déjà accordés sur les copies antérieures. Une archive existante garde ses fichiers et ses métadonnées historiques. Toute correction de métadonnées Zenodo demande une décision et une vérification distinctes.
