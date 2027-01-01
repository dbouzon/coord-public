# COORD Client for Firefox

Candidate 0.4.2 — per-server counters, resumable delivery and Firefox download tracking. Permissions remain unchanged.

Firefox WebExtension for COORD. The v1 gateway is read-only. The v2 delivery section can launch Mission A, download verified results and acknowledge delivery, triggering server-side purge. The server owns permissions and counters. No local executable or credential is bundled.

## Try it

1. Start a COORD instance with the client gateway enabled. The `acces-client.opt-in` file at the repository root must explicitly list allowed mission IDs, for example `{"missions":["m-demo-001"]}`. Use fictional data for demonstrations.
2. In Firefox 140 or later, open `about:debugging#/runtime/this-firefox`, choose “Load Temporary Add-on” and select `manifest.json`.
3. Click COORD Client on the toolbar, enter the server origin and connect. Grant the requested origin permission. Only HTTP or HTTPS origins on `127.0.0.1` are allowed.
4. Select a mission or the global view. Enable live flow to refresh the visible view.

Temporary installation ends when Firefox restarts. Mozilla signing and AMO publication remain to be qualified.

## Mission A delivery (v2)

Connect to an authorized loopback gateway, enter the dedicated client token, choose a theme, message limit and relative download folder, then launch. The extension verifies SHA-256 and confirms only completed downloads. The server purges the delivery after acknowledgement. Pending deliveries can resume without launching another LLM call.

The token is kept in Firefox session storage and is cleared when Firefox or the extension restarts. It is not stored in persistent local storage. Enter it again to reconnect. On upgrade, the old `v2jeton` local entry is removed.

Load the ZIP contents as a temporary add-on for qualification. The unsigned ZIP is not an AMO-signed release.

## Verify

With Node.js 20 or later, from this directory

```sh
node --test tests/*.test.js
```

For Firefox validation, install `web-ext` in a development environment and run `web-ext lint --source-dir .`. Test with a real COORD server, denied origin, expired cursor and hidden view. Record Firefox version and source SHA.

## Scope

The browser uses the existing HTTP/JSON gateway contract. It does not open raw TCP/TCC connections. Spike #231 tested a Firefox page with a WebSocket↔TCP bridge and a JS port; direct integration of that transport remains separate work. V1 excludes mutations. V2 permits Mission A creation and delivery acknowledgement with a dedicated token. Remote authentication and billing are outside this scope. Polling stops when the view is hidden. Incoming data is rendered as text.

## License

GNU AGPL v3 for files in this directory, see [LICENSE](LICENSE). A commercial option is described in [LICENSE-COMMERCIALE.md](LICENSE-COMMERCIALE.md). Copyright © 2026 Denis Bouzon, [ORCID](https://orcid.org/0009-0007-8894-8902).

## Build

Run `python3 build.py` to create an unsigned ZIP in `dist/`. The CI workflow checks tests and packaging. See the [spike report](RAPPORT-SPIKE-231.md) for prototype results and limitations.


## 0.4.1 recovery

Reconnect to the same origin and use Refresh after interruption. The launch key and acknowledgement are retained for the same delivery. An uncertain Firefox download ID blocks acknowledgement. Abandoning local tracking requires confirmation and does not stop a running server mission. Legacy pending records without sufficient state require manual review.

## Server counters (0.4.2)

Add an authorized loopback origin or select a saved server. The connection banner shows the active server’s input and output tokens separately from the mission budget. Unavailable measurements remain unavailable.
