# COORD Pivot — répertoire de prépublication (mission M-COORD-PIVOT-01)

[English](README.en.md) · [Changelog](CHANGELOG.md) · [Licence](LICENSE.md)

**Coord Pivot** est l'adaptateur interne du moteur COORD vers une API LLM, selon un profil
fermé `openai-chat-v1`. Ce répertoire est un **cliché de prépublication** : il rassemble, en un
seul endroit, la fonction, la spécification, le code, les tests et les documents de
recette de la mission. La source canonique reste `go/internal/pivot`, `go/internal/pivothub`
et `docs/spec/pivot` du dépôt ; tout écart doit être corrigé dans la source, jamais ici.

## La fonction

Coord Pivot expose deux points d'entrée vers l'API LLM :

- **`P`** : échange requête → réponse unitaire (adaptateur P1a).
- **`PFlux`** : flux SSE (lot P2) : deltas → chunk terminal → chunk usage → `[DONE]`,
  EOF prématuré = erreur, annulation coopérative, silence inter-chunk borné, texte
  publié seulement après validation intégrale.

Garanties principales :

- Fail-closed partout : registre, voûte, manifeste d'autorisations ou profil corrompu = refus de tout appel.
- Idempotence durable : un échange émis n'est JAMAIS rejoué ; l'incertitude est payée (rapprochement 72 h).
- Voûte monétaire en centimes entiers : réservation conservative AVANT émission, plafond global liant.
- Estimation conservative rejetée en dehors des bornes : jamais de plafonnement silencieux ; plafond de sortie toujours envoyé au fournisseur.
- Profil fermé : `model` imposé par le profil, champs inconnus rejetés, champs fixes prioritaires (conflit = rejet).
- DNS épinglé anti-rebinding, redirections interdites, clé de confiance 0600 sans lien symbolique.
- Le rejet CLRC/6 ne porte que `t` et `ref` ; aucun code interne ne fuit sur le fil.

## La spec

| Chemin | Rôle |
| --- | --- |
| `spec/spec-M-COORD-PIVOT-01-v0.3-figee.md` | Spécification v0.3 figée (référence du périmètre interne) |
| `spec/spec-M-COORD-PIVOT-01-v0.5-version-de-travail.md` | Spécification v0.5, version de travail (décision pilote du 13/12/2026 : on code) |
| `docs/adaptateur-interne.md` | Documentation de l'adaptateur interne (lot P3) |
| `docs/contrat-profil.md` | Contrat de profil de confiance (lot P3) ; aucun profil de déploiement publié |

## Le code

`go/` : module minimal `coordengine`, sans clé et sans réseau externe (tous les
tests utilisent des serveurs factices déterministes sur 127.0.0.1).

| Paquet | Rôle |
| --- | --- |
| `internal/pivot` | Adaptateur : fonction `P` + flux SSE `PFlux`, 31 tests + batterie F3 + 9 panels de stress P1-P9 |
| `internal/pivothub` | Raccordement réel hub/voûte (lot P1b) : états persistés RESERVE→EMIS→RECU→CLOTURE, verrou multi-processus, voûte monétaire durable, matrice de crashes |
| `internal/persist` | Écriture atomique |
| `internal/jcs` | Canonisation JSON |
| `internal/pivot/schemas` | Schémas des chunks SSE fixés avant lancement du P2, empreintes au manifeste |

Vérification :

```sh
cd go
go build ./...
go vet ./internal/...
go test -race -count=1 ./internal/pivot/ ./internal/pivothub/ ./internal/persist/ ./internal/jcs/
cd internal/pivot/schemas && sha256sum -c manifeste.json
```

Vecteurs JCS inclus (`docs/conformite-v15/ordre_cles_utf16.json`, identiques au module principal) : le test `jcs` passe aussi dans le cliché.

## Le stress test

`recette/recette-stress-P1-P9-2026-12-13.md` documente la campagne de stress P1-P9 :
9 panels (crashes, concurrence, voûte, SSE, etc.), exécutés avec `go test -race`.
Campagne **reçue jusqu'à P9 incluse** (13/12/2026). Un job CI `pivot` dédié
(vet + race + empreintes des schémas) tourne sur le dépôt canonique.

## Ce qui reste à faire pour ce module

- Consigner le verdict OpenAI sur la spec v0.5 finale (publiée en l'état « version de travail »).
- Observation du premier run CI `pivot` sur GitHub Actions.
- Publication d'un profil de déploiement (aucun publié à ce jour ; seul le contrat de profil existe).
- Mode RÉEL : jeton root-only, triple verrou ; tout appel réel facturable exige l'autorisation écrite du pilote.
- Décisions pilote : tag `coord-pivot-v0.5`, fusion éventuelle dans main, sync du bare VPS, ménage des branches.

## Gouvernance

Mission suivie dans l'issue dbouzon/coord#100. Les lots P1a, P1b, P2 et P3 sont livrés et
fusionnés ; la campagne de stress P1-P9 est reçue jusqu'à P9 incluse (13/12/2026). Mise en
service, fusions et activations relèvent du pilote uniquement.

## Licence

AGPL-3.0-only + option commerciale. Copyright © 2026 Denis Bouzon — ORCID 0009-0007-8894-8902.
