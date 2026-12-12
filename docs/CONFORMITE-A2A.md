# Conformité A2A — matrice des endpoints

Dernière mise à jour : 12/12/2026 (mission M-COORD-PUB-01).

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

## Ce qui n'est pas encore prouvé

- **Test croisé avec un agent A2A d'un autre éditeur** : tous les tests automatisés opposent des instances COORD entre elles (serveurs factices, adaptateurs Mistral et Claude Code). L'interopérabilité de bout en bout avec un agent tiers reste à démontrer.
- **Validation de l'Agent Card contre le schéma officiel A2A en CI** : les cartes servies suivent la structure du SDK, mais aucune vérification de schéma automatisée n'est encore en place.
