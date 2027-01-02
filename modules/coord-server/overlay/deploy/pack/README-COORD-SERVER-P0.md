# COORD Server P0 — Pack binaire unique plug & play

[English quick start](README-START.md) · [Guide de démarrage FR](README-DEMARRAGE.md)

## 1. Proposition de valeur

Un développeur externe télécharge une archive, lance une commande et obtient une mission démo fonctionnelle en moins de 60 secondes — sans Go, sans compilation, sans variable d'environnement, sans compte externe, sans clé API. Serveur COORD auto-hébergeable : un binaire Go + SQLite, zéro cloud.

## 2. Essayer en 60 secondes

```sh
tar -xzf coord-server-linux-amd64.tar.gz && cd linux && ./coord-server
# ouvrir http://127.0.0.1:8790/health puis http://127.0.0.1:8790/missions/demo
```

Windows : extraire le `.zip` et lancer `.\coord-server.exe`.

## 3. Brancher un connecteur

Connecteurs attendus : Firefox, VS Code, Linear. Installer l'extension/le connecteur, ouvrir `http://127.0.0.1:8790/`. Les routes métier protégées utilisent le jeton local de `config.toml`. La configuration et la qualification des connecteurs restent propres à chaque connecteur.

## 4. Configuration générée

Au premier lancement, `coord-server` crée dans le répertoire courant :
- `config.toml` (permissions 0600) : adresse d'écoute loopback `127.0.0.1:8790`, jeton local persistant, clé publique d'assertion Ed25519, chemins ;
- `data/` (permissions 0700) : registre SQLite `coord.db` (mission-firefox) et clé privée locale `cle-assertion.key` (0600).

Options : `--config <chemin>`, `--port <port>`, `--help`, `--version`.

## 5. Construire depuis les sources

```sh
bash deploy/pack/build-server-p0.sh
# produit dist-p0/coord-server-linux-amd64.tar.gz, dist-p0/coord-server-windows-amd64.zip, dist-p0/SHA256SUMS
```

Le lanceur est `go/cmd/coord-server` ; le moteur et le Manager embarqué vivent dans `go/internal/managerapp` (réutilisation de `cmd/coord-manager`), la démo dans `go/internal/demo`.

## 6. Qualification et limites connues

- P0-01/P0-03..P0-08 qualifiés en local sur Linux amd64 (voir PR associée : temps jusqu'à `/health`, SHA256 vérifiés, scan des secrets).
- P0-02 (Windows réel) reste à qualifier. La CI est bloquée par la facturation GitHub ; la cross-compilation seule ne qualifie pas. P0-09 (README suivi par un tiers) reste ouvert.
- Limite Windows connue : la fermeture brutale de la console (croix de la fenêtre) n'est pas interceptable par Go ; utiliser Ctrl+C. Documenté dans la spec v2.0 §8.
- Le jeton n'est affiché en clair qu'à sa création ; il est persistant dans `config.toml` et n'apparaît jamais dans les journaux.

## 7. Licences

Code COORD : **AGPL-3.0-only** (`LICENSE`) + licence commerciale (`LICENSE-COMMERCIALE.md`). Dépendances tierces selon leurs licences respectives (ex. a2a-go Apache-2.0), préservées dans `NOTICE.md`.
