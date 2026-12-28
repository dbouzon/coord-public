# Limitations connues

> Page en miroir de `dbouzon/coord-public` ; les numéros de PR référencent ce dépôt public.

Dernière mise à jour : 28/12/2026.

Cette page dit ce que COORD **ne sait pas faire** ou **ne sait pas encore prouver**. Elle est maintenue à jour : un projet sérieux dit aussi ce qu'il ne fait pas.

## Déploiement et installation

- **Paquets publiés : clients uniquement.** Le VSIX/ZIP de coord-vscode 0.8.0 (`interfaces/coord-vscode/releases/`) et le ZIP de COORD Client Firefox 0.4.2 (`coord-plugin-firefoxe/releases/`) sont publiés avec empreintes SHA-256. Ni PyPI, ni image Docker, ni binaire serveur : le code se vérifie depuis ce dépôt (batteries, démonstration sans clé API), mais le déploiement serveur suit la procédure interne du VPS de production. Le parcours « machine vierge → serveur opérationnel en 10 minutes » n'existe pas encore.
- **COORD Client Firefox 0.4.2** est disponible en source pour la consultation des missions, budgets et flux via v1 et la livraison Mission A via v2. coord-vscode 0.8.0 est publié en VSIX/ZIP pour VS Code (ouverture et suivi de missions), 74 tests exécutés côté extension. Les connexions restent limitées à 127.0.0.1. La signature Mozilla et la distribution restent à qualifier. Les compteurs de tokens sont affichés par serveur lorsque la mesure est disponible. Voir le [guide](coord-plugin-firefoxe/README.fr.md).
- **Routage inter-serveurs (Coord Net, ~30 %)** : transport local ou déporté (MCP) en place ; rien entre deux serveurs COORD distants.

## Interopérabilité A2A

- **Aucun test de charge dédié au rail A2A** : le stress test publié (`docs/rapport-stress-ab-v06.md`) porte sur le bus Coord Lang v0.6 et la voie hub v4, pas sur `coord-a2a/`. Les chemins fail-closed (doublon (i, q), écart de séquence, HMAC invalide) sont testés à un exemplaire chacun, pas sous volume.

- La matrice exacte des endpoints A2A (implémentés / non implémentés) est publiée dans [`docs/CONFORMITE-A2A.md`](docs/CONFORMITE-A2A.md) : ni streaming (`message/stream`), ni notifications push, ni resubscription.
- **Aucun test croisé avec un agent A2A d'un autre éditeur** : les tests du rail opposent des instances COORD entre elles (serveurs factices, adaptateurs Mistral et Claude Code). L'interopérabilité avec un agent A2A tiers n'est pas prouvée par un test automatisé.

## Mesures

- Le gain de trafic LLM ([`banc-bpe/`](banc-bpe/)) est mesuré en **tokens de tokenizers publics** (o200k_base, cl100k_base, tekken), pas en coût réel : c'est un proxy, les découpages propriétaires varient.
- Le banc compare la **consigne historique réelle** (prose, avec découpage initial et explication longue) à la **consigne COORD Lang** : le gain mesure le passage de l'une à l'autre, **pas une compression à contenu strictement égal**.
- La **qualité des réponses n'est pas mesurée** : le banc compte des tokens, il ne note pas les sorties.
- Le corpus du banc est **synthétique mais déterministe** (seed figé, empreintes sha256 dans `banc-manifeste.json`) ; la mesure sur corpus de production reste interne, même protocole, et concorde.
- La latence n'est pas publiée en banc indépendant.
- **Benchmarks négatifs** : aucun banc publié ne compare COORD à un simple bus de messages ; cette comparaison reste à faire.

## Maturité

- **Aucun usage tiers documenté** : le seul cas d'usage documenté est le projet lui-même (Coord by Coord).
- Le mainteneur est unique (le pilote). La gouvernance humaine est un choix architectural, pas une équipe.
- Les versions sont suivies dans [`CHANGELOG.md`](CHANGELOG.md).
