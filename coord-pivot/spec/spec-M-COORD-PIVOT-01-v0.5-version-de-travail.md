# Spec M-COORD-PIVOT-01 — Coord Pivot : adaptateur interne du moteur vers une API LLM

Version 0.5 — Auteur : Mistral (pour le pilote Denis Bouzon)

## 0. Changelog et références

**v0.5** (13/12/2026 au soir) : intègre la 3e revue (A_CORRIGER) et ses 5 conditions minimales :
1. **Règles d'entrée/sortie et réservation fermées** : rejet (plus plafonnement silencieux) de toute entrée au-dessus de la borne ; surcoût de formatage des messages compté ; **plafond de sortie toujours envoyé au fournisseur** ; refus de tout appel facturable sans plafond prouvable ; modèle retourné divergent = rejet ou exposition ; arrondi/débordements définis ; sort de la réservation à l'expiration (72 h) explicité.
2. **Contrat aligné sur la réponse OpenAI réelle** : liste fermée de métadonnées inertes reconnues puis ignorées (`id`, `object`, `created`, `model`) ; fixture issue de la réponse officielle dans la batterie ; mapping fermé `max_tokens`/`max_completion_tokens` par profil ; invariant sémantique `total = prompt + completion` en **seconde étape du validateur Go** ; concordance schéma↔validateur présentée comme **test différentiel sur un corpus défini**, pas comme preuve d'identité.
3. **DNS ancré à la connexion effectivement établie** : anti-rebinding/TOCTOU (dialer épinglé à l'adresse vérifiée, toutes les réponses A/AAAA, refus de toutes les plages non globales y compris ULA IPv6 et IPv4-mappées, pas de re-résolution libre, nom DNS conservé pour TLS/SNI).
4. **Résolution de `ref` définie** (forme, stabilité, opacité, accès autorisé) + **tombstone durable d'idempotence** après purge, atomique avec le règlement.
5. **Références et métadonnées corrigées** : branche P1a erronée déclarée nulle et non avenue ; description de la PR #22 mise à jour vers la v0.4/v0.5 ; **datation corrigée : toutes les décisions datent du 13/12/2026** (les mentions « 14/12 » antérieures étaient des erreurs de datation, corrigées ici).

Décision pilote structurante (13/12/2026) : le périmètre est l'**adaptateur interne** ; la participation adressable d'une API est une **mission future distincte** (évolution versionnée du protocole).

Références épinglées :
- Dépôt : `dbouzon/coord-public`, `main` @ `2497b84` (`2497b84f77255e4018c77bd46990f072d9586d38`).
- Protocole : CLRC/6 gelé v1.0, codec `go/internal/clrc6`, **intouchable** (aucun opcode, sous-type ou code wire nouveau ; le payload ERR:REJ/reject ne transporte que `t` et `ref`).
- Paquet d'accueil : `go/internal/pivot`.
- Sources externes citées par la revue et admises : comptage de tokens conversationnel OpenAI (marqueurs de formatage), types officiels `ChatCompletion`, paramètres officiels (`max_completion_tokens`).

## 1. Objet, périmètre et invariants (13/12/2026)

Coord Pivot est un **adaptateur interne du moteur vers une API LLM**, profil fermé `openai-chat-v1` (contrat propre à COORD). Pas un participant Coord Lang, pas d'annuaire, aucune trame.

**Flux habilités** (registre interne, table fermée — chaque entrée définit les 4 éléments exigés par la revue) :

| Flux | Provenance de l'entrée | Identité qui demande | Contenu rendu | Emplacement de remise |
| --- | --- | --- | --- | --- |
| `plan` | payload `PLAN:REQ` du flux de mission | l'exécutant déclaré de la mission (rôle `EXEC`) | proposition de texte de plan (donnée opaque) | le hub l'encapsule dans le champ contenu du `PLAN:REQ` ; jamais ailleurs |
| `preuve` | payload `EVID:OBS` | l'exécutant déclaré (`EXEC`) | synthèse de preuve (donnée opaque) | champ contenu de l'`EVID:OBS` ; jamais ailleurs |

**Invariant vérifiable (remplace « aucune transition ne peut être suggérée »)** : la sortie du pivot est une **donnée opaque** (une proposition). Aucun parseur ni outil n'en extrait d'instructions ; le pivot ne peut pas muter la machine d'états du hub ; **seule une action explicitement autorisée du pilote ou de l'acteur prévu** (via les verbes de gouvernance CLRC/6) change l'état. Vérifié par test : le contenu renvoyé n'apparaît jamais comme instruction exécutée ni comme argument d'un verbe de gouvernance.

## 2. La fonction (P1a)

Ordre des vérifications fail-closed (chaque échec court-circuite tout ce qui suit) :
1. Profil de confiance (0600, registre interne) — `E_PROFIL_INCONNU`.
2. Registre interne : profil enregistré ET flux habilité pour le demandeur (table §1) — `E_ANNEXE_REFUSEE`.
3. Idempotence (hub) : empreinte = sha256(mission + flux + profil + version du profil + contexte d'autorisation + requête canonique). Rejeu identique → réponse enregistrée renvoyée (pas une erreur) ; contenu différent sous même clé → `E_REJEU` ; en cours → `E_EN_COURS`. **Portée unique de la clé** : (mission, flux, profil/version, autorisation) — un EchangeID n'est jamais libre de reboucler (tombstone §5.3).
4. Requête canonique (§3) — `E_PAYLOAD`.
5. Budget (§5) : **rejet de l'entrée hors borne, plafond de sortie envoyé au fournisseur**, réservation — `E_POLICY` ou `E_PAYLOAD`.
6. Appel HTTP unique (§4).
7. Validation (§3) — `E_PAYLOAD`.
8. Normalisation, encapsulation par le flux, règlement.

États hub : `RESERVE → EMIS → RECU → CLOTURE`.

## 3. Profil fermé `openai-chat-v1` (contrat aligné sur la réponse réelle)

**Requête** (fermée) : `messages` (requis), `temperature` (0-2), `max_tokens` (> 0, optionnel). Le `model` est **imposé par le profil**. Rejetés : `stream`, `tools`, `tool_choice`, `n`, `logprobs`, tout champ inconnu, tentative d'imposer un modèle.

**Champ de plafond de sortie, mapping fermé par profil** : le profil porte `champ_borne_sortie ∈ {max_tokens, max_completion_tokens}` (traduction fermée). Le plafond **envoyé au fournisseur** est toujours `min(borne requête, borne profil)` ; requête au-dessus de la borne profil → rejet `E_PAYLOAD`. Le choix du champ est lié au `model` du profil (certains modèles de raisonnement n'acceptent pas `max_tokens`).

**Réponse — deux niveaux de validation** :
- **Structurel (schéma 2020-12 embarqué, empreintes fixées)** : clés de premier niveau autorisées = `choices`, `usage`, **plus une liste fermée de métadonnées inertes reconnues puis ignorées : `id`, `object`, `created`, `model`**. Tout autre champ inconnu → rejet. `choices[0]` : `message.content` (chaîne), `finish_reason ∈ {stop, length, content_filter}`. `usage` : 3 entiers. Les métadonnées inertes sont **vérifiées de forme puis ignorées** (jamais transmises au-delà de `model`, voir §5).
- **Sémantique (seconde étape, validateur Go)** : `total_tokens = prompt_tokens + completion_tokens` ; `usage` sans champ supplémentaire ; entiers dans l'entier Go 64 bits ; `model` retourné identique au `model` du profil, sinon **rejet** (ou classement en exposition si un coût a pu être engagé, matrice §5.2).
- **Fixture issue de la réponse officielle** (documentée par les types `ChatCompletion`) dans la batterie : elle doit être acceptée.
- **Concordance schéma↔validateur** : présentée comme **test différentiel sur un corpus défini** (vecteurs partagés : doublons de clés JSON, champs null, résidus après l'objet, entiers hors plage, usage incohérent, usage avec champs supplémentaires, métadonnées inertes, réponses valides) — elle prouve l'accord sur ce corpus, pas l'identité des validateurs sur toute entrée ; le corpus est versionné avec empreintes.

**Priorité des champs** : champs fixes du profil > requête ; conflit → rejet `E_PAYLOAD` (pas d'écrasement silencieux).

## 4. Sécurité HTTP (SSRF ancré à la connexion)

- **URL du profil seul** : https (exception localhost factice), sans userinfo/fragment/query ; hôte, port, chemin du profil ; redirections interdites.
- **DNS anti-rebinding/TOCTOU** : résolution contrôlée **avant** la connexion ; **toutes** les réponses A/AAAA vérifiées ; **toutes plages non globales refusées** (RFC1918, loopback, link-local, **ULA IPv6**, **IPv4-mappées IPv6**) ; exception unique : factices localhost explicites du lot de tests. **Le dialer est épinglé à l'adresse vérifiée : aucune re-résolution libre après vérification** ; le nom DNS original est conservé pour la vérification TLS/SNI.
- **TLS strict** (chaîne et nom vérifiés, pas de contournement) ; **Content-Type de réponse exigé** `application/json` ; **limites appliquées après décompression** (comptage sur les octets lus, pas annoncés) ; limites séparées requête/réponse ; timeout borné.
- **Clé** : fichier 0600, **refus des liens symboliques**, permissions et propriété vérifiées au chargement ; secret jamais dans journal, erreurs ou métadonnées.
- **Proxy système ignoré** (variables d'environnement).

## 5. Budget : bornes prouvables et matrice complète

### 5.1 Estimation conservatrice (reproductible, sans plafonnement silencieux)
- **Entrée** : `octets(messages + rôles) + surcoût de formatage` — le surcoût compte les marqueurs de structure du format chat : **+32 tokens par message** (borne supérieure des marqueurs de conversation, source : comptage officiel conversationnel OpenAI ; si un jour une tokenisation exacte fiable est disponible pour le modèle exact, elle peut remplacer cette borne, sinon elle tient). **Entrée calculée > `bornes_tokens[0]` → REJET `E_PAYLOAD` avant émission, jamais plafonnement** : aucun contenu complet ne part avec une estimation réduite.
- **Sortie** : `min(max_tokens requête, bornes_tokens[1])`, **et ce plafond est envoyé au fournisseur** (champ §3). **Aucun appel facturable sans plafond fournisseur effectif** ; si le profil ne peut pas l'imposer (champ absent du modèle), refus `E_POLICY`.
- Réservation = `(entree × tarif_entree + sortie × tarif_sortie)` micro-centimes EUR, **arrondie au centime supérieur** ; arithmétique 64 bits avec contrôle de débordement (débordement = rejet) ; estimation impossible → refus.
- Tarifs liés au `model` du profil ; **modèle retourné divergent → rejet** (ou exposition §5.2 si émission a eu lieu).

### 5.2 Matrice des issues

| Issue | Preuve | Résolution |
| --- | --- | --- |
| Échec avant émission | pas d'envoi | **Libération** |
| Émis sans réponse certaine (timeout, coupure, crash EMIS→RECU) | aucun verdict | **Issue inconnue** : aucune relance ; réservation **conservée en rapprochement** jusqu'à `rapprochement_max_heures` (défaut 72 h) ; incident journalisé avec **propriétaire** (le hub) ; règlement au relevé fournisseur s'il survient ; **à l'expiration : clôture de l'incident** — le solde réservé pour l'utilisateur est libéré, la **dette potentielle envers le fournisseur est portée par l'incident**, jamais masquée ; condition de clôture : relevé obtenu OU expiration atteinte sans relevé (incident archivé, consultable) ; jamais de réservation éternellement bloquée |
| Réponse valide, usage cohérent, modèle conforme | validé §3 | **Règlement idempotent au réel, borné par le grant** |
| Usage > réservation, réponse invalide, statut ambigu, modèle divergent post-émission | usage/relevé | **Plafonnement au grant**, incident d'exposition externe (dette portée par l'incident), aucun débit silencieux au-delà |

**Distinction comptable** : le solde réservé pour l'utilisateur et la dette potentielle envers le fournisseur sont deux grandeurs séparées ; l'incident porte la seconde.

### 5.3 Atomicité, tombstones et stockages
- Ordre des écritures durables défini à chaque état (RESERVE, EMIS, RECU, CLOTURE) ; verrou atomique et durable par clé d'échange ; concurrence multi-processus par le verrou.
- **Tombstones d'idempotence** : après purge de la réponse, un **tombstone durable** subsiste (clé d'échange, empreinte, état de règlement) — **le même identifiant ne peut jamais redevenir libre** et déclencher un second appel facturable. Le tombstone est écrit **atomiquement avec le règlement** ; il est stocké séparément du contenu de réponse (rétention régie par profil) et n'est jamais purgé avec lui.
- Deux stockages distincts : journal (sans contenu, chaîne de hachage) ; stockage d'idempotence (réponses, rétention régie) ; tombstones (durables, hors rétention courte).

## 6. Flux SSE (P2, après réception de P1b)

Texte seul ; parseur d'événements conforme ; **schémas des chunks terminaux et d'usage fixés avant lancement de P2** (critère d'entrée) ; annulation coopérative ; EOF prématuré = erreur ; `[DONE]` = marqueur ; dépassement de borne = abandon. Texte complet publié au flux seulement après validation. Mêmes règles budgétaires §5.

## 7. Codes : causes internes, `ref` et résolution

Les huit codes (`E_PROFIL_INCONNU`, `E_ANNEXE_REFUSEE`, `E_EN_COURS`, `E_REJEU`, `E_PAYLOAD`, `E_POLICY`, `E_TIMEOUT`, `E_ISSUE_INCONNUE`) sont des **causes internes** uniquement — ils ne sont pas des champs transmis. Le rejet CLRC/6 (`ERR:REJ/reject`) ne transporte que `t` et `ref` (registre gelé). 

**Forme de `ref`** : identifiant **opaque, stable, non interprétable** de forme `pivot:<empreinte d'échange court>` ; sa stabilité est garantie (jamais réutilisé, jamais réécrit). **Résolution** : un destinataire autorisé (participant de la mission concernée) obtient le détail via le **journal local du hub**, par le service interne de consultation du journal (accès existant, authentifié, sans contenu de requête ni secret) ; le journal lie `ref` → cause interne, matrice §5.2, état de l'échange. Aucun nouveau code wire, opcode ou sous-type ; les codes CLRC/6 (`E_PROFILE`, `E_POLICY`, `E_STATE`, `E_CONFLICT`, `E_PAYLOAD`) restent les codes du rejet métier, la cause pivot étant le détail résolu par `ref`.

## 8. Frontières

llmbridge : face amont (HTTP du moteur). Pivot : adaptateur interne (hub → API). Connecteurs : adaptateurs spécialisés. **Une seule autorité de facturation** : la voûte ; budgets, réservations, règlements, incidents transitent par elle. La sécurité HTTP du pivot est propre au pivot (profil déclaratif fermé).

## 9. Lotissement et réceptions

- **P1a — faisabilité seule** : package autonome, dépendances injectées, factices déterministes. Preuve de faisabilité ; aucun raccordement réel, aucune recette de production. **Critère d'entrée P1b : réception de P1a par le pilote.**
- **P1b — raccordement réel** : hub, voûte, verrouillage atomique et durable, résolution budgétaire, reprise après redémarrage, collisions, concurrence multi-processus, **matrice de crashes vérifiée point par point**, tombstones. **Critère d'entrée P2 : réception de P1b + schémas des chunks terminaux/usage fixés.**
- **P2 — SSE** (§6).
- **P3 — CI, documentation, manifeste** : job CI `pivot` ; documentation de l'adaptateur interne et du **contrat de profil** ; **aucun profil de confiance de déploiement publié**.

## 10. Tests (corpus versionné)

F1 : factices buffer déterministes ; fixture issue de la réponse officielle OpenAI ; vecteurs §3 (métadonnées inertes, doublons de clés, champs null, résidus, entiers hors plage, usage incohérent, usage avec champs supplémentaires, `max_tokens` refusé pour un modèle `max_completion_tokens`, conflit champs fixes, model dans la requête refusé) ; §4 (URL avec query/userinfo/fragment, hôte privé, ULA IPv6, IPv4-mappée, re-résolution impossible à observer par le dialer épinglé, clé 0644 ou symlink refusée, Content-Type absent rejeté) ; §5 (entrée hors borne rejetée avant émission, plafond envoyé vérifié, débordement arithmétique, modèle retourné divergent, expiration du rapprochement) ; **test différentiel corpus schéma↔validateur** (empreintes). F2 (P1b) : crashes injectés à chaque état, rejeu concurrent multi-processus, reprise, tombstone après purge (second appel impossible), expiration avec incident. F3 (P2) : chunk malformé, EOF, `[DONE]` absent, annulation, bornes, timeout inter-chunk.

## 11. Hors périmètre

Participant adressable / annuaire (mission future, évolution versionnée) ; modification du codec gelé ; nouveaux codes/opcodes/sous-types wire ; retry ; function-calling (noyau) ; inférence embarquée ; surfaces externes ; schémas arbitraires en configuration ; profils de confiance de déploiement publiés.

## 12. Alignement (corrections de record, 13/12/2026 au soir)

- **Branche `mission/pivot-01-p1a`** : créée par erreur au SHA de `main` (2497b84) — **déclarée nulle et non avenue** ; elle ne porte aucun contenu P1a. Le contenu P1a (SHA `341cdf32fcf0b4bf56f8794eea6fbf2f8ff8f274`) vit sur la branche nommée `mission/pivot-01-p1b` (erreur de nommage historique, constatée par la 3e revue) ; la PR #22 reste sur cette branche. Un renommage propre sera fait au moment de la mise en conformité P1a avec la spec (branche neuve `mission/pivot-01-p1a-v2` reprenant le contenu au SHA `341cdf3`), après PLAN_ACCEPTE.
- **Description de la PR #22** : mise à jour — elle décrit un lot P1a **antérieur à la v0.4/v0.5** ; les mentions d'annuaire et de libérations de réservation y sont marquées obsolètes ; mise en conformité du code requise avant toute candidature (v0.5 : model hors requête, registre interne, rejet d'entrée hors borne, plafond envoyé, métadonnées inertes, DNS épinglé, tombstones).
- **Datation corrigée** : toutes les décisions (période interne, participation future, licence) datent du **13/12/2026** ; les mentions « 14/12/2026 » antérieures étaient des erreurs de datation de rédaction, sans effet sur les décisions elles-mêmes.
- Écart de licence : arbitré le 13/12/2026 — AGPL-3.0-only + option commerciale.

## 13. Historique

- v0.1 → A_CORRIGER (1re revue) ; v0.2 ; v0.3 → A_CORRIGER (2e revue) ; v0.4 → A_CORRIGER (3e revue).
- v0.5 : cinq conditions de la 3e revue intégrées (bornes d'entrée/sortie sans plafonnement silencieux, surcoût de formatage, plafond fournisseur, contrat aligné sur la réponse réelle avec métadonnées inertes et mapping `max_completion_tokens`, invariant sémantique en seconde étape, concordance comme test différentiel sur corpus, DNS épinglé anti-rebinding, `ref` résoluble, tombstones durables, matrice d'expiration, alignement des métadonnées PR/branches et datation corrigée).
