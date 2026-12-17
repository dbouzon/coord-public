# Vecteurs COORD v1

Vecteurs de référence pour le SDK Go avec certains recoupements Python.
Ils ne démontrent pas une conformité croisée générale. La spécification
applicable est la source normative à qualifier pour chaque attendu.

## Portée

- JCS Go couvre le sous-ensemble entier COORD. L'oracle Python de test est
  indépendant du moteur Rail.
- CoordLang Go traite des paquets JSON. Le moteur Python analyse le langage
  Rail textuel. L'oracle Python de paquet est partiel.
- L'enveloppe TCC est comparée sur le profil LANG. Le profil RAIL textuel
  reste distinct. Le lecteur Go ne conserve pas de registre de rejeu.
- Les tests Python utilisent les fichiers originaux du clone, sans copie.
- Les sorties TCC ont été générées depuis le codec Python. Leur qualification
  indépendante contre la spécification reste à compléter. Les sources RFC
  indiquées identifient les exemples JCS. Les autres attendus synthétiques
  doivent être validés en revue avant réception.

## Rejouer

Installer Python 3, pytest et la version de Go de `coord-connect/sdk/go.mod`.
Depuis la racine du clone :

```sh
(cd coord-connect/sdk && go test -race -count=1 ./...)
python3 -m pytest -q coord-rail
```

Voir `rapports/vecteurs-01.md` pour les limites et résultats.
