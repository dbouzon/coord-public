# COORD Server Pack

[Guide français](README-pack.md)

COORD Server is distributed for Linux amd64 and Windows amd64. The pack includes the Manager executable, configuration, API catalogue, service files and license notices. Build archives with `bash deploy/pack/build-pack.sh` from the repository root and verify `SHA256SUMS` in `dist/`.

## Linux

Extract the Linux archive into `/opt/coord` with the top-level `linux` directory stripped. Create the dedicated `coord` account and a writable `/var/lib/coord` directory owned by it. Install `systemd/coord-manager.service` in `/etc/systemd/system/`.

Before starting, provision the protected `/etc/coord/manager.env` file with `COORD_MISSION_FIREFOX_REGISTRE` pointing to an absolute persistent SQLite path and `COORD_FIREFOX_ASSERTION_PUBKEY` containing the pilot's Ed25519 public key in hex. Initialize the registry once as the service account using `coord-manager -initialiser-registre-firefox` with that environment. Restore a backup if an existing registry is lost.

Run `sudo systemctl daemon-reload` and `sudo systemctl enable --now coord-manager`. Open the loopback address configured in `config/config.init.json` (default http://127.0.0.1:8790/). The session token is printed in the service log. Restrict access to logs and data.

## Windows

Extract the archive. From an elevated PowerShell session run `./install.ps1 -AssertionPublicKey <64-hex-character-public-key>`. This first-installation script creates the COORD-Server service and protected data under `%ProgramData%\COORD`. Existing installations are not overwritten. Use `Get-Service COORD-Server` to inspect the service.

## Administration and maintenance

The default Net discovery port is 49152, connector listeners use 49153–49280 and Manager HTTP defaults to 8790 on loopback. Change the Manager address in the configuration and restart the service. API accounts require explicit activation.

Back up persistent data with the service stopped before upgrading. Keep the previous archive and configuration for rollback. The Windows service host currently terminates the Manager process on stop. Check running work before stopping. Full migration and live mission recovery require separate qualification.

## Licensing

AGPL-3.0 and commercial license terms are included in the archive under `licenses/`.
