# COORD Lang — contrat d’appel et de reprise v0.1

Le paquet Go `go/internal/coordlang/` contient le registre d’appels durable et les types de charges. Les adaptateurs de transport et leurs tests se trouvent dans `go/internal/coordrail/`.

## Contrat

Une demande porte un `request_id`, une opération, des paramètres et une échéance. La clé du registre associe le demandeur à l’identifiant. L’empreinte JCS de l’opération et des paramètres permet de détecter un conflit de réutilisation de la clé.

Le registre enregistre la demande avant l’effet externe. La transition atomique de `ACCEPTED` vers `RUNNING` réserve l’exécution à un seul appelant. Le résultat terminal est persisté avant son envoi. Après une perte de réponse, une consultation ou un renvoi avec la même clé permet de retrouver l’état enregistré. Une clé expirée conserve une trace empêchant sa réexécution.

## Schémas JSON

- [Demande](../../schemas/call.schema.json)
- [État](../../schemas/call-state.schema.json)
- [Résultat](../../schemas/call-result.schema.json)
- [Erreur](../../schemas/call-error.schema.json)

## Recette

Depuis la racine du dépôt, avec Go 1.27 et les dépendances du module :

```sh
cd go
go test -race -count=1 ./internal/coordlang ./internal/coordrail
go vet ./internal/coordlang ./internal/coordrail
```

Les tests couvrent notamment la concurrence sur le registre et la reprise après perte de réponse. Les essais utilisent des intervenants simulés. Les paramètres de rétention doivent être définis par le pilote avant exploitation.
