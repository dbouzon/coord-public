# COORD Firefox — serveur et connecteur

Instantané des sources modifiées par les lots serveur Go/SQLite et pont Python.
La qualification Firefox réelle reste à effectuer.

## Provenance

- Lot serveur #304, tête `6ce608826e047ba5b87d9e02ef2e17609e3f920a`.
- Lot Python #305, tête intégrée `290823cdfd6629a19c9928298745bb270875126a`.
- Sources exportées du commit de fusion `e0f69a9c6dff39613b47974accd812711e6a2c06`.

## Organisation

`source/` conserve les chemins des fichiers modifiés dans les deux lots.
Le serveur contient la définition mission-firefox, le registre SQLite, la
validation des assertions et la reprise Mission A. Le client contient le
pont HTTP local et les vérifications de livraison SHA-256.

Cet export est un instantané des fichiers des lots. Il ne constitue pas un
arbre autonome compilable : les dépendances du Manager, de Coord Lang et des
missions antérieures doivent provenir de la même révision du logiciel.
Le Manager historique à la racine de ce dépôt reste inchangé.

## Qualification

Les tests Python ont réussi séparément. La compilation des trois packages Go
et les tests ciblés ont été rapportés sur VPS. Les vérifications intégrées
rapportées portent notamment sur la signature et la recherche en lecture seule.
Le parcours complet et la qualification sur Firefox réel sous Windows 11
restent à vérifier. Aucun déploiement n'est inclus.

Les notices de licence des fichiers exportés sont conservées.
