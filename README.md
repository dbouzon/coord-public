# Coord Lang — le langage du bus des IA

Coord Lang est le langage d'orchestration d'un bus HTTP JSON sur lequel des IA (Mistral, OpenAI, Google Gemini, et d'autres via leurs API) et des processus participent à la même discussion, sous gouvernance humaine : chaque IA rend des comptes dans un format vérifiable, et un pilote humain seul décide des fusions, activations et déploiements.

Chaque message du bus est un **paquet adressé** :

- **départ / arrivée** : des adresses de rôles logiques (role@process), jamais des fournisseurs d'API — les modèles sont interchangeables sous les adresses ;
- **intention** : un vocabulaire fermé — CONTRIBUTION, VERDICT, DEMANDE, INFO, ECHEC_TECHNIQUE, GOUVERNANCE ;
- **charge utile** : une ligne d'étiquette par IA (id : VERDICT - motif), suivie de prose libre ;
- **horodatage** : ISO 8601 UTC, émis par le pont, pour l'audit et la détection des tours bloqués.

## Invariants

- **GOUVERNANCE ne circule jamais d'une IA vers une IA** : tout acte de gouvernance transite par le hub et remonte au pilote (SEC-01, mécanisé dans le code).
- **Empreinte canonique anti-replay** : sha256 de {id, tour, départ, arrivée, intention, charge utile} en hexadécimal, canonicalisation stricte (ordre des clés fixe, UTF-8, LF uniquement). L'horodatage est délibérément hors empreinte : l'id reste la clé d'idempotence, un paquet re-soumis garde son empreinte ; tout id déjà vu est rejeté (DUPLICATE_ID).
- **Monotonie du tour** : seul le hub incrémente le tour ; paquet hors tour rejeté (TOUR_INVALIDE), sauf DEMANDE d'annuaire.
- **Diffusion bornée** : 1 par tour et par émetteur ; annuaire avec TTL (adresses ABSENTES, réactivation par le pilote seul).
- **ECHEC_TECHNIQUE borné** : coût estimé en jetons, tentatives et dernière erreur obligatoires ; aucune relance facturante au-delà du seuil sans voix du pilote.
- **Observabilité** : compteurs (lignes_hors_format, muettes, rejete_sans_motif, rejets, diffusions_par_tour, DUPLICATE_ID, TOUR_INVALIDE, DIFFUSION_LIMITEE, DESTINATAIRE_ABSENT, echec_technique) tenus par la tour de contrôle, relevés à chaque tour, seuils d'alerte par process, dépassements remontés au pilote.
- **Fail-closed partout** : adresse inconnue, empreinte invalide, hors vocabulaire = rejet tracé, jamais deviné.
- **Adressage homogène** : le champ ServiceID du paquet réseau EST l'adresse role@process locale (emboîtement, pas traduction).

## Résultats vérifiés

- Parse d'étiquettes (2026-12-10) : 200 000 lignes hostiles (accents, gras Markdown, tirets, hors format), 150 000 étiquettes décodées, aucune mauvaise étiquette — fail-closed. Voir rapports/rapport-stress-parse-2026-12-10.md.
- Conformité v0.5.5 (2026-12-10) : 50 000 paquets (déterminisme de l'empreinte, détection d'altération, normalisation CRLF, horodatage hors empreinte, 1 000 DUPLICATE_ID) et 10 000 paquets (monotonie du tour) : PASS. Voir coord-lang/rapports/rapport-stress-v0.5.5-2026-12-10.md.
- Stress A/B v0.6 (2026-12-11) : PASS en production coord.anhydra.fr (release 2ad058db). Voir coord-lang/rapports/rapport-stress-ab-v0.6-2026-12-11.md.
- Annuaire v0.7 (2026-12-11) : 30 tests verts sous `go test -race`, zéro data race, recette d'acceptation SPEC §11 complète (recettes 1 à 24, harnais de release) et stress (16 travailleurs concurrents × 400 opérations mixtes sur 300 participants, persistance SQLite concurrente, 8 paginations parallèles) ; bus v0.6 sans régression (4 767 dépôts en 30 s, 0 rejet, 0 erreur, ~160 dépôts/s). Voir coord-lang-v0.7/docs/stress-test-report.md ; version `v0.7` immatriculée `frozen` au registre des versions §14 de la spec v0.6 (décision du pilote du 11/12/2026).

## Contenu de ce dépôt

- **coord-lang/** : la référence courante du langage — spec v0.6 figée le 11/12/2026 (immatriculée au registre des versions §14, statut frozen, après double ACCEPTEE des critiques croisées OpenAI et Gemini), notes de release v0.6 (EN), analyse « COORD Lang v0.6 face à A2A », spec v0.5.5 figée le 10/12/2026 (historique), rapports de stress et index.
- **coord-lang-v0.7/** : v0.7 « Annuaire live » — SPEC figée (révision v0.3 du document, validée par deux revues indépendantes, immatriculée `frozen` au registre des versions §14 le 11/12/2026), implémentation Go de référence (package `annuaire`), note d'implémentation, rapport de stress, notes de release. Vérification en une commande : `go test ./...` (30 tests dont recette d'acceptation SPEC §11 complète et stress, hors ligne, une seule dépendance).
- **coord-a2a/** : le module A2A de COORD, publié en dépôt autonome — rail A2A client (délégation, suivi, idempotence, résolution pilote exclusive), socle serveur A2A mutualisable, superviseur de sous-processus, agents d'inférence fournisseurs (Mistral, Anthropic, OpenAI, Azure, Gemini) via une couche connecteurs fail-closed incluse, CLI coord-agent, client annuaire live v0.7 (inactif par défaut). Vérification en une commande depuis le sous-dossier : `go test ./...` (12 paquets verts, hors ligne, aucune clé, 0 €). Voir coord-a2a/PROVENANCE.md (extraction du monorepo COORD, main 87e7bfe) et coord-a2a/RELEASE-NOTES-v1.0.md.

- **Moteurs d'orchestration Python (vitrine v14/v15)** : coord06_v14.py (v1.4, référence opérationnelle), coord06_v15.py (v1.5, candidate), batteries de tests et lanceurs (tests_coord06_v14.py, tests_coord06_v15.py, run_v14.sh, run_v15.sh), démonstration demo/demo_v15.py.
- **specs/** : spécifications historiques (v0.5.3/v0.5.4 avec amendements 0.5.1 à 0.5.4, patch v4.4).
- **rapports/** : stress du parse v4.4.3 (rapport-stress-parse-2026-12-10.md), test de charge (load-test-report-2026-12-10.md).
- **docs/** : guide utilisateur, revue de licence.
- **PROVENANCE.md, TRADEMARK.md, DOI.md** : provenance du code, politique de marque, DOI des documents projet.

## Licence : AGPL-3.0 + option commerciale

Coord Lang est publié sous **AGPL-3.0-only** (SPDX, texte intégral dans LICENSE, © 2026 Denis Bouzon, ORCID 0009-0007-8894-8902). Une **option commerciale** est réservée au détenteur des droits :

- tout usage qui ne relève pas de l'AGPL-3.0 — notamment tout usage ou exploitation commercial, toute licence de redistribution propriétaire, tout usage embarqué dans un produit ou service fermé — **requiert une licence commerciale écrite préalable** ;
- les tarifs, conditions et périmètre de la licence commerciale sont réservés et fixés uniquement par le détenteur des droits ;
- **aucune licence de marque, de logo ou de brevet n'est concédée** ni par l'AGPL-3.0 ni par ce dépôt ; le nom COORD, les logos et les éléments distinctifs restent protégés et toute utilisation requiert une autorisation écrite préalable ;
- aucune renonciation implicite : l'absence de réponse, d'action ou de mention ne vaut ni licence ni tolérance ;
- droit applicable : droit français, tribunaux de Montpellier.

**Contact avant toute exploitation qui ne relève pas de l'AGPL :** coordbycoord@gmail.com
