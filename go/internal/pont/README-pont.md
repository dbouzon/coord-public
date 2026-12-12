# Noyau du pont COORD — M-COORD-BRIDGES-01 (J1)

Le noyau (`go/internal/pont`) porte les sessions multi-IA multi-missions : dépôt de documents par mission, tools LECTURE SEULE, garde-fous, journal avec empreintes sha256, isolation inter-missions. Toute inférence passe par le rail `coord.llm.v1` (`coord/llmbridge/`) : **aucun adaptateur fournisseur ici** (amendement v0.2-bis).

## Utilisation

```sh
# déployer le token GitHub du dépôt de confiance vers le fs réel (0600)
coord-pont -deployer-token -gh-depot <dépôt> -gh-cible $HOME/.github_key_ro

# un échange (jeton du rail par COORD_BRIDGE_JETON, jamais en argument)
COORD_BRIDGE_JETON=... coord-pont -mission coord-bridges-01 \
  -modele mistral/mistral-small-latest -message "..."
```

Sessions : `<racine>/<mission-id>/depot/` (documents téléposés par l'application à chaque échange, zéro cache), `historique.jsonl`, `tools.jsonl` (chaque appel : outil, arguments, octets, sha256, statut OK/ERREUR/DÉSACTIVÉ/PLAFOND).

## Garde-fous (spec v0.2)

- Lecture seule stricte : aucun tool n'écrit (SEC-01).
- Plafonds configurables : 200 Ko/lecture, 20 appels de tools/échange, 15 s/tool ; plafond atteint = tour final SANS tools (journalisé PLAFOND).
- Anti-boucle : 3 échecs consécutifs identiques (outil+arguments) = outil désactivé pour l'échange (DESACTIVÉ).
- Décodage des arguments dans le noyau (leçon T6b de M-COORD-PONT-TOOLS-01) : chaîne JSON, objet, vide/null acceptés ; JSON invalide refusé explicitement.
- Expurgation des secrets : `sk-`, `AIza`, `ghp_`, `github_pat_` → `[EXPURGE]`.
- Fail-closed : sans token GitHub valide (0600 exact, régulier, non symlink), les tools `gh_*` sont ABSENTS ; `lire_document` (aucune connexion) reste proposé.
- Isolation inter-missions (§2.5) : résolution par mission-id validé `[a-z0-9-]` exclusivement ; nom simple requis pour `lire_document` (aucun chemin, aucun `..`) ; journaux séparés. Test T-isolation avec scénario de fuite rejoué.
- Règle de réception : toute IA cite les sources réellement lues (chemins + sha256 du journal) ; sans empreinte correspondante, la réponse est réputée non fondée (NON_VERIFIABLE).

## Self-test (0 €, entièrement factice)

```sh
cd go && go test ./internal/pont/ -v
```

Rail et GitHub simulés par `httptest` : T-decodage (chaîne/objet/vide/null/invalide), T-isolation (fuite, traversées, journaux, ID invalide, scan des sorties), fail-closed du token (absent/vide/0644/symlink/valide/déploiement 0600), plafond de lecture, absent explicite, binaire, expurgation, anti-boucle (désactivation après 3 échecs), boucle complète function calling avec journal sha256, outils GitHub factices, plafond d'appels avec tour final sans tools. **Critère : 0 échec** (`go vet ./... && go test ./...`).

## Ajouter un fournisseur

Une entrée dans `registre-fournisseurs.json` (format canonique du repo), le modèle au format préfixe SDK du rail (`mistral/mistral-small-latest`). Zéro code. La qualification réelle (triple verrou + autorisation écrite du pilote) reste requise pour tout appel facturable ; le test GO/NO-GO de pass-through des `tool_calls` via le rail doit être passé et documenté pour tout nouveau fournisseur avant tout usage des tools en réel.
