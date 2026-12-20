# Changelog — Python Lang

## Correctifs livraisons et lecture HTTP — 20/12/2026

- Chaque ACK libère une place de `max_livraisons` ; les identifiants restent connus jusqu'à saturation (`REGISTRE_MEMOIRE_PLEIN`), aucune éviction silencieuse. Copies indépendantes des livraisons diffusées.
- Lecture HTTP durcie : JSON strict (clés dupliquées et constantes non finies rejetées), contrôle du jeton avant lecture du corps, longueur ASCII bornée, écoute IPv6 loopback.
- 3 nouveaux tests de régression ; 15/15 tests Python exécutés localement, qualification VPS conforme. Source : dépôt de développement, main `1214fd1bff92ec6bf4ddf786ee7622a3bebe1fda`.

## 0.8 candidate — 20/12/2026

- Standalone bounded memory bus, six intentions, turns, presence, broadcast, ACK and reproposal.
- Explicit version, safe integer turns, token expiry and revocation, per-start server sessions.
- 12 local Python tests and four smoke benchmark cells passed. Go/Python and VPS qualification pending. Source revision `6afa1e3ed48984c9aae7d89de9eb3ffe2df28891`.
