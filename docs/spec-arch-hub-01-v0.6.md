# SPEC-ARCH-HUB-01 — Hub d’inférence LLMBridge, rail COORD Lang et relais Coord-Connect

**Version :** v0.6 — candidate au gel, prête pour l’implémentation
**Date :** 12 décembre 2026
**Statut :** GELÉE le 12/12/2026 par décision du pilote — ne vaut ni activation ni autorisation de déploiement
**Remplace :** SPEC-ARCH-HUB-01 v0.5, conservée comme historique
**Décision d’architecture visée :** LLMBridge est conservé comme hub unique des inférences nominales ; COORD Lang est le rail de gouvernance ; le relais `coord-connectd` raccorde l’entrée MCP au rail ; l’agent T2 consomme les demandes et appelle le hub.
**Base de code examinée :** `dbouzon/coord`, branche `main`, SHA `03f930a22d6a5da4d3e62b4c28f2147b3cbb280e`.
**Corrections intégrées :** critique Claude du 12/12/2026 (B1 à B3, M4 à M10, m11 à m14), revue des points 1 à 5 de la v0.5 (relance autorisée par le hub, chemin de résolution, magasin de résultats, empreintes déterministes, codes d’erreur et suspension) et vérification des écarts au SHA de base (§11.1), arbitrées et validées par le pilote le 12/12/2026.

## 1. Objet et résultat attendu

La présente spécification définit les frontières et les échanges entre quatre composants qui ont des responsabilités distinctes :

1. le **bus COORD Lang**, rail de messages, de gouvernance et de suivi des participants ;
2. le **relais `coord-connectd`**, façade d’entrée et de sortie entre le serveur MCP et le bus ;
3. l’**agent T2**, participant qui traite une demande COORD et sollicite un modèle ;
4. **LLMBridge**, hub d’inférence qui applique une liste fermée de destinations et transmet les appels aux API LLM autorisées.

Le flux nominal visé est : demande MCP → façade `coord-connectd` (`POST /demandes`) → paquet COORD Lang → agent T2 → LLMBridge → API LLM ; puis réponse de l’agent T2 → paquet COORD Lang → façade → réponse MCP (`GET /demandes/{request_id}/reponse`).

La réussite signifie qu’une demande réelle suit ce chemin, que le retour est corrélé à la demande initiale, que chaque appel facturable est contrôlé avant émission, qu’aucune demande expirée ne déclenche d’appel, et qu’aucun chemin direct vers un fournisseur ne sert le trafic de production.

## 2. Décisions d’architecture

### 2.1 COORD Lang est le rail

Le bus COORD Lang transporte les paquets, vérifie l’identité et les autorisations de l’émetteur, applique les règles de tour et de livraison, gère les accusés de réception et fournit l’accès à l’annuaire live. Il ne choisit pas de modèle, n’appelle pas d’API d’inférence et ne décide pas du contenu d’une réponse.

Les paquets utilisent la version COORD Lang autorisée par le registre d’exécution. La v0.7 est une évolution du protocole et de son annuaire. Son immatriculation ou son statut de spécification ne suffit pas à autoriser son emploi en production : le registre de production doit l’admettre et le pilote doit activer explicitement cette version.

### 2.2 LLMBridge est le hub d’inférence

Tous les appels d’inférence des dialogues de production passent par LLMBridge. Il garde une liste fermée de destinations qualifiées, les clés fournisseurs, l’authentification des consommateurs et les limites locales de consommation. Il transmet les réponses et les erreurs selon le contrat HTTP versionné `coord.llm.v1`.

LLMBridge ne porte pas la logique des missions COORD, les tours, les rôles ou les verdicts. Il ne réessaie pas un appel, ne bascule pas silencieusement vers un autre fournisseur et ne fournit pas de streaming dans le périmètre de cette version.

Les adaptateurs directs vers les fournisseurs peuvent servir à des qualifications isolées autorisées par écrit par le pilote. Ils ne constituent pas une voie de secours de production.

### 2.3 `coord-connectd` est une façade de service, pas le SDK

La façade `coord-connectd` est un service distinct du SDK Go `go/pkg/coordclient`. Elle reçoit les requêtes du serveur MCP, les transforme en paquets COORD Lang et expose les réponses corrélées au serveur MCP. Elle peut utiliser le SDK pour parler au bus, mais le SDK ne fournit pas à lui seul les routes HTTP de cette façade.

La façade n’est ni le rail, ni un moteur d’inférence. Elle ne peut pas attribuer à un appelant une identité, un rôle, un tour ou un budget que le pilote ne lui a pas configuré. Elle applique une limitation de débit par identité appelante avant tout dépôt sur le bus (§13.7) et une file bornée par émetteur.

Le SDK Coord-Connect v0.5 du dépôt est un client générique du bus. Avant d’en faire une dépendance publique pour des applications Go extérieures au dépôt, son API doit cesser d’exposer `coordengine/internal/coordlang.Paquet` dans les signatures publiques. Le contrat public doit employer des types exportés et importables par les consommateurs externes.

### 2.4 L’agent T2 traite la demande

T2 est un processus dédié basé sur l’agent A2A réel `coord-agent`, exécuté sous un compte système dédié et une unité systemd durcie. Il consomme sa boîte COORD Lang, valide le paquet et son empreinte, vérifie l’échéance de la demande (§4.5), applique les contrôles de mission et de budget, appelle LLMBridge avec son jeton dédié, valide le résultat selon le schéma du type de demande (§8.2), puis redépose un paquet de réponse ou un signal d’échec.

Le contenu d’une demande est une donnée **non fiable** : T2 n’a ni outil, ni accès fichier, ni accès aux secrets ; une sortie de modèle n’est jamais exécutée ni interprétée comme une instruction système, ni par T2 ni par aucun autre composant.

T2 ne clôture pas la mission et ne remplace pas le pilote. Une réponse de modèle n’est pas automatiquement un verdict d’acceptation : la règle de réception indépendante et les droits de gouvernance restent ceux de COORD.

## 3. Topologie et sens des échanges

