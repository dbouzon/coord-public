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

## Résultats vérifiés (2026-12-10)

- Parse d'étiquettes : 200 000 lignes hostiles (accents, gras Markdown, tirets, hors format), 150 000 étiquettes décodées, aucune mauvaise étiquette — fail-closed. Voir rapports/rapport-stress-parse-2026-12-10.md.
- Conformité v0.5.5 : 50 000 paquets (déterminisme de l'empreinte, détection d'altération, normalisation CRLF, horodatage hors empreinte, 1 000 DUPLICATE_ID) et 10 000 paquets (monotonie du tour) : PASS. Voir rapports/rapport-stress-v0.5.5-2026-12-10.md.

## Contenu de ce dépôt

- coord-lang/ : la référence courante du langage — spec v0.5.5 figée le 10/12/2026 (critiques croisées : OpenAI ACCEPTEE, Gemini ACCEPTEE sans réserve), rapport de stress de conformité et index.
- specs/coord-lang-v0.5.3.md : spécification v0.5.4 (historique des amendements 0.5.1 à 0.5.4 inclus).
- specs/patch-coord-lang-v44.md : historique du patch v4.4 (consigne d'étiquetage compacte, parse tolérant).
- rapports/ : stress test du parse (v4.4.3) et test de charge (2026-12-10).

## Licence : AGPL-3.0 + option commerciale

Coord Lang est publié sous **AGPL-3.0-only** (SPDX, texte intégral dans LICENSE, © 2026 Denis Bouzon, ORCID 0009-0007-8894-8902). Une **option commerciale** est réservée au détenteur des droits :

- tout usage qui ne relève pas de l'AGPL-3.0 — notamment tout usage ou exploitation commercial, toute licence de redistribution propriétaire, tout usage embarqué dans un produit ou service fermé — **requiert une licence commerciale écrite préalable** ;
- les tarifs, conditions et périmètre de la licence commerciale sont réservés et fixés uniquement par le détenteur des droits ;
- **aucune licence de marque, de logo ou de brevet n'est concédée** ni par l'AGPL-3.0 ni par ce dépôt ; le nom COORD, les logos et les éléments distinctifs restent protégés et toute utilisation requiert une autorisation écrite préalable ;
- aucune renonciation implicite : l'absence de réponse, d'action ou de mention ne vaut ni licence ni tolérance ;
- droit applicable : droit français, tribunaux de Montpellier.

**Contact avant toute exploitation qui ne relève pas de l'AGPL :** coordbycoord@gmail.com
