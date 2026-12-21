# Conformité A2A — matrice des endpoints

> Page en miroir de `dbouzon/coord-public` ; les numéros de PR référencent ce dépôt public.

Dernière mise à jour : 13/12/2026 (missions M-COORD-PUB-01/01e).

Le rail COORD A2A (répertoires `a2a/`, `coord-a2a/`, `go/internal/a2a/`) parle JSON-RPC sur HTTP. Cette page dit précisément ce qui est implémenté et testé, et ce qui ne l'est pas.

## Implémenté et testé

| Fonction A2A | État | Preuve rejouable |
| --- | --- | --- |
| Découverte : `/.well-known/agent-card.json` (Agent Card) | servie par les socles d'agents, résolue par le rail (fail-closed si la carte est illisible) | `coord-a2a/mistral/mistral_test.go`, `coord-a2a/rail_test.go` |
| `message/send` | synchrone : le run se déroule dans l'appel ; un envoi qui ne produit pas une tâche A2A suivable est **refusé** (identifiant de tâche durable exigé) | `coord-a2a/rail.go`, `coord-a2a/ti06b_test.go` |
| `tasks/get` | suivi borné de l'état d'une tâche, fail-closed sur l'inconnu | `coord-a2a/rail.go` |
| `tasks/cancel` | avec vérification de l'état terminal après annulation (`ANNULATION_NON_CONFORME` sinon) | `coord-a2a/rail.go` |
| Transport JSON-RPC sur HTTP | seul transport supporté | `a2a/factories.go` (`NewAgentInterface`, `TransportProtocolJSONRPC`) |
| Écoute locale (127.0.0.1) + jeton d'authentification | mode déporté | `coord-a2a/socle/socle.go` |

## Non implémenté

| Fonction A2A | État |
| --- | --- |
| `message/stream` (SSE) | non implémenté |
| `tasks/resubscribe` | non implémenté |
| Notifications push (`pushNotificationConfig`) | non implémenté |
| Transports gRPC / REST-JSON | non implémentés (JSON-RPC uniquement) |

## Éprouvé sous

Les chemins fail-closed du rail sont testés **à un exemplaire chacun**, pas sous volume : un doublon (i, q) à contenu identique, un écart de séquence, un HMAC invalide, une identité changée, une session sans certificat client, et des sessions locale + distante concurrentes sur la même mission (batterie de gel, `gel_test.go`). Aucun test de charge dédié au rail A2A n'existe : le stress test publié ([`docs/rapport-stress-ab-v06.md`](../docs/rapport-stress-ab-v06.md)) porte sur le bus Coord Lang v0.6 et la voie hub v4, pas sur `coord-a2a/`.

## Ce qui n'est pas encore prouvé

- **Test croisé avec un agent A2A d'un autre éditeur** : tous les tests automatisés opposent des instances COORD entre elles (serveurs factices, adaptateurs Mistral et Claude Code). L'interopérabilité de bout en bout avec un agent tiers reste à démontrer.
- **Validation de l'Agent Card contre le schéma officiel A2A en CI** : les cartes servies suivent la structure du SDK, mais aucune vérification de schéma automatisée n'est encore en place.
