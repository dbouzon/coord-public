# Vecteurs partagés COORD v1

Les fichiers JSON sont lus par les tests Go du SDK et les tests Python sous
`coord-rail/`. Chaque cas porte un identifiant, une famille, une entrée, une
sortie attendue et une source. Les octets TCC sont représentés en hexadécimal.

## Rejouer depuis un clone

Installer Python 3, pytest et la version de Go indiquée dans
`coord-connect/sdk/go.mod`. Depuis la racine :

```sh
(cd coord-connect/sdk && go test -race -count=1 ./...)
python3 -m pytest -q coord-rail
```

## Portée

- JCS compare le sous-ensemble entier COORD. Les nombres RFC hors de ce
  sous-ensemble sont marqués comme refusés. L'oracle Python de test est
  indépendant du moteur Rail.
- CoordLang vérifie les formes, empreintes et le décodage JSON strict.
  L'oracle Python est un oracle de test partiel du contrat, pas une
  implémentation du service CoordLang.
- CoordRail vérifie les octets du profil LANG de l'enveloppe TCC.
  La retransmission est contrôlée par le registre Python. Le lecteur Go
  vérifie l'enveloppe sans registre de rejeu. Les charges de reçu sont des
  données de transport synthétiques.

La parité complète des services et des machines d'état n'est pas établie.
Voir `rapports/vecteurs-01.md` pour les limites et divergences.
