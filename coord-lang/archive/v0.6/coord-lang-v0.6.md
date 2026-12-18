# Spec Coord Lang v0.6

Date : 11/12/2026. **Statut : frozen au registre (§14), figement décidé par le pilote le 11-12-2026** — les révisions 2 et 3 (menées sous le libellé provisoire « v0.5.6-consolidated ») ont reçu l'ACCEPTEE double des critiques croisées (OpenAI gpt-oss-120b et Gemini gemini-3.5-flash-lite, comptes rendus du 11/12/2026) ; le figement frozen reste l'acte exclusif du pilote. Par décision du pilote, la version s'immatricule `v0.6` — rupture wire justifiant un cran de version ; le libellé provisoire disparaît.
La révision 4 lève les contradictions relevées par la passe de critique de Claude Code : statut du vecteur d'empreinte (déjà aligné en r3), sémantique de `EN_RETARD`, et suppression de la migration d'empreintes (archives v0.5.5 en lecture seule). Les ajouts de la révision 4 sont marqués **[r4]**, ceux de la révision 3 **[r3]**, ceux de la révision 2 **[r2]**, ceux de la consolidation initiale **[nouveau]**.

**[r2] Immatriculation** : la version s'immatricule `v0.6` (décision pilote du 11/12/2026). Le travail a été mené sous le libellé provisoire « v0.5.6-consolidated » (révisions 1 à 4), conservé dans l'historique des critiques pour la traçabilité. La version « v0.5.6 » antérieure, en sommeil (immatriculation en cours, décision pilote), reste une entrée distincte du registre (§14) ; aucun écrasement n'a lieu. Remplace, une fois figée, la v0.5.5 (commit 34c5ee2) et ses amendements.

## 1. Mission

Coord Lang est le contrat d'interopérabilité et de réception d'un bus HTTP JSON unique entre les IA (via leurs API) et les process internes. Ce n'est plus un dialecte de compression (banc BPE v1.3 : PAS_PASSE du seuil de 30 % sur le gain total).

- Format lisible, en clair, non compressé.
- Les adresses désignent des rôles, jamais des fournisseurs. Les fournisseurs n'apparaissent que dans la configuration du pont.
- Une IA n'établit jamais de connexion directe vers une autre API.

## 2. Acteurs

- **Pont, process** : code qui écrit les en-têtes et appelle les modèles. Un LLM ne produit que du texte.
- **Tour de contrôle** (`coordinatrice@systeme`) : annuaire, livraison, compteurs. Seule à livrer. **[nouveau]** C'est du code déterministe, sans appel à un LLM ; un modèle qui étiquette est un pair comme un autre.
- **Pilote** (`pilote@coord`) : l'humain, seule autorité de décision (SEC-01). Il dispose aussi d'un accès hors bus.

## 3. Paquet

```
{"id": "UUIDv7", "lang_version": "0.6", "tour": 14,
 "depart": "role@process", "arrivee": "role@process",
 "intention": "VERDICT", "horodatage": "2026-12-10T21:15:00Z",
 "empreinte": "sha256-jcs:<hex>", "payload": "<texte>"}
```

**[nouveau]** Tous les champs sont obligatoires, aucun autre n'est admis, 1 Mio au plus, UTF-8. `role` et `process` suivent `[a-z0-9_-]{1,64}`. Un `process` seul en `arrivee` désigne une diffusion. `tour` est un entier positif ou nul. L'horodatage, ISO 8601 UTC, est émis par le pont.

**[r2]** `lang_version` identifie la version du langage (§14). Comme l'horodatage, il est exclu de l'empreinte, pour ne pas invalider le vecteur de test ni les archives.

**[r2]** Un paquet de plus de 1 Mio est rejeté `PAYLOAD_TROP_GROS` (413). Aucune fragmentation n'est prévue dans cette version ; un dépassement se traite par le canal hors bus du pilote.

### 3.1 Intentions (vocabulaire fermé)

| Intention | Sens |
| --- | --- |
| `CONTRIBUTION` | proposition de contenu, destinée aux pairs du tour |
| `VERDICT` | étiquettes, routées vers le process atelier |
| `DEMANDE` | question à une IA ou à la tour, jamais auto-exécutée |
| `INFO` | donnée, fil, contexte, réponse de l'annuaire |
| `ECHEC_TECHNIQUE` | échec facturable ou de pipeline, vers la tour et le pilote |
| `GOUVERNANCE` | décision, activation, déploiement, via la tour vers le pilote |

### 3.2 Empreinte

