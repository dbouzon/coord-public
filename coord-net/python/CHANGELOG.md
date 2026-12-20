# Changelog — Python Net/TCC

## Correctif admission descripteurs — 20/12/2026

- `select` remplacé par `MSG_PEEK` à délai borné, avec restauration du timeout initial : l'admission CNET accepte des descripteurs de fichiers supérieurs à `FD_SETSIZE`.
- Nouveau test `test_net_descripteurs.py` (descripteur ≥ 1100, réellement exécuté avec `ulimit -n` ≥ 4096).
- 51/51 tests Python exécutés localement (VPS). Correctif appliqué sur la base publique (correctif JSON/CBOR conservé). Source du delta : dépôt de développement, main `1214fd1bff92ec6bf4ddf786ee7622a3bebe1fda` (mission M-COORD-CI-PY-CORRECTIFS-01, qualification VPS conforme).

## Candidat — 20/12/2026

- TCC v0.2 : cadrage, limites par profil, CRC-32 et lecture bornée.
- CNET v2 : découverte, HELLO, accords, HMAC, sessions LANG et rejeu corrélé.
- Contrôle des opcodes et du request_id au retour ; fermeture fail-closed en cas de réponse invalide.
- 47 tests Python exécutés localement. Qualification croisée Go/Python rapportée sur VPS au SHA source `0590d93bfba8d98f19a633426734de975149429c`. Réception finale indépendante en attente.

## Réception finale — 20/12/2026

- Réception indépendante finale : ACCEPTEE_AVEC_RESERVES_NON_BLOQUANTES (troisième revue). La réserve de portabilité (chemin de repli du harnais Go) a été corrigée avant fusion.
- Fusion au main du dépôt de développement au SHA `9fc730bba8625a2433d0ba4b98eec9eb9673f339` ; qualification complète rejouée sur la source fusionnée (47/47 tests Python, 4/4 tests Go, non-régression). Les modules publiés ici sont inchangés (identité octet par octet vérifiée par blob SHA).

## Correctif JSON/CBOR — 20/12/2026

- Rejet des constantes JSON non standard et des clés dupliquées dans les cartes.
- Bornes CBOR symétriques à l’encodage et au décodage Python.
- 50/50 tests Python réussis localement. Source privée fusionnée `4a6a18c5f2ea55b14d27393f810bb71185ea092d`. Qualification croisée VPS conforme, puis fusion au main privé `9fa61d44e2c843918c969796191a682331ff0493` : privé et public alignés octet par octet sur `coord_net.py` (`a8a6c24d`).
