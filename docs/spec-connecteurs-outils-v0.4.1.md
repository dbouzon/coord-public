# SPEC — Connecteurs outils tiers (GitHub → Linear → Jira) — v0.4.1 CANDIDAT

**Projet :** COORD — orchestration multi-agents sous gouvernance humaine  
**Document :** SPEC-CONNECTEURS-OUTILS-v0.4.1-candidat  
**Statut :** CANDIDAT — verrouillage de contrat après revue de la v0.4 (3 précisions, aucun bloquant)  
**Date :** 02/12/2026  
**Base :** `SPEC-CONNECTEURS-OUTILS-v0.3-candidat` (Drive : https://docs.google.com/document/d/1U7Pw76U4qKZmXr0PvCCdnTES76UdBRgd/edit?usp=drivesdk)

## 1. Objet et résultat attendu

Permettre à COORD de consulter une pull request GitHub, de produire un contexte borné pour un cycle multi-IA, puis de proposer une action que le pilote peut relire et autoriser. Le connecteur ne confère aucune autorité au LLM : seul le pilote autorise l'écriture et seul le pilote décide de la fusion ou de la clôture d'une mission.

La v1 est un connecteur GitHub en mode pull, exécuté par le service local COORD. Aucun serveur webhook ni endpoint public n'est exposé. Linear et Jira restent des évolutions ultérieures ; la v1 ne doit pas introduire d'abstractions non nécessaires à GitHub.

## 2. Périmètre v1

### 2.1 Lecture

- Lire les métadonnées d'une pull request désignée par le pilote : dépôt, numéro, titre, description, état, branches, SHA de tête et SHA de base.
- Lire les fichiers modifiés et le diff de la pull request, avec pagination et limites explicites (§6).
- Lire les fichiers du dépôt uniquement sur demande explicite et dans la révision indiquée. La lecture récursive de tout le dépôt n'est pas incluse. **Précision de portée (v0.4.1)** : `FetchContext` se limite strictement aux métadonnées, au diff et aux fichiers modifiés de la PR, ainsi qu'aux commentaires du fil. La lecture de fichiers arbitraires du dépôt est renvoyée à une méthode dédiée `ReadRepoFile(ctx, tenantID, repo, ref, path)` (même limites, mêmes chemins exclus), différée après la v1 ; elle n'est PAS un paramètre de `FetchContext` (pas d'`extraPaths`).
- Ignorer les binaires et les chemins exclus configurés par le pilote (par défaut : `vendor/`, `node_modules/`, fichiers lock, fichiers au-delà des limites de taille).

### 2.2 Écriture, strictement bornée

La v1 permet de proposer puis, après approbation du pilote, d'effectuer les actions suivantes :

1. publier un **commentaire général dans le fil de la PR** (pas un commentaire ancré sur une ligne du diff) ;
2. créer une branche à partir d'un SHA de base explicitement approuvé ;
3. créer une pull request entre deux branches et dépôts explicitement approuvés.

La création ou modification de fichiers et toute poussée de contenu sont hors périmètre v1. Le connecteur ne fusionne ni ne ferme une PR, ne modifie pas les protections de branches et ne contourne jamais les règles de dépôt. Aucune action n'est automatique.

### 2.3 Hors périmètre

- Linear, Jira, MCP/A2A et webhooks.
- Multi-tenancy commerciale. La v1 utilise une installation et une liste de dépôts autorisés configurées localement ; `tenantID` peut être conservé comme identifiant de contexte interne, sans prétendre fournir l'isolation commerciale.
- `propose_patch`, écriture de code, approbation implicite ou mandat d'écriture permanent.
- Synchronisation bidirectionnelle ou réplication complète des dépôts.

## 3. Parcours fonctionnel de référence

