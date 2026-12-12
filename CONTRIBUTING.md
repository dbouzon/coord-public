# Contribuer à COORD

COORD avance par **missions gouvernées** : un travail = une issue, une
branche par tâche, une exécution, une réception indépendante, et une fusion
réservée au pilote humain. Aucune IA ne valide son propre travail.

## Cycle d'une contribution

1. Ouvrez une issue décrivant le problème ou la proposition.
2. Une branche par tâche (une tâche par branche).
3. Tests obligatoires :
   - Python : `sh run_v15.sh` (53/53) et vecteurs de conformité ;
   - Go : `go vet ./...` et `go test ./...` ;
   - aucune régression des batteries existantes.
4. PR avec description, SHA de tête et preuves d'exécution.
5. Revue indépendante (un relecteur différent de l'auteur), verdict ancré
   au SHA.
6. Fusion par le mainteneur uniquement.

## Règles non négociables

- Aucune clé API, jeton ou donnée personnelle dans les commits.
- Fail-closed partout : une erreur doit refuser, jamais tenter.
- Stdlib uniquement pour les moteurs (Go standard library, Python
  standard library) ; toute dépendance nouvelle est arbitrée.
- Messages de commit : impératif court, une tâche par commit.
- Langue : français pour la documentation, identifiants en anglais.

## Licence des contributions

En contribuant, vous acceptez que votre contribution soit publiée sous
AGPL-3.0 (texte dans [`LICENSE`](LICENSE)).
