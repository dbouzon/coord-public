# COORD Firefox

Module source Go/SQLite et Python issu des lots serveur et pont Firefox.
L'arborescence est isolée du Manager historique à la racine du dépôt public.

Source de référence : `e0f69a9c6dff39613b47974accd812711e6a2c06` (fusion des lots #304 et #305).
Les dépendances internes Go nécessaires au Manager et à la passerelle sont incluses.
L'extension WebExtension 0.4.2, les protocoles Python et le moteur Rail de Mission A
sont également présents. Le lanceur `coord-firefox-signer` expose uniquement la
route de signature de la passerelle sur loopback.

## Vérifications

Prérequis de la révision source : Go 1.27, Python 3 et Node.js pour les tests WebExtension.

```sh
cd modules/coord-firefox
python3 coord-plugin-firefoxe/test_coord_firefox.py
node --test coord-plugin-firefoxe/tests/*.test.js
cd go
go build ./cmd/coord-manager ./cmd/coord-firefox-signer
go vet ./internal/pilot ./internal/manager/mission ./cmd/coord-manager ./cmd/coord-firefox-signer
go test -count=1 ./internal/pilot ./internal/manager/mission ./cmd/coord-manager
go test -race -count=1 ./internal/pilot ./internal/manager/mission ./cmd/coord-manager
```

La qualification intégrée et le test Firefox réel restent nécessaires.
Les tests Python ont été exécutés localement. La compilation Go de cet export
public reste à vérifier avec la chaîne Go requise.

## Configuration de test

Les chemins et secrets doivent être fournis hors dépôt. Le Manager exige
`COORD_MISSION_FIREFOX_REGISTRE` (chemin absolu d'un registre SQLite existant)
et `COORD_FIREFOX_ASSERTION_PUBKEY` (clé publique Ed25519 hex).
Pour une première installation, initialiser une seule fois le registre avec
`coord-manager -initialiser-registre-firefox`. Après perte, restaurer la
sauvegarde, sans réinitialiser le registre.

Le Manager reçoit les chemins absolus `-missiona-script` vers
`go/internal/manager/mission/missiona.py` et `-missiona-data` vers un dossier
privé de résultats. L'exécution de ce lot doit être explicitement activée
avec `COORD_MISSION_FIREFOX_EXECUTION=simulee`. La passerelle de modèles
de test et son jeton `COORD_BRIDGE_JETON` sont à configurer séparément.

Le signataire exige `COORD_FIREFOX_ASSERTION_KEY_FILE`,
`COORD_CLIENT_JETONS_FILE`, `COORD_FIREFOX_OWNER_MAP` et le même chemin
`COORD_MISSION_FIREFOX_REGISTRE`. Protéger les fichiers et limiter leur accès
aux comptes de service concernés. Démarrer avec `-data` vers un répertoire
privé absolu et `-addr 127.0.0.1:8791`. Le pont utilise
`COORD_PASSERELLE_URL`, `COORD_MANAGER_URL`, `COORD_MANAGER_TOKEN` et
`COORD_FIREFOX_PONT_TOKEN`. Le transport Coord Lang doit être raccordé au
Manager dans l'environnement de recette.

Aucune clé, base de production ou configuration VPS n'est incluse.
Ne pas exposer ces services directement sur Internet.
