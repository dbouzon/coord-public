module github.com/dbouzon/osnias-clearing/coord/a2a

go 1.27

require (
	coordengine v0.0.0
	github.com/a2aproject/a2a-go/v2 v2.9.0
	golang.org/x/sys v0.49.0
)

require (
	github.com/google/uuid v1.6.0 // indirect
	golang.org/x/mod v0.42.0 // indirect
	golang.org/x/sync v0.24.0 // indirect
)

replace coordengine => ../go
