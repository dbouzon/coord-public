
## Façade coord.facade.v1 — coord-connectd (M-COORD-HUB-T1-01, #84)

Jalon T1 de la SPEC-ARCH-HUB-01 : raccordement de `vps-mcp` au bus via la
façade `coord-connectd` (Go, `go/internal/facade` + `go/cmd/coord-connectd`),
contrat figé `docs/contrats/coord.facade.v1.md` + schémas
`demande.schema.json` / `reponse.schema.json` (écart de gel comblé en T1).

### Routes (loopback uniquement)

| Route | Méthode | Réponse |
|---|---|---|
| `/demandes` | POST | `202 {request_id, expire_at}` ; 400/401/409/429/503 |
| `/demandes/{id}/reponse` | GET | `200` réponse corrélée ; `202` en cours ; `404`/`409`/`410` |
| `/demandes/{id}/etat` | GET | `200 {etat}` : recue, deposee_bus, en_traitement, terminee, echec, expiree |

Garanties : jeton de façade **distinct** (identité mappée côté serveur, champs
d'identité du corps ignorés) ; rate limit 20 dépôts/min/identité + file bornée
100 avec `Retry-After` **avant** tout dépôt bus ; corps ≤ 64 Ko ;
`Idempotency-Key` ≤ 128 avec empreinte SHA-256 (redélivrance sans second dépôt,
conflit 409) ; `expire_at` fixé par la façade, `410` après échéance ;
`503 BUS_INDISPONIBLE` si le dépôt bus échoue (la demande n'est pas mise en
file, l'entrée d'idempotence est retirée) ; corrélation request_id ↔ paquet
bus ↔ réponse (payload `{"request_id":...}`) ; persistance SQLite (WAL) qui
survit au redémarrage ; journaux expurgés, jamais de corps ni de jeton.

### Démarrage (fail-closed)

```sh
export COORD_FACADE_JETON_BUS=...      # jeton BUS de la façade
export COORD_JETON_MCP=...             # un jeton par identité appelante
coord-connectd --bus-url http://127.0.0.1:8080 \
  --journal /var/lib/coord/facade-journal.jsonl \
  --db /var/lib/coord/facade.db \
  --arrivee-t2 agent@coord-agent \
  --identites vps-mcp:COORD_JETON_MCP
```

### Tests

`go test ./internal/facade/` : 9 recettes sur transport bus factice — nominal
(dépôt visible sur le bus, réponse corrélée), lectures (202/404/401), jetons,
limites de corps, idempotence (redélivrance + conflit), rate limit (429 +
`Retry-After`, aucun dépôt bus au-delà), tunnel coupé (503 puis reprise),
expiration (410, réponse tardive ignorée), redémarrage (persistance).

