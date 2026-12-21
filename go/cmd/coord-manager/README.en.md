# COORD Manager — first release

Go service with an embedded HTML interface. This release provides a source catalogue, a declared local inventory and a one-shot check of IPv4 loopback ports. Versions specific to the modules, installation and configurable parameters remain to be qualified. The GitHub SHA shown designates the whole repository.

*Read this document in [français](README.md).*

## Startup

From `go/` with Go 1.27, per the repository module

```sh
go test ./cmd/coord-manager
go build -o coord-manager ./cmd/coord-manager
./coord-manager -api-catalogue ../docs/catalogue/api.json
```

Open the loopback URL displayed and enter the session token printed in the console. The interface never stores the token in browser storage. The process refuses any non-loopback listen address. Do not expose this prototype on the Internet.

## COORD OpenAPI

The banner displays COORD OpenAPI. The `-api-catalogue` flag points to the public file `docs/catalogue/api.json`. The page reads the documented providers and tariffs through `GET /api/openapi/catalogue`, protected by the session token. Without a valid path, the server answers 503. The button re-reads the local file without contacting any provider. Tariffs are indicative. Collection, configuration and activation remain to be done.

## Private GitHub

Synchronisation is triggered by the button. Provide `COORD_GITHUB_TOKEN` in the service environment with read access to the repository if needed. Never put the token in the repository. Synchronisation only reads the `main` commit.

## Optional inventory

Pass `-inventory /path/inventory.json` to display declared versions. Example format, with a real SHA to fill in

```json
[
  {"id":"engine","version":"v1.5","commit":"0123456789abcdef0123456789abcdef01234567"}
]
```

Identifiers are those of the catalogue. This file does not prove that a service is running. Without it, the state stays unconfigured. The 49152-49280 port check probes temporary IPv4 TCP links on 127.0.0.1. It does not consult COORD Net quarantines and reserves no port.

## Scope

No privileged installation, no service mutation, no LLM request. Distribution manifests, systemd detection, settings, secrets and protocol negotiation remain for the next releases. Independent acceptance covers the submitted SHA.

## Licence

AGPL-3.0. See [LICENSE](LICENSE).