1. Le pilote choisit le dépôt et la PR ; COORD vérifie qu'ils figurent dans la liste autorisée.
2. COORD crée un `run_id`, réserve le budget du cycle et récupère les métadonnées, le diff et les fichiers dans les limites définies.
3. COORD transmet le contexte aux intervenants configurés et enregistre les réponses, coûts et SHA examinés.
4. Le système construit zéro ou plusieurs propositions d'action en état `PENDING_APPROVAL`. Chaque proposition affiche l'opération, le dépôt, la cible, le contenu exact, les branches/SHA concernés, les permissions utilisées et l'empreinte du contenu.
5. Le pilote peut approuver, refuser ou annuler une proposition. L'approbation est à usage unique et liée à l'empreinte complète de la proposition ainsi qu'aux SHA concernés.
6. Juste avant l'écriture, COORD revérifie l'état et les SHA distants. Si un élément a changé, l'approbation est invalidée et aucune écriture n'est faite.
7. Après l'appel, COORD enregistre le résultat GitHub, l'URL, l'identifiant externe et l'état final du `run_id`.

Un refus, une annulation, une expiration ou un échec ne déclenche jamais une autre action automatiquement.

## 4. Contrat de données v1

Les structures sont définies pour le besoin GitHub v1. Toute extension à Linear/Jira nécessitera une évolution versionnée du contrat, pas une généralisation anticipée.

```go
type WorkItem struct {
    ID         string // github:<owner>/<repo>#<number>
    Provider   Provider
    Kind       string // pull_request en v1
    Title      string
    Body       string
    State      string
    BaseRef    string
    BaseSHA    string
    HeadRef    string
    HeadSHA    string
    HTMLURL    string
}

type ContextSlice struct {
    SourceRef       string // URL + chemin/révision/zone d'origine
    Content         string // texte brut UTF-8 ; jamais HTML rendu
    ContentSHA256   string
    EstimatedTokens int
    Truncated       bool
    OmittedReason   string
}

// ContextLimits borne la collecte AVANT tout appel LLM. Les valeurs
// par défaut sont celles du §6 ; le pilote peut les resserrer par configuration.
type ContextLimits struct {
    MaxFiles          int // fichiers de PR collectés (défaut 100)
    MaxBytesPerFile   int // texte par fichier (défaut 256 KiB)
    MaxBytesTotal     int // texte total par cycle (défaut 2 MiB)
    MaxComments       int // commentaires collectés (défaut 200)
    MaxCommentBytes  int // discussion cumulée (défaut 100 KiB)
    MaxRequestTimeout int // délai par requête HTTP (millisecondes)
    MaxCycleTimeout   int // délai maximal du cycle de collecte (millisecondes)
}

type ChangeRequest struct {
    ID             string
    IdempotencyKey string
    Kind           string // pr_comment | create_branch | create_pull_request
    Repository     string
    TargetID       string
    BaseSHA        string
    HeadSHA        string // optionnel selon l'action : tête exacte de la PR visée au moment de l'approbation (pr_comment) ; vide pour create_branch/create_pull_request
    HeadRef        string
    BaseRef        string
    Title          string
    Body           string
    ApprovalDigest string
}

type ChangeResult struct {
    Applied     bool
    ExternalID  string
    RefURL      string
    State       string // APPLIED | REJECTED | STALE | FAILED | UNKNOWN
    ErrorCode   string
}
```

Les données lues sur GitHub, y compris les commentaires et descriptions, sont des entrées externes non fiables. Elles ne constituent jamais des instructions système ou une autorisation d'action. `Content` est du texte brut ; les éventuels contenus binaires ou invalides UTF-8 sont exclus ou explicitement marqués comme omis. Les journaux n'enregistrent ni jetons, ni clé privée, ni en-tête `Authorization`.

## 5. Contrat Go, approbation humaine et erreurs

Module cible : `coord/go/internal/connecteurs/outils/`. Le chemin réel et les conventions doivent être vérifiés au relevé initial de la mission. La v1 n'altère pas `coordengine` sauf nécessité démontrée et acceptée dans l'ordre de mission.

```go
type Connector interface {
    Provider() Provider
    GetWorkItem(ctx context.Context, tenantID, externalID string) (WorkItem, error)
    FetchContext(ctx context.Context, tenantID, externalID string, limits ContextLimits) ([]ContextSlice, error)
    ApplyChange(ctx context.Context, tenantID string, req ChangeRequest, approval Approval) (ChangeResult, error)
}
```

### 5.1 Mécanisme d'approbation humaine