**Entrée :**

`ChatGPT/OpenAI → tunnel sortant → vps-mcp → façade coord-connectd → bus COORD Lang`

**Inférence et retour :**

`bus COORD Lang → agent T2 → LLMBridge → destination LLM qualifiée`

`agent T2 → bus COORD Lang → façade coord-connectd → vps-mcp → tunnel → ChatGPT/OpenAI`

Les réponses et signaux de T2 parviennent à la façade **par le bus** ; la façade ne reçoit rien de T2 par HTTP.

Le tunnel est une liaison d’entrée/sortie entre ChatGPT et le serveur MCP. Il n’est pas le rail interne des agents. Il ne donne aucun accès direct aux clés API fournisseurs.

Les adresses COORD désignent des participants disposant d’une identité et d’un processus raccordé au bus. Une destination LLM configurée dans LLMBridge est une route d’inférence, pas automatiquement un participant de l’annuaire. Une API fournisseur ne figure comme participant que si un connecteur distinct possède sa propre adresse COORD, son jeton et sa présence sur le rail.

## 4. Contrats entre composants

### 4.1 Entrée MCP vers la façade — contrat `coord.facade.v1`

La façade reçoit une requête authentifiée provenant du serveur MCP. Elle associe l’identité technique du demandeur à une adresse COORD et à des permissions configurées. Les champs d’identité, de rôle, d’adresse source, de tour et de destination sont déterminés ou validés côté serveur ; le client ne peut pas usurper un participant en les fournissant dans son corps de requête.

Le contrat HTTP interne `coord.facade.v1` comprend :

- `POST /demandes` : soumettre une demande (serveur MCP → façade). Corps ≤ 64 Ko. En-tête `Idempotency-Key` fourni par le serveur MCP. Réponse `202` avec `request_id` et `expire_at` (fixé par la façade, jamais par le client).
- `GET /demandes/{request_id}/reponse` : `200` réponse corrélée ; `202` en cours ; `410` expirée ; `404` inconnue ; `409` conflit d’identité ou d’idempotence.
- `GET /demandes/{request_id}/etat` : état borné (`recue`, `deposee_bus`, `en_traitement`, `terminee`, `echec`, `expiree`), sans contenu.

Les routes `/repondre` et `/signal` de la v0.4 sont **supprimées** de la v1 : les réponses et signaux transitent par le bus. Toute route supplémentaire exige un appelant et un sens documentés dans le contrat.

Limitation de débit : par identité appelante, 20 dépôts de demande par minute et une file d’attente bornée à 100 requêtes par émetteur ; au-delà, `429 RATE_LIMITE_FAÇADE` avant tout dépôt sur le bus. Ce contrôle protège la file du bus ; il ne remplace pas les quotas du hub (§6).

Les méthodes, schémas JSON, codes HTTP, limites de corps, délais, idempotence, pagination et règles de corrélation sont figés dans `docs/contrats/coord.facade.v1.md` au commit de gel et exigibles dès la recette T1. Les routes ne sont accessibles que sur loopback ou par un canal authentifié explicitement prévu ; elles ne sont pas publiées directement sur Internet.

### 4.2 Façade vers COORD Lang

La façade construit et dépose les paquets auprès du bus avec une adresse de départ liée à son jeton. L’identité de la demande d’origine et l’identifiant du paquet sont conservés dans le contexte de corrélation. Les validations, empreintes, transitions et règles de livraison restent celles de la version COORD Lang activée.

Une réponse HTTP `202` du bus signifie uniquement que le paquet a été accepté par le bus selon son contrat. Elle ne signifie ni que T2 l’a traité, ni qu’un appel fournisseur a réussi, ni que le demandeur a reçu le résultat.

### 4.3 Agent T2 vers LLMBridge

T2 appelle exclusivement l’endpoint versionné `coord.llm.v1`, avec un jeton Bearer propre à T2 et un modèle déclaré dans la liste fermée du hub. Il ne dispose jamais des clés API fournisseurs.

**Identifiant d’appel et idempotence.** L’identifiant d’appel est dérivé de façon déterministe : `SHA-256(mission_id ‖ paquet_id ‖ empreinte_paquet ‖ destination ‖ modele ‖ tentative)`, avec `tentative = 1` par défaut. Il est transmis dans l’en-tête `Idempotency-Key` ; `X-Coord-Mission` porte mission, paquet, empreinte et tentative.

Deux empreintes distinctes sont définies : `empreinte_paquet`, empreinte du paquet COORD (§4.2), entrée de l’identifiant d’appel ; et `empreinte_corps`, SHA-256 du corps JSON canonique (RFC 8785) envoyé au hub, calculée par le hub et conservée avec l’appel. Le corps envoyé au hub est une fonction déterministe du paquet et d’une configuration versionnée (gabarit, modèle, `max_tokens`, température) ; il ne contient ni horodatage, ni nonce, ni élément d’ordre aléatoire. Le numéro de version du gabarit est tracé dans le journal d’appel.

Même clé d’idempotence et même `empreinte_corps` : le hub renvoie l’état ou le résultat conservé, sans second appel amont si l’appel est `en_cours`, `termine` ou `indetermine`. Même clé et `empreinte_corps` différente : `409 IDEMPOTENCY_CONFLICT`, sans appel amont. Sur ce `409`, T2 n’envoie jamais un corps modifié pour contourner : il lit l’état de l’appel (`GET /v1/appels/{id}`) ; si `termine`, il consomme le résultat conservé ; sinon il publie un échec `AUTRE` corrélé.

**Tentative n+1.** Le hub refuse (`409 TENTATIVE_NON_AUTORISEE`, aucun appel amont) toute requête portant `tentative > 1` qui ne correspond pas à une **autorisation de relance** enregistrée par le pilote pour le même `(mission_id, paquet_id, empreinte_paquet)` et la tentative précédente. Une autorisation de relance est à usage unique : elle est consommée atomiquement à la réservation de la tentative n+1. Elle est liée au consommateur qui possédait l’appel d’origine. Elle ne peut pas être créée par un jeton consommateur. Sa durée de validité est de 24 heures ; au-delà, elle devient caduque et la quarantaine reste ouverte (§6.4).

