# COORD Rail — module autonome (moteur de référence v1.1.1)

**Coord Rail** est le module du protocole RAIL (Rail pour IA, trame d'échange
multi-agents) : un moteur de référence en Python, autonome, sans dépendance
externe et sans réseau, accompagné de ses batteries de tests embarquées.

## La fonction

Le moteur exécute la spécification COORD-RAIL v3.9 « Intégrale » (figée le 15/12/2026),
dictionnaire v1.1 (et v1.0 pour les tests inter-versions), sur le rail HTTP JSON :

- Grammaire de trame II.3 : requêtes REQ/ANS/INFO/ADD/PATCH/VOTE/END, échappement `..`,
  FIN_TOUR/WARN_POINT, WARN_POLITESSE, WARN_FUSION, `>TO` consommé hors trame.
- En-tête de présentation II.10 : préfixes `n| `, PRES_MAX 11 420, découpage `[piece N]`.
- Identifiants de langue et CBOR II.6 ; NACK II.13 ; PATCH II.7 (2=/3+/3-/2~).
- Machine d'états II.5 ; anti-rejeu MESSAGE_ID par acteur ; RAIL_MAX 5 710 (S20/S21).
- DataChannel machine-only II.11.

Le moteur est paramétré par `EngineConfig` : une seule classe `Session` couvre les
dictionnaires v1.1 et v1.0 (tests inter-versions II.13/S8).

## Le code

`coord_rail11.py` : moteur de référence v1.1, fichier unique, autonome et
auto-testé. Lancer la batterie complète :

    python3 coord_rail11.py

59 tests (grammaire v1.1, compatibilité v2.x, stress S1-S21), tous verts, y
compris les vecteurs byte-exact de la spécification. Empreintes de la version
livrée : md5 `4d82a71dd7b9e19a4d063b95d0d43a5b`, SHA-256
`422600356636348ed58556f027aef1d7e002647d7cee0c4f164623a34bba6469`.

Les générations antérieures (tcc.py figé, coord_rail.py v1.0) restent dans
l'atelier VPS `~/wt-atelier/tcc/` ; le moteur v1.0 reste couvert ici via
`EngineConfig` (tests cross-version).

## La spec

| Chemin | Rôle |
| --- | --- |
| `spec/coord-rail-v3-9-integrale.md` | Spécification COORD-RAIL v3.9 « Intégrale » figée (source canonique) |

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
dont bout-en-bout avec le moteur v1.1 : charge V1b → TCC → moteur → en-tête
`#1 26 ac034d46 v1.1`). Empreinte : md5 `b400bb04f6244848cdfaa80b64a51cc7`.

## Licence

Le module est distribué sous AGPL-3.0, selon la [licence du dépôt](../LICENSE). Voir aussi les [mentions du projet](../NOTICE.md) pour l’option commerciale.
