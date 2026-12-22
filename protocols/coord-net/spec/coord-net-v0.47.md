# COORD Net v0.47

COORD Net transporte les paquets Coord Lang sur TCP. La coordinatrice publie la carte, puis le client échange directement avec le connecteur. Le code de référence se trouve dans `go/internal/coordrail`.

## Protocole et limites

- CNET v2 est la seule version de négociation acceptée. Le préambule utilise CBOR déterministe et la cible du HELLO est vérifiée avec le secret dérivé.
- TCC v0.2 transporte les paquets. Une trame complète est limitée à 65 535 octets, en-tête et CRC compris.
- Un port de connecteur accepte au plus 32 authentifications en cours et 50 sessions servies. Le créneau HELLO est libéré après l’écriture de l’accord. Au-delà de 50 sessions, le connecteur ferme sans accord.
- Une rafale d’ouvertures peut dépasser temporairement la limite HELLO. Échelonner les ouvertures réduit ces refus.
- Après une remise incertaine, reconnecter puis réémettre le même identifiant et la même empreinte permet de reconnaître une admission antérieure. La décision applicative reste hors du transport.
- Le loopback reste le périmètre de référence. Une sortie réseau exige une protection TLS adaptée.

## Recette locale

Depuis la racine du dépôt, avec Go 1.27 et les dépendances du module :

```sh
cd go
go test -race -count=1 ./internal/coordrail ./internal/coordlang
go vet ./internal/coordrail ./internal/coordlang
go test -race -count=1 -v ./internal/coordrail ./internal/coordlang -run 'TestP10PortCinquanteSessions|TestHelloReponseInfoCorrelee|TestAppelRepriseApresPerte|TestAppelConsultationEtRegressionInfo'
```

P10 ouvre 50 sessions, échange sur chacune, vérifie le refus de la 51e et la libération des créneaux. Les tests HELLO/INFO et de reprise complètent la recette. Les bancs de test utilisent des intervenants simulés sur loopback.

La campagne comparative de l’exécutant sur VPS a mesuré 50/50 sessions, 8 670 INFO/s et un reçu p95 de 14,02 ms. Ces mesures dépendent de la machine et de la charge. Une ouverture simultanée a produit 18 refus transitoires ; le passage échelonné à 60 ms n’en a produit aucun. Les cinq reprises observées après coupure ont retourné `ALREADY_ADMITTED`.

La validation locale de cette publication couvre les tests ciblés ci-dessus. La suite Go globale présente aussi des échecs préexistants dans `internal/clrc6` et `pkg/coordclient` dans l’environnement de recette, reproduits sur la base publique.
