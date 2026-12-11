# SPEC-Coord-Lang-v0.7 — Annuaire live du rail

**Version de la spécification :** v0.3
**Statut :** FIGÉE — décision du pilote du 11/12/2026 ; validée par OpenAI (PLAN_ACCEPTE, tour 2) et Gemini (PLAN_ACCEPTE, relecture croisée) ; version `v0.7` immatriculée `frozen` au registre §14 de la base v0.6 (décision du pilote, release du 11/12/2026) ; mise en œuvre régie par §12 et §13
**Date :** 11 décembre 2026
**Base normative :** Coord Lang v0.6 figée, décision pilote du 11/12/2026
**SHA-256 de la base :** `fd8d13c67be01a0bbd4caf4d29482ddb224114f3331ee111be1ff41d29e69e8d`
**Périmètre :** registre local des applications et connecteurs d'API, présence live, découverte par paquet `hello`, historique des changements.

## 14. Journal des versions

- **v0.2** : candidate, prête à coder.
- **v0.3** : corrections après critique OpenAI (verdict A_CORRIGER) : (1) transitions `unreachable` et retour explicités, dont le retour direct `unreachable` -> `connected` sans passer par `stale` ; (2) impact de `unreachable` sur les opérations ; (3) autorisation vérifiée à chaque étape, participants créés après initialisation inclus ; (4) quotas et throttling `hello`/`heartbeat` avec code `RATE_LIMITED` ; (5) sémantique de snapshot et pagination face aux changements concurrents ; (6) contrôle et audit de l'horloge injectable ; (7) journalisation et audit des actions critiques ; (8) cas défi échoué puis heartbeat ; (9) concurrence et races sur profils et transitions ; (10) clause anti-fuite sur le traitement des erreurs. Validée OpenAI (PLAN_ACCEPTE tour 2) et Gemini (PLAN_ACCEPTE tour 1), figée le 11/12/2026.
- **v0.7 (immatriculation, release)** : la version `v0.7` est immatriculée au registre §14 de la base v0.6 et prend le statut `frozen` (décision du pilote du 11/12/2026). Preuves : spec v0.3 figée (commit c6098936), validée OpenAI (PLAN_ACCEPTE tour 2) et Gemini (PLAN_ACCEPTE tour 1) ; implémentation fusionnée (merge 28aae6f6, incréments 1 à 5) ; stress concurrent (bc716fc) et harnais de release (4bde18b) verts, recettes §11 n°1 à n°24 toutes couvertes, paquets v0.6 non annuaire inchangés (recette 1). L'activation en production reste une décision distincte du pilote : le registre d'exécution de chaque déploiement (§14 de v0.6) continue d'admettre v0.7 en atelier uniquement tant que le pilote n'a pas activé. La présente entrée est une consignation de release, sans changement normatif.

## 0. Décision de versionnement

La v0.6 est figée et son §13 dispose que toute évolution ultérieure du protocole crée une nouvelle version. Ce document porte donc l'évolution sous **Coord Lang v0.7**. Il ne modifie ni le document v0.6 ni son empreinte.

La version v0.7 réutilise l'enveloppe, le transport HTTP JSON et les intentions de v0.6. Elle définit de nouvelles sémantiques pour des payloads JSON d'annuaire sous `DEMANDE` et `INFO`. Le registre de versions peut inscrire v0.7 en `draft` pour le développement et les tests. La production n'accepte v0.7 qu'après immatriculation et décision de gel du pilote conformément au §14 de v0.6.

Les paquets ordinaires v0.6 continuent à suivre exactement leur contrat existant. Les paquets d'annuaire v0.7 portent `lang_version: "0.7"` et l'en-tête `X-Coord-Lang-Version: 0.7`. Le coordinateur rejette toute divergence entre ces deux valeurs.

## 1. Résultat attendu

Le coordinateur maintient un fichier logique durable, nommé **carte du rail**, alimenté par :

1. l'inventaire d'installation fourni par le démarrage ou le gestionnaire local de connecteurs ;
2. les annonces et mises à jour authentifiées des participants ;
3. les heartbeats périodiques ;
4. les défis de présence légers envoyés par le coordinateur aux participants déjà connus.

Sur réception d'un paquet `DEMANDE` `annuaire.hello`, le coordinateur renvoie à l'émetteur une photographie horodatée de tous les participants qu'il est autorisé à voir, leur statut courant, leurs capacités publiées et le résumé de leur historique récent.

« Tous les participants » signifie tous ceux connus du registre dans le périmètre du rail local et visibles selon les droits de l'émetteur. Cette version ne réalise ni balayage d'Internet, ni découverte automatique de services arbitraires, ni fédération de plusieurs rails.

## 2. Contrat de transport et corrélation

