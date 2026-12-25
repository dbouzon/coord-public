# COORD Client pour Firefox

Extension WebExtensions de consultation en lecture seule de la passerelle COORD `/api/client/v1`. Le serveur conserve les droits, les compteurs et les tarifs. Aucun exécutable local ni jeton dans l’extension.

## Essayer

1. Démarrer une instance COORD avec la passerelle client activée. Le fichier `acces-client.opt-in` à la racine du référentiel doit contenir explicitement les identifiants autorisés, par exemple `{"missions":["m-demo-001"]}`. Utiliser des données fictives pour la démonstration.
2. Dans Firefox 140 ou ultérieur, ouvrir `about:debugging#/runtime/this-firefox`, choisir « Charger un module complémentaire temporaire » et sélectionner `manifest.json`.
3. Cliquer sur COORD Client dans la barre d’outils, saisir l’origine du serveur et connecter. Autoriser l’origine demandée. Seules les origines `127.0.0.1` en HTTP ou HTTPS sont autorisées.
4. Choisir une mission ou la vue globale. Activer le suivi du flux pour rafraîchir la vue visible.

Le chargement temporaire disparaît au redémarrage de Firefox. La signature Mozilla et la publication AMO restent à qualifier. Aucune publication n’est effectuée ici.

## Vérifier

Avec Node.js 20 ou ultérieur, depuis ce répertoire

```sh
node --test tests/*.test.js
```

Pour la validation Firefox, installer `web-ext` dans un environnement de développement puis lancer `web-ext lint --source-dir .`. Tester avec un serveur COORD réel, une origine refusée, un curseur expiré et une vue masquée. Consigner version Firefox et SHA.

## À qualifier (réserves de réception)

- Permissions Firefox : `storage`, `scripting`, `downloads` + origines optionnelles `127.0.0.1` et `https://github.com/*` — à valider par `web-ext lint` et sur Firefox réel.
- Réception réelle Firefox : expéditeurs des messages, révocation des permissions (désenregistrement du content script), téléchargements (`downloads.onChanged` : SUCCES/ANNULE/ERREUR/INDISPONIBLE).
- Recette du mode A : les 9 scénarios de l'annexe v0.4 sont couverts en simulation (`tests/recette-mode-a.test.js`) ; la recette sur navigateur réel reste à exécuter par le pilote.

## Limites

Le navigateur utilise le contrat HTTP/JSON de la passerelle existante. Il ne parle pas directement TCP/TCC. Le spike #231 a testé une page Firefox avec un pont WebSocket↔TCP et un portage JS ; l’intégration directe de ce transport reste une évolution distincte. Aucune action de mutation, facturation ou authentification distante dans ce lot. Le suivi se suspend lorsque la vue est masquée. Les données reçues sont affichées comme texte.

## Licence

GNU AGPL v3 pour les fichiers de ce répertoire, voir [LICENSE](LICENSE). Une option commerciale est décrite dans [LICENSE-COMMERCIALE.md](LICENSE-COMMERCIALE.md). Copyright © 2026 Denis Bouzon, [ORCID](https://orcid.org/0009-0007-8894-8902).

## Construire l’archive

`python3 build.py` produit une archive ZIP non signée dans `dist/`. Le workflow CI vérifie les tests et la construction. Le [rapport du spike](RAPPORT-SPIKE-231.md) distingue les résultats du prototype et la qualification de l’extension.
