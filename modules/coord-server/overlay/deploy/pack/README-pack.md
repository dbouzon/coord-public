# Pack COORD Server autonome (M-COORD-SERVER-01)

[English guide](README-pack.en.md)

Pack prêt à installer sur Linux et Windows. Aucun Go ni Python requis sur la cible.

## Linux (amd64)

```sh
sudo tar -xzf coord-server-<sha>-linux-amd64.tar.gz -C /opt/coord --strip-components=1
sudo useradd -r -s /usr/sbin/nologin coord 2>/dev/null || true
sudo mkdir -p /var/lib/coord && sudo chown coord:coord /var/lib/coord
sudo cp /opt/coord/systemd/coord-manager.service /etc/systemd/system/
sudo systemctl daemon-reload
```

Le Manager écoute sur `127.0.0.1:8790` (loopback uniquement). Ouvrir `http://127.0.0.1:8790/` et saisir le jeton de session affiché dans `journalctl -u coord-manager`.

## Windows (amd64)

Extraire le `.zip`, puis en PowerShell admin :

```powershell
powershell -ExecutionPolicy Bypass -File install.ps1 -AssertionPublicKey <cle-publique-hex-64>
```

Données dans `%ProgramData%\COORD`. Service Windows `COORD-Server` démarré automatiquement.

## Contenu

- `bin/` : binaire autonome
- `config/` : catalogue API + configuration initiale **sans secrets**
- `systemd/` (Linux) ou `install.ps1` (Windows) : installation service
- `docs/` : ce guide (FR/EN)
- `licenses/` : AGPL-3.0 + licence commerciale
- `SHA256SUMS` : manifeste d'empreintes

## Désinstallation

- Linux : `sudo systemctl disable --now coord-manager && sudo rm /etc/systemd/system/coord-manager.service`
- Windows : `sc.exe stop COORD-Server && sc.exe delete COORD-Server`, puis conserver une sauvegarde de `%ProgramData%\COORD` avant toute suppression

Licence : AGPL-3.0 + licence commerciale (voir `licenses/`).

## Configuration requise avant démarrage

Le service Linux lit `/etc/coord/manager.env`. Créer ce fichier avec des permissions restrictives. Renseigner `COORD_MISSION_FIREFOX_REGISTRE` avec un chemin absolu sous `/var/lib/coord` et `COORD_FIREFOX_ASSERTION_PUBKEY` avec la clé publique Ed25519 hexadécimale fournie par le pilote. Aucun secret privé ne doit être placé dans le pack.

Pour une première installation seulement, initialiser le registre avec `coord-manager -initialiser-registre-firefox`, sous le compte de service et avec `COORD_MISSION_FIREFOX_REGISTRE` défini. En cas de perte, restaurer le registre depuis une sauvegarde. Après configuration, lancer `sudo systemctl enable --now coord-manager`.

L’installateur Windows réalise une première installation. Il refuse d’écraser une installation existante. Fournir la clé publique Ed25519 du pilote avec `-AssertionPublicKey`. Le service utilise un hôte Windows dédié. L’arrêt du Manager est forcé. Vérifier les travaux en cours avant l’arrêt et sauvegarder le registre avant toute mise à jour.