**Comptage des tokens.** Entrée : le hub réserve avec un majorant conservateur, documenté et testé (compteur fournisseur si disponible, sinon majorant par taille du corps, marge ≥ 10 %) ; toute estimation supérieure à 32 000 tokens d’entrée est refusée avant appel. Sortie : la réservation est `max_tokens` de la requête (≤ 2 000) ; les tokens de réflexion éventuels sont inclus dans le compte de sortie. La qualification vérifie qu’une valeur de `max_tokens` borne effectivement réflexion + texte sur chaque modèle ; sinon le modèle n’est pas qualifié.

LLMBridge valide la forme et la taille des en-têtes, l’authentification, la destination, le modèle et les quotas avant tout appel amont. Il transmet le nom réel du modèle et les compteurs d’usage réellement retournés par le fournisseur ; aucune valeur d’usage ni identité de modèle n’est inventée.

### 4.4 Agent T2 vers COORD Lang

Après un résultat validé, T2 redépose une réponse COORD Lang liée à la mission et au paquet d’origine. En cas d’échec, T2 émet un `ECHEC_TECHNIQUE` ou un signal métier conforme au contrat, avec un code stable :

| Code | Cause | Retry automatique |
|---|---|---|
| `LLM_TIMEOUT` | délai d’appel dépassé, appel non émis ou résultat connu absent | non |
| `LLM_RATE_LIMIT` | refus 429 du fournisseur | non |
| `LLM_INVALID_RESPONSE` | réponse non conforme au schéma (§13.10) | non |
| `LLM_INDETERMINE` | appel émis, résultat inconnu (§6.4) | non |
| `LLM_ABANDONNE` | abandon décidé par le pilote | non |
| `DEMANDE_EXPIREE` | `expire_at` dépassé (§4.5) | non |
| `QUOTA_DEPASSE` | refus de quota par le hub, avant appel amont | non |
| `DESTINATION_SUSPENDUE` | plafond d’indéterminés atteint (§13.5) | non |
| `AUTRE` | tout le reste, y compris `409` d’idempotence non résoluble | non |

Le code `RATE_LIMITE_FACADE` (HTTP 429) reste propre à la façade et n’est pas émis par T2. Pour `QUOTA_DEPASSE` et `DESTINATION_SUSPENDUE`, T2 échoue **immédiatement** : il ne laisse pas attendre une demande dont l’échéance est éloignée ; la façade expose l’état `echec` avec ce code. L’erreur ne contient ni clé, ni jeton, ni prompt intégral, ni détail fournisseur non nécessaire.

### 4.5 Expiration des demandes

Chaque demande porte `expire_at`, fixé par la façade. Avant tout appel hub, T2 vérifie `now < expire_at − marge` ; sinon il publie un échec corrélé `DEMANDE_EXPIREE` sans aucun appel hub.

Ordre strict des délais, valeurs mesurées en T1 : `délai amont du hub < délai d’appel de T2 < expire_at < timeout MCP/tunnel`.

## 5. Annuaire et présence live

L’annuaire COORD Lang v0.7 décrit les applications et connecteurs effectivement raccordés au rail : identifiant, adresse COORD, logiciel/version, compatibilité, capacités déclarées, statut de présence et statut amont. Il permet la découverte autorisée par `hello`, les heartbeats et le suivi historique prévu par le profil `coord.directory.v1`.

L’annuaire n’est pas un catalogue Internet ni un routeur d’API. Il ne rend pas une destination LLM autorisée ; LLMBridge applique sa propre liste de destinations et ses propres jetons.

La présence annoncée par heartbeat n’est pas une preuve que l’API amont est saine. Le statut amont doit être mesuré séparément, avec une source et une date. Aucun heartbeat ne réactive une identité désactivée ou révoquée par le pilote.

T2 et la recette nominale fonctionnent avec l’annuaire en mode `draft` ; le jalon T3 conditionne l’activation de la v0.7 en production, pas la recette nominale.

Avant l’activation en production, le démarrage du bus doit utiliser un stockage persistant pour les fiches et événements que la spécification exige de conserver. Les transitions, événements, curseurs et politique de rétention doivent survivre au redémarrage selon les règles de la v0.7. Une initialisation en mémoire seule ne satisfait pas ce critère.

## 6. Contrôles de coûts et d’idempotence

### 6.1 Contrôle à trois niveaux

Le moteur/agent COORD applique la voûte de mission avant chaque appel : appels autorisés, plafond de tokens et budget tarifaire de la mission. LLMBridge ajoute un plafond indépendant par jeton consommateur et destination. Chaque destination active porte de plus un **plafond agrégé**, somme de tous les consommateurs, jeton de qualification compris (§13.4). Ces contrôles se complètent ; un quota de tokens ne doit pas être présenté comme un plafond garanti en euros.

La configuration d’une destination est fermée par défaut. Une destination sans clé valide, convention vérifiée, modèle exact et limites explicites reste inactive. Une configuration de quota absente ou invalide ne doit jamais signifier « illimité ». Tout nouveau jeton consommateur exige un arbitrage du pilote sur son effet agrégé.

### 6.2 Réservation, consommation et règlement

Les quotas de LLMBridge sont définis par consommateur et par destination, sur une **fenêtre glissante de 24 heures** : à l’instant t, la consommation comptée est celle des réservations dont l’horodatage est dans ]t − 24 h, t]. Il n’existe pas de remise à zéro calendaire. Une fenêtre illisible ou indéterminée est traitée fail-closed. Les paramètres de fenêtre font partie de la configuration.

La configuration précise les plafonds d’appels, de tokens d’entrée et de sortie, les limites de concurrence et les paramètres de fenêtre. Les contrôles et réservations sont atomiques sous appels concurrents et leur état est durable après redémarrage.

