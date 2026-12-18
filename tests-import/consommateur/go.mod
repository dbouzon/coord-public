module exemple.com/coord-consommateur

go 1.27

require (
	github.com/dbouzon/coord-public/coord-commun v0.3.1
	github.com/dbouzon/coord-public/coord-connect v0.6.6
	github.com/dbouzon/coord-public/coord-lang v0.7.0
)

require (
	github.com/dustin/go-humanize v1.1.0 // indirect
	github.com/fxamacker/cbor/v2 v2.10.0 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/ncruces/go-strftime v1.1.0 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	github.com/x448/float16 v0.8.4 // indirect
	golang.org/x/sys v0.49.0 // indirect
	modernc.org/libc v1.80.1 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.12.1 // indirect
	modernc.org/sqlite v1.64.0 // indirect
)

replace github.com/dbouzon/coord-public/coord-commun => ../../coord-commun

replace github.com/dbouzon/coord-public/coord-connect => ../../coord-connect

replace github.com/dbouzon/coord-public/coord-lang => ../../coord-lang
