# Plan d'implémentation — COORD Net v0.41 (M-COORD-NET-02)

**Branche :** `mission/coordnet-v041` depuis `main`. **Règle impérative :** extension du paquet `go/internal/coordnet` (v0.44 figée) et du harnais `go/cmd/harnais-coordnet` — aucun paquet doublon. **Aucun delta de protocole** : la structure `Paquet` (champs 1-11, CBOR keyasint), les états et le wire format v0.44 restent inchangés ; la v0.41 ajoute le transport HTTPS au-dessus.

## Architecture retenue

- **Hub** (`coordhub`) : API HTTP JSON en loopback (`127.0.0.1` pendant le dev), registre SQLite (WAL), jetons Bearer (empreinte SHA-256 seule en base, jamais le jeton).
- **Nœud** (`coordnode`) : client HTTPS sortant uniquement, aucun port ouvert ; stocke la réponse localement AVANT de l'envoyer ; resend idempotent sans rappel modèle.
- Le paquet Net v0.44 voyage en `application/cbor` sur HTTPS ; le pont TRANSIT local (`Envelopper`/`Decharger`) reste la remise locale côté nœud.

## Fichiers ajoutés dans `go/internal/coordnet/`

| Fichier | Rôle |
| --- | --- |
| `etat.go` | Constantes d'état (EN_ATTENTE/PRIS/ACQUITTE/TERMINE/ECHEC) + transitions valides, fail-closed |
| `registre.go` | Registre SQLite hub : schéma T5 (noeud/paquet/contenu), WAL, migrations, CRUD, échéances |
| `hub.go` | Routes T3 : `GET /v1/paquets/suivant` (long poll 30 s), `POST /v1/paquets/{id}/ack`, `POST /v1/reponses`, `GET /v1/blocs/{sha256}` ; auth Bearer, 401/403/404/409/413 |
| `noeud.go` | Client sortant : poll/ack/appel/envoi, reconnexion, vérification SHA-256 des blocs (cache inclus), MTU, reprise après arrêt brutal |
| `harnais` | `go/cmd/harnais-coordnet` : sous-scénario bout-en-bout multi-nœuds (httptest loopback) |

## Jalons

1. Plan (ce document) — commit avant code.
2. Couche état + registre SQLite : cycle EN_ATTENTE→PRIS→ACQUITTE→TERMINE/ECHEC, PRIS sans ack sous 30 s → EN_ATTENTE, reprise après réouverture de la base.
3. Hub HTTP loopback + tests d'intégration (nœuds simulés, httptest).
4. Nœud sortant + pont TRANSIT + tests (idempotence, crash, bloc altéré).
5. Harnais bout-en-bout multi-nœuds.
6. Compte rendu Drive 08-Coord-Net + push branche sur le bare. Pas de fusion, pas de déploiement.

## Points consignés pour le pilote (hors périmètre, à arbitrer)

- La spec T3 ne prévoit pas de route d'upload de blocs (`contenu`) : le hub accepte les blocs via méthode interne (CLI admin), le `GET /v1/blocs/{sha256}` lit. Aucun invention de route wire.
- Une réponse déposée avec `Usage.Erreur` non vide fait passer le paquet à ECHEC (interprétation de « signale un échec », T4) ; sinon TERMINE.
- Délai post-accusé (T4) : `appels permis × délai par appel + 30 s`, configurable côté hub (défaut 5 × 60 s + 30 s).
