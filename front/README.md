# Front COORD — parcours client

[English](README.en.md) · [Changelog](CHANGELOG.md) · [Licence](LICENSE.md)

Interface web client de COORD (mission M-COORD-FRONT-01, issue #84) :
5 écrans (accueil tableau, création, dialogue de cadrage, ordre + devis,
suivi), 5 langues (fr, en, de, es, zh-Hans), responsive mobile-first,
données de démonstration clairement identifiées.

- Aucun framework, aucun outil de construction : HTML/CSS/JS purs.
- Tests : `python3 test-ui.py` (i18n, clés, états, scripts) et
  `go test ./cmd/coord-front/` côté gateway.
- Installation de recette, configuration, bascule démo→réel et feuille
  de route Google/Drive : voir `../docs/front.md`.

La maquette historique du pilote (mission #25) reste dans
`../pilot/ui/`, intacte, source d'inspiration de ce front.

## Écran GitHub (M-COORD-FGH-01)

`js/ecrans/github.js` (route `/github`) : onboarding du repo GitHub du
client (token fine-grained collé, guide 3 étapes, carte d'état avec
badges d'expiration, lancement de mission GitHub par pull request).
Fail-closed : sans `activer:true` côté serveur, aucun formulaire. Le
jeton ne survit pas à la requête POST (ni localStorage ni affichage).
Documentation d'intégration (routes, codes, curl) : `../docs/front-github.md`.
Recette dédiée : `node test-ui-github.js` (16 scénarios spec §4.1 +
missions GitHub), en plus de `test-ui.py` et `test-ui-exec.js`.

## Choix de source à la création (M-COORD-CREATION-03)

`js/ecrans/creation.js` propose trois modes mutuellement exclusifs :
Chat (par défaut), Google Drive, GitHub. La source est une proposition
facultative : une mission peut être créée et cadrée sans aucune
source externe (mission en chat, aucun appel Drive/GitHub). Zéro
chemin de dossiers au cadrage = mission en chat ; un seul chemin est
refusé par le serveur (400 DOSSIERS_INCOHERENTS).
Recette dédiée : `node test-ui-creation03.js` (35 vérifications :
modes, parcours chat/drive/github, isolation des erreurs, écran
mission « Mission en chat »), en plus des harnais ci-dessus.

## Flux chat de la mission (M-COORD-CHAT-01)

L'écran mission détecte le flux par `GET /chat/messages` : 200 = flux
chat (premier encart « Dialogue avec votre directeur », bulles type
SMS colorées par rôle, retour au dialogue sans condition, mission
rédigée en dessous après acceptation), 409 CHAT_ABSENT = mission
historique conservée. Aucun mot « Ordre » à l'écran, aucun journal.
Recette dédiée : `node test-ui-chat01.js` (30 vérifications : D1..D8,
ouverture, cycles illimités, validation ancrée à la version,
exécution, clôture, repli historique), en plus des harnais ci-dessus.