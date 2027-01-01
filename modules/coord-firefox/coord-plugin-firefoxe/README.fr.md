# COORD Client pour Firefox

Version candidate 0.4.2 — compteurs par serveur, reprise de livraison et suivi des téléchargements par identifiant Firefox. Permissions inchangées.

Extension Firefox COORD. La passerelle v1 est en lecture seule. La livraison v2 permet de lancer Mission A, de télécharger les résultats vérifiés et d’accuser réception, ce qui déclenche la purge côté serveur. Les droits et compteurs restent côté serveur. Aucun exécutable ni secret n’est embarqué.

## Essayer

1. Démarrer une instance COORD avec la passerelle client activée. Le fichier `acces-client.opt-in` à la racine du référentiel doit contenir explicitement les identifiants autorisés, par exemple `{"missions":["m-demo-001"]}`. Utiliser des données fictives pour la démonstration.
2. Dans Firefox 140 ou ultérieur, ouvrir `about:debugging#/runtime/this-firefox`, choisir « Charger un module complémentaire temporaire » et sélectionner `manifest.json`.
3. Cliquer sur COORD Client dans la barre d’outils, saisir l’origine du serveur et connecter. Autoriser l’origine demandée. Seules les origines `127.0.0.1` en HTTP ou HTTPS sont autorisées.
4. Choisir une mission ou la vue globale. Activer le suivi du flux pour rafraîchir la vue visible.

Le chargement temporaire disparaît au redémarrage de Firefox. La signature Mozilla et la publication AMO restent à qualifier. Aucune publication n’est effectuée ici.

## Livraison Mission A (v2)

Connecter une passerelle loopback autorisée avec le jeton client dédié. Renseigner le thème, le maximum de messages et le sous-dossier relatif de téléchargement. Après contrôle SHA-256 et téléchargement terminé, l’extension confirme la livraison. Le serveur purge les fichiers confirmés. Une livraison en attente peut reprendre sans nouvel appel LLM.

Le jeton reste dans le stockage de session Firefox et disparaît au redémarrage de Firefox ou de l’extension. Il n’est pas enregistré dans le stockage local persistant. Le ressaisir pour reconnecter. La mise à niveau supprime l’ancienne entrée locale `v2jeton`.

Pour qualifier le ZIP non signé, extraire son contenu puis charger son `manifest.json` comme module temporaire. La signature AMO reste distincte.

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

Le navigateur utilise le contrat HTTP/JSON de la passerelle existante. Il ne parle pas directement TCP/TCC. Le spike #231 a testé une page Firefox avec un pont WebSocket↔TCP et un portage JS ; l’intégration directe de ce transport reste une évolution distincte. V1 reste en lecture seule. V2 autorise la création de Mission A et l’accusé de livraison avec un jeton dédié. La facturation et l’authentification distante sont hors périmètre. Le suivi se suspend lorsque la vue est masquée. Les données reçues sont affichées comme texte.

## Licence

GNU AGPL v3 pour les fichiers de ce répertoire, voir [LICENSE](LICENSE). Une option commerciale est décrite dans [LICENSE-COMMERCIALE.md](LICENSE-COMMERCIALE.md). Copyright © 2026 Denis Bouzon, [ORCID](https://orcid.org/0009-0007-8894-8902).

## Construire l’archive

`python3 build.py` produit une archive ZIP non signée dans `dist/`. Le workflow CI vérifie les tests et la construction. Le [rapport du spike](RAPPORT-SPIKE-231.md) distingue les résultats du prototype et la qualification de l’extension.


## Reprise 0.4.1

Après une interruption, reconnecter la même origine puis utiliser Actualiser. La clé de lancement, le manifeste et l’accusé restent liés à la livraison. Un téléchargement dont Firefox ne permet plus de déterminer l’identifiant bloque la confirmation. Abandonner le suivi local demande une confirmation et ne stoppe pas une mission serveur déjà lancée. Les anciennes reprises 0.4.0 sans état exploitable sont signalées pour vérification manuelle.

## Compteur par serveur (0.4.2)

Ajouter une origine loopback autorisée ou sélectionner un serveur mémorisé. Le bandeau affiche les tokens entrants et sortants du serveur actif, séparément du budget de mission. Une mesure indisponible reste indiquée comme telle.
