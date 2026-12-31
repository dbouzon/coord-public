# coord-vscode — connecteur Python VS Code (#292)

Connecteur stdio expérimental. Le transport TypeScript reste le défaut jusqu’à qualification de parité et décision du pilote. Le Manager conserve la gouvernance et le rail.

## Contrat

- NDJSON sur stdin/stdout, 64 Kio maximum par ligne. Le handshake `hello` reçoit le jeton machine de 32 octets encodé en base64 via stdin. Aucun secret en argument, environnement ou journal. La version `lang_version` du handshake désigne le module Python 0.8.
- `open` reçoit un UUID v4 et une tâche. Le paquet réseau LANG 0.6 contient `coord.lang.call.v1`, l’opération `mission-vscode.open`, ses paramètres et une échéance UTC. Le reçu d’admission et le résultat sont vérifiés par identifiant et empreinte de paquet.
- `state` consulte `coord.lang.call.state.v1` en INFO et vérifie le reçu puis la trame d’état. Les états sont ceux du contrat Go. En cas d’indisponibilité, le registre local est affiché avec `distant: INDISPONIBLE`.
- `stop` renvoie `ARRET_NON_CONFIGURE` jusqu’à qualification d’un arrêt métier.
- Le registre SQLite WAL persiste l’identifiant et l’empreinte avant envoi. Un identifiant déjà utilisé est refusé localement. Une coupure après envoi reste incertaine ; aucun rejeu automatique.

## Limites

Python 3.10+ requis. Les connexions hors loopback sont refusées en
attendant la qualification TLS. La cible est `coordinatrice@systeme`.

Le lot de référence a été qualifié sur VPS avec 48 PASS pour la batterie
unité/banc, 11 PASS pour le harnais Go et 13 PASS pour l’API du Manager de
production. Le harnais vérifie la coupure incertaine, la reprise par état
distant et une seule exécution du service. L’API vérifie le livrable conforme
au schéma scellé et les refus 400/401/404/503. Ces deux bancs sont distincts.

Restent à qualifier la parité mesurable avec le transport TypeScript,
l’intégration dans VS Code réel, TLS hors loopback, l’arrêt métier
(`stop` renvoie `ARRET_NON_CONFIGURE`), vscode.dev et les espaces non
approuvés. Le transport TypeScript reste le défaut jusqu’à qualification
de parité et décision du pilote. La CI VPS du SHA public reste à confirmer.

Les jobs du Manager restent en mémoire et renvoient 404 après redémarrage.
La persistance du livrable reste à spécifier.

## Tests

```sh
sh connecteur/coord-vscode/run.sh
```

Le banc couvre la corrélation des reçus et résultats, la consultation, le conflit et une coupure après admission sans nouvel appel. Aucun appel IA ni clé API requis.

## Qualification du harnais

```sh
(cd go && go build -o /tmp/harnais-vscode ./cmd/harnais-vscode-interop)
python3 connecteur/coord-vscode/qualif_manager_go.py /tmp/harnais-vscode
```

Le harnais utilise le transport, l’adaptateur et le registre d’appels Go réels.
Son service `svcMission` valide le schéma scellé et renvoie un identifiant de
banc. La coupure est injectée après lecture du reçu d’admission ; le test
vérifie l’état distant et le nombre d’invocations du service grâce à un audit
temporaire contenant uniquement les identifiants.

## Qualification du Manager de production

```sh
(cd go && go build -o /tmp/coord-manager ./cmd/coord-manager)
python3 connecteur/coord-vscode/qualif_manager_prod.py /tmp/coord-manager
```

Le vrai binaire `coord-manager` est lancé en loopback avec autorisation
`COORD_MISSION_VSCODE_EXECUTION=simulee` (moteur déterministe, aucun LLM) :
création réelle du livrable conforme au schéma de sortie scellé, consultation
d’état, 400/401/404, 503 `EXECUTION_NON_CONFIGUREE` sans autorisation.
Limite documentée : les jobs restent en mémoire (404 après redémarrage).