Le paquet conserve les champs obligatoires de v0.6. Aucune nouvelle intention, route HTTP ou colonne d'enveloppe n'est ajoutée.

| Flux | Enveloppe | `depart` | `arrivee` |
|---|---|---|---|
| Requête d'annuaire ou annonce | `DEMANDE` | participant authentifié | `coordinatrice@systeme` |
| Réponse d'annuaire | `INFO` | `coordinatrice@systeme` | `depart` de la requête |
| Défi du coordinateur | `DEMANDE` | `coordinatrice@systeme` | participant enregistré |
| Réponse au défi | `INFO` | participant authentifié | `coordinatrice@systeme` |

Le payload est un document JSON UTF-8 conforme à `coord.directory.v1`. Il est transporté comme texte dans le champ `payload` de l'enveloppe. Le champ `request_id` du payload de réponse reprend l'`id` du paquet de requête. Le coordinateur répond avec un nouvel `id` de paquet et conserve le même `tour`, sauf règle de tour v0.6 contraire.

Une erreur de transport ou de validation de l'enveloppe utilise les codes et statuts de rejet de v0.6. Une erreur fonctionnelle d'annuaire, une réponse partielle ou un refus de profil est représenté dans un payload `INFO` structuré lorsque le paquet a été accepté par le bus.

Le stockage SQL/SQLite est un détail privé d'implémentation. Le seul contrat accessible aux applications est le protocole JSON ci-dessous. Aucun client du rail n'envoie de SQL ni ne reçoit les identifiants de base de données.


## 3. Modèle du participant

### 3.1 Identité

Une fiche de participant contient au minimum :

- `participant_id` : UUIDv7 stable, créé par le coordinateur et jamais réattribué ;
- `participant_type` : `application`, `ai_connector`, `service`, `coordinator` ou `other` ;
- `display_name` et `local_alias` facultatif ;
- `coord_address` : adresse `role@process` autorisée sur le rail ;
- `network_address` facultatif : identité COORD Net uniquement si la correspondance est configurée et validée ;
- `owner` ou organisation responsable, avec classe de visibilité ;
- `registration_source` : `local_inventory`, `operator` ou `authenticated_announcement` ;
- `created_at`, `updated_at`, `profile_revision`, `enabled`, `revoked_at`.

L'adresse COORD est unique dans le périmètre du rail. Un alias ne remplace jamais l'adresse canonique pour le routage ou les autorisations. Une API externe est représentée par son connecteur enregistré ; sa clé d'API reste dans le processus qui l'utilise.

### 3.2 Logiciel et compatibilité

La fiche expose, si connus : nom et version du connecteur, application ou fournisseur amont, famille/modèle/version amont, versions Coord Lang et profils d'extension acceptés, protocoles et transports, ainsi que l'heure et la provenance de vérification de ces informations.

### 3.3 Capacités

Une capacité comporte :

- `id` namespacé et version de la capacité ;
- description courte ;
- types MIME et formats acceptés et produits ;
- références et empreintes des schémas d'entrée et de sortie ;
- modalités : `text`, `image`, `audio`, `video`, `file`, `tools` ;
- outils ou opérations disponibles, avec versions et préconditions ;
- limites déclarées : taille, contexte, durée, concurrence et quota ;
- `source` parmi `operator`, `connector`, `probe` ou `verified_test` ;
- `declared_at`, `verified_at` et `verification_method`.

Des mesures de coût ou de latence peuvent être publiées avec unité, source, fenêtre de mesure et date. Elles sont marquées `indicative: true` et ne sont jamais interprétées comme une garantie ou une offre commerciale. Les capacités déclarées ne sont pas assimilées à des capacités testées.

### 3.4 État courant

La fiche maintient séparément le statut du participant sur le rail et l'état du service amont.

`rail_status` prend l'une de ces valeurs :

- `registered` : connu du registre, aucun signal live valide encore reçu ;
- `connected` : signal authentifié récent dans le TTL ;
- `stale` : aucun signal dans le TTL ; participant à recontrôler ;
- `unreachable` : le TTL est dépassé et le défi léger a échoué ou expiré ;
- `disabled` : désactivé administrativement ;
- `revoked` : accès révoqué ; état prioritaire et non réactivable par heartbeat.

`upstream_status` prend `healthy`, `degraded`, `unavailable`, `not_checked` ou `unknown`. Le coordinateur ne déduit jamais `healthy` de `rail_status: connected`.

Chaque état expose `last_seen_at`, `last_probe_at`, `status_since`, `presence_ttl_seconds`, `status_source` et un code `status_reason`. Les horodatages sont UTC ISO 8601. Une photographie « live » est une observation horodatée ; elle ne garantit pas l'état futur.

### 3.5 Sémantique de `unreachable` (correction n°1)