**[nouveau]** `empreinte` = SHA-256 du tableau JSON `[id,tour,depart,arrivee,intention,payload]`, sérialisé selon la RFC 8785 (JCS), sans espaces. Les `CRLF` du payload sont remplacés par `LF` avant hachage, et le payload transmis est cette forme normalisée. L'horodatage et `lang_version` sont exclus.

**[r2]** L'algorithme est versionné dans la valeur : `sha256-jcs:<hex>` pour cette spec ; les paquets acceptés sous v0.5.5 portent leur forme d'origine (`sha256:<hex>`, calculée selon la v0.5.5 §12.1). La tour rejette une empreinte d'algorithme inconnu par `EMPREINTE_ALGO_INCONNU` (400). Le rejet `EMPREINTE_INVALIDE` reste réservé à une empreinte d'algorithme annoncé mais incorrecte.

**[r4]** Archives v0.5.5 en lecture seule : la tour conserve, par `id`, l'algorithme utilisé à l'acceptation et ne recalcule, ne réécrit ni ne migre jamais une empreinte acceptée. Les archives v0.5.5 restent vérifiables et rejouables selon leur spec d'origine. Aucun outil de migration, aucune fenêtre de double calcul : les dépôts nouveaux n'admettent que `sha256-jcs`.

Attention en Go : `json.Marshal` échappe `<`, `>`, `&`, U+2028 et U+2029, ce que JCS ne fait pas. **[r2]** Le moteur Go doit donc utiliser un sérialiseur JCS conforme à la RFC 8785 (implémentation de référence validée, ex. `github.com/gowebpki/jcs`) ; tout encodeur maison doit passer le vecteur de test ci-dessous avant mise en service.

Vecteur de test obligatoire :

```
["0183f2a1-7c21-7abc-8f3d-2e9a1b4c5d6e",14,"ia_critique@atelier-01","atelier-01","VERDICT","m1 : INTEGRE - <clair> & précis\n"]
sha256-jcs:38c6499cc4ee02ad8e84d93e1fe70ce1c259380b410f9718acaab5aaed4922ff
```

