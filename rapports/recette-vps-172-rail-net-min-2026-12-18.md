# Recette VPS — mission M-COORD-RAIL-NET-MIN-01 (#172) — 18/12/2026

Branche : mission/rail-net-min-01, tête 4a67bd4f52db1e15ea7b083813e1eee33d025842
(base 0b8693f, tête de #171 après correctif A_CORRIGER request_id divergent).

Toutes les recettes sont exécutées depuis un clone neuf du bare local
( /tmp/recette172), pas depuis l'espace de travail.

## Découpage livré (trois fichiers)

| Fichier | Rôle | Octets |
|---|---|---|
| coord-rail/coord_rail_grammar.py | grammaire pure (constantes, regex, ErrorCode, en-tête II.10, CBOR LANG_ID, Ref/Frame/RejectReport/RailReject/EngineConfig, parse_turn, nack_intention, apply_op) | 16 565 |
| coord-rail/coord_rail11.py | moteur de session (Session, transitions, permissions, anti-rejeu MESSAGE_ID, DataChannel, mk_session ; réexport API publique) | 21 541 |
| coord-rail/tests/test_coord_rail11.py | batterie 68 tests + first_frame + codes | 29 965 |

## Mesures (R6)

- Grammaire seule (produire/lire une trame) : 16 565 o (vs 66 843 o avant).
- Grammaire + moteur (session complète) : 38 106 o, soit -43,0 %.
- Payload filaire d'un tour : inchangé (protocole figé).
- Wheel 1.4.0 : 60 186 o (vs 64 843 o en 1.3.0) ; sdist 69 977 o.

## Recettes

- R1 Batterie moteur (clone neuf, unittest discover) : **68/68 OK**.
- R2 Exécution directe python3 coord-rail/tests/test_coord_rail11.py : **68/68 OK**.
- R3 Batterie TCC (clone neuf) : **23/23 OK** ; venv neuf installé : **23/23 OK**.
- R4 Packaging (clone neuf) : build sdist+wheel OK ; extraction du sdist hors
  dépôt, 68/68 depuis le sdist, reconstruction wheel OK, installation venv
  neuf OK (imports coord_rail11, coord_rail_grammar, coord_rail11_stack ;
  API publique Session/mk_session/Frame/Ref/ErrorCode/compute_header/
  DataChannel/RailReject vérifiés). Tests hors wheel, présents dans le sdist.
- R5 Suite Go complète (clone neuf, go 1.27.5) : **36 paquets ok, 0 FAIL**
  (coordrail 14,5 s), y compris TestRetourJSONInvalideFermeEtNeConsommePas et
  TestRetourRequestIDDivergentFermeEtNeConsommePas (correctif #171).
- R6 Mesures : ci-dessus.

## Non-régression comportementale

Le seul refactoring est l'extraction du parsing pur (parse_turn) et du NACK
(nack_intention) vers la grammaire ; la session comptabilise rejets et
avertissements (rappels += len(rejets), ordre par liste inchangé). Aucune
divergence observée : 68/68 verts avant et après découpage.

## CI GitHub

Non vérifiable depuis le VPS : les 21 jobs des deux workflows restent en
échec uniforme sur #171 (cause plateforme suspectée, journaux inaccessibles
via connecteur). Les recettes ci-dessus constituent la qualification locale
au SHA 4a67bd4.

