# Spec Coord Lang v0.5 — langage d'orchestration du bus HTTP JSON

Version : v0.5.5. Date : 10/12/2026. Auteur : Vibe (Mistral), à la demande et sous gouvernance du pilote Denis Bouzon.

> **Statut : FIGÉE le 10/12/2026**, sur décision du pilote, après critiques croisées (OpenAI : ACCEPTEE ; Gemini : ACCEPTEE sans réserve). Version normative de référence. Post-figement du 10/12/2026 (décision pilote, retour IA tierce) : bandeau de statut et renvois documentaires, sans aucune modification normative du contenu.

## 1. Mission

Coord Lang est le langage d'orchestration d'un bus HTTP JSON unique, où les IA (via leurs API) et les process internes participent à la même discussion, sur le même rail, dans le même format.

Décisions fondatrices (10/12/2026) :
- Le banc BPE v1.3 (verdict PAS_PASSE du seuil de 30 % sur le gain total) clôt le volet compression : Coord Lang n'est plus un dialecte d'économie de jetons mais un contrat d'interopérabilité et de réception.
- Sur un bus interne (loopback), le débit n'est pas contraint. Contraintes réelles : latence des IA, coût des jetons côté API, attention du pilote. Format lisible, en clair, non compressé ; la redondance (en-têtes, empreintes) est de la robustesse gratuite.
- Les API sont interchangeables : les adresses désignent des rôles, jamais des fournisseurs.

## 2. Modèle général

```
BUS INTERNE (HTTP JSON, loopback)

[OpenAI] [Mistral] [Gemini]        <- des API, pas des pairs
     |        |        |
     +---+----+---+---+
         |  paquets adressés
         v
   [coordinatrice@systeme]         <- tour de contrôle : annuaire + écoute + arbitre, seule à livrer
         |
         v
   [process : ateliers, missions, réception, harnais]
         |
         v
   [pilote@coord]                  <- autorité : décisions GOUVERNANCE effectives à sa voix
```

Règle structurelle : une IA dépose des paquets adressés sur le bus ; elle n'établit jamais une connexion directe vers une autre API. L'adressage déclare une intention de dialogue ; le hub décide de la livraison.

## 3. Le paquet Coord

Tout message du bus est un paquet. En-tête externe écrit par le code (pont, process, hub), jamais composé par un LLM.

{
  "id": "0183f2a1-7c21-7abc-8f3d-2e9a1b4c5d6e",
  "tour": 14,
  "depart": "ia_redactrice@atelier-01",
  "arrivee": "ia_critique@atelier-01",
  "intention": "VERDICT",
  "horodatage": "2026-12-10T21:15:00Z",
  "empreinte": "sha256:<id+tour+depart+arrivee+intention+payload>",
  "payload": "<texte libre + lignes d'étiquette Coord Lang>"
}

### 3.1 Adresses (départ, arrivée)

Forme : role@process.
- role : ia_redactrice, ia_critique, ia_archiviste, coordinatrice, pilote, harnais-test... Identifiant logique, indépendant du fournisseur d'API qui le porte à un instant donné.
- process : contexte d'exécution : atelier-01, mission-71, systeme, coord. La même IA dans deux ateliers a deux adresses distinctes.
- Arrivées particulières : une adresse de process seule (atelier-01) = diffusion à tous les pairs du process ; coordinatrice@systeme = à arbitrer ; pilote@coord = remonte à l'humain.

### 3.2 Intentions (vocabulaire fermé)

- CONTRIBUTION : proposition de contenu — diffusée aux pairs du tour.
- VERDICT : étiquette sur une contribution — routée au process atelier.
- DEMANDE : question à une IA ou au hub — routée, jamais auto-exécutée.
- INFO : donnée, fil, contexte — publiée au destinataire.
- ECHEC_TECHNIQUE : échec pipeline/facturable — remonte à coordinatrice + pilote.
- GOUVERNANCE : décision, activation, déploiement — TOUJOURS via coordinatrice, remonte au pilote.

### 3.3 Empreinte

empreinte = sha256(id + tour + depart + arrivee + intention + payload) — forme consolidée par 11.1 ; l'horodatage en est exclu (voir 14.1). Couvre l'adressage : la destination d'un paquet ne peut pas être réécrite en route sans que cela soit détectable.

