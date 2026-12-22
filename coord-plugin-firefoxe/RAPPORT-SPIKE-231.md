# Spike #231 — Coord Net × Lang C × Firefox

## Résultat rapporté par l’exécutant

Une page Firefox ESR headless a échangé avec Coord Net 0.45.5 et l’hôte Lang C 0.8 via un pont WebSocket↔TCP en loopback. Le portage JavaScript a corrigé une différence de cadrage TCC (en-tête de 45 octets). Aucun binaire natif côté navigateur.

| Mesure du run rapporté | Valeur |
|---|---|
| Découverte | 686 ms |
| Admission | 589 ms |
| 50 dépôts | médiane 8 ms, p95 34 ms |
| Trafic TCC émis / reçu | 27 225 / 19 395 octets |
| RSS Firefox | environ 1,79 Go |

Le contrôle négatif a aussi été rapporté concluant avec droits accordés volontairement à la session B. La revue statique OpenAI a accepté le correctif du commit `f1c8211`. Les mesures sont celles du rapport, pas un engagement de performance.

## Sources et limites

- [Issue #231](https://github.com/dbouzon/coord/issues/231)
- [PR #233](https://github.com/dbouzon/coord/pull/233)
- [Banc du spike](../spikes/firefox-langc-01/)

Le spike utilisait une page de test, pas une extension signée. Ce client Firefox utilise la passerelle HTTP/JSON existante, en lecture seule. Le transport direct WebSocket/TCC reste une évolution à qualifier séparément. Aucune publication Mozilla ni recette sur téléphone n’a été réalisée dans le spike.
