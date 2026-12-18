module github.com/dbouzon/coord-public/coord-a2a

go 1.27

// Adoption M-COORD-COMMUN-01 : socle commun (verrou).
require github.com/dbouzon/coord-public/coord-commun-v0.3 v0.3.1

// replace : les deux modules vivent dans le même dépôt (monorepo),
// résolution locale sans réseau.
replace github.com/dbouzon/coord-public/coord-commun-v0.3 => ../../coord-commun-v0.3

require (
	github.com/a2aproject/a2a-go/v2 v2.9.0
	golang.org/x/sys v0.49.0
)

require (
	github.com/google/uuid v1.6.0 // indirect
	golang.org/x/mod v0.41.0 // indirect
	golang.org/x/sync v0.23.0 // indirect
)
