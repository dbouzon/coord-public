# Contrat HTTP du hub — coord.llm.v1

**Statut :** figé au commit de gel de SPEC-ARCH-HUB-01 v0.6 ; exigible dès la recette T0.
**Portée :** hub d’inférence LLMBridge : inférence, registre du cycle de vie des appels, magasin de résultats et interface d’administration.
**Transport :** HTTP/1.1 sur loopback exclusivement ; jamais publié sur Internet. Le hub ne parle pas au bus COORD Lang.

## 1. Rôles et jetons

- **Jeton consommateur** (T2, qualification) : porte l’identité du consommateur ; limité aux routes §2 et §3 de ses propres appels ; ne peut pas créer d’autorisation de relance ni accéder aux clés fournisseurs.
- **Jeton pilote** : distinct de tout jeton consommateur ; accès aux routes §4 uniquement ; chaque appel journalisé en audit de gouvernance (1 an).
- Absence ou invalidité de jeton : `401 JETON_INVALIDE`. Un jeton consommateur n’obtient jamais les droits du jeton pilote (`403`).

## 2. Inférence

### `POST /v1/chat/completions`

En-têtes : `Authorization: Bearer <jeton consommateur>` ; `Idempotency-Key: <identifiant d’appel SHA-256(mission_id || paquet_id || empreinte_paquet || destination || modele || tentative)>` ; `X-Coord-Mission: <mission, paquet, empreinte, tentative>` (champs bornés, expurgés, sans prompt ni secret) ; `Content-Type: application/json`.

Corps : JSON ≤ 1 Mo ; `model` dans la liste fermée ; `max_tokens` ≤ 2 000 obligatoire ; plafond vérifiable de 32 000 tokens d’entrée ; `reasoning_effort` facultatif, ensemble fermé `none | minimal | low | medium | high` (M-COORD-HUB-GEM-01 : transmis tel quel au fournisseur via le SDK, jamais inventé ; toute autre valeur = `REQUETE_INVALIDE`).

Séquence obligatoire avant tout appel amont : authentification → validation des en-têtes → destination et modèle dans la table active → idempotence → tentative n+1 autorisée → quotas (réservation atomique : appels, tokens entrée estimés avec majorant, `max_tokens` de sortie, concurrence). Tout échec produit un refus sans appel amont.

Réponses :
- `200` : complétion + `model` réel + `usage` exact du fournisseur ; règlement de la réservation sur l’usage réel.
- `409 IDEMPOTENCY_CONFLICT` : même clé, `empreinte_corps` différente.
- `409 TENTATIVE_NON_AUTORISEE` : `tentative > 1` sans autorisation de relance valide.
- `409 RESULTAT_DISPONIBLE` : appel déjà `termine` (l’état ou le résultat conservé est renvoyé, sans second appel amont).
- `410 RESULTAT_PURGE` : doublon après purge du magasin de résultats ; aucun nouvel appel amont.
- `429 QUOTA_DEPASSE` : quota appels/entrée/sortie/concurrence de la fenêtre glissante 24 h, ou plafond agrégé de destination ; avant tout appel amont.
- `429 DESTINATION_SUSPENDUE` : plafond d’indéterminés ouverts atteint (couple consommateur/destination ou destination).
- `403 DESTINATION_REFUSEE` / `403 MODELE_REFUSE` : destination ou modèle hors table active.
- `502 ERREUR_FOURNISSEUR` (sans détail sensible), `504 LLM_TIMEOUT` (appel passé `indetermine` selon §5).

### `GET /v1/models`

Liste fermée des destinations et modèles actifs pour le consommateur.

## 3. Registre du cycle de vie (jeton consommateur, ses appels uniquement)

### `GET /v1/appels?etat=<etat>&notifie=<bool>`

