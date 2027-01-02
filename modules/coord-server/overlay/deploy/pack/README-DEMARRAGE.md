# COORD Server — Démarrage en 60 secondes

[English version](README-START.md)

Aucune installation requise : un seul binaire, aucun Go, aucun compte, aucune clé API.

## 1. Télécharger et extraire

```sh
tar -xzf coord-server-linux-amd64.tar.gz
cd linux
```

Sous Windows : extraire `coord-server-windows-amd64.zip`, puis ouvrir `windows\`.

## 2. Lancer

Linux

```sh
./coord-server
```

Windows, dans PowerShell depuis le dossier `windows\`

```powershell
.\coord-server.exe
```

Au premier lancement, le binaire crée automatiquement `data/`, `config.toml` et un jeton local, puis affiche :

```text
COORD Server prêt
  Statut  : http://127.0.0.1:8790/
  Santé   : http://127.0.0.1:8790/health
  Token   : ... (aussi stocké dans config.toml)
  Arrêt   : Ctrl+C
```

Si le port 8790 est occupé, choisir un autre port et utiliser l’URL affichée dans le terminal.

```sh
./coord-server --port 18790
```

Sous Windows

```powershell
.\coord-server.exe --port 18790
```

## 3. Ouvrir la page de statut

Ouvrir http://127.0.0.1:8790/ : version, statut, mission `demo` installée, connecteurs attendus (Firefox, VS Code, Linear) et les trois étapes pour brancher un premier connecteur.

## 4. Voir la démo

Ouvrir http://127.0.0.1:8790/missions/demo (ou `GET /health` pour la sonde `{"status":"ok",...}`).

## 5. Arrêter

`Ctrl+C` (ou SIGTERM) : le serveur s'arrête proprement, libère le port, et peut être relancé immédiatement. Supprimer `data/` et `config.toml` repart d'un état neuf.

Options : `--config <chemin>`, `--port <port>`, `--help`, `--version`.

Licence : AGPL-3.0-only + licence commerciale COORD (voir LICENSE).
