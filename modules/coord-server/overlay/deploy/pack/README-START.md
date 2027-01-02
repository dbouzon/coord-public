# COORD Server — Start in 60 seconds

[Version française](README-DEMARRAGE.md)

No installation needed: a single binary, no Go, no account, no API key.

## 1. Download and extract

```sh
tar -xzf coord-server-linux-amd64.tar.gz
cd linux
```

On Windows: extract `coord-server-windows-amd64.zip`, then open `windows\`.

## 2. Run

Linux

```sh
./coord-server
```

Windows, in PowerShell from the `windows\` folder

```powershell
.\coord-server.exe
```

On first launch, the binary automatically creates `data/`, `config.toml` and a local token, then prints:

```text
COORD Server prêt
  Statut  : http://127.0.0.1:8790/
  Santé   : http://127.0.0.1:8790/health
  Token   : ... (also stored in config.toml)
  Arrêt   : Ctrl+C
```

If port 8790 is busy, choose another port and use the URL printed in the terminal.

```sh
./coord-server --port 18790
```

On Windows

```powershell
.\coord-server.exe --port 18790
```

## 3. Open the status page

Open http://127.0.0.1:8790/ : version, status, installed `demo` mission, expected connectors (Firefox, VS Code, Linear) and the three steps to plug in a first connector.

## 4. See the demo

Open http://127.0.0.1:8790/missions/demo (or `GET /health` for the `{"status":"ok",...}` probe).

## 5. Stop

`Ctrl+C` (or SIGTERM): the server shuts down cleanly, frees the port, and can be relaunched immediately. Deleting `data/` and `config.toml` starts from a fresh state.

Options: `--config <path>`, `--port <port>`, `--help`, `--version`.

License: AGPL-3.0-only + COORD commercial license (see LICENSE).
