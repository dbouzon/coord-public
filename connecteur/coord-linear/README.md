# COORD — coord-linear (connecteur Linear, lot 1, issue #286)

Connecteur **Python léger** côté Linear : réception webhook (HMAC-SHA256 hex sur
corps brut, comparaison constante, `Linear-Delivery` obligatoire, ordre strict
longueur → signature → delivery → base → timestamp ±60 s → organisation →
persistance → 200 < 5 s ; 413 / 401 / 400 / 415 / 200-sans-traitement), machine à
états SQLite WAL (`enregistree → annoncee → transmise → reponse_recue →
repondue → close`, une transaction par transition, timers 60/180 s sérialisés
par `request_id`), dépôt Lang vers la mission serveur (#288) via Coord
Net/TCC, client GraphQL OAuth Linear (429/Retry-After, retries 1/4/16 s + gigue,
renouvellement atomique des jetons, relecture du marqueur `[coord:<req>:<rôle>]`
avant publication). Écoute 127.0.0.1 uniquement, secrets en fichiers 0600,
logs JSON expurgés, `/healthz`, SIGTERM ≤ 10 s, config validée au démarrage.

Indépendant de `mission-linear` (#288) : aucun choix de mission depuis les
textes Linear.

## Schémas (figés avant code)
`schemas/coord-linear/` : `demande-lang.schema.json`, `reponse-lang.schema.json`,
`association.schema.json`, `evenement-webhook-linear.schema.json`.

## Réutilisation (SHA de départ `1f5a5974…`)
`protocols/coord-lang/python/coord-lang-c/` (`coord_lang_c`, `coord_net`,
`coord_tcc`, `hote_lang_c`), `spikes/net-tcc-python-01/`.

## Recette
```sh
sh connecteur/coord-linear/run.sh   # fonctionne depuis n'importe quel répertoire, exit != 0 si FAIL
```

## Limites connues (mocks)
Les tests Linear (HTTP/GraphQL) passent par un transport injecté ; aucune
limite officielle Linear n'est inventée ici (point 4 de la critique). Le test
croisé Python ↔ Go est marqué BLOCKED dans cette batterie unitaire : il doit
être exécuté séparément via le banc Manager ci-dessous.

Copyright © 2026 Denis Bouzon — ORCID: https://orcid.org/0009-0007-8894-8902 — AGPL-3.0-only

## Qualification avec le Manager réel

Les tests Python seuls utilisent des doubles Linear. Le banc `qualif_290.py`
vérifie le transport. Le banc `qualif_manager.py` lance le véritable Manager,
crée et associe une instance, puis tue et relance le processus avec les mêmes
bases. Depuis le commit synchronisé contenant les deux modules, la CI Linux
exécute les tests Python, le vet et le race detector Go, le stress ×20 et le
banc intégré. Celui-ci doit obtenir 12 PASS avec 0 échec ; aucun appel réel
à Linear ni à une IA.

Depuis la racine de ce dépôt, sur Linux :

```sh
(cd go && go build -o /tmp/coord-manager-linear ./cmd/coord-manager)
python3 recette/banc-290/qualif_manager.py /tmp/coord-manager-linear 18790
```

Le port HTTP indiqué doit être libre. Le banc utilise aussi le port de
découverte CNET 49152 et la plage 49153–49280. Il crée ses secrets temporaires
et ses bases dans un répertoire privé supprimé à la fin. Aucun appel Linear réel.

## Transport du Manager

Le transport expérimental reste désactivé par défaut. Le pilote fournit
`COORD_LINEAR_TRANSPORT_CONFIG` avec le chemin absolu d’un fichier JSON privé
(0600). Exemple de structure avec chemins à adapter.

```json
{
  "machine": "coord-linear-client",
  "jetons": "/chemin/prive/jetons.json",
  "bus_db": "/chemin/prive/bus.sqlite"
}
```

Le fichier des jetons suit le format de `coordrail.ChargerJetons` et doit
contenir le jeton base64 de 32 octets de la machine autorisée. Le connecteur
reçoit ce même jeton en hexadécimal dans son fichier privé. Le transport exige
également `COORD_MISSION_LINEAR_EXECUTION=simulee`, une instance créée dans
Manager et son association à `coord-linear`. Il réserve les ports CNET indiqués
ci-dessus. Vérifier leur disponibilité avant démarrage sur un hôte partagé.