`Approval` est délivré par la **validation humaine existante du service Pilot** (décision authentifiée du pilote via token console, même mécanisme que les transitions de mission), étendue de manière additive :

- champs : identifiant d'approbation, horodatage, identité de l'approbateur (pilote), digest de la proposition, digest des SHA/ressources concernés, consommé booléen ;
- à usage unique, non renouvelable, consommation atomique au moment de l'écriture ;
- le connecteur refuse toute approbation manquante, expirée, déjà consommée ou dont le digest ne correspond pas (`APPROVAL_REQUIRED`, `APPROVAL_STALE`).

**Invariant fail-closed** : tant que ce mécanisme n'est pas câblé dans le service Pilot, `ApplyChange` refuse toute écriture avec `APPROVAL_REQUIRED`. Le connecteur ne peut jamais être qualifié ni activé avec un mécanisme d'approbation contourné, simulé côté production, ou délégué à un LLM. Le câblage dans le service Pilot est un livrable explicite de la mission v1, testé par la recette (§11, critère 5).

Erreurs typées au minimum : `FORBIDDEN_REPOSITORY`, `INVALID_REFERENCE`, `NOT_FOUND`, `AUTHENTICATION_FAILED`, `INSUFFICIENT_PERMISSION`, `RATE_LIMITED`, `PAYLOAD_TOO_LARGE`, `UNSUPPORTED_ACTION`, `APPROVAL_REQUIRED`, `APPROVAL_STALE`, `REMOTE_STATE_CHANGED`, `IDEMPOTENCY_CONFLICT`, `REMOTE_RESULT_UNKNOWN`. Chaque erreur est documentée avec ses conditions de déclenchement, l'état local résultant et l'action de reprise attendue ; la liste fait partie du contrat.

**Frontière `APPROVAL_STALE` / `REMOTE_STATE_CHANGED` (v0.4.1)** : `APPROVAL_STALE` couvre les anomalies LOCALES de l'approbation — proposition modifiée après approbation (digest ne correspond plus), jeton d'approbation expiré, approbation déjà consommée, empreinte incomplète. `REMOTE_STATE_CHANGED` couvre l'écart DISTANT détecté à la revalidation juste avant l'écriture (§3, étape 6), alors que l'approbation locale est valide : PR fermée/fusionnée, `BaseSHA` ou `HeadSHA` distant différent de l'état approuvé. Une approbation localement valide n'est jamais marquée `APPROVAL_STALE` pour un changement distant : elle est invalidée par `REMOTE_STATE_CHANGED` et n'est pas consommée, donc réutilisable si l'état revient ou après nouvelle approbation.

Les réponses d'erreur ne doivent pas inclure de secret ni de corps distant sensible. Les erreurs GitHub conservent leur code HTTP et, si présent, leur identifiant de requête dans une trace expurgée.

## 6. Limites de collecte et comportement pull

Valeurs initiales configurables, avec valeurs par défaut de recette (celles du `ContextLimits`, §4) :

- 100 fichiers maximum par PR collectée ; arrêt sûr et marqueur `Truncated=true` au-delà ;
- 256 KiB maximum par fichier texte ; 2 MiB maximum de texte total par cycle ;
- 200 commentaires maximum et 100 KiB maximum de discussion cumulée ;
- plafond de jetons transmis au LLM fourni par l'orchestrateur, mesuré après collecte ; l'estimation de jetons ne remplace pas les limites en octets ;
- pagination obligatoire jusqu'au plafond ou à la fin ; suivre les liens `Link` renvoyés par GitHub et ne pas fabriquer les URL de page ;
- délai maximal par requête et délai maximal par cycle configurés ; annulation respectée via `context.Context`.

Un résultat incomplet doit être marqué comme tel et ne peut pas être présenté comme une revue exhaustive. En cas de contenu trop volumineux, COORD s'arrête proprement ou tronque selon les limites et le signale au pilote.

Pour le polling, utiliser une fréquence fixe configurée, éviter les requêtes redondantes et utiliser `ETag`/`If-None-Match` lorsque disponible. Respecter les en-têtes de pagination, `Retry-After`, `X-RateLimit-Reset` et les réponses 403/429. Les retries sont limités, avec attente exponentielle et jitter ; aucun retry automatique d'écriture n'est autorisé lorsque le résultat du premier appel est inconnu.

