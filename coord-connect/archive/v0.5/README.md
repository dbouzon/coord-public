# Coord Connect — SDK Go v0.5

Le SDK permet à une application de déposer et de suivre des demandes sur le bus COORD. Il prend en charge les empreintes, le journal d’idempotence et la reprise selon la spécification.

## Références

- [Spécification v0.5](../../docs/spec-coord-connect-v0.5.md)
- [Sources et tests du SDK](../../go/pkg/coordclient/)
- [Façade HTTP](../../go/internal/facade/)
- [Point d’entrée du service](../../go/cmd/coord-connectd/)
- [Manifeste de packaging](../../packaging/modules/coord-connect.json)
- [Contrat de la façade](../../docs/contrats/coord.facade.v1.md)

## Vérification

Depuis la racine du dépôt

```sh
cd go
go test ./pkg/coordclient ./internal/facade
go build ./cmd/coord-connectd
```

Le SDK dépend actuellement de packages internes au module Go du dépôt. Son import depuis un module Go externe reste à qualifier.