`unreachable` est une observation de présence, pas une décision d'autorisation. Il ne modifie ni les droits, ni la visibilité, ni l'adressabilité : `access_for_requester.can_address` reste évalué selon les règles du bus, inchangées. Un émetteur peut toujours déposer un paquet pour un participant `unreachable` ; la livraison suit les règles v0.6 du bus (files et reprises existantes). `hello` expose l'état pour que l'émetteur décide en connaissance de cause.

Conséquences explicites :

- `unreachable` ne suspend ni ne rejette les opérations de fiche (`profile.update`, `withdraw`) : elles restent autorisées pour l'adresse authentifiée ;
- les défis cessent après une durée configurable en `unreachable` (défaut : 24 h) pour ne pas sonder indéfiniment un participant absent ; la sortie de cet état ne peut venir que d'un heartbeat ou défi réussi ;
- seule une action opérateur peut passer un participant `unreachable` à `disabled` ou `revoked`.

## 4. Opérations du profil `coord.directory.v1`

Chaque payload commence par :

```json
{
  "extension": "coord.directory.v1",
  "operation": "...",
  "request_id": "<id du paquet de requête>"
}
```

Pour une requête émise dans un paquet, `request_id` est égal à l'`id` de son enveloppe. Pour la réponse, il reprend l'ID original. Les opérations inconnues sont refusées sans effet.

**Autorisation à chaque étape (correction n°3).** Pour chaque opération, sans exception et y compris pour les participants créés après l'initialisation du registre : le coordinateur vérifie l'identité authentifiée de l'enveloppe, puis l'autorisation de l'adresse pour cette opération et cette fiche, avant tout décodage de sémantique, tout accès au registre et tout effet. Le résultat de cette vérification n'est jamais mis en cache entre deux paquets. Les règles de préprovisionnement de `announce` s'appliquent identiquement aux adresses ajoutées après le démarrage ; aucune règle « historique » ou « première inscription » ne dispense d'autorisation.

### 4.1 `announce` — création/mise à jour de la fiche

`announce` est autorisé uniquement si l'adresse authentifiée est préautorisée à enregistrer cette adresse et ces capacités. L'auto-annonce ne permet pas de choisir librement `participant_id`, d'usurper une autre adresse ou de modifier la fiche d'un tiers.

Payload supplémentaire :

```json
{
  "participant": {
    "participant_type": "ai_connector",
    "display_name": "Connecteur exemple",
    "coord_address": "redacteur@process-01",
    "software": {"name": "coord-connector", "version": "1.2.0"},
    "compatibility": {"coord_lang": ["0.7"]},
    "upstream": {"provider": "provider-id", "model": "model-id", "version": "model-version"},
    "capabilities": []
  }
}
```

Le coordinateur alloue `participant_id`, fixe `registration_source`, timestamps et `profile_revision`, valide le profil, écrit l'événement d'historique puis répond `accepted`, `partial` ou `rejected` avec les champs acceptés et les motifs. Une annonce ne rend pas à elle seule le participant `connected` : un heartbeat authentifié est nécessaire.

### 4.2 `heartbeat` — présence périodique

Payload supplémentaire : `participant_id`, `profile_revision`, `reported_at`, et éventuellement un résumé `upstream_status`. L'identité dans l'enveloppe doit correspondre à l'adresse de la fiche. Le coordinateur fixe `last_seen_at` à son heure de réception, pas à l'heure déclarée par le client.

Valeurs par défaut : intervalle de 30 secondes, TTL de 90 secondes. Elles sont configurables par rail ; `TTL >= 2 × intervalle` est exigé. Les valeurs effectives sont renvoyées dans `hello`. Les heartbeats ne contiennent ni données de mission ni secrets.