Avant l’appel fournisseur, le hub réserve l’usage maximal autorisé par la requête (comptage selon §4.3). Si la requête ne fournit pas de limite vérifiable, le hub impose une limite configurée ou refuse l’appel. Après la réponse, il règle la réservation sur `usage` réel. Si l’usage est absent ou invalide, le hub conserve la réservation maximale ou place la consommation en état à réconcilier ; il ne rend pas les tokens disponibles par hypothèse.

Le rejet de quota survient avant tout appel fournisseur et retourne `QUOTA_DEPASSE`. La recette vérifie qu’aucun appel amont n’a été émis après un refus.

### 6.3 Appels répétés et idempotence

Aucun composant ne relance automatiquement une inférence après une réponse perdue ou un timeout. La livraison d’un paquet par le bus peut être répétée selon le contrat du rail ; T2 et LLMBridge empêchent qu’une répétition connue déclenche un deuxième appel facturable, par l’identifiant déterministe et l’empreinte du corps (§4.3).

Un doublon terminé renvoie le résultat conservé ; un doublon en cours n’ouvre pas un second appel. Cette règle protège contre les doubles facturations sans promettre une garantie « exactly once » que les API fournisseurs ne garantissent pas. Après la purge du magasin de résultats (§6.5), un doublon reçu renvoie `410 RESULTAT_PURGE`, sans nouvel appel amont.

### 6.5 Magasin de résultats

Les journaux ne contiennent jamais de contenu (prompt ni réponse). Le contenu d’une réponse n’existe que dans le **magasin de résultats** du hub, composant distinct des journaux.

- **Contenu :** réponse du fournisseur, modèle réel, compteurs d’usage, clé = identifiant d’appel. Le prompt n’est **pas** stocké (seule son empreinte l’est).
- **Protection :** chiffrement au repos avec une clé distincte des clés fournisseurs, stockée hors dépôt ; permissions système strictes ; lecture réservée au hub, au consommateur propriétaire de l’appel (rejeu) et au pilote.
- **Rétention :** 24 heures après `termine` (couvre les redélivrances du bus, bornées par `expire_at`) ; pour un indéterminé disposant d’une réponse conservée : jusqu’à résolution, puis 24 heures. Purge effective et journalisée (événement sans contenu).
- **Après purge,** l’état d’idempotence (empreintes, statut, usage) subsiste 30 jours.

### 6.4 Appels indéterminés : quarantaine, quota, concurrence

**États d’un appel :** `recu` → `reserve` → `en_cours` → `termine` | `refuse` | `indetermine`. Un `indetermine` passe ensuite à `resolu_consomme`, `resolu_relance` ou `resolu_abandonne`, par décision du pilote uniquement.

**Entrée en `indetermine`.** Tout appel passé à `en_cours` (requête émise vers le fournisseur) sans règlement : timeout local, réponse perdue, ou trouvé en `en_cours` au redémarrage du hub. Il n’est jamais promu `termine` ni `refuse` par défaut.

**Quota.** La réservation de l’appel reste imputée à la fenêtre glissante de 24 h comptée depuis son horodatage, puis en sort. L’appel reste en quarantaine et est compté au rapprochement financier comme « indéterminé non résolu ». Un plafond d’indéterminés ouverts par consommateur et destination (§13.5) suspend la destination (fail-closed) quand il est atteint.

**Concurrence.** L’appel libère son slot de concurrence à l’expiration du timeout local. Un indéterminé n’occupe donc pas le slot et ne bloque pas T2 ; c’est le plafond d’indéterminés ouverts qui borne le risque.

**Quarantaine.** Enregistrement durable : identifiant d’appel, mission, paquet, empreinte, consommateur, destination, modèle, horodatages, réservation, réponse conservée si elle existe. Lisible par le pilote via une liste. **Exempté de la rétention de 30 jours tant qu’il n’est pas résolu** ; la décision de résolution est un événement d’audit de gouvernance (rétention 1 an).

**Interface d’administration du hub.** Loopback uniquement (§8), jeton **pilote** distinct de tout jeton consommateur, chaque appel journalisé en audit de gouvernance (1 an) :

- `GET /admin/quarantaine` : liste des appels indéterminés (métadonnées uniquement) ;
- `POST /admin/quarantaine/{id_appel}/resoudre` avec `decision` dans `consommer_tel_quel`, `autoriser_nouvel_appel` ou `abandonner`.

L’acte du pilote est **unique et fait foi côté hub**. Le hub ne parle pas au bus : T2 en est informé par interrogation.

**Notification de T2.** T2 interroge `GET /v1/appels?etat=resolu_*&notifie=false` (portée : ses propres appels, jeton T2), à chaque redélivrance concernée et à cadence fixe de 60 secondes (§13.5). Pour chaque résolution :

- `consommer_tel_quel` : T2 lit le résultat conservé (`GET /v1/appels/{id}/resultat`), le valide selon le schéma du type de demande (§13.10) et le dépose sur le bus ;
- `autoriser_nouvel_appel` : T2 vérifie l’échéance (§4.5). Si la demande n’est pas expirée, T2 émet la tentative n+1 (§4.3). Sinon T2 publie `DEMANDE_EXPIREE`, l’autorisation est annulée et l’acquittement porte `non_executee` ;
- `abandonner` : T2 publie un `ECHEC_TECHNIQUE` corrélé au demandeur avec le code stable `LLM_ABANDONNE`.

T2 acquitte chaque résolution (`POST /v1/appels/{id}/acquitter`, résultat `deposee` ou `non_executee`). Une résolution non acquittée est ré-notifiée ; tant qu’elle n’est pas acquittée, elle reste visible dans la liste du pilote.

Un appel indéterminé pour lequel T2 a publié `LLM_INDETERMINE` reste en quarantaine jusqu’à la résolution du pilote ; aucune résolution automatique, quel que soit le délai. Le hub notifie le pilote à la création de l’indéterminé, puis par rappel à 24 heures et à 7 jours. Un rappel n’est pas un traitement.

## 7. Destinations et état d’exploitation

État d’exploitation déclaré au 12/12/2026, à revérifier au jalon T0 :