## 4. La charge utile (Coord Lang in-band, v4.5)

La charge utile reste du texte, seule partie produite par un LLM. Consigne v4.5 :

« Étiquette chaque IA attendue de ce tour, UNE ligne par IA au format "id : VERDICT - motif court", puis développe en prose naturelle en dessous si besoin. »

- Verdicts : INTEGRE, REJETE, RESERVE, RIEN_A_AJOUTER, ECHEC_TECHNIQUE. REJETE exige un motif (compteur rejete_sans_motif, v4.4.2).
- Parse v4.4.3 (atelierIndexSansAccent) : ids accentués, étiquettes accentuées, gras Markdown, tirets ; première étiquette gagne ; fail-closed (tour perdu, jamais de mauvaise étiquette).
- Fil corrigé (chatFilRecent, borne = nombre de messages, plafond 2048 octets/entrée) : étiquetage informé, environ 250 jetons/tour de surcoût assumé (M-COORD-ATELIER-TRANS-01).
- Objectif de conformité : « n'importe quelle API branchée produit des étiquettes décodables », mesuré par les compteurs existants (lignes_hors_format, muettes, rejete_sans_motif).

## 5. Règles de routage

1. Le hub ne route que ce qu'il sait adresser. Adresse inconnue = paquet rejeté en fail-closed avec trace, jamais devinée.
2. Intention GOUVERNANCE ne circule jamais d'une IA vers une IA : tout acte de gouvernance transite par coordinatrice@systeme et remonte au pilote (SEC-01).
3. Les IA déposent, la coordinatrice livre. Seul le hub initie des livraisons.
4. Une IA ne peut jamais créer, autoriser, reprendre ou clôturer une mission seule (mandat, SEC-01).
5. Destinataire absent ou injoignable = paquet conservé ou rejeté avec trace, jamais perdu silencieusement.

## 6. La tour de contrôle (coordinatrice@systeme)

1. Annuaire vivant : résolution d'adresses, état des tours, présence des pairs. Consultable par paquet DEMANDE, réponse en INFO.
2. Écoute permanente : reçoit tout en copie ; détecte tours bloqués, adresses mortes, accumulations de GOUVERNANCE.
3. Arbitre : quand on ne sait pas, la DEMANDE à la tour de contrôle est l'opération de secours universelle. « Ne pas savoir » n'est pas un échec, c'est un type de paquet.

Le pilote est l'autorité au-dessus de la tour : ses demandes ne sont jamais refusées, les décisions ne deviennent effectives qu'à sa voix.

## 7. Relations avec coordnet

Prolongement, pas concurrent. Même adressage (role@process), mêmes intentions, transportés en CBOR sur le rail A2A inter-agents (extension de go/internal/coordnet). Deux encodages, un langage :
- rail HTTP JSON : bus interne du présent (pont llmbridge, API LLM) ;
- rail CBOR coordnet : transport inter-agents natif, incluant à terme un type verdict_tour en champ structuré.

