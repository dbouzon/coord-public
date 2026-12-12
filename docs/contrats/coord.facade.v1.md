# Contrat HTTP de façade — coord.facade.v1

**Statut :** figé au commit de gel de SPEC-ARCH-HUB-01 v0.5 ; exigible dès la recette T1.
**Portée :** routes internes de la façade `coord-connectd` entre le serveur MCP (`vps-mcp`) et le bus COORD Lang.
**Transport :** HTTP/1.1 sur loopback exclusivement (ou canal authentifié explicitement prévu) ; jamais publié sur Internet.

## 1. Authentification et identité

- Chaque requête porte un jeton Bearer de façade, distinct du jeton bus et des jetons LLMBridge.
- Le jeton identifie un participant COORD unique ; identité, rôle, adresse source, tour et destination sont déterminés ou validés côté serveur à partir du jeton.
- Le client ne peut pas fournir ni modifier ces champs dans le corps de la requête ; toute tentative est ignorée ou rejetée (`409`).
- Absence ou invalidité de jeton : `401 JETON_INVALIDE`.

## 2. Limitation de débit et file

- 20 dépôts de demande par minute et par identité appelante ; file bornée à 100 requêtes par émetteur.
- Au-delà : `429 RATE_LIMITE_FACADE` avec `Retry-After`, avant tout dépôt sur le bus.

## 3. Routes

### 3.1 `POST /demandes`

Soumettre une demande. **Appelant :** serveur MCP.

Requête :

- En-têtes : `Authorization: Bearer <jeton façade>` ; `Idempotency-Key: <chaîne ≤ 128 caractères, fournie par l’appelant>` ; `Content-Type: application/json`.
- Corps : JSON ≤ 64 Ko, schéma `demande.schema.json` (type de demande, charge utile bornée, aucun champ d’identité, de rôle, de tour ou de destination).

Réponses :

- `202` : `{"request_id": "<uuid>", "expire_at": "<RFC 3339>"}` — `expire_at` est fixé par la façade, jamais par le client.
- `400 CORPS_INVALIDE` : JSON invalide, schéma non respecté, corps trop grand.
- `401 JETON_INVALIDE` ; `409 IDEMPOTENCY_CONFLICT` (même `Idempotency-Key`, corps d’empreinte différente) ; `429 RATE_LIMITE_FACADE`.
- `503 BUS_INDISPONIBLE` : dépôt sur le bus impossible ; la demande n’est pas mise en file.

### 3.2 `GET /demandes/{request_id}/reponse`

**Appelant :** serveur MCP (polling). Réponses :

- `200` : réponse corrélée complète, schéma `reponse.schema.json`.
- `202` : en cours, pas de contenu.
- `404` : identifiant inconnu pour cette identité appelante.
- `410` : demande expirée.
- `409` : conflit d’identité.

### 3.3 `GET /demandes/{request_id}/etat`

**Appelant :** serveur MCP. Réponse `200` : `{"etat": "<recue|deposee_bus|en_traitement|terminee|echec|expiree>"}`, sans contenu de réponse ni détail interne. Les mêmes codes d’erreur que §3.2 s’appliquent.

Les routes `/repondre` et `/signal` de la v0.4 sont supprimées : les réponses et signaux de T2 transitent par le bus.

## 4. Corrélation et expiration

- `request_id` (façade) ↔ identifiant de paquet COORD Lang ↔ identifiant d’appel hub : la ligne de corrélation est journalisée à chaque étape.
- `expire_at` est fixé par la façade à la réception ; la façade refuse tout traitement après échéance et rend `410`. T2 vérifie `now < expire_at − marge` avant tout appel hub (`DEMANDE_EXPIREE`, aucun appel hub).
- Ordre strict des délais, valeurs mesurées en T1 : `délai amont du hub < délai d’appel de T2 < expire_at < timeout MCP/tunnel`.

## 5. Idempotence

- `Idempotency-Key` fournie par l’appelant sur `POST /demandes` ; la façade conserve l’empreinte du corps (SHA-256).
- Même clé et même empreinte : `202` avec le même `request_id` (redélivrance sans nouveau dépôt bus).
- Même clé et empreinte différente : `409 IDEMPOTENCY_CONFLICT`, aucun dépôt bus.
- Les enregistrements d’idempotence sont conservés selon la rétention des journaux d’usage (30 jours).

## 6. Erreurs

Toute erreur est bornée et expurgée : ni secret, ni prompt intégral, ni détail fournisseur. Chaque erreur porte un code stable (`JETON_INVALIDE`, `CORPS_INVALIDE`, `IDEMPOTENCY_CONFLICT`, `RATE_LIMITE_FACADE`, `BUS_INDISPONIBLE`) et un `request_id` lorsque connu.

## 7. Journalisation

Par requête : horodatages, identité appelante, `request_id`, état, empreinte du corps, code d’erreur. Identifiant de session ChatGPT si fourni : à titre indicatif non authentifiant. Aucun prompt ni réponse intégrale par défaut.

## 8. Schémas

`demande.schema.json` et `reponse.schema.json` sont versionnés dans ce même répertoire au commit de gel ; toute modification crée `coord.facade.v2`, jamais de changement silencieux de v1.