| Destination | État déclaré | Modèles qualifiés | Clé |
|---|---|---|---|
| `gemini/` | active | gemini-3.5-flash-lite, gemini-3.8-flash | valide |
| `openai/` | retirée | — | invalidée (401) |
| `mistral/` | à qualifier | — | convention à établir |
| `anthropic/` | à qualifier | — | convention à établir |
| `meta/`, `deepseek/`, `zai/` | déclarées-fermées | — | — |

La table active de LLMBridge contient exclusivement les modèles qualifiés par une recette vérifiable et autorisés par le pilote. Les noms de modèles sont exacts, contrôlés à l’entrée et comparés à la réponse amont. Aucun routage automatique vers un autre modèle ou fournisseur n’est permis.

Les versions installées sur le VPS, leur SHA ou empreinte, les unités systemd, les ports, les chemins de configuration sans secrets et les clés de journalisation sont consignés dans un relevé de déploiement. Les affirmations sur l’état du VPS sont distinguées des éléments vérifiés dans le dépôt GitHub.

## 8. Sécurité et journalisation

- Bus, façade, hub, métriques et API administratives écoutent uniquement sur loopback, sauf exception documentée et approuvée par le pilote.
- Tunnel bus, jeton façade et jetons LLMBridge sont distincts, à portée minimale, révocables et stockés hors dépôt avec des permissions strictes.
- Les clés API fournisseurs restent dans l’environnement de LLMBridge ; aucun processus MCP ou T2 ne les reçoit.
- **Contenu non fiable.** Le contenu d’une demande est une donnée non fiable ; aucune sortie de modèle n’est exécutée ni interprétée comme une instruction système, ni par T2 ni par un autre composant.
- **Validation des réponses.** Le contrat de réponse définit, par type de demande, un schéma de validation (JSON Schema ou limites de longueur et de jeu de caractères). Une réponse non conforme est un `LLM_INVALID_RESPONSE`.
- Les erreurs externes sont bornées et expurgées. Aucun prompt ni réponse intégrale dans les journaux ; le contenu des réponses n’est conservé que dans le magasin de résultats (§6.5).
- Les journaux d’appel contiennent : identifiant d’appel, mission/paquet/empreinte/tentative, consommateur, destination et modèle demandés, modèle réel, horodatages, durée, statut, compteurs `usage`, réservation/règlement, code d’erreur et identifiant fournisseur disponible.
- La façade journalise l’identité du serveur MCP et, si fourni, l’identifiant de session ChatGPT à titre **indicatif non authentifiant**.
- Les champs de corrélation sont validés, limités en longueur et expurgés des caractères de contrôle afin d’éviter l’injection de logs.
- Toute modification de configuration active (destination, clé, quota, jeton ou version de protocole) est traçable et nécessite l’autorité prévue par le pilote.

## 9. Plan d’implémentation

### T0 — Durcir le hub LLMBridge

- Émettre un jeton distinct par consommateur, dont un dédié à T2.
- Implémenter les quotas atomiques et persistants par jeton et destination sur fenêtre glissante, avec réservation/règlement, plafond agrégé par destination et refus `QUOTA_DEPASSE`.
- Ajouter la corrélation validée par `X-Coord-Mission` et `Idempotency-Key` déterministe, les journaux d’usage expurgés et l’idempotence des appels.
- Implémenter la quarantaine des appels indéterminés (§6.4) : états durables, plafonds d’indéterminés, interface d’administration `/admin/quarantaine`, autorisations de relance à usage unique, notifications.
- Implémenter le magasin de résultats chiffré (§6.5) et la purge journalisée.
- N’activer que les destinations ayant passé la qualification et reçu l’accord du pilote.

**Sortie T0 :** tests positifs et négatifs, concurrence, redémarrage, résultat amont indéterminé, preuve d’absence d’appel fournisseur après rejet, rapprochement réservation/usage/journaux.

### T1 — Raccorder `vps-mcp` à la façade

- Geler et publier le contrat versionné `docs/contrats/coord.facade.v1.md` (routes `POST /demandes`, `GET /demandes/{id}/reponse`, `GET /demandes/{id}/etat` ; schémas JSON, codes HTTP, limite de corps 64 Ko, délais, idempotence, pagination, limitation de débit).
- Mapper l’identité MCP au participant COORD autorisé sans laisser l’appelant choisir son identité ou son niveau de permission.
- Déposer et récupérer les paquets via le bus, avec corrélation, `expire_at` et erreurs bornées.
- En cas de tunnel arrêté ou expiré, rendre une erreur propre, journalisée et bornée ; ne pas garder de requête bloquée indéfiniment.

**Sortie T1 :** recette tunnel → MCP → façade → paquet visible sur le bus → réponse corrélée ; recette tunnel coupé ; recette demande expirée (zéro appel hub) ; vérification d’authentification, de limitation de débit et des limites.

### T2 — Mettre l’agent d’inférence en service

- Déployer `coord-agent` en processus permanent, sous utilisateur dédié et unité systemd durcie, sans outil ni accès fichier ni secret.
- L’annoncer sur COORD Lang avec ses capacités réelles et son statut amont mesuré (annuaire en `draft` admis pour la recette nominale).
- Consommer une `DEMANDE`, vérifier paquet/empreinte/mission/échéance, réserver le budget, appeler LLMBridge et publier le résultat ou le signal d’échec avec le code stable.
- Interroger les résolutions non acquittées (cadence 60 secondes) et acquitter chaque résolution exécutée (§6.4).
- Restreindre l’egress de l’agent de sorte que les API fournisseurs ne soient accessibles qu’au travers de LLMBridge.

**Sortie T2 :** cycle réel complet demande → T2 → hub → modèle qualifié → réponse bus → façade, avec corrélation de bout en bout et rapprochement des journaux ; test egress négatif actif : une connexion directe depuis l’identité système de T2 vers le fournisseur doit échouer.

### T3 — Activer l’annuaire v0.7 en production