Cette spec ne modifie rien au périmètre de la mission en cours M-COORD-NET-02 (v0.41, issue #71).

## 8. Critères de validation

- A/B réel (1-2 ateliers réels, sous autorisation d'appels facturables du pilote) : la consigne v4.5 produit des étiquettes aussi fiables que v4.4.1 sur des modèles réels.
- Compteurs de production (lignes_hors_format, muettes, rejete_sans_motif, jetons d'étiquetage) dans leurs plages attendues.
- Tout delta de protocole (nouvelle intention, changement d'adresse) exige un verdict croisé avant fusion.

## 9. Héritage documentaire

- Patch Coord Lang v4.4 à v4.4.3 : journal Drive « Patch Coord Lang v4.4 — consigne d'étiquetage compacte (S+E2) — figé, fusionné, déployé », main 17bba16, release 17bba16b.
- Rapports post-déploiement v4.4.3 (Drive 07-Coord-Lang) : stress test PASS complet ; banc BPE v1.3 reproductible, verdict PAS_PASSE (artefact documenté, choix de gouvernance).
- Corrections : chatFilRecent (994a300), compteurs v4.4.2 (2b8d4b7), faille id accentué (1a670e7, 17bba16).



## 10. Amendments v0.5.1 (réponse à la critique OpenAI A_CORRIGER du 10/12/2026)

### 10.1 (Bloquant 1) Résolution de conflits pilote / coordinatrice

- Le pilote a toujours le dernier mot. La coordinatrice peut différer une livraison, jamais décider contre le pilote.
- En cas de désaccord, l'objet monte en GOUVERNANCE vers pilote@coord ; en attendant sa voix, la règle est le statu quo : rien ne change (fail-closed par défaut).
- Il n'existe donc pas d'état de conflit durable : soit le pilote tranche (délai de sa seule compétence), soit rien ne se passe. Ce point relève du mandat (SEC-01) et est déjà appliqué en production (fusions, activations, déploiements réservés au pilote).

### 10.2 (Bloquant 2) Réactivité de l'intention GOUVERNANCE

- Le transit obligatoire par coordinatrice@systeme est un chemin logique (traçabilité, non-circulation IA vers IA), pas un goulot : un paquet GOUVERNANCE est routé en priorité immédiate, sans file d'attente ni arbitrage préalable.
- Le pilote dispose en outre d'un accès direct hors bus (terminal root sur le VPS) : le verrou ne peut jamais le ralentir.
- Ce que le verrou interdit, c'est uniquement GOUVERNANCE directe d'une IA vers une IA (contournement de gouvernance), pas la réactivité.

### 10.3 (Majeur 1) Fail-closed, fonctionnement détaillé

- Un paquet rejeté (adresse inconnue, destinataire absent, empreinte invalide, hors vocabulaire d'intentions) n'est JAMAIS livré partiellement ni deviné.
- Chaque rejet produit une trace complète : id du paquet, départ/arrivée, intention, empreinte, motif du rejet, horodatage. Les traces sont conservées et consultables par le pilote.
- Un paquet rejeté est rejouable (re-soumission par l'émetteur ou le hub) sans duplication : l'id UUID v7 sert de clé d'idempotence.
- Compteur dédié alimenté par les rejets, surveillé comme les autres (lignes_hors_format, muettes, rejete_sans_motif).

### 10.4 (Majeur 2) Charge utile : texte libre, exceptions

- « Texte libre » = prose naturelle sans contrainte de forme, longueur ou style, en dessous des lignes d'étiquette. Aucun parsing de la prose ; seule la ligne d'étiquette est décodée.
- Exceptions et cas dégradés, déjà tranchés en production (parse v4.4.3, stress-testé) :
  - réponse sans ligne d'étiquette décodable = tour compté muet (non étiqueté), jamais un échec du tour ni une mauvaise étiquette ;
  - ligne d'étiquette hors cibles attendues = comptée lignes_hors_format, ignorée pour la réception ;
  - REJETE sans motif = compteur rejete_sans_motif, le verdict reste valide pour la réception ;
  - réponse vide ou erreur d'API = ECHEC_TECHNIQUE remonté à coordinatrice + pilote.
- Les intentions complexes ne demandent jamais de format de payload supplémentaire : la sémantique portée par l'intention suffit au routage ; la richesse reste dans la prose.

### 10.5 (Mineur 1) Glossaire

- paquet : unité de message du bus (en-tête + charge utile).
- role@process : adresse d'un pair ; rôle logique dans un contexte d'exécution.
- tour : cycle d'échange d'un atelier (une sollicitation, N réponses, réception).
- étiquette : ligne « id : VERDICT - motif » décodée par le parse.
- verdict : jugement de réception (INTEGRE, REJETE, RESERVE, RIEN_A_AJOUTER, ECHEC_TECHNIQUE).
- muette : réponse dont aucune étiquette n'a été décodée.
- fail-closed : en cas d'erreur ou d'ambiguïté, ne rien faire plutôt que risquer une mauvaise action.
- pilote : l'humain (Denis Bouzon), seule autorité de décision (SEC-01).

### 10.6 (Mineur 2) Impact coordnet sur la présente spec

- Aucun. Le bus HTTP JSON et cette spec restent inchangés tant que le rail CBOR n'est pas mis en service ; l'articulation (mêmes adresses, mêmes intentions) est un alignement de vocabulaire, pas une dépendance. La mission M-COORD-NET-02 (v0.41) ne lit ni ne modifie cette spec.



## 11. Amendments v0.5.2 (intégration de la critique d'état IA du 10/12/2026 soir)

### 11.1 (Bloquant 1) Empreinte et anti-replay

Remplace 3.3 et complète 10.3 : empreinte = sha256(id + tour + depart + arrivee + intention + payload). Un paquet rejoué, même avec un nouvel id, ne reproduit plus l'empreinte attendue du tour courant ; un id déjà vu est rejeté avec trace DUPLICATE_ID même si l'empreinte est valide. L'idempotence devient cryptographique, pas seulement logique.

### 11.2 (Bloquant 2) Monotonie du tour

Seule coordinatrice@systeme incrémente le tour d'un process. Tout paquet dont le tour diffère du tour courant du process est rejeté avec trace TOUR_INVALIDE (tour obsolète ou anticipé), sauf DEMANDE d'annuaire, qui est acceptée hors tour. Deux tours concurrents du même process ne peuvent donc pas coexister.

### 11.3 (Bloquant 3) Limitation de la diffusion

La diffusion (arrivée = process seul) est limitée à 1 paquet par tour et par émetteur ; au-delà, rejet avec trace DIFFUSION_LIMITEE. Compteur diffusions_par_tour surveillé comme les autres compteurs (lignes_hors_format, muettes, rejete_sans_motif, rejets). L'explosion combinatoire des diffusions en cascade est ainsi structurellement impossible.

### 11.4 (Majeur 4) Séparateur formel étiquettes / prose

Les lignes d'étiquette sont en tête de payload, jusqu'à la première ligne vide. Tout ce qui suit la première ligne vide est de la prose, jamais parsée. Un verdict cité en prose ne peut donc plus produire de faux positif d'étiquette. NB : ce point est un delta du parseur (v4.4.3 ne connaît pas ce séparateur) : il exigera un amendement v4.6 du parse avec tests de régression et verdict croisé avant tout déploiement ; la spec le fige comme contrat cible, le déploiement reste décision du pilote.

### 11.5 (Majeur 5) ECHEC_TECHNIQUE : coût et relance

Un paquet ECHEC_TECHNIQUE contient obligatoirement : cout_estime_jetons, tentatives, derniere_erreur. La coordinatrice ne relance jamais un ECHEC_TECHNIQUE dont cout_estime_jetons dépasse le seuil du process sans voix du pilote (fail-closed monétaire, cohérent avec la voûte du module connecteurs). Aucune boucle de retry facturante n'est possible.

### 11.6 (Majeur 6) TTL de l'annuaire

Toute adresse sans réponse depuis N tours (N défini par process, défaut 3) est marquée ABSENTE dans l'annuaire. Tout paquet vers une adresse ABSENTE est rejeté immédiatement, sans conservation, avec trace DESTINATAIRE_ABSENT. Seul le pilote peut réactiver une adresse.

### 11.7 (Mineur 7) Glossaire complété

- bus : le canal HTTP JSON unique où tous les paquets transitent, en loopback, jamais en direct IA vers IA.
- coordinatrice : coordinatrice@systeme, tour de contrôle, seule à livrer, jamais à décider contre le pilote.

### 11.8 (Mineur 8) Héritage : banc BPE v1.3 sourcé

Banc BPE v1.3 : rapport « Rapport banc BPE v1.3 — rejeu post-déploiement v4.4.3 — 10-12-2026.md » (Drive 07-Coord-Lang, id 1Yq_lorlFJPlgvpWtE9vIZCJMK5RfV8CxZDL4SW0FOBk). Verdict PAS_PASSE du seuil de 30 % sur le gain total ; gains totaux mesurés : 29,9 % (o200k_base), 29,3 % (cl100k_base), 28,3 % (mistral-tekken) ; minimums 23,1 / 22,6 / 21,9 %. Artefact reproductible (2 passages identiques).



## 12. Amendments v0.5.3 (intégration de la revue Gemini du 10/12/2026 soir)

### 12.1 (A) Sémantique et canonicalisation de l'empreinte

- L'empreinte atteste l'intégrité de CE paquet précis (lié à cet id et à ce tour) ; l'anti-replay repose, lui, sur le registre des id déjà vus (DUPLICATE_ID). Les deux mécanismes sont distincts et complémentaires ; un réémetteur qui régénère un id produit un nouveau paquet, donc une nouvelle empreinte, soumis au registre.
- Canonicalisation stricte avant hachage : sérialisation JSON des champs concaténés, ordre des clés fixe (id, tour, depart, arrivee, intention, payload), UTF-8, échappement JSON standard, fins de ligne LF uniquement dans le payload (normalisation CRLF -> LF avant hachage). Toute implémentation calcule le même sha256 sur le même message logique.

### 12.2 (B) Séparateur : cas dégradés et statut transitoire

- Si la première ligne du payload n'est pas une étiquette valide (ligne d'introduction du type « Voici mes étiquettes : »), elle est comptée lignes_hors_format et le parse continue ligne à ligne jusqu'à la première ligne vide, sans jamais deviner au-delà. Si aucune étiquette n'est décodée avant la ligne vide : réponse muette, fail-closed.
- Statut transitoire explicite : la règle du séparateur (11.4) n'est PAS ACTIVE en production tant que le parseur v4.6 n'est pas déployé. Jusqu'au déploiement (décision pilote), le comportement effectif reste celui du v4.4.3 (parsing de toutes les lignes, première étiquette gagne). La spec cible et le code déployé divergent temporairement de façon documentée et assumée.

### 12.3 (C) ECHEC_TECHNIQUE et TTL de l'annuaire

- Un ECHEC_TECHNIQUE n'est PAS compté comme une absence de réponse pour le TTL de l'annuaire : il signale une défaillance facturable/pipeline, pas la disparition du pair. Seule l'absence de réponse sans signalement alimente le compteur de TTL. Une latence ou un quota temporaire ne déclasse donc pas une adresse ; seule le pilote réactive une adresse ABSENTE.
- Champ d'horodatage ajouté à l'en-tête du paquet : horodatage ISO 8601 UTC, émis par le pont, pour l'audit et la détection des tours bloqués (la tour de contrôle s'appuie dessus pour l'annuaire et les tours).

### 12.4 (D) Vocabulaire et observabilité

- Frontière nette : jamais de nom de fournisseur dans les adresses ni dans les règles de routage ; uniquement des rôles logiques. Les fournisseurs n'apparaissent que dans la configuration du pont, jamais dans le langage.
- Section Observabilité et compteurs (référence unique) : lignes_hors_format, muettes, rejete_sans_motif, rejets (paquets), diffusions_par_tour, DUPLICATE_ID, TOUR_INVALIDE, DIFFUSION_LIMITEE, DESTINATAIRE_ABSENT, echec_technique. Toute section de la spec renvoie à cette liste ; les compteurs sont surveillés par le pilote comme les existants en production.



## 13. Amendments v0.5.4 — adressage homogène Coord Lang / Coord Net (décision pilote 10/12/2026 soir)
### 13.1 Principe : deux étages d'une même adresse

L'adressage Coord Lang est un adressage de livraison locale (bus HTTP JSON d'un nœud) ; l'adressage Coord Net est un adressage de routage inter-machines. Ils ne forment pas deux vocabulaires concurrents mais deux étages d'un espace de noms hiérarchique unique :

[NetworkID].[OrganizationID].[NodeID]  +  role@process
\___________ routage COORD Net ______/   \_ livraison Coord Lang _/

### 13.2 Règles normatives

1. Le champ ServiceID du Paquet Net (v0.44, champs De/Vers) EST l'adresse role@process de Coord Lang. Même forme, même sémantique. La correspondance est une inclusion, pas une table de traduction.
2. Livraison locale : sur le bus interne d'un nœud, l'adresse s'écrit sous forme abrégée role@process ; le préfixe réseau est implicite (soi-même).
3. Sortie de nœud : quand un paquet quitte le nœud (rail coordnet), la tour de contrôle résout l'adresse abrégée en adresse canonique complète (NetworkID, OrganizationID, NodeID, ServiceID). Le Paquet Net route jusqu'au NodeID ; le bus local du nœud de destination livre par role@process. Chaque couche ne lit que son étage : le Net ne connaît pas les rôles, le bus local ne connaît pas le routage.
4. Diffusion : la diffusion locale (arrivée = process seul) reste confinée au nœud ; toute diffusion inter-nœuds est un usage Net futur à spécifier explicitement, jamais héritée de la règle locale.
5. Actes : les intentions (CONTRIBUTION, VERDICT, DEMANDE, INFO, ECHEC_TECHNIQUE, GOUVERNANCE) sont la sémantique applicative portée par la charge utile ; les genres Net (tour1, tour2, fusion, correction, reponse) sont le vocabulaire de transport. Un paquet Net de genre reponse peut transporter une charge d'intention VERDICT. Jamais de conflit : étages distincts.
6. Les règles existantes (11.2 monotonie du tour, 11.3 limite de diffusion, empreinte anti-replay 11.1, TTL annuaire 11.6) s'appliquent à l'étage locale ; leur équivalent inter-nœuds relève de la spec coordnet et du registre hub (unicité des id, redistribution, échéances), sans redondance normative entre les deux étages.

### 13.3 Rectification de la section 7

La section 7 (relations avec coordnet) est rectifiée ainsi : coordnet est le prolongement du bus au-delà du nœud ; les adresses sont homogènes par emboîtement (ServiceID = role@process) ; les actes s'alignent par étage (intentions applicatives, genres de transport). Le pont est assuré par la résolution de la tour de contrôle (adresse abrégée -> adresse canonique). Aucune modification du wire v0.44 n'est requise par cet amendement.

### 13.4 Statut

Amendement normatif de la spec Coord Lang ; alignement documentaire coordnet à consigner lors de la fusion de mission/coordnet-v041 (note de conformité ServiceID). Sans effet sur le code déployé (bus HTTP JSON inchangé) ; sans delta du wire coordnet.

## 14. Amendments v0.5.5 — cohérence de l'exemple et observabilité (revue Meta IA du 10/12/2026)

La v0.5.4 a été validée INTEGRE par Meta IA avec deux remarques mineures, toutes deux vérifiées exactes contre le texte. Elles sont intégrées ici.

### 14.1 (Remarque 1) Horodatage : exemple du paquet et couverture par l'empreinte

- Le champ horodatage (introduit en 12.3) figure désormais dans l'exemple de paquet du §3 ; l'exemple d'empreinte du §3 est actualisé vers la forme consolidée 11.1. Un dev qui implémente depuis le §3 ne peut plus omettre le champ ni hacher l'ancienne forme.
- Tranchage : l'horodatage N'EST PAS couvert par l'empreinte. Justification : 10.3 fait de l'id la clé d'idempotence et autorise la re-soumission d'un paquet rejeté ; le même paquet re-soumis conserve id, tour et empreinte identiques, seul l'horodatage change (émis par le pont à l'instant de l'émission). Couvrir l'horodatage rendrait toute re-soumission invalide et contredirait 10.3. L'empreinte atteste l'intégrité du message logique ; l'horodatage atteste l'instant d'émission, à des fins d'audit et de détection des tours bloqués (12.3).
- Conséquence sur 12.1 : la liste de canonicalisation (id, tour, depart, arrivee, intention, payload) est inchangée ; l'horodatage en est explicitement exclu.

### 14.2 (Remarque 2) Observabilité : lieu, lecteur, fréquence

- Les compteurs (liste de référence 12.4) sont conservés par la tour de contrôle (coordinatrice@systeme) dans l'état du process, cumulés par tour et par process.
- Consultables par le pilote de deux façons : paquet DEMANDE à l'annuaire (réponse en INFO, §6.1) sur le bus, ou en direct via son terminal sur le VPS.
- Relevé à chaque tour. Seuils d'alerte définis par process dans la configuration de la tour de contrôle ; tout dépassement remonte à pilote@coord en GOUVERNANCE.

### 14.3 Statut

Amendements documentaires, sans effet sur le code déployé ni sur le wire v0.44. Statut : FIGÉE le 10/12/2026 par décision du pilote (OpenAI : ACCEPTEE ; Gemini : ACCEPTEE sans réserve). Figement et dépôt dans le repo : décision du pilote uniquement.

