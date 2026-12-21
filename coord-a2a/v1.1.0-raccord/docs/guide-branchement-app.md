# Guide de branchement d'une application sur le rail COORD Lang

Ce guide repond a la question du developpeur : « je connecte mon appli a qui,
et comment savoir qui est present sur le rail ? »

- Base normative : Coord Lang v0.6 figee (épinglée `docs/coord-lang-v0.6.md`,
  sha256 `fd8d13c6...`).
- Découverte : profil `coord.directory.v1`, opération `hello` (SPEC Coord Lang
  v0.7 candidate, §4.6). La v0.7 est `draft` : acceptée en atelier uniquement,
  jamais en production, tant que le pilote n'a pas figé et immatriculé la
  version au registre §14.

## 1. Ce que le pilote fournit a l'app

| Element | Role |
|---|---|
| URL du bus | API HTTP loopback du coordinateur (ex. `http://127.0.0.1:8790`) |
| Adresse COORD | `role@process` de l'app (ex. `ia_redactrice@atelier-01`) |
| Jeton | secret bearer couvrant cette adresse |

## 2. Les trois routes du bus

| Route | Role |
|---|---|
| `POST /v1/paquets` | déposer un paquet (202 sans corps) |
| `GET /v1/boite?adresse=role@process` | retirer le prochain paquet livré (200/204) |
| `POST /v1/paquets/{id}/ack?adresse=…` | accuser réception |

En-têtes : `Authorization: Bearer <jeton>` et `X-Coord-Lang-Version: <version>`
(égal au champ `lang_version` du paquet, sinon rejet).

## 3. Le paquet (enveloppe v0.6, champs fermes)

```json
{
  "id": "0183f2a1-7c21-7abc-8f3d-2e9a1b4c5d6e",
  "lang_version": "0.6",
  "tour": 14,
  "depart": "ia_redactrice@atelier-01",
  "arrivee": "coordinatrice@systeme",
  "intention": "DEMANDE",
  "horodatage": "2026-12-11T12:00:00Z",
  "empreinte": "sha256-jcs:<hex>",
  "payload": "<texte>"
}
```

- `intention` : `CONTRIBUTION`, `VERDICT`, `DEMANDE`, `INFO`,
  `ECHEC_TECHNIQUE`, `GOUVERNANCE`.
- `empreinte` : `sha256-jcs` du tableau JCS `[id, tour, depart, arrivee,
  intention, payload]` (RFC 8785, CRLF normalisés en LF, horodatage et
  `lang_version` exclus).
- Taille maximale : 1 Mio, enveloppe incluse.

## 4. Savoir qui est present : hello

L'app depose un paquet `DEMANDE` vers `coordinatrice@systeme` (hors contrôle de
tour), avec `lang_version: "0.7"` et le payload :

```json
{
  "extension": "coord.directory.v1",
  "operation": "hello",
  "request_id": "<id du paquet>",
  "filters": {"participant_type": ["application", "ai_connector"]},
  "include": {"capabilities": true, "versions": true, "access_for_requester": true},
  "page_size": 100,
  "cursor": null
}
```

La tour repond dans la boite de l'app par un paquet `INFO` corrélé par
`request_id` (égal a l'é`id` du paquet de requête), contenant la carte du rail :
participants visibles, adresse `coord_address`, type, état
(`registered/connected/stale/unreachable/disabled/revoked`), capacités
publiées, et `access_for_requester.can_address`.

L'énumération ne confère aucun droit : chaque paquet adressé est contrôlé de
nouveau au dépôt et a la livraison.

Codes fonctionnels du profil : `OK`, `PARTIAL`, `INVALID_REQUEST`,
`NOT_AUTHORIZED`, `CURSOR_EXPIRED`, `PROFILE_REJECTED`,
`STALE_PROFILE_REVISION`, `CHALLENGE_EXPIRED`, `NOT_FOUND` (fermés,
fail-closed).

## 5. Sequence type d'une application seule

1. Déposer `hello` → recevoir la carte du rail.
2. Choisir un destinataire avec `can_address: true`.
3. Lui déposer le paquet métier (`CONTRIBUTION`, `DEMANDE`…).
4. Lire les réponses dans sa boîte, acker chaque paquet.

## 6. Etat de l'implémentation (M-COORD-ANNUAIRE-01, increments 1 et 2)

- `hello` : implémenté (registre inventaire local, fiches `registered`,
  filtres `participant_type`/`rail_status`/`capability`, inclusions,
  pagination opaque, politique live 30 s / TTL 90 s).
- `heartbeat` : implémenté (incrément 2). Dépôt d'un `heartbeat` avec les
  champs `participant_id`, `profile_revision`, `reported_at`,
  `upstream_status` ; réponse `heartbeat.result` avec la fiche du demandeur.
  Règles : l'adresse authentifiée de l'enveloppe fait foi (on ne bat que pour
  soi), `last_seen_at` est l'heure serveur (`reported_at` n'est jamais utilisé
  pour dater), fiche non inscrite ou révoquée = `NOT_AUTHORIZED`, champs
  heartbeat refusés sur `hello` (`INVALID_REQUEST`), TTL 90 s évalué
  paresseusement à la lecture : `connected` -> `stale` (`status_reason`
  `TTL_EXPIRE`), un heartbeat revalide immédiatement (`HEARTBEAT_VALID`).
- `announce`, défis de présence (chemin vers `unreachable`), `history`,
  persistance `directory_*` : non inclus (missions ultérieures de la
  SPEC v0.7).

