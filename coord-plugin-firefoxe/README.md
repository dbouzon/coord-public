# COORD Client for Firefox

Read-only WebExtension for the COORD `/api/client/v1` gateway. The server owns permissions, counters and prices. No local executable or token is embedded in the extension.

## Try it

1. Start a COORD instance with the client gateway enabled. The `acces-client.opt-in` file at the repository root must explicitly list allowed mission IDs, for example `{"missions":["m-demo-001"]}`. Use fictional data for demonstrations.
2. In Firefox 140 or later, open `about:debugging#/runtime/this-firefox`, choose “Load Temporary Add-on” and select `manifest.json`.
3. Click COORD Client on the toolbar, enter the server origin and connect. Grant the requested origin permission. Only HTTP or HTTPS origins on `127.0.0.1` are allowed.
4. Select a mission or the global view. Enable live flow to refresh the visible view.

Temporary installation ends when Firefox restarts. Mozilla signing and AMO publication remain to be qualified.

## Verify

With Node.js 20 or later, from this directory

```sh
node --test tests/*.test.js
```

For Firefox validation, install `web-ext` in a development environment and run `web-ext lint --source-dir .`. Test with a real COORD server, denied origin, expired cursor and hidden view. Record Firefox version and source SHA.

## Scope

The browser uses the existing HTTP/JSON gateway contract. It does not open raw TCP/TCC connections. Spike #231 tested a Firefox page with a WebSocket↔TCP bridge and a JS port; direct integration of that transport remains separate work. This version excludes mutations, billing and remote authentication. Polling stops when the view is hidden. Incoming data is rendered as text.

## License

GNU AGPL v3 for files in this directory, see [LICENSE](LICENSE). A commercial option is described in [LICENSE-COMMERCIALE.md](LICENSE-COMMERCIALE.md). Copyright © 2026 Denis Bouzon, [ORCID](https://orcid.org/0009-0007-8894-8902).

## Build

Run `python3 build.py` to create an unsigned ZIP in `dist/`. The CI workflow checks tests and packaging. See the [spike report](RAPPORT-SPIKE-231.md) for prototype results and limitations.
