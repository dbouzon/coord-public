# COORD Pivot — répertoire de prépublication (mission M-COORD-PIVOT-01)

**Coord Pivot** est l'adaptateur interne du moteur COORD vers une API LLM, selon un profil
fermé `openai-chat-v1`. Ce répertoire est un **cliché de prépublication** : il rassemble, en un
seul endroit autonome, la spécification, le code, les tests et les documents de recette de la
mission. La source canonique reste `go/internal/pivot`, `go/internal/pivothub` et `docs/spec/pivot`
du dépôt ; tout écart doit être corrigé dans la source, jamais ici.

## Contenu

| Chemin | Rôle |
| --- | --- |
| `spec/spec-M-COORD-PIVOT-01-v0.3-figee.md` | Spécification v0.3 figée (référence du périmètre interne) |
| `spec/spec-M-COORD-PIVOT-01-v0.5-version-de-travail.md` | Spécification v0.5, version de travail (décision pilote du 13/12/2026 : on code) |
| `recette/recette-stress-P1-P9-2026-12-13.md` | Recette de la campagne de stress P1-P9 |
| `docs/adaptateur-interne.md` | Documentation de l'adaptateur interne (lot P3) |
| `docs/contrat-profil.md` | Contrat de profil de confiance (lot P3) ; aucun profil de déploiement publié |
| `go/` | Code + tests autonomes (module `coordengine` minimal) |

Paquets Go inclus : `internal/pivot` (adaptateur P1a : fonction `P` + flux SSE `PFlux` du lot P2,
31 tests + batterie F3 + 9 panels de stress P1-P9), `internal/pivothub` (raccordement réel
hub/voûte, lot P1b : états persistés RESERVE→EMIS→RECU→CLOTURE, verrou multi-processus, voûte
monétaire durable, matrice de crashes), `internal/persist` (écriture atomique), `internal/jcs`
(canonisation JSON). Schémas des chunks SSE fixés avant lancement du P2, empreintes au manifeste.

## Vérification

```sh
cd go
go build ./...
go vet ./internal/...
go test -race -count=1 ./internal/pivot/ ./internal/pivothub/ ./internal/persist/ ./internal/jcs/
cd internal/pivot/schemas && sha256sum -c manifeste.json
```

Aucune clé, aucun réseau externe : tous les tests utilisent des serveurs factices
déterministes sur 127.0.0.1.

## Garanties principales

- Fail-closed partout : registre, voûte, manifeste d'autorisations ou profil corrompu = refus de tout appel.
- Idempotence durable : un échange émis n'est JAMAIS rejoué ; l'incertitude est payée (rapprochement 72 h).
- Voûte monétaire en centimes entiers : réservation conservative AVANT émission, plafond global liant.
- Estimation conservative rejetée en dehors des bornes : jamais de plafonnement silencieux ; plafond de sortie toujours envoyé au fournisseur.
- Profil fermé : `model` imposé par le profil, champs inconnus rejetés, champs fixes prioritaires (conflit = rejet).
- Flux SSE (P2) : contrat fermé deltas → terminal → usage → `[DONE]`, EOF prématuré = erreur, annulation coopérative, silence inter-chunk borné, texte publié seulement après validation intégrale.
- DNS épinglé anti-rebinding, redirections interdites, clé de confiance 0600 sans lien symbolique.
- Le rejet CLRC/6 ne porte que `t` et `ref` ; aucun code interne ne fuit sur le fil.

## Gouvernance

Mission suivie dans l'issue dbouzon/coord#100. Les lots P1a, P1b, P2 et P3 sont livrés et
fusionnés ; la campagne de stress P1-P9 est reçue jusqu'à P9 incluse (13/12/2026). Un job CI
`pivot` dédié (vet + race + empreintes des schémas) tourne sur le dépôt canonique. Mise en
service, fusions et activations relèvent du pilote uniquement. Le jeton du rail réel reste
inaccessible à l'outillage automatisé (root-only) : tout appel réel facturable exige son
autorisation écrite.

## Licence

AGPL-3.0-only + option commerciale. Copyright © 2026 Denis Bouzon — ORCID 0009-0007-8894-8902.