- Brancher le stockage persistant, les migrations, la sauvegarde, la reprise et la rétention de l’annuaire.
- Vérifier les fiches, heartbeats, statuts amont, défis, autorisations, quotas et règles de révocation sur le bus réel.
- Confirmer que le registre de production admet la version 0.7 et que les services clients utilisent les mêmes versions.
- Faire acter explicitement l’activation par le pilote après réception indépendante.

**Sortie T3 :** recette de redémarrage et de restauration ; preuve de version et de configuration actives ; autorisation du pilote consignée. Sans cet acte, v0.7 reste en atelier.

## 10. Recette intégrée et critères d’acceptation

La recette de référence utilise un identifiant de mission, un paquet et une destination déterminés. Le rapport donne le SHA de départ, le SHA livré, les commandes, les résultats et les empreintes des preuves.

1. **Chemin nominal réel :** demande depuis le tunnel, entrée sur le bus, traitement T2, appel à un modèle actif via LLMBridge, réponse au demandeur. Une ligne de corrélation permet de relier paquet, mission, appel hub, usage fournisseur et réponse.
2. **Hub unique :** inspection de configuration et d’egress, **plus test négatif actif** : une connexion directe vers le fournisseur depuis l’identité système de T2 doit échouer.
3. **Authentification :** absence ou invalidité de jeton refusée ; un jeton T2 ne permet pas d’utiliser le jeton façade ni les clés fournisseur.
4. **Destination :** modèle hors liste ou déclaré fermé refusé avant trafic amont ; modèle réel de réponse contrôlé.
5. **Quota :** appel, token ou concurrence au-delà de la limite refusés ; requêtes concurrentes ne dépassent pas la somme autorisée ; plafond agrégé de destination respecté ; aucun appel amont n’est émis après refus.
6. **Idempotence :** redélivrance d’un même paquet après crash de T2 → un seul appel amont ; même `Idempotency-Key` avec corps différent → `409 IDEMPOTENCY_CONFLICT`, aucun appel amont.
7. **Appels indéterminés :** un indéterminé ne bloque pas la concurrence, survit à la purge des journaux et au redémarrage, le plafond d’indéterminés suspend la destination à l’atteinte.
8. **Expiration :** demande expirée → zéro appel hub, erreur corrélée `DEMANDE_EXPIREE`.
9. **Entrée non fiable :** une demande contenant une injection de prompt ne produit aucun effet hors réponse validée ; réponse non conforme au schéma → `LLM_INVALID_RESPONSE`.
10. **Persistance et reprise :** redémarrage du hub, de l’agent, du bus et de la façade ; compteurs, réservations, appels indéterminés et fiches annuaire respectent leurs règles et ne permettent pas de double dépense.
11. **Erreurs :** rate limit, timeout, réponse malformée, absence d’usage, interruption tunnel ou bus ; pas de fallback fournisseur ni de retry d’inférence silencieux ; erreur corrélée et exploitable.
12. **Données :** vérification des journaux pour confirmer l’absence de clés, prompts et réponses intégrales.
13. **Gouvernance :** aucune IA ni aucun composant ne clôture ou n’active une mission sans décision explicite du pilote.
14. **Relance :** requête `tentative=2` sans autorisation → `409 TENTATIVE_NON_AUTORISEE`, aucun appel amont ; autorisation à usage unique (rejeu refusé) ; autorisation caduque refusée.
15. **Résolutions :** chaque résolution (`consommer_tel_quel`, `autoriser_nouvel_appel`, `abandonner`) est notifiée à T2, exécutée, acquittée et visible dans l’audit.
16. **Relance expirée :** après `autoriser_nouvel_appel` sur une demande expirée, zéro appel hub, `DEMANDE_EXPIREE`, autorisation annulée.
17. **Magasin de résultats :** journaux sans contenu ; magasin chiffré ; purge effective ; doublon après purge → `410 RESULTAT_PURGE`, aucun appel amont.
18. **Déterminisme du corps :** redélivrance avec corps construit de façon non déterministe (test négatif) → `409` ; T2 ne modifie pas le corps et lit l’état.
19. **Quota et suspension :** `QUOTA_DEPASSE` et `DESTINATION_SUSPENDUE` échouent immédiatement côté T2, code visible via la façade ; levée de suspension uniquement après résolution du pilote.

La recette E2E factice à 0 € valide les contrats et la chaîne logicielle ; elle ne remplace pas une recette réelle fournisseur. Une recette réelle ne prétend pas prouver l’absence de facturation : elle vérifie la réservation, l’usage annoncé par le fournisseur et le rapprochement des journaux.

## 11. État de la base de code et écarts à traiter

La relecture de `dbouzon/coord` au SHA de base `03f930a22d6a5da4d3e62b4c28f2147b3cbb280e` constate :

- `llmbridge/bridge.py` et son README décrivent un hub HTTP `coord.llm.v1`, connecté au moteur par `baseURL`, avec destinations fermées, secrets par variables d’environnement et aucun retry/fallback/streaming ; les quotas par consommateur/destination, l’idempotence déterministe, `X-Coord-Mission` et la quarantaine restent à implémenter dans T0.
- `go/pkg/coordclient` est le SDK Go client du bus. Il ne constitue pas le serveur façade `coord-connectd` défini en §4.1. Les deux composants doivent avoir des noms, dépôts, contrats et responsabilités sans ambiguïté.
- `go/cmd/bus-v06` attache l’annuaire live avec une configuration v0.7 en mode `draft` ; son démarche initialise l’annuaire en mémoire. Le stockage persistant et la porte d’activation production sont à traiter avant T3.
- L’interface `AppAdapter` du SDK expose un type provenant de `coordengine/internal/coordlang`. Son API publique doit être corrigée avant distribution à des intégrateurs Go extérieurs.
- Les contrats `docs/contrats/coord.facade.v1.md` et `docs/contrats/coord.llm.v1.md` (routes `/v1/appels` et `/admin/quarantaine`) sont créés au commit de gel de la présente spécification ; leur existence est vérifiée au SHA de gel (critère de gel §13.12).