**Ordre face à un défi (correction n°8).** Si un heartbeat valide arrive alors qu'un défi est en vol ou vient d'échouer : le heartbeat prime et rétablit `connected` (événement `presence.restored`), car il est un signal authentifié plus récent. Le résultat du défi en vol arrivé ensuite est ignoré (journalisé `challenge.superseded`, sans effet d'état). À l'inverse, un heartbeat, même valide, ne peut jamais annuler ni retarder une révocation, une désactivation ou toute action opérateur : ces états sont prioritaires.

### 4.3 `presence.challenge` — contrôle actif léger

Le coordinateur envoie un défi à un participant déjà enregistré quand son TTL est dépassé ou lors d'un contrôle configuré. Le défi doit être traité localement par le connecteur : aucune inférence LLM, action métier, lecture de contenu applicatif ou requête fournisseur facturable n'est déclenchée.

Le défi contient `challenge_id`, `participant_id`, `issued_at` et `expires_at`. La réponse `presence.response` renvoie le même `challenge_id`, l'état du connecteur et, si disponible sans coût, `upstream_status`. Un défi expiré est un échec de présence ; il ne révoque pas le participant.

### 4.4 `profile.update` — modification de fiche

Même authentification et autorisation que `announce`. Le coordinateur vérifie `expected_profile_revision` pour éviter d'écraser une mise à jour concurrente. En cas de succès, il incrémente `profile_revision` et journalise les différences. Les champs système (`participant_id`, `created_at`, `registration_source`, `rail_status`) ne sont jamais modifiables par l'annonceur.

### 4.5 `withdraw` — retrait volontaire

Un participant autorisé peut demander son retrait. Le coordinateur passe la fiche à `disabled`, cesse les défis et conserve son historique. Seul un opérateur autorisé peut la réactiver. La révocation (`revoked`) est une action administrative distincte, définitive pour l'identifiant concerné.


### 4.6 `hello` — obtenir la carte du rail

Payload de requête :

```json
{
  "extension": "coord.directory.v1",
  "operation": "hello",
  "request_id": "<id-paquet>",
  "filters": {
    "participant_type": ["application", "ai_connector"],
    "rail_status": ["registered", "connected", "stale", "unreachable"],
    "capability": ["text.generate"]
  },
  "include": {
    "capabilities": true,
    "versions": true,
    "history_summary": true,
    "access_for_requester": true,
    "performance": false
  },
  "page_size": 100,
  "cursor": null
}
```

`filters` et `include` sont facultatifs. Sans filtre, la réponse couvre tous les participants visibles pour l'émetteur. Le coordinateur applique l'autorisation avant filtre, comptage et pagination afin de ne pas révéler l'existence d'entrées cachées.

La réponse `hello.result` contient `request_id`, `snapshot_id`, `generated_at`, `effective_presence_policy`, `participants`, `page` et, si demandé, `history_summary`. Pour chaque participant, elle renvoie les champs autorisés des §3.1–3.4 et `access_for_requester` (`can_address`, `allowed_actions`). L'énumération ne confère pas d'autorisation ; chaque paquet adressé est contrôlé à nouveau par les règles du bus.

**Sémantique de snapshot (correction n°5).** La première page fixe un `snapshot_id` : la liste ordonnée des `participant_id` visibles et leurs données de profil sont figées à cet instant. Toutes les pages suivantes servies avec le même curseur d'origine servent ce même snapshot, jusqu'à son expiration (durée configurable, défaut 5 minutes). Sémantique explicite face aux changements concurrents :

- un participant ajouté après la création du snapshot n'apparaît pas dans ce snapshot ;
- un participant révoqué ou passé hors visibilité après la création du snapshot est retiré des pages restantes (la révocation est prioritaire sur la stabilité du snapshot) ; sa fiche est omise sans mention d'existence ;
- les états de présence (`rail_status`, `last_seen_at`) sont, par exception, lus à l'heure de service de chaque page : la fraîcheur ne ment pas ;
- aucune garantie de cohérence n'est fournie entre deux snapshots distincts ; un client qui voit un changement doit re-demander une première page, pas mélanger des curseurs de snapshots différents.

Exemple de participant dans la réponse :

```json
{
  "participant_id": "<uuidv7>",
  "participant_type": "ai_connector",
  "display_name": "Connecteur exemple",
  "coord_address": "redacteur@process-01",
  "profile_revision": 3,
  "software": {"name": "coord-connector", "version": "1.2.0"},
  "compatibility": {"coord_lang": ["0.7"]},
  "upstream": {"provider": "provider-id", "model": "model-id", "version": "model-version"},
  "capabilities": [{"id": "text.generate", "input": ["text/plain"], "output": ["text/plain"], "source": "connector", "verified_at": null}],
  "presence": {
    "rail_status": "connected",
    "upstream_status": "not_checked",
    "last_seen_at": "2026-12-11T12:00:00Z",
    "last_probe_at": "2026-12-11T12:00:02Z",
    "status_since": "2026-12-11T11:58:10Z",
    "presence_ttl_seconds": 90,
    "status_source": "heartbeat",
    "status_reason": "HEARTBEAT_VALID"
  },
  "access_for_requester": {"can_address": true, "allowed_actions": ["send"]}
}
```

### 4.7 `history` — événements antérieurs

La requête fournit une période UTC, un ou plusieurs `participant_id` visibles, les types d'événements souhaités, `page_size` et `cursor`. La réponse `history.result` est bornée et paginable. Le résumé de `hello` ne remplace pas cette opération.

## 5. Présence : algorithme déterministe

Le coordinateur applique ces transitions :

| Événement | Ancien état | Nouvel état | Action persistée |
|---|---|---|---|
| Fiche validée | inexistant | `registered` | `participant.registered` |
| Heartbeat valide | `registered`, `stale`, `unreachable` ou `connected` | `connected` | Met à jour `last_seen_at`; événement si changement d'état |
| TTL dépassé | `connected` | `stale` | `presence.stale`; programme un défi léger |
| Défi expiré/échoué | `stale` | `unreachable` | `presence.unreachable` |
| Défi réussi ou heartbeat valide | `stale` ou `unreachable` | `connected` | `presence.restored` |
| Désactivation opérateur / retrait accepté | état non révoqué | `disabled` | `participant.disabled` |
| Révocation opérateur | tout état | `revoked` | `participant.revoked`; interdit toute réactivation par le connecteur |

**Retour depuis `unreachable` (correction n°1).** Le retour de `unreachable` vers `connected` est **direct et volontaire** : un participant qui était injoignable n'est pas tenu de transiter par `stale`. `stale` signifie « aucun signal dans le TTL » ; `unreachable` signifie « contrôle actif échoué ». Un signal authentifié valide (heartbeat ou défi réussi) suffit donc à rétablir `connected` avec l'événement `presence.restored`. `stale` n'est jamais un état de « quarantaine ». Cette règle est normative : aucune implémentation ne doit exiger un passage par `stale` avant rétablissement.

**Concurrence et atomicité (correction n°9).** Les transitions de présence d'un même participant sont évaluées de manière atomique sous un verrou par participant côté coordinateur (ou transaction store équivalente) : un heartbeat et l'expiration du TTL ne peuvent pas produire d'état intermédiaire ni d'événement dupliqué ; l'ordre d'application est l'ordre d'arrivée sur l'horloge du coordinateur. Les mises à jour de profil sont sérialisées par `expected_profile_revision` (§4.4) : deux mises à jour concurrentes sur la même révision produisent exactement un succès et un `STALE_PROFILE_REVISION`, sans écriture partielle. Les mises à jour de profil et les transitions de présence portent sur des champs disjoints ; elles n'exigent pas de sérialisation croisée.

Un heartbeat valide met à jour `last_seen_at` même si l'état reste `connected`, mais le journal d'événements ne crée pas une ligne durable par heartbeat. Il enregistre la première présence, les transitions, les annonces/modifications, défis non concluants, désactivations et révocations. Des compteurs agrégés peuvent compter les heartbeats sans créer de séries métriques par participant.

`upstream_status` est un champ séparé. Il est mis à jour seulement par une observation explicitement définie : réponse de santé non facturable du connecteur, résultat d'un appel réel déjà demandé, ou action opérateur. Il inclut `observed_at` et `source`. Un ancien état amont expire selon un TTL configurable et devient `unknown` ou `not_checked`.

**Horloge du coordinateur (correction n°6).** Toute décision horaire (TTL, `last_seen_at`, `status_since`, expiration de snapshot et de curseur, expiration de défi) utilise exclusivement l'horloge du coordinateur. L'injection d'horloge est un moyen **réservé aux tests** : le code de production ne fournit qu'une source unique (heure système UTC du coordinateur). L'injection est vérifiée par un test de non-régression garantissant qu'aucun chemin de production ne construit ou n'injecte d'horloge alternative. Toute transition d'état et tout événement journalisé portent l'horodatage serveur qui a décidé la transition, pas une heure reçue du client ; `generated_at` de chaque réponse en atteste l'heure de production. `reported_at` du client n'est jamais utilisé pour dater une présence (§4.2).


## 6. Persistance et rétention

L'implémentation utilise le stockage persistant existant du coordinateur si disponible ; elle ne crée pas une seconde base concurrente. Si SQLite est le stockage retenu après inventaire du code, les migrations ajoutent les structures logiques suivantes :

- `directory_participant` : identité, adresse unique, type, profil courant, source, activation/révocation, timestamps et révision ;
- `directory_capability` : capacités versionnées liées à `participant_id` et `profile_revision` ;
- `directory_presence` : `rail_status`, `upstream_status`, dernières observations et TTL ;
- `directory_event` : journal d'événements append-only ;
- `directory_authorization` ou réutilisation des règles d'accès existantes ;
- `directory_snapshot` facultatif si le mécanisme de pagination ne peut garantir un snapshot stable autrement.

Les migrations sont réversibles avant toute donnée de production et idempotentes selon les conventions existantes du dépôt. Clés et jetons ne sont pas copiés dans ces tables ; la provenance de sécurité référence l'identité authentifiée sans stocker le secret.

Rétention par défaut des événements : 90 jours, configurable. L'événement de révocation et les métadonnées minimales empêchant la réattribution d'une identité sont conservés selon la politique du pilote. La purge est transactionnelle, journalisée et ne modifie pas les fiches courantes.

**Journalisation et audit (correction n°7).** Chaque action critique est journalisée dans `directory_event` (append-only) avec : type d'événement, `participant_id` concerné, acteur (adresse authentifiée ou `operator`), horodatage serveur, révision de profil avant/après pour les modifications, `status_source` et `status_reason` pour les transitions. Sont journalisés au minimum : création (`participant.registered`), modification de profil (`profile.updated`), transitions de présence (`presence.*`), défis (`challenge.issued`, `challenge.result`, `challenge.superseded`), désactivation (`participant.disabled`), révocation (`participant.revoked`). Les journaux n'exposent aucun secret ni payload de mission ; ils sont bornés en taille par ligne. L'audit post-incident est possible avec les seuls événements et l'identité authentifiée, sans accès aux paquets.

## 7. JSON, limites et erreurs

- Payload maximal : limite de paquet v0.6 (1 Mio), enveloppe incluse.
- `page_size` par défaut : 100 ; minimum 1 ; maximum 500.
- Taille maximale d'une page de réponse : 800 Kio de payload JSON, afin de laisser une marge pour l'enveloppe ; si la réponse dépasse, le coordinateur réduit la page et fournit `next_cursor`.
- `cursor` opaque, limité à l'émetteur authentifié, au `snapshot_id` et à la durée configurée ; durée par défaut 5 minutes.
- Horodatages RFC 3339 UTC ; identifiants en UUIDv7 canoniques minuscules.
- JSON strict UTF-8 ; champs obligatoires validés ; propriétés inconnues rejetées dans les objets de contrôle `coord.directory.v1`. Les objets de capacité peuvent porter `extensions` namespacées pour permettre des capacités futures sans interprétation implicite.

**Quotas et throttling (correction n°4).** Le coordinateur borne les requêtes d'annuaire par adresse authentifiée (compteurs en mémoire, sans label par participant) :

- `heartbeat` : accepté si le dernier heartbeat accepté date d'au moins un quart d'intervalle (défaut 7,5 s) ; au-delà de 10 requêtes par minute par adresse, les suivantes reçoivent `RATE_LIMITED` sans effet d'état ;
- `hello` : au-delà de 60 requêtes par minute par adresse, `RATE_LIMITED` ;
- `announce`/`profile.update` : au-delà de 10 requêtes par minute par adresse, `RATE_LIMITED` ;
- les défis sont déjà bornés par participant et globalement (§8).

Les compteurs de quota ne créent aucune série métrique par participant. Les limites sont configurables par rail et exposées dans la politique renvoyée par `hello` (`effective_presence_policy` et `rate_limits`). `RATE_LIMITED` est un refus fonctionnel sans aucun effet d'état : un heartbeat throttled ne rafraîchit pas `last_seen_at` et ne peut donc pas être utilisé pour maintenir artificiellement `connected` ; le client doit respecter l'intervalle annoncé.

Codes fonctionnels retournés dans les payloads `INFO` :

`OK`, `PARTIAL`, `INVALID_REQUEST`, `NOT_AUTHORIZED`, `RATE_LIMITED`, `CURSOR_EXPIRED`, `PROFILE_REJECTED`, `STALE_PROFILE_REVISION`, `CHALLENGE_EXPIRED`, `NOT_FOUND`.

Les codes inconnus échouent de manière fermée. La requête `hello` ne fait pas de défi synchrone à chaque participant : elle renvoie l'état live déjà maintenu par le coordinateur et les timestamps de fraîcheur. Cela évite de rendre la réponse dépendante d'un participant lent.

**Clause anti-fuite sur les erreurs (correction n°10).** Toute réponse d'erreur, quel que soit le code, obéit aux règles de visibilité §8 : elle ne révèle ni l'existence d'une fiche masquée ou d'un participant hors droits, ni une adresse, ni un chemin interne, ni une erreur SQL ou système brute, ni un secret. Les motifs d'erreur sont génériques et codés (`status_reason`), exprimés sans contenu de fiche. Une erreur de décodage ne confirme pas l'existence de l'opération visée au-delà du code fermé retourné. Les chaînes de diagnostic sont expurgées avant toute journalisation (§8).

## 8. Sécurité et visibilité

Trois portées de visibilité sont définies :

- `rail_member` : visibilité par défaut aux participants authentifiés du rail : adresse COORD, type, nom public, versions, capacités autorisées, statut rail et dates de présence ;
- `operator` : propriétaire, source d'installation, détails de diagnostic, historique complet et mesures internes ;
- `private` : configuration locale et données opérationnelles sensibles, jamais rendues par `hello` ni `history`.

Les secrets (jetons, clés API/privées, cookies), payloads de mission, prompts, réponses LLM et chemins privés sont interdits dans tout champ de fiche ou événement. Les chaînes de diagnostic sont nettoyées des secrets avant persistance.

`announce`, `profile.update`, `heartbeat` et `withdraw` sont autorisés pour l'adresse authentifiée uniquement. La création de participants par une annonce n'est acceptée que si l'adresse est préprovisionnée ou si une règle opérateur l'autorise. L'opération `hello` donne une carte consultable mais aucun droit d'adresser un participant. Les droits sont évalués à nouveau au dépôt et à la livraison.

Les contrôles actifs de présence sont bornés par participant et globalement. Par défaut : un défi en vol par participant, délai de réponse 5 secondes, au plus une relance après 30 secondes, puis `unreachable`. Ces seuils sont configurables et exposés dans la politique live renvoyée par `hello`.

## 9. Modèle Go logique

Les noms de packages peuvent suivre l'architecture existante du dépôt ; les responsabilités et sémantiques suivantes sont normatives :

```go
type Directory interface {
    Announce(ctx context.Context, authenticatedAddress string, profile Profile) (ProfileResult, error)
    Update(ctx context.Context, authenticatedAddress string, expectedRevision uint64, patch ProfilePatch) (ProfileResult, error)
    Heartbeat(ctx context.Context, authenticatedAddress string, report HeartbeatReport) error
    Withdraw(ctx context.Context, authenticatedAddress string) error
    Hello(ctx context.Context, requester string, query HelloQuery) (HelloSnapshot, error)
    History(ctx context.Context, requester string, query HistoryQuery) (HistoryPage, error)
    ApplyChallengeResult(ctx context.Context, authenticatedAddress string, result ChallengeResult) error
}
```

Le handler Coord Lang valide d'abord l'enveloppe et l'identité de `depart`, décode le payload par `extension`/`operation`, vérifie l'autorisation, appelle le service annuaire, puis émet la réponse `INFO` corrélée. La logique métier du répertoire n'est pas placée dans un fournisseur LLM ni dans le pilote.

Les fonctions internes de store sont transactionnelles pour la création/mise à jour de profil et l'ajout de l'événement associé. Le coordinateur ne confirme pas une mise à jour avant que son état et son événement soient durablement écrits.

## 10. Périmètre d'implémentation

### Inclus

- inventaire local au démarrage depuis la source d'installation existante ;
- enregistrement/mise à jour authentifiés ;
- heartbeat, TTL et défis légers ;
- état live et statut amont séparés ;
- requêtes `hello` et `history` via `DEMANDE`/`INFO` ;
- pagination, filtrage, contrôle d'accès, journal durable ;
- quotas et throttling par adresse authentifiée ;
- intégration des compteurs globaux bornés.

### Exclu de cette livraison

- balayage du réseau ou d'Internet ;
- fédération entre hubs ou annuaire mondial ;
- lancement automatique d'un appel LLM pour mesurer la santé ;
- partage de secrets ou de prompts ;
- négociation automatique de prix, sélection ou invocation automatique d'un connecteur ;
- flux push/stream de changements ; la présence live est consultable dans chaque photographie `hello`.


## 11. Recette et tests d'acceptation

Tous les tests utilisent une horloge contrôlée, un stockage temporaire et des participants simulés. Aucun fournisseur LLM ni réseau externe n'est appelé.

1. **Compatibilité v0.6 :** les fixtures et tests existants de v0.6 restent inchangés et passent ; les paquets v0.6 non annuaire gardent leur comportement.
2. **Version :** v0.7 `draft` est rejetée en production et acceptée en test seulement si l'option d'atelier est activée ; en-tête et `lang_version` divergents sont rejetés.
3. **Provisioning :** une entrée de l'inventaire local crée une fiche `registered` ; aucune entrée n'est `connected` avant un signal authentifié.
4. **Annonce :** profil autorisé accepté, révision initiale fixée par le serveur, événement créé ; adresse usurpée, participant non préprovisionné ou champ système modifié refusé.
5. **Heartbeat :** identité correspondante actualise l'heure serveur ; horloge client falsifiée n'altère pas `last_seen_at` ; heartbeat d'un autre participant refusé.
6. **TTL :** à 89 s après dernière présence, état inchangé ; à 90 s, transition vers `stale` et défi programmé ; défi expiré produit `unreachable` ; réponse valide rétablit `connected`.
7. **Révocation :** heartbeat reçu après révocation ne réactive pas la fiche ; le routage ne livre pas de paquet au participant révoqué.
8. **Séparation des états :** `rail_status: connected` et `upstream_status: unavailable` sont simultanément possibles et correctement renvoyés.
9. **Hello :** réponse corrélée au paquet demandeur ; instantané horodaté ; filtres et options appliqués ; participants `registered`, `connected`, `stale`, `unreachable`, `disabled` et `revoked` traités selon les droits.
10. **Pagination :** mêmes `snapshot_id` sur toutes les pages ; aucun doublon ni omission ; curseur expiré, modifié ou présenté par un autre émetteur refusé.
11. **Historique :** chaque transition et changement de profil produit un événement ; heartbeats ordinaires ne créent pas une ligne par période ; purge respecte la rétention configurée.
12. **Confidentialité :** vérification automatisée qu'aucun jeton, clé, prompt, payload, cookie ou chemin privé ne figure dans les réponses et événements.
13. **Défi non facturable :** faux connecteur vérifie que le défi n'appelle aucun endpoint de génération ou d'action métier.
14. **Persistance :** redémarrage du coordinateur conserve les fiches, états calculables, versions de profil et historique ; un participant dont le TTL a expiré n'est pas réannoncé connecté par défaut.
15. **Bornes :** JSON invalide, UTF-8 invalide, capacités trop volumineuses, page > limites et filtres inconnus donnent les erreurs prévues sans écriture partielle.
16. **Concurrence :** deux mises à jour à même `expected_profile_revision` : une seule réussit, l'autre reçoit `STALE_PROFILE_REVISION`.
17. **Observabilité :** compteurs ajoutés sans labels à cardinalité non bornée ; aucune adresse individuelle, aucun ID de participant ni de paquet comme label.

Recettes ajoutées en v0.3 :

18. **Retour `unreachable` :** un heartbeat valide reçu alors que le participant est `unreachable` rétablit `connected` en une seule transition (`presence.restored`), sans passage par `stale` ; l'événement `challenge.superseded` est journalisé si un défi était en vol.
19. **Défi échoué puis heartbeat :** défi expiré (`stale` -> `unreachable`) puis heartbeat valide dans la même fenêtre : `connected`, pas d'état intermédiaire ; le résultat tardif du défi n'a aucun effet.
20. **Quotas :** un flux de heartbeats au-delà du quota reçoit `RATE_LIMITED` sans mise à jour de `last_seen_at` ni événement ; `hello` en rafale reçoit `RATE_LIMITED` ; aucun effet sur les autres participants.
21. **Snapshot :** participant ajouté après la première page absent du snapshot en cours ; participant révoqué entre deux pages omis des pages restantes sans mention ; états de présence servis à l'heure de la page ; curseurs de snapshots différents non mélangeables.
22. **Horloge :** test de non-régression vérifiant qu'aucun chemin de production n'injecte d'horloge alternative ; toutes les transitions journalisées portent l'horodatage serveur.
23. **Erreurs sans fuite :** pour chaque code d'erreur, vérification automatisée qu'aucune adresse, fiche masquée, chemin interne ou texte système n'apparaît dans le payload d'erreur.
24. **`unreachable` sans perte de droits :** participant `unreachable` reste adressable (`can_address` inchangé) ; ses opérations de fiche restent autorisées ; les défis cessent après la durée configurée.

Pour chaque recette, consigner le SHA de départ, branche, commande exécutée, résultat et SHA soumis. Tout `PASS` doit être adossé à une exécution réelle.

## 12. Ordre de réalisation

1. Inventorier dans le dépôt les composants d'annuaire, d'authentification, de stockage, de bus et de métriques ; relever la branche et le SHA de départ. Réutiliser les interfaces existantes si elles satisfont ce contrat.
2. Ajouter types JSON et validation stricte du profil `coord.directory.v1`, avec fixtures valides et invalides.
3. Ajouter stockage/migrations, transitions d'état et journal transactionnel ; tests avec horloge contrôlée.
4. Ajouter le handler `DEMANDE`/`INFO` pour `announce`, `heartbeat`, `profile.update`, `withdraw`, `hello` et `history`.
5. Ajouter le gestionnaire de TTL et de défis légers, avec connecteurs simulés.
6. Ajouter filtrage des droits, pagination par snapshot et tests de non-divulgation.
7. Ajouter quotas et throttling par adresse authentifiée, puis métriques bornées et tests de redémarrage.
8. Exécuter non-régression v0.6 et l'ensemble des recettes §11 ; soumettre le SHA exact pour réception indépendante.

Le développement ne modifie pas directement la spec v0.6 frozen, ne fusionne pas et n'active pas v0.7 en production sans décision explicite du pilote.

## 13. Critère de sortie

Un développeur externe authentifié peut envoyer `DEMANDE/hello`, recevoir en `INFO` une carte JSON paginable, comprendre qui est enregistré, connecté, périmé, injoignable, désactivé ou révoqué, connaître les capacités publiées et leurs sources, consulter l'historique autorisé, puis adresser un participant selon les droits du rail. Le tout fonctionne sans accès SQL et sans exposer de secret.

La v0.7 ne peut passer de candidate à frozen qu'après réussite complète de la recette §11, mise à jour du registre §14, validation de la compatibilité COORD Net (§11 de v0.6) et décision du pilote.

[exit 0]