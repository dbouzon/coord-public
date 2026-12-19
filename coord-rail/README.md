# COORD Rail — module autonome (moteur de référence RAIL, moteur v1.2.1 / dictionnaire v1.1)

[English](README.en.md) · [Changelog](CHANGELOG.md) · [Licence](LICENSE.md)

**Coord Rail** est le module du protocole RAIL (Rail pour IA, trame d'échange
multi-agents) : un moteur de référence en Python, autonome, sans dépendance
externe et sans réseau, accompagné de sa batterie de tests (coord-rail/tests/).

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
  rejet en cascade), décodage CBOR minimal strict de LANG_ID.
- Moteur v1.2.1 (16/12/2026) : reprise après rejet restreinte aux verbes reconnus de
  l'autre dictionnaire (un rejet isolé n'absorbe plus la trame suivante), références
  collées en position de référence obligatoire rejetées `E_REF`, commentaire
  `RAIL_MAX` corrigé (spec II.2 : 5 710 octets). Le dictionnaire filaire
  reste en v1.1, la TCC en v0.2, la spécification en v3.9 — la version du moteur
  désigne le moteur seul (`MOTEUR_VERSION`). Historique : `CHANGELOG.md`.

Le moteur est paramétré par `EngineConfig` : une seule classe `Session` couvre les
dictionnaires v1.1 et v1.0 (tests inter-versions II.13/S8).

## Installation autonome

Depuis la racine du dépôt (mission #170 : pyproject.toml et commande de construction vivent à la racine), avec Python 3.10 ou ultérieur :

```sh
python3 -m pip install .
PYTHONPATH=coord-rail python3 -m unittest discover -s coord-rail/tests
PYTHONPATH=coord-rail:preuves python3 -m coord_rail11_stack.batterie
```

Le paquet expose `coord_rail11`, `coord_rail_grammar` et `coord_rail11_stack`. Les tests restent hors du wheel et sont livrés via le sdist (mission #172). Le moteur n’a aucune dépendance d’exécution externe. La construction du paquet utilise setuptools. La référence TCC (ex coord_rail11_stack.py) vit désormais dans preuves/coord_rail11_stack/ : même import public, batterie inchangée (mission #170).

## Le code

Découpage en trois fichiers (mission M-COORD-RAIL-NET-MIN-01, issue #172) :

`coord_rail_grammar.py` : grammaire v1.1, couche pure (~16,6 Ko) — constantes
filaires et regex, codes d'erreur, en-tête de présentation II.10 (CRC inchangé),
LANG_ID CBOR, types (Ref, Frame, RejectReport, RailReject, EngineConfig),
parsing pur d'un tour (`parse_turn`), NACK cross-version (`nack_intention`),
validation PATCH (`apply_op`). Aucun état de session.

`coord_rail11.py` : moteur de session v1.2.1 (~21,5 Ko) — Session, transitions,
permissions, anti-rejeu MESSAGE_ID, flux DATA, `mk_session` ; réexporte
l'API publique de la grammaire (imports existants inchangés).

`tests/test_coord_rail11.py` : batterie complète (68 tests) déplacée depuis le
moteur. Lancer la batterie :

    PYTHONPATH=coord-rail python3 -m unittest discover -s coord-rail/tests

68 tests (grammaire v1.1, compatibilité v2.x, stress S1-S21, correctifs v1.2 et
régressions v1.2.1), tous verts, y compris les vecteurs byte-exact de la spécification.
Empreintes de la génération mono-fichier : voir l'historique git (mission #108).

Les générations antérieures (tcc.py figé, coord_rail.py v1.0) restent dans
l'atelier VPS `~/wt-atelier/tcc/` ; le moteur v1.0 reste couvert ici via
`EngineConfig` (tests cross-version).

## La spec

| Chemin | Rôle |
| --- | --- |
| `spec/coord-rail-v3-9-integrale.md` | Spécification COORD-RAIL v3.9 « Intégrale » figée (source canonique) |
| `LICENSE`, `LICENSE.md`, `LICENSE-COMMERCIALE.md` | Licence AGPL-3.0 et option commerciale |
| `CHANGELOG.md` | Historique des versions du moteur |

## Limites

Module de référence et de recette : aucun appel réseau, aucune clé, aucune IA
réelle. L'intégration opérationnelle (rail HTTP JSON de Coord) reste dans les
modules `a2a/`, `connecteur/` et `go/` du dépôt.

## Le filaire

`preuves/coord_rail11_stack/` : couche filaire Phase 1 (ex coord-rail/coord_rail11_stack.py, mission #170), contre-vérification indépendante de
l'enveloppe TCC v0.2 (tcc.py figé reste la source). En-tête 45 octets gros-boutiste,
CRC-32 IEEE unique sur l'enveloppe, profils pairs LANG/RAIL, plafonds (TCC_WIRE_MAX
65 535, RAIL 5 710 charge), HELLO CBOR extensible avec clé « lang » (II.6, fail-closed
0xFF), anti-rejeu MESSAGE_ID par acteur, NACK transporté par l'opcode TRAME (II.13),
flux DATA machine-only (II.11). Batterie : `PYTHONPATH=coord-rail:preuves python3 -m coord_rail11_stack.batterie` —
23 tests (vecteurs V1/V1b/V2/V3 byte-exact, 9 négatifs, 4 HELLO, 6 session filaire
dont bout-en-bout avec le moteur v1.2.1 : charge V1b → TCC → moteur → en-tête
`#1 26 ac034d46 v1.1`). Empreinte : md5 `b400bb04f6244848cdfaa80b64a51cc7`.