### 11.1 Vérification au SHA de base (relecture du 12/12/2026)

Une relecture en lecture seule du code de `main` au SHA `03f930a22d6a5da4d3e62b4c28f2147b3cbb280e` (12/12/2026) a vérifié les écarts suivants, confirmant que la présente spécification décrit une architecture cible :

| Élément prévu par la spec | État vérifié dans `main` |
|---|---|
| Hub source de vérité des appels (relance, quarantaine, résolution pilote, magasin chiffré, expiration 24 h) | LLMBridge encore relais sans état : uniquement `/ping`, `/v1/models`, `/v1/chat/completions` ; ni API de quarantaine ni magasin de résultats |
| Autorisation de relance, idempotence, quotas par consommateur | Absents de LLMBridge (ni `Idempotency-Key`, ni réservation persistante, ni quotas individuels et agrégés) |
| T2 interroge le hub et acquitte | `coord-agent` annonce sa présence à l’annuaire et émet un heartbeat, mais aucune boucle ne consomme les demandes COORD Lang ni n’interroge le hub |
| Toute inférence de production passe par LLMBridge | **Écart bloquant** : le connecteur Gemini réel est débranché de LLMBridge et appelle le fournisseur via le connecteur HTTP direct ; migration requise, puis vérification de l’egress de T2 |
| Façade `coord-connectd` | Aucun service ni route de façade dans `main` ; le SDK `coordclient` existe mais ne la remplace pas ; le service déployé sur le VPS doit être rapproché de son code d’origine dans le relevé T0 |
| Annuaire v0.7 en production | Démarrage en mode `draft`, annuaire créé en mémoire ; persistance exigée avant activation (T3) |
| SDK distribuable | `AppAdapter` expose encore un type interne dans l’interface publique ; à corriger avant distribution à des intégrateurs externes |

Le changement de rôle de LLMBridge (du relais sans état au registre persistant du cycle de vie des appels : quotas, idempotence, résultats, quarantaine, administration) devra être reflété dans le contrat `coord.llm.v1.md`, le README et les recettes. Aucun test n’a été exécuté lors de cette relecture.

Cette liste décrit l’état du dépôt au SHA de base, pas l’état vérifié des services déjà installés sur le VPS. Toute différence entre code et déploiement est consignée dans le relevé T0.

## 12. Risques et mesures

| Risque | Mesure exigée |
|---|---|
| Double appel après perte de réponse | Identifiant déterministe, empreinte du corps, journal durable, état indéterminé sans retry automatique |
| Dépassement de quota sous concurrence | Réservation atomique avant appel et recette parallèle |
| Quota remis à zéro après redémarrage | Stockage persistant, reprise fail-closed si état illisible |
| Appel direct contournant LLMBridge | Restriction d’egress, inspection de configuration et test négatif actif |
| Fuite de clé ou de prompt dans les logs | Expurgation, journalisation par métadonnées et inspection de recette |
| Faux « plafond en euros » basé sur tokens seuls | Séparer plafond de mission, prix fournisseur et quota hub ; rapprocher usage et facture |
| Indéterminé bloquant T2 | Libération du slot de concurrence au timeout ; plafond d’indéterminés ouverts suspendant la destination |
| Somme des jetons dépassant la capacité fournisseurs | Plafond agrégé par destination, tout nouveau jeton arbitré par le pilote |
| Injection de prompt via l’entrée MCP | Contenu non fiable, T2 sans outil ni secret, validation par schéma des réponses |
| Réponse payée jamais lue | `expire_at` vérifié par T2 avant tout appel hub |
| Annuaire perdu au redémarrage | Persistance, sauvegarde et recette de restauration avant activation v0.7 |
| Confusion SDK/façade | Contrats et exécutables distincts ; vérification de l’API publique SDK |
| Destination non qualifiée activée | Liste fermée, état inactif par défaut et autorisation pilote |

## 13. Décisions et gouvernance

Les arbitrages du pilote du 12/12/2026 complètent et corrigent ceux du 11/12/2026.

### 13.1 Fenêtre de quota

Fenêtre glissante de 24 heures : à l’instant t, la consommation comptée est celle des réservations dont l’horodatage est dans ]t − 24 h, t]. Aucune remise à zéro calendaire. Une fenêtre illisible ou indéterminée est traitée fail-closed.

### 13.2 Quotas par consommateur (destination `gemini/`)

- **T2 :** 40 appels / 200 000 tokens d’entrée / 20 000 tokens de sortie par fenêtre, concurrence 1.
- **Jeton de qualification pilote (hors production) :** 10 appels / 20 000 tokens d’entrée / 10 000 tokens de sortie par fenêtre.
- Les quotas s’appliquent à la destination `gemini/` (somme des modèles `gemini-3.5-flash-lite` et `gemini-3.8-flash`). Des sous-quotas par modèle sont facultatifs et requerront un arbitrage ultérieur (tarifs différents).
- Toute nouvelle destination exige l’arbitrage explicite de ses quotas par le pilote avant activation.

### 13.3 Plafond par requête

32 000 tokens d’entrée, 2 000 tokens de sortie (`max_tokens`). Le `max_tokens` par défaut de T2 est fixé à **1 000** ; avec 20 000 tokens de sortie par fenêtre, cela permet jusqu’à 20 appels pleins par fenêtre ; le quota de 40 appels reste un plafond théorique documenté. Toute requête sans limite vérifiable est refusée, jamais complétée par un défaut implicite.

### 13.4 Plafond agrégé par destination

`gemini/` : 50 appels / 220 000 tokens d’entrée / 30 000 tokens de sortie par fenêtre, somme de tous les consommateurs, jeton de qualification compris. Tout nouveau jeton consommateur exige un arbitrage du pilote sur son effet agrégé.

### 13.5 Appels indéterminés, suspension et résolution