**[r3]** La valeur canonique attendue est `sha256-jcs:38c6499cc4ee02ad8e84d93e1fe70ce1c259380b410f9718acaab5aaed4922ff` (hexadécimal minuscule, préfixe de l'algorithme conforme au §3.2). Le vecteur couvre la normalisation CRLF → LF : le récepteur remplace tout CRLF du payload reçu par LF avant calcul, puis vérifie l'empreinte (recette §12, item 9).

L'empreinte détecte une altération accidentelle ou une incohérence. Elle n'authentifie rien.

**[r2] Clause de non-déterminisme du rejeu.** Le rejeu garantit l'identité de l'`id`, de l'empreinte et du `payload` (intégrité syntaxique et structurelle). Il ne garantit en aucun cas l'idempotence sémantique des réponses produites par les IA : deux exécutions d'un même paquet sur un LLM peuvent diverger (température, version de modèle). Toute comparaison se fait au niveau de l'empreinte du paquet d'origine ; les écarts de sortie sont inhérents au modèle et ne constituent pas une violation du protocole.

## 4. Authentification **[nouveau]**

- Chaque émetteur a son jeton secret, transmis par `Authorization: Bearer`, y compris en loopback. Aucun LLM ne le voit.
- La tour associe chaque jeton aux adresses `depart` autorisées.
- Seul le jeton du pilote autorise `pilote@coord`. Aucun autre jeton ne couvre cette adresse ni `coordinatrice@systeme`. Les comptes de service ne peuvent pas lire le jeton du pilote.
- La tour conserve l'empreinte des jetons, sait les révoquer et n'en écrit aucun dans les journaux.
- **[r2]** Chaque jeton porte une expiration (`exp`) ; la rotation s'opère par le pilote via le canal d'administration de la tour, avec une période de grâce (défaut 24 h) où l'ancien jeton reste valable pour les dépôts en cours. Un jeton expiré est rejeté comme un jeton révoqué.

## 5. API du bus **[nouveau]**

| Route | Rôle |
| --- | --- |
| `POST /v1/paquets` | déposer : 202 accepté, sans corps ; sinon rejet avec son code |
| `GET /v1/boite?adresse=…` | le destinataire retire son prochain paquet : 200 ou 204 |
| `POST /v1/paquets/{id}/ack?adresse=…` | accuser réception : 200 |

**[r3]** Sémantique de l'acquittement : `id` inconnu ou déjà purgé → 404 `ADRESSE_INCONNUE` n'étant pas applicable, code `ACK_ID_INCONNU` ; `id` déjà acquitté par cette adresse → 409 `ACK_DEJA_FAIT` ; `adresse` non couverte par le jeton → 403 `EMETTEUR_NON_AUTORISE`. Un acquittement n'efface jamais la trace du paquet.

**[r2]** Contrat d'interface unifié : le moteur Go est aligné sur cette table (code 202 sans corps ; paramètre `adresse` seul, `address` refusé ; ack en `POST` avec `adresse` en query-string ; `requeueDelay` par défaut 30 s, exposé dans la configuration du service). Le pont gère le polling de sa boîte et son retry local fondé sur l'`id` ; aucune logique d'état métier ne côté serveur HTTP au-delà de ce qui est spécifié ici.

**[r2]** En-tête obligatoire `X-Coord-Lang-Version` sur chaque appel du bus ; sa valeur doit correspondre à une version connue du registre (§14), sinon rejet `VERSION_LANG_INCONNUE` (400).

Un jeton ne lit que ses propres adresses. Un paquet non acquitté après 30 s (réglable) est reproposé : le destinataire ignore un `id` déjà traité. Avant un appel facturable, il note cet `id` ; après un arrêt brutal, il signale un échec et ne rappelle pas le modèle.

## 6. Acceptation et rejet

La tour vérifie dans cet ordre, et s'arrête au premier échec :

| Contrôle | Code de rejet | HTTP |
| --- | --- | --- |
| jeton manquant, expiré ou révoqué | `EMETTEUR_NON_AUTORISE` | 401 |
| jeton valide mais `depart` non couvert | `EMETTEUR_NON_AUTORISE` | 403 |
| `X-Coord-Lang-Version` absent ou inconnu **[r2]** | `VERSION_LANG_INCONNUE` | 400 |
| concordance `lang_version` du paquet ⇄ `X-Coord-Lang-Version` **[r3]** | `FORMAT_INVALIDE` | 400 |
| version connue mais non `frozen` (production) **[r3]** | `VERSION_LANG_NON_FIGEE` | 403 |
| forme et taille (> 1 Mio : `PAYLOAD_TROP_GROS`) **[r2]** | `FORMAT_INVALIDE` / `PAYLOAD_TROP_GROS` | 400 / 413 |
| intention connue | `INTENTION_INCONNUE` | 400 |
| empreinte d'algorithme annoncé mais incorrecte | `EMPREINTE_INVALIDE` | 400 |
| empreinte d'algorithme inconnu **[r2]** | `EMPREINTE_ALGO_INCONNU` | 400 |
| `id` déjà accepté, même empreinte | `DUPLICATE_ID` | 409 |
| `id` déjà accepté, autre empreinte (alerte pilote) | `ID_CONFLIT` | 409 |
| tour | `TOUR_INVALIDE` | 409 |
| adresse connue | `ADRESSE_INCONNUE` | 404 |
| destinataire non `ABSENTE` | `DESTINATAIRE_ABSENT` | 409 |
| limite de diffusion | `DIFFUSION_LIMITEE` | 429 |

**[r2]** Les codes HTTP sont exacts : 401 pour un jeton absent, expiré ou révoqué ; 403 pour un jeton valide mais non autorisé pour l'adresse ; jamais un 400 générique à la place.

- Un rejet n'est jamais livré, même en partie. Sa trace conserve id, adresses, intention, empreinte, motif et horodatage.
- Seuls les paquets acceptés entrent au registre des `id`, qui survit au redémarrage. Un paquet rejeté peut être resoumis avec le même `id` et la même empreinte ; si un champ couvert change, il faut un nouvel `id`. **[r3]** Un rejet n'est jamais mis en cache négativement sur l'`id` : une resoumission avec le même `id` et la même empreinte, une fois la condition fautive levée (tour valide, destinataire revenu, etc.), est réévaluée intégralement dans l'ordre du tableau et peut être acceptée. Le registre des `id` ne conserve que les acceptations.
- Vérification et enregistrement forment une opération atomique, comme la création des copies à livrer.
- Un destinataire connu mais momentanément injoignable : le paquet accepté est conservé.

## 7. Tours, diffusion, présence

Seule la tour incrémente le tour d'un process.

| Paquet | Tour passé | Tour futur |
| --- | --- | --- |
| `ECHEC_TECHNIQUE` | accepté, `EN_RETARD` | rejeté |
| `GOUVERNANCE` du pilote | accepté | accepté |
| autre `GOUVERNANCE` | transmise au pilote, `EN_RETARD` | rejetée |
| `DEMANDE` à la tour (annuaire) | acceptée | acceptée |
| tout autre paquet | rejeté | rejeté |

Un paquet `EN_RETARD` ne change pas le tour et ne déclenche aucune relance.

**[r2]** Un paquet `EN_RETARD` est livré immédiatement avec ce statut, sans modification ni relance : `payload` et `empreinte` sont inchangés, le champ `tour` ne bouge pas. Le statut est visible dans les réponses de `GET /v1/boite` (champ `statut`).

- Diffusion : un paquet par tour et par émetteur, remis une fois à chaque pair non `ABSENTE` du process. **[r3]** Un second paquet de diffusion du même émetteur pour le même tour est rejeté `DIFFUSION_LIMITEE` (429), cf. §6.
- Une adresse attendue, muette sans signalement pendant N tours consécutifs (défaut 3), devient `ABSENTE`. Un `ECHEC_TECHNIQUE` ne compte pas comme silence. Seul le pilote réactive.

## 8. Gouvernance et échecs

- Une `GOUVERNANCE` ne circule jamais d'IA à IA. Elle est routée sans file d'attente vers le pilote.
- Émise par un autre que le pilote, c'est une demande, sans effet sans sa décision. En attendant : statu quo.
- Une IA ne peut ni créer, ni autoriser, ni reprendre, ni clôturer seule une mission. La tour peut différer une livraison, jamais décider contre le pilote.
- Le payload d'un `ECHEC_TECHNIQUE` est un objet JSON écrit par le code : `cout_estime_jetons`, `tentatives`, `derniere_erreur`. **[r2]** `derniere_erreur` porte un code standardisé : `LLM_TIMEOUT`, `LLM_RATE_LIMIT`, `LLM_INVALID_RESPONSE`, `EMPREINTE_ALGO_INCONNU`, ou `AUTRE`. Au-dessus du seuil de coût du process, aucune relance sans le pilote. Le nombre de tentatives est plafonné par process.

## 9. Étiquetage

Consigne v4.6 :

> Commence directement par les étiquettes, sans introduction : UNE ligne par IA attendue, au format « id : VERDICT - motif court », sans ligne vide entre elles. Laisse ensuite UNE ligne vide, puis développe en prose si besoin.

- Verdicts : `INTEGRE`, `REJETE`, `RESERVE`, `RIEN_A_AJOUTER`, `ECHEC_TECHNIQUE`.
- Tolérances conservées : accents, gras Markdown, tirets. La première étiquette d'un id gagne.
- Lignes vides en tête ignorées. Exception unique : un premier bloc d'une seule ligne finissant par « : », sans étiquette, est compté `lignes_hors_format` et le bloc suivant est lu. Ensuite, rien n'est lu après la ligne vide.
- Ligne invalide ou cible inattendue : `lignes_hors_format`. Aucune étiquette : réponse `muettes`, sans deviner.
- `REJETE` sans motif : compté `rejete_sans_motif`, le verdict reste valide.
- Réponse vide ou erreur d'API : `ECHEC_TECHNIQUE`.

**[nouveau]** Fil transmis à l'étiqueteur : chaque contribution à étiqueter est entière. Les autres entrées sont plafonnées à 2048 octets, coupées sur une frontière UTF-8 et marquées « [TRONQUÉ] ». **[r2]** La coupe recule jusqu'au dernier caractère UTF-8 complet : jamais de césure au milieu d'un caractère multioctet ; l'implémentation est testée contre ce cas. Si l'ensemble dépasse la limite du modèle, `ECHEC_TECHNIQUE`, jamais de coupe silencieuse. Le surcoût en jetons est à mesurer.

La consigne et le parseur v4.6 sont déployés ensemble. D'ici là, le comportement v4.4.3 reste en vigueur.

## 10. Observabilité

Compteurs tenus par la tour, par process et par tour : `lignes_hors_format`, `muettes`, `rejete_sans_motif`, `rejets` (ventilés par code du §6), `diffusions_par_tour`, `en_retard`, `echec_technique`. Relevé à chaque tour ; les seuils sont configurés par process et leur dépassement remonte au pilote. **[r2]** La tour expose ces compteurs sur un endpoint `/metrics` au format Prometheus, en loopback uniquement, pour la surveillance automatisée. **[r3]** Cardinalité des labels maîtrisée : seuls `process`, `tour`, `code` et `intention` sont admis comme labels ; jamais `id` de paquet, jamais d'adresse individuelle d'émetteur, afin d'éviter une explosion de séries.

## 11. COORD Net

- Adresse complète : `[NetworkID].[OrganizationID].[NodeID]` + `role@process`. En local, le préfixe est implicite.
- Le `ServiceID` du paquet Net est l'adresse `role@process`. Le réseau route sur le `NodeID` et transporte le `ServiceID` sans l'interpréter.
- Les intentions sont applicatives ; les genres Net (`tour1`, `tour2`, `fusion`, `correction`, `reponse`) relèvent du transport.
- La diffusion reste locale. **[nouveau]** Un paquet venu d'un autre nœud ne peut jamais valoir décision du pilote ; la tour de destination applique ses propres autorisations.
- **[r2]** Matrice de correspondance `role@process` ⇄ `ServiceID` à annexer avant toute mise en service multi-nœuds ; sans elle, la mise en service Net est refusée.
- **À vérifier avant fusion :** compatibilité avec le format réel (v0.44) et la mission M-COORD-NET-02. Cette spec ne modifie pas ce format.

## 12. Recette

1. Vecteur d'empreinte du §3.2 reproduit.
2. Jeton absent ou révoqué rejeté ; un pont se déclarant `pilote@coord` rejeté.
3. Rejet puis resoumission corrigée côté annuaire : une seule acceptation. Deux dépôts simultanés : idem.
4. Redémarrage : aucun paquet accepté perdu, aucun `id` réaccepté.
5. Chaque ligne du tableau des tours.
6. Étiquetage : introduction, lignes vides en tête, verdict cité en prose, contribution de plus de 2048 octets.
7. A/B réel (1 à 2 ateliers, appels autorisés par le pilote) : fiabilité au moins égale à la v4.4.3.
8. **[r2]** Troncature sur caractère multioctet : la coupe recule au caractère complet ; le marquage « [TRONQUÉ] » suit.
9. **[r2]** Empreinte : rejet d'un algorithme inconnu ; lecture en lecture seule d'une archive v0.5.5, sans recalcul ni réécriture.
10. **[r2]** Bus : 202 sans corps ; `address` refusé ; ack par `POST` + `adresse` ; `X-Coord-Lang-Version` absent → 400 ; paquet > 1 Mio → 413.
11. **[r2]** `EN_RETARD` : livraison immédiate avec statut, `payload` et `empreinte` inchangés, `tour` invariant.
12. **[r2]** Registre des versions (§14) : dépôt d'une version non figée refusé hors statut `frozen` pour la production.
13. **[r3]** Acquittements : `id` inconnu → 404, déjà acquitté → 409, adresse non couverte → 403.
14. **[r3]** Resoumission après rejet conditionnel (tour ou destinataire redevenus valides) : acceptation possible, aucun cache négatif sur l'`id`.
15. **[r3]** Normalisation CRLF → LF du payload reçu avant calcul d'empreinte, vérifiée sur le vecteur du §3.2.
16. **[r3]** `/metrics` : labels limités à `process`, `tour`, `code`, `intention` ; présence interdite de `id` ou d'adresse dans les séries.

## 13. Ordre de réalisation et validation

1. Paquet, empreinte, acceptation et registre, avec un pont simulé.
2. API, authentification, tours et compteurs.
3. Étiquetage v4.6, puis A/B réel.

Figement sur décision du pilote, après critique croisée par des destinations dont le modèle réel a été vérifié. Tout changement de protocole ultérieur crée une nouvelle version.

## 14. Immatriculation et versionnage **[r2]**

- Registre tenu par la tour : chaque version du langage y est associée à un statut parmi `draft`, `pending`, `frozen`, et à l'empreinte de sa spec (`spec_hash`).
- Toute spec candidate naît `draft` ; la critique croisée la fait passer `pending` ; le figement en `frozen` est l'acte exclusif du pilote.
- Un paquet portant une `lang_version` inconnue du registre est rejeté (§6). En production, seules les versions `frozen` sont acceptées ; les ateliers de test peuvent être configurés pour admettre une `draft` ou `pending`, sur décision écrite du pilote.
- La présente spec s'immatricule `v0.6` (décision pilote du 11/12/2026, après double ACCEPTEE des critiques croisées) et se fige `frozen` (acte du pilote, 11-12-2026), après implémentation, recette §12 et stress A/B verts. L'entrée « v0.5.6 » en sommeil demeure, distincte ; sa reprise ou sa clôture relève du pilote seul.
- Le champ `lang_version` du paquet et l'en-tête `X-Coord-Lang-Version` doivent coïncider ; toute divergence est rejetée `FORMAT_INVALIDE`.