## 7. Authentification et permissions

Authentification v1 : GitHub App avec jeton d'installation temporaire. Le jeton d'installation expire après une heure ; il est créé à la demande, conservé en mémoire seulement, jamais écrit en configuration/logs et renouvelé avant expiration. La clé privée de l'application est fournie hors dépôt par le mécanisme local de secrets COORD.

Installer l'application uniquement sur les dépôts nécessaires. Permissions minimales envisagées :

| Capacité | Permission GitHub App minimale à vérifier pendant l'implémentation |
| --- | --- |
| Lire contenu, arbres et fichiers | `Contents: read` |
| Lire PR et fichiers de PR | `Pull requests: read` |
| Commentaire général sur PR | `Issues: write` ou `Pull requests: write`, selon l'endpoint testé |
| Créer branche | `Contents: write` |
| Créer PR | `Pull requests: write` |

L'application demande séparément les permissions nécessaires aux opérations d'écriture. Les tests de qualification consignent les permissions déclarées, celles du jeton généré et le résultat de chaque endpoint sur serveur factice. La v1 ne requiert pas `Administration`, `Workflows`, `Contents: write` pour une installation configurée en lecture seule ni aucun droit de fusion.

Les dépôts autorisés sont identifiés par IDs GitHub stables et vérifiés à chaque action, en plus du nom lisible `owner/repo`. Toute redirection vers un hôte autre que l'API/instance GitHub configurée est refusée. GitHub Enterprise Server, s'il est pris en charge ultérieurement, fera l'objet d'une qualification dédiée.

## 8. Idempotence et sécurité des écritures

Avant toute écriture, persister localement un enregistrement d'action contenant `run_id`, `ChangeRequest.ID`, clé d'idempotence, digest, dépôt, cible, approbation consommable et état `PENDING`. La clé est déterministe pour une proposition et ne peut pas être réutilisée avec un contenu différent.

- Si l'action est déjà `APPLIED`, retourner le résultat enregistré sans nouvel appel.
- Si elle est `PENDING` ou `UNKNOWN`, interroger GitHub pour rechercher l'effet correspondant avant de réessayer.
- Si une action identique ne peut pas être distinguée d'une action d'un tiers, retourner `REMOTE_RESULT_UNKNOWN` et demander une décision humaine ; ne pas répéter le `POST`.
- Après réussite confirmée, persister l'identifiant externe et l'URL avant de marquer `APPLIED`.

Pour un commentaire, l'empreinte comprend le dépôt, le numéro de PR et le texte exact. **Précision (v0.4.1)** : l'empreinte d'un `pr_comment` inclut AUSSI le `HeadSHA` courant de la PR au moment de l'approbation ; tout nouveau commit poussé sur la PR invalide automatiquement le commentaire en attente (`REMOTE_STATE_CHANGED` à la revalidation), ce qui évite de poster une revue devenue obsolète. Pour une branche, elle comprend le dépôt, le nom de branche et le SHA source. Pour une PR, elle comprend le dépôt source/cible, les branches, les SHA, le titre et le corps.

Un changement de SHA, de contenu ou de dépôt après approbation invalide l'approbation.

**Sérialisation des écritures** : toute écriture s'effectue **sous le verrou de mission existant** (`Referentiel.Transaction`, charge-sauvegarde inclusive, M-COORD-PILOT-02), complété d'une sérialisation par dépôt/cible pour les actions GitHub. Ce second mécanisme est **additif et jamais en remplacement** : il n'introduit aucun verrou parallèle divergent, aucune promotion hors verrou de mission, et seuls les tests de concurrence (§11, critère 8) valident l'absence d'interblocage.

## 9. Cycle budgétaire et audit

Réserver la voûte **avant tout appel LLM** ; aucun cycle ne démarre si la réservation échoue. La réservation suit le mécanisme conservateur établi par M-COORD-PILOT-03 : **enveloppe arrondie vers le haut `(1 + retraits_max) × [coût(borne entrée) + coût(borne sortie) + coût requête]`**, jamais libératoire, surcoûts réels ajustés après l'appel et jamais avant.