Plafond de 3 indéterminés ouverts par couple (consommateur, destination) ; à l’atteinte, ce couple seul est suspendu (fail-closed). Plafond additionnel de 5 indéterminés ouverts par destination, tous consommateurs confondus. La suspension est levée dès qu’une résolution du pilote ramène le nombre d’ouverts sous le plafond ; aucune levée automatique par l’écoulement du temps. Résolution uniquement par le pilote via l’interface d’administration du hub (§6.4), avec autorisation de relance à usage unique valable 24 heures ; aucune résolution automatique, même après 7 jours ; notifications pilote à la création, à 24 h et à 7 jours ; T2 consulte les résolutions non acquittées à chaque redélivrance concernée et à cadence fixe de 60 secondes, et les acquitte (`deposee` ou `non_executee`).

### 13.6 Rétention des journaux

30 jours pour les journaux d’usage (appels hub, réservation/règlement, états d’idempotence) ; 1 an minimum pour les journaux d’audit de gouvernance (activations, clés, quotas, verdicts, résolutions d’indéterminés). La quarantaine des appels indéterminés est exempte de la purge de 30 jours tant qu’elle n’est pas résolue. Aucun prompt ni réponse intégrale dans les journaux ; le contenu des réponses n’est conservé que dans le magasin de résultats (§6.5), chiffré au repos, retenu 24 heures après `termine` ou après résolution.

### 13.7 Limitation de débit et expiration à la façade

20 dépôts de demande par minute et par identité appelante, file bornée à 100 requêtes par émetteur, `429 RATE_LIMITE_FAÇADE` au-delà. `expire_at` fixé par la façade ; l’échéance est vérifiée par T2 avant tout appel hub (code `DEMANDE_EXPIREE`).

### 13.8 Rapprochement financier

Hebdomadaire, comparaison des compteurs hub (réservation, règlement, usage annoncé par le fournisseur) à la facturation fournisseur, consignée dans le Drive. Alerte pilote si écart supérieur à **5 % ou 1 €** (le seuil le plus contraignant s’applique). Le rapprochement se fait au niveau destination ; un rapprochement par consommateur n’est possible qu’avec des clés ou projets fournisseur distincts, à arbitrer séparément.

### 13.9 Indépendance de la réception

L’évaluateur d’une livraison ne peut pas appartenir à la même famille de modèles que celui qui l’a produite ni que celui qui sert la production visée. À défaut de relecteur d’une autre famille disponible, la relecture est assurée par le pilote, avec consignation explicite de cette limite dans le verdict.

### 13.10 Validation des réponses

Par type de demande, un schéma de validation (JSON Schema ou limites de longueur et de jeu de caractères) est défini dans le contrat de réponse ; une réponse non conforme est un `LLM_INVALID_RESPONSE`. Aucune sortie de modèle n’est exécutée ni interprétée comme une instruction système.

### 13.11 Exécution et verdicts

L’exécutant publie un plan et un ordre de mission dans `dbouzon/coord`. L’évaluateur indépendant examine le plan avant exécution puis la livraison au SHA soumis. Tout verdict `PASS` cite une commande effectivement exécutée et ses résultats. Une modification de SHA ou d’empreinte de preuve rend le verdict précédent caduc.

### 13.12 Critères de gel

La présente spécification est gelable lorsque :

1. B1 à B3 et M4 à M10 sont intégrés (m11 à m14 également intégrés dans cette version) ;
2. une re-critique ciblée a porté sur §4, §6 et §13, rendue par un évaluateur conforme au §13.9 ;
3. l’existence de `docs/contrats/coord.facade.v1.md` et de `docs/contrats/coord.llm.v1.md` est vérifiée au SHA de gel ;
4. le pilote acte le gel.

### 13.13 Autorité

La fusion, la clôture de la mission et l’activation en production restent des décisions du pilote. La présente version n’autorise ni déploiement, ni ouverture de destination, ni appel facturable.

## 14. Historique

- **v0.1 :** architecture initiale soumise à critique croisée.
- **v0.2 :** intègre la critique Gemini du 11/12/2026 (2 bloquants, 2 majeurs, 2 mineurs), verdict Gemini `PLAN_ACCEPTE`.
- **v0.3 :** clarifie les frontières entre rail, SDK, façade, agent et hub ; confronte les affirmations au SHA de base du dépôt ; formalise quotas atomiques, règlement d’usage, appels indéterminés, critères de recette, persistance de l’annuaire et gouvernance d’activation. Validée par re-critique Gemini (`PLAN_ACCEPTE`, 11/12/2026).
- **v0.4 :** arbitre le §13 (quotas, plafonds, rétention, rapprochement, appels indéterminés, contrat de façade). Verdict Gemini `PLAN_ACCEPTE` sur la cohérence de l’arbitrage ; **gel annulé** après critique Claude du 12/12/2026 (3 bloquants, 7 majeurs).
- **v0.5 :** intègre la critique Claude du 12/12/2026 et les arbitrages pilote du même jour : contrat de façade avec route d’entrée et expiration des demandes (B1, M8), sémantique de fenêtre glissante unique (B2), quarantaine des appels indéterminés sans blocage de T2 (B3), idempotence déterministe (M4), plafond agrégé par destination (M5), comptage des tokens borné et `max_tokens` T2 à 1 000 (M6), quotas par destination (M7), limitation de débit et entrée non fiable (M9), indépendance de la réception (M10), seuil financier 5 % ou 1 € (m11), test egress négatif actif (m12), annuaire `draft` en T2 (m13) et critères de gel explicites (m14). Candidate au gel selon §13.12.
- **v0.6 :** intègre la revue des points 1 à 5 de la v0.5 : tentative n+1 soumise à autorisation de relance à usage unique (24 h), résolution des indéterminés par interface d’administration du hub avec T2 exécuteur et acquitteur (60 s), magasin de résultats chiffré distinct des journaux (24 h), empreintes `empreinte_paquet`/`empreinte_corps` canonique RFC 8785 et corps déterministe, tableau des codes d’erreur étendu (`LLM_ABANDONNE`, `QUOTA_DEPASSE`, `DESTINATION_SUSPENDUE`) et portée de la suspension par couple (consommateur, destination) avec plafond agrégé 5. Candidate au gel selon §13.12.
