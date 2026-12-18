module github.com/dbouzon/coord-public/coord-connect-v0.6

go 1.27

// Adoption M-COORD-COMMUN-01 J4/T5 : socle commun.
require github.com/dbouzon/coord-public/coord-commun-v0.3 v0.3.1

// replace : les deux modules vivent dans le même dépôt (monorepo),
// résolution locale sans réseau, fidélité par blob SHA.
replace github.com/dbouzon/coord-public/coord-commun-v0.3 => ../coord-commun-v0.3

require (
	github.com/fxamacker/cbor/v2 v2.10.0
	modernc.org/sqlite v1.64.0
)

require (
	github.com/dustin/go-humanize v1.1.0 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/ncruces/go-strftime v1.1.0 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	github.com/x448/float16 v0.8.4 // indirect
	golang.org/x/sys v0.49.0 // indirect
	modernc.org/libc v1.80.1 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.12.1 // indirect
)