Liste paginée des appels du consommateur, métadonnées uniquement. États : `recu`, `reserve`, `en_cours`, `termine`, `refuse`, `indetermine`, `resolu_consomme`, `resolu_relance`, `resolu_abandonne`. Filtre `notifie=false` : résolutions à traiter par T2.

### `GET /v1/appels/{id_appel}`

État complet : état, tentative, empreintes (`empreinte_paquet`, `empreinte_corps`), destination, modèle demandé et réel, horodatages, réservation/règlement, `usage`, code d’erreur, `expire_at` éventuel.

### `GET /v1/appels/{id_appel}/resultat`

`200` : réponse conservée dans le magasin de résultats (consommateur propriétaire uniquement) ; `410 RESULTAT_PURGE` après purge (24 h après `termine` ou résolution).

### `POST /v1/appels/{id_appel}/acquitter`

Corps : `{"resultat": "deposee" | "non_executee"}`. Marque la résolution notifiée comme traitée par T2. Une résolution non acquittée est ré-notifiée et reste visible dans la liste pilote.

## 4. Administration (jeton pilote, loopback)

### `GET /admin/quarantaine`

Liste des appels `indetermine` et résolutions non acquittées : métadonnées uniquement (identifiant, mission, paquet, empreinte, consommateur, destination, modèle, horodatages, réservation, présence d’une réponse conservée).

### `POST /admin/quarantaine/{id_appel}/resoudre`

Corps : `{"decision": "consommer_tel_quel" | "autoriser_nouvel_appel" | "abandonner"}`.

- `consommer_tel_quel` : requis une réponse conservée ; passe l’appel en `resolu_consomme` et le notifie à T2.
- `autoriser_nouvel_appel` : enregistre une **autorisation de relance** à usage unique, liée à `(mission_id, paquet_id, empreinte_paquet)` et au consommateur d’origine, valable 24 h ; passe en `resolu_relance` après consommation atomique par la tentative n+1.
- `abandonner` : clôt sans réponse (`resolu_abandonne`) ; T2 publie `LLM_ABANDONNE` au demandeur.

Réponses : `202` décision enregistrée et notifiée ; `409` décision impossible (ex. `consommer_tel_quel` sans réponse conservée) ; `404` appel inconnu. Chaque décision est un événement d’audit de gouvernance (rétention 1 an).

## 5. Sémantique commune

- **Fenêtre glissante de 24 h** : consommation = réservations horodatées dans ]t − 24 h, t] ; aucune remise à zéro calendaire ; fenêtre illisible = fail-closed.
- **Quotas** : par couple (consommateur, destination) : T2 40 appels / 200 000 entrée / 20 000 sortie, concurrence 1 ; qualification 10 / 20 000 / 10 000 ; plafond agrégé `gemini/` : 50 / 220 000 / 30 000. Réservation avant appel, règlement sur usage réel ; usage absent ou invalide = réservation conservée ou état à réconcilier.
- **Indéterminés** : `en_cours` sans règlement (timeout, réponse perdue, état trouvé au redémarrage) ; libère le slot de concurrence au timeout ; plafonds 3 par couple et 5 par destination ; suspension du couple ou de la destination ; levée uniquement par résolution pilote ; notifications à la création, 24 h, 7 jours.
- **Magasin de résultats** : chiffré au repos (clé distincte des clés fournisseurs, hors dépôt) ; prompt jamais stocké ; rétention 24 h ; purge journalisée sans contenu ; l’état d’idempotence subsiste 30 jours.
- **Journalisation** : identifiant d’appel, mission/paquet/empreinte/tentative, consommateur, destination, modèle demandé et réel, horodatages, durée, statut, `usage`, réservation/règlement, code d’erreur. Jamais de secret, prompt ni réponse intégrale dans les journaux.
- **Retry/fallback** : aucun ; le hub ne bascule jamais vers un autre fournisseur ni modèle.
- **Versionnage** : toute modification crée `coord.llm.v2` ; jamais de changement silencieux de v1.
