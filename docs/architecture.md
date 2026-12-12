# Architecture COORD (modules et flux)

Ce document détaille la carte des modules du pack COORD, telle que définie dans la vision produit (SPEC-VISION-COORD-01, dossier Drive 01-Specifications).

## Le pack COORD

| Module | Rôle | Où il vit |
| --- | --- | --- |
| Coord Core | Noyau : missions, verdicts, machine à états, gouvernance du pilote | `go/` + moteurs Python `coord06*.py` |
| Coord Lang | Langage du protocole : verdicts, phases, grammaire commune, schémas | `schemas/`, `docs/spec/`, `coord-lang/` |
| Coord Annuaire | Registre des agents | `a2a/annuaire/` |
| Coord Connect | Branchement des applications locales et connecteurs LLM directs | `connecteur/`, `go/internal/connecteurs/`, `llmbridge/` |
| Coord Client | Point de branchement unique des applications clientes (locales ou distantes) | à spécifier (v1.0) |
| Coord A2A | Rail de dialogue inter-agents HTTP JSON | `a2a/`, `coord-a2a/` |
| Coord Net | Transport local/déporté transparent | `mcp/`, `a2a/rail.go` |
| Coord Front | Client de référence (front web du pilote) | `front/`, `go/cmd/coord-front/` |

## Flux : comment une app parle au serveur

```
Application (locale) ──Coord Connect──┐
                                     ├── Coord Client ──> Serveur COORD (Coord Core)
Application (distante) ──rail HTTP───┘        │
                                               ├── Coord Connect ──> LLM (OpenAI, Mistral)
                                               ├── Coord A2A ────> agents (locaux/déportés)
                                               └── Coord Annuaire ─> qui est joignable
```

Règles :

1. Toute application cliente passe par Coord Client (authentification du pilote, pas de client anonyme en écriture).
2. Local : accès direct via Coord Connect. Distant : uniquement par le réseau (rail HTTP JSON), jamais d'accès direct aux fichiers ni aux connecteurs.
3. Le compteur de trafic (type Orpheus) est côté serveur : un client ne déclare jamais sa propre consommation ; il alimente la voûte monétaire et le journal d'audit.
4. Un agent ne sait jamais s'il parle à un voisin local ou à un service distant (Coord Net).
5. La gouvernance n'est pas contournable côté client : refus du serveur explicites, jamais d'auto-réception, écriture réservée au pilote.

## Découpage physique du dépôt

Le découpage physique actuel (a2a/, go/, connecteur/, front/...) correspond aux modules selon la table ci-dessus. Un réalignement des noms de répertoires sur les noms de modules (coord-core/, coord-client/...) est envisagé pour la v1.0 ; il se fera par mission dédiée (spec, batteries, revue des deux IA, fusion par le pilote), jamais en renommage direct.
