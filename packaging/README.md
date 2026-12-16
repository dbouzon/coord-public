# Distribution et COORD Manager

Le catalogue machine se trouve dans `packaging/modules/*.json`. Il décrit les
composants de ce dépôt, leur source, leur cible, leurs ressources, leur rôle
et leurs ports TCP déclarés. Le schéma est dans `packaging/module.schema.json`.
Les champs `settings` décrivent les paramètres proposés à une interface de
configuration. Les valeurs sensibles doivent être saisies et stockées hors
dépôt. Les valeurs contenant `PREFIX` sont à résoudre lors du déploiement. La version d'un binaire reste `null` lorsqu'aucune
version de distribution n'est définie. Le SHA Git identifie les sources du
checkout. Le catalogue ne fournit pas de version distante en temps réel.
Pour afficher la version GitHub, le gestionnaire peut interroger GitHub et
comparer le SHA de la branche choisie au SHA du reçu local.

## Commandes Linux

Prérequis de construction Go et Python 3, avec la version Go indiquée dans
les fichiers `go.mod`. Make est facultatif. Les dépendances Go doivent être
accessibles ou présentes dans le cache.

```sh
make doctor
make catalog
make build MODULE=coord-front
make test MODULE=coord-a2a
make install MODULE=coord-front DESTDIR=/tmp/coord-stage
make status MODULE=coord-front DESTDIR=/tmp/coord-stage
make ports MODULE=coord-net
```

Sans Make, utiliser `python3 scripts/coord-pack.py ACTION --module IDENTIFIANT`.
Les actions sont `catalog`, `status`, `ports`, `doctor`, `build`, `test`
et `install`. `MODULE=all` est la valeur par défaut. Les tests de tous les
modules peuvent demander davantage de temps et des sockets loopback.

`PREFIX=/usr/local` est la valeur par défaut. `DESTDIR` ajoute une racine
de recette au préfixe. Une installation directe exige explicitement
`ALLOW_SYSTEM_INSTALL=1`. Aucun service n'est démarré, aucune unité n'est
activée et aucun secret n'est créé. Les reçus sont dans
`PREFIX/share/coord/installed/`. Ils décrivent les fichiers posés et le SHA
source. `source_dirty` signale un checkout modifié. Un reçu manquant signifie
que l'installation n'est pas enregistrée par cet outil. Les fichiers d'une
ancienne version ne sont pas supprimés automatiquement.

## Services et configuration

- `coord-front` installe le binaire, les fichiers HTML/CSS/JS et un modèle
  d'unité systemd dans `PREFIX/share/coord/systemd/`. Copier et examiner le
  modèle avant activation. Créer un utilisateur de service dédié, préparer
  `/var/lib/coord` avec les droits adaptés et créer
  `/etc/coord/gateway.json` à partir de `packaging/gateway.example.json`.
  Remplacer le secret de session par une valeur aléatoire et protéger le
  fichier. L'écoute est limitée à 127.0.0.1:8080. Le front statique ne
  nécessite pas Node.js.
- `llmbridge` installe un lanceur `coord-llmbridge` et ses modules Python.
  Le mode factice nécessite seulement Python. Le mode réel exige un
  environnement Python dédié avec les dépendances de
  `packaging/requirements-llmbridge.txt`, une configuration et les variables
  d'environnement prévues par le pont. Voir `coord-bridge/v1.0/README.md`.
  Les dépendances et secrets ne sont pas installés automatiquement.
- Les exécutables `coord-bus`, `coord-maieutique`, `coord-mission`,
  `coord-pont` et `coord-agent` sont également disponibles. `coord-a2a-legacy`
  et `coord-exp` servent aux usages historiques ou expérimentaux.
- `coord-pilot`, `coord-connect`, `coord-a2a` et `coord-mcp` ont leurs
  propres options. Consulter l'aide du binaire installé. Le pilote et les
  façades nécessitent une configuration adaptée avant usage. Les fichiers
  UI du pilote sont installés sous `PREFIX/share/coord/pilot/ui`.
- `coord-net`, `coord-lang` et `coord-pivot` sont des bibliothèques Go.
  Leur construction est vérifiable avec `make build`. Aucune installation
  autonome n'est proposée pour ces bibliothèques. Coord Net est intégré au
  moteur Go et ne fournit pas ici de démon autonome. `coord-rail` installe
  les deux fichiers Python de référence dans `PREFIX/lib/coord/coord-rail`.
  Les bibliothèques `coord-python-v15` et `coord-python-v14` installent leurs
  sources et dépendances historiques dans un répertoire sous `PREFIX/lib/coord`.
  Ajouter ce répertoire à `PYTHONPATH` pour importer le moteur choisi.

## Ports

`make ports MODULE=coord-net` vérifie la possibilité de liaison TCP sur
127.0.0.1 pour 49152 et 49153–49280. Chaque socket est fermée immédiatement.
Le résultat est indicatif, car un autre processus peut prendre un port
ensuite. Les ports dynamiques sont signalés sans sélection. Les valeurs
décrivent les valeurs par défaut ou les plages du code. Vérifier également
les paramètres effectifs du service avant démarrage.

## Vérification du paquet

```sh
python3 scripts/test_coord_pack.py
python3 -m unittest discover -s coord-rail -p 'coord_rail11*.py'
```

Les manifests sont contrôlés par le programme de construction. Les tests
applicatifs et la CI existante restent les références pour chaque composant.
Les modèles systemd existants dans `deploy/` conservent leur périmètre
historique.
