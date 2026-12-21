# Coord Core v1.5

[English](README.en.md) · [Changelog](../CHANGELOG.md) · [Licence](LICENSE)

Module Go autonome du moteur normatif COORD. Il expose la machine d’états, les habilitations, les empreintes JCS, le budget, l’arrêt, la reprise et le référentiel local des missions.

## Utilisation

Le paquet public est `github.com/dbouzon/coord/coord-core/v1.5`. Les composants internes sont embarqués dans le module. L’application appelante reste responsable de l’authentification des identités et des décisions du pilote.

## Vérification

Depuis ce répertoire avec Go 1.27

```sh
go build ./...
go vet ./...
go test -race -count=1 ./...
```

La spécification est disponible dans [spec/coord-spec-1.0.md](spec/coord-spec-1.0.md).

## Provenance

Sources extraites de `go/internal/` au commit `fa1a7d0fe9fa5b12569be7b85ad81b3d13ced4ed` du dépôt privé. Les imports sont adaptés au module autonome. Le test JCS utilise une copie locale du vecteur partagé `docs/conformite-v15/ordre_cles_utf16.json`. Le moteur de la racine reste inchangé.

Licence des sources AGPL-3.0-only avec option commerciale selon les fichiers de licence. Les notices de la spécification sont conservées.