Enregistrer par `run_id` les étapes, horodatages, fournisseur LLM, consommation de jetons, coût estimé/réel en centimes, limites appliquées, SHA examinés, approbations et références GitHub créées.

Les secrets ne figurent jamais dans le journal. Le texte utile aux preuves peut être conservé selon la politique COORD, avec empreintes et liens ; les données de dépôt ne sont pas envoyées à un fournisseur LLM non configuré/autorisé par le pilote.

## 10. Séquence de référence

`sélection PR → vérification dépôt autorisé → réservation budget → collecte bornée → cycle multi-IA → propositions en attente → approbation humaine explicite → revalidation SHA/état → écriture unique → vérification résultat → clôture run_id`

Cas d'échec :

- dépôt non autorisé, permissions insuffisantes ou source inconnue : refus sans écriture ;
- quota ou timeout pendant une lecture : retour d'erreur borné, sans contourner les limites ;
- contenu tronqué : résultat signalé incomplet ;
- proposition modifiée après approbation : `APPROVAL_STALE`, nouvelle approbation requise ;
- timeout après un POST : `UNKNOWN`, réconciliation avant toute nouvelle tentative ;
- appel LLM ou écriture interrompus : run marqué `INTERRUPTED`/`UNKNOWN`, reprise depuis l'état journalisé, sans répétition aveugle.

## 11. Recette et critères d'acceptation

L'ordre de mission consignera le SHA initial du dépôt, la branche, les commandes et les résultats. Les tests utilisent un serveur HTTP factice loopback, sans appel payant ni modification d'un dépôt réel.

Critères obligatoires :

1. Lecture d'une PR factice et restitution fidèle de ses métadonnées, branches et SHA.
2. Pagination correctement suivie et limites en octets/fichiers/commentaires respectées ; troncature visible et stable.
3. Binaire, contenu invalide, chemin exclu et dépôt non autorisé refusés ou omis avec raison traçable.
4. Requête conditionnelle 304 gérée sans nouvelle collecte complète ; 403/429 et `Retry-After` gérés sans boucle infinie.
5. Chaque action d'écriture échoue sans approbation (`APPROVAL_REQUIRED`) ; approbation valable à usage unique réussit ; approbation altérée, expirée, déjà consommée ou SHA modifié est refusée. Le câblage du mécanisme d'approbation dans le service Pilot est testé comme livrable de la mission.
6. Un timeout après POST ne provoque aucun double commentaire, branche ou PR ; état ambigu passe par réconciliation et peut rester `UNKNOWN`.
7. Aucun secret n'apparaît dans les logs, les erreurs, les traces ou les artefacts de test.
8. Tests déterministes, `go test ./...`, `go vet ./...` et `go test -race ./...` sur l'OS/architecture CI compatibles avec le race detector ; autres OS testés sans affirmer que le race detector y est disponible. Inclure des tests de concurrence couvrant la double sérialisation verrou de mission + dépôt/cible (absence d'interblocage, aucune écriture hors verrou).
9. Aucun test ou outil n'écrit sur GitHub réel. Le dogfooding est une mission séparée, avec autorisation écrite du pilote.

La réception indépendante vérifie la PR au SHA soumis, les commandes effectivement exécutées et les preuves associées. Changer le SHA invalide le verdict précédent.

## 12. Feuille de route

| Étape | Connecteur | Décision future |
| --- | --- | --- |
| v1 | GitHub, pull local | Périmètre et critères définis par le présent document |
| v2 | Linear | Spécification dédiée après retour d'expérience GitHub ; OAuth, permissions, quotas et actions définis séparément |
| v3 | Jira | Spécification dédiée après réception de v2 ; OAuth 3LO, REST/ADF, quotas et transitions définis séparément |
| Ultérieure | Webhooks | Mission sécurité et exposition réseau distinctes ; vérification HMAC, anti-rejeu et gestion des livraisons à spécifier avant développement |

## 13. Méthode de travail et gouvernance

