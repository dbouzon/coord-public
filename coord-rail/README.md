# COORD Rail — module autonome (moteur de référence RAIL, moteur v1.2 / dictionnaire v1.1)

**Coord Rail** est le module du protocole RAIL (Rail pour IA, trame d'échange
multi-agents) : un moteur de référence en Python, autonome, sans dépendance
externe et sans réseau, accompagné de ses batteries de tests embarquées.

## La fonction

Le moteur exécute la spécification COORD-RAIL v3.9 « Intégrale » (figée le 15/12/2026),
dictionnaire v1.1 (et v1.0 pour les tests inter-versions), sur le rail HTTP JSON :

- Grammaire de trame II.3 : requêtes REQ/ANS/INFO/ADD/PATCH/VOTE/END, échappement `..`
  (parseur et sérialisation symétriques depuis le moteur v1.2), FIN_TOUR/WARN_POINT,
  WARN_POLITESSE, WARN_FUSION, `>TO` consommé hors trame.
- En-tête de présentation II.10 : préfixes `n| `, PRES_MAX 11 420, découpage `[piece N]`.
- Identifiants de langue et CBOR minimal strict II.6 ; NACK II.13 ; PATCH II.7 (2=/3+/3-/2~).
- Machine d'états II.5 ; anti-rejeu MESSAGE_ID par acteur ; RAIL_MAX 5 710 (S20/S21).
- DataChannel machine-only II.11.
- Moteur v1.2 (16/12/2026) : rééchappement des lignes à points à la sérialisation,
  reprise après rejet d'une ligne d'intention (corps ignoré jusqu'au point, pas de
  rejet en cascade), décodage CBOR minimal strict de LANG_ID. Le dictionnaire filaire
  reste en v1.1, la TCC en v0.2, la spécification en v3.9 — la v1.2 désigne le moteur
  seul (`MOTEUR_VERSION`). Historique : `CHANGELOG.md`.

Le moteur est paramétré par `EngineConfig` : une seule classe `Session` couvre les
dictionnaires v1.1 et v1.0 (tests inter-versions II.13/S8).

## Le code

`coord_rail11.py` : moteur de référence v1.2 (dictionnaire v1.1), fichier unique,
autonome et auto-testé. Lancer la batterie complète :

    python3 coord_rail11.py

63 tests (grammaire v1.1, compatibilité v2.x, stress S1-S21, correctifs v1.2), tous
verts, y compris les vecteurs byte-exact de la spécification. SHA-256 du moteur : `c696d92d7e3d4dc379b293771349fbb7f987a6c8448f420e9ca267290574fc8e`.

## La spec

| Chemin | Rôle |
| --- | --- |
| [COORD Rail v3.9](../docs/coord-rail/coord-rail-v3-9-integrale.md) | Spécification COORD-RAIL v3.9 « Intégrale » figée (source canonique) |
| [CHANGELOG.md](CHANGELOG.md) | Historique des versions du moteur |

## Limites

Module de référence et de recette : aucun appel réseau, aucune clé, aucune IA
réelle. L'intégration opérationnelle (rail HTTP JSON de Coord) reste dans les
modules `a2a/`, `connecteur/` et `go/` du dépôt.

## Le filaire

`coord_rail11_stack.py` : couche filaire Phase 1, contre-vérification indépendante de
l'enveloppe TCC v0.2 (tcc.py figé reste la source). En-tête 45 octets gros-boutiste,
CRC-32 IEEE unique sur l'enveloppe, profils pairs LANG/RAIL, plafonds (TCC_WIRE_MAX
65 535, RAIL 5 710 charge), HELLO CBOR extensible avec clé « lang » (II.6, fail-closed
0xFF), anti-rejeu MESSAGE_ID par acteur, NACK transporté par l'opcode TRAME (II.13),
flux DATA machine-only (II.11). Batterie : `python3 coord_rail11_stack.py` —
23 tests (vecteurs V1/V1b/V2/V3 byte-exact, 9 négatifs, 4 HELLO, 6 session filaire
dont bout-en-bout avec le moteur v1.2 : charge V1b → TCC → moteur → en-tête
`#1 26 ac034d46 v1.1`). Empreinte : md5 `b400bb04f6244848cdfaa80b64a51cc7`.
