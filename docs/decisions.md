# Journal des décisions du pilote — COORD

Copyright 2026 Denis Bouzon — ORCID 0009-0000-8894-8902 — SPDX-License-Identifier: AGPL-3.0-only

Décisions durables du pilote (Denis Bouzon/Lamalice), par date. Chaque entrée
correspond à des releases effectives du même jour ; les commits cités sont la
référence technique. Ce journal rend le projet autoportant pour toute
relecture (humaine, ChatGPT ou autre IA).

## 2026-12-04 — parcours « Analyse de document »

- Front sur le back du 03/12 (M-COORD-DEBAT-02, commit 3ed2005) : la page
  Analyse de document utilise le dépôt PDF local et le journal du débat du
  back-end, plus la liste exhaustive de connecteurs d'Engine.
- Question d'ouverture + confidentialité + livrable (M-COORD-DEBAT-03,
  commits fb6c865, cbaa3bd, 26c9f7c) : « Quelle est votre demande sur ce
  document ? » ; note de confidentialité (PDF source supprimé du serveur en
  fin de débat, aucun document conservé) ; livrable markdown mis en page +
  téléchargement .docx ; synthèse plafonnée à 1500 caractères, texte continu,
  pas de questions au pilote, références à la fin.
- Convention CSS (commit cbaa3bd) : front/assets/coord.css est LA feuille de
  styles qui fait autorité (chargée en dernier) ; tout nouveau style COORD
  y vit.
- Page /creation débranchée (M-COORD-CREATION-04, commit 30bc51e) : seuls
  document et bar restent créables ; redirection par défaut vers
  ?type=document ; missions existantes pilotables à 100 %.
- Listes d'IA servies par /api/tarifs (M-COORD-IAS-TARIFS, commit d871d7a) :
  pages Démo = clés de la page tarifs, tri prix d'entrée croissant, cartes
  logo+nom+badge ; fail-closed si /api/tarifs échoue.
- Retouches de page (M-COORD-DOC-RETOUCHES, commit f90d4cb) : mention
  d'analyse au-dessus de la liste des IA ; bouton « Démarrer l'analyse ».
- Source 12 Ko (commit a0b00a2) : le texte source est transmis intégralement
  aux IA jusqu'à 12 000 caractères ; au-delà, résumé par modèle neutre.
- Posts enrichis (commit 971fa72) : prise de position en 5 affirmations,
  chacune avec argumentation ; posts de tour en 2 à 4 phrases argumentées,
  pas de formulation télégraphique.
- Page de rendu épurée (M-COORD-DOC-RENDU, commit 8c04d38) : titre
  « Dialogue avec votre directeur » supprimé ; rendus en 0.95rem ; le
  livrable interdit de rediscuter les choix de forme (aucune section
  Questions).
- Posts en direct (M-COORD-DOC-DIRECT, commit b2c1e43) : affichage au fil de
  l'eau (poll 1 s) + la vue suit automatiquement le dernier post.
- Lancement en un clic (M-COORD-DOC-1CLIC, commit de6e777) : le flux de
  discussion s'ouvre automatiquement à la création, le débat se lance
  automatiquement dès que la source est disponible.
- Page livrable retravaillée (M-COORD-DOC-PAGE, commit 3f9e5ed) : rappel du
  NOM du document puis de la demande au-dessus du livrable ; posts
  justifiés, police plus grande ; chaque post identifié par le nom du
  connecteur (Mistral, Gemini...) ; journal du débat supprimé de la page,
  remplacé par « Des remarques ? » ; mise en page aérée du livrable.
- Nommage automatique (M-COORD-DOC-NOMAUTO, commit e11bc1b) : plus de saisie
  du nom pour une analyse ; la mission se nomme elle-même (16 car. max,
  slug du thème ou du document, sans appel IA, figé, collisions suffixées).

## Outils de travail (M-COORD-OUTILS-01)

- tools/patch-sure.py : patch d'ancre unique avec vérification syntaxique
  (node --check / gofmt) et restauration sur échec — réponse aux pièges
  d'échappement heredoc/argv.
- tools/livrer.sh : build + dépôt du front + bascule + vérifications prod
  en une commande (--dry-run supporté).
- tools/recette.sh : harnais + 9 batteries front + go test, tableau final.
