# Coord Lang v0.8 — implémentations Python candidates

Deux implémentations autonomes sont conservées séparément.

- [coord-lang-python](coord-lang-python/README.md) fournit le bus 0.8 en mémoire sur HTTP.
- [coord-lang-c](coord-lang-c/python/README.md) propose le contrat C expérimental sur Coord Net/TCC. Le client externe est décrit dans [CLIENT-EXTERNE](coord-lang-c/python/CLIENT-EXTERNE.md).

Les sources Go de référence restent dans `go/`. La version C et son
Annuaire simulé restent à qualifier avant activation. Cette organisation des
fichiers ne change aucun contrat filaire.

Depuis la racine du dépôt, lancer `bash coord-lang/v0.8/coord-lang-python/qualification.sh`.
Pour C, depuis `coord-lang/v0.8/coord-lang-c/python/`, lancer
`python3 -m unittest -v`, `python3 fixtures_c.py` et
`python3 spike_c.py --gardes`. Le banc complet se lance avec
`python3 spike_c.py`. Il nécessite le port de découverte Net libre.