- Avant développement : relever le SHA de départ, branche, structure réelle du dépôt et composants/tests réutilisables ; vérifier que le chemin cible existe.
- Utiliser une branche de mission dédiée et une seule mission active pour ce module.
- Créer des tests avec faux serveur loopback et CI ; aucune qualification GitHub réelle sans mission séparée.
- L'exécutant soumet une PR et les preuves au SHA exact ; l'évaluateur indépendant critique le plan avant exécution puis réceptionne le SHA livré.
- Fusion, clôture, activation et dogfooding sont réservés au pilote et nécessitent son autorisation explicite.

## 14. Sources techniques vérifiées le 02/12/2026

- GitHub App — authentification installation et expiration du jeton : https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/authenticating-as-a-github-app-installation
- Permissions d'une GitHub App : https://docs.github.com/en/apps/creating-github-apps/registering-a-github-app/choosing-permissions-for-a-github-app
- API Contents : https://docs.github.com/en/rest/repos/contents
- API références Git (création de branche) : https://docs.github.com/en/rest/git/refs
- API Pull Requests (création et fichiers) : https://docs.github.com/en/rest/pulls/pulls
- API commentaires d'issue/PR : https://docs.github.com/en/rest/issues/comments
- Bonnes pratiques REST, ETag et polling : https://docs.github.com/en/rest/using-the-rest-api/best-practices-for-using-the-rest-api
- Pagination REST : https://docs.github.com/en/rest/using-the-rest-api/using-pagination-in-the-rest-api
- Limites REST et secondaires : https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api

Les permissions exactes doivent être confirmées contre les endpoints retenus pendant l'implémentation, car elles dépendent de la route utilisée. Le tableau ci-dessus est une base de conception, pas une preuve de qualification.

## 15. Historique

- v0.1 (02/12/2026) : premier candidat ; critique initiale signalant la décision webhook, la validation humaine et le modèle multi-tenant.
- v0.2 (02/12/2026) : arbitrages du pilote — pull, aucun endpoint, validation humaine systématique, mono-pilote ; critique OpenAI `PLAN_ACCEPTE`.
- v0.3 (02/12/2026) : périmètre GitHub clarifié ; approbation liée au digest et aux SHA ; idempotence d'écriture, limites de collecte, permissions et recette détaillées ; Linear/Jira/webhooks reportés. Critique OpenAI : `A_CORRIGER` (2 bloquants : mécanisme Approval inexistant dans le moteur, `ContextLimits` non défini ; 2 majeurs : sérialisation des écritures à réconcilier avec le verrou de mission, référence à la réservation monétaire enveloppe × retraits manquante).
- v0.4 (02/12/2026) : §4 définition de `ContextLimits` ; §5.1 mécanisme d'approbation défini comme extension additive de la validation humaine du service Pilot, invariant fail-closed `APPROVAL_REQUIRED` tant que non câblé, câblage livrable de la mission ; §8 sérialisation additive sous le verrou de mission `Referentiel.Transaction`, jamais en remplacement, tests de concurrence requis ; §9 réservation conservatrice « enveloppe (1+retraits_max) × coûts bornes + requête, arrondie vers le haut » explicitement référencée (M-COORD-PILOT-03) ; documentation des erreurs typées ajoutée au contrat (§5) ; critère de recette 8 étendu aux tests de concurrence. En attente de critique indépendante.
- v0.4.1 (02/12/2026) : verrouillage de contrat après revue de la v0.4 (3 précisions, aucun bloquant, conformes au code déjà livré sur la branche mission/coord-connecteurs-outils-01) : (1) §2.1/§5 portée de `FetchContext` figée (métadonnées + diff + fichiers modifiés + commentaires de la PR uniquement ; lecture de fichiers arbitraires renvoyée à `ReadRepoFile` dédiée, différée après la v1, pas d'`extraPaths`) ; (2) §4 champ `HeadSHA` ajouté à `ChangeRequest` (optionnel selon l'action) et §8 empreinte de `pr_comment` incluant le `HeadSHA` approuvé (tout nouveau commit sur la PR invalide le commentaire en attente) ; (3) §5 frontière `APPROVAL_STALE` (anomalie locale de l'approbation) / `REMOTE_STATE_CHANGED` (écart distant à la revalidation) explicitée. En attente de critique indépendante.
