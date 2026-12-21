
**Objet :** répondre à l'exigence de l'étude de cadrage Trame commune v0.3, §12 (« État d'implémentation cité par la revue ») : rattacher à chaque affirmation le SHA exact de la pièce, la commande réellement exécutée et le résultat des tests, avant tout verdict `PASS`.

**Date :** 15/12/2026. **Émetteur :** Mistral (rédacteur des moteurs de référence).

---

## 1. Pièces et empreintes SHA-256

| Pièce | Rôle | SHA-256 |
|---|---|---|
| `coord_rail.py` | Moteur de référence COORD-RAIL v1.0 (grammaire, états, rejets, 20 tests) | `dc3224b25f566223752b94800ce7b8abb7b32cf9cb9bb6733c1dee7913f05a5a` |
| `tcc.py` | Moteur de référence TCC v0.1 (trame commune, profils LANG/RAIL, 14 tests) | `a545729d0871dc3ae31f3b1dcc3a5aac850bcd86bbf43aa3ddc7bfc33dc7420e` |
| Spec COORD-RAIL v1.1 « Raccord ferme » (document) | Décision pilote : profils pairs, jamais imbriqués | `1102f2597f7cd02160e57a0b7c144d3db6cfcffe2fa567f6bb563b9f6fe29f09` |

> Les pièces `coord_rail.py` et `tcc.py` sont publiées dans les canvases de code correspondants ; la spec v1.1 dans son canvas. Toute recopie doit vérifier l'empreinte avant usage (règle de fidélité du projet, transferts épinglés au SHA).

## 2. Corrections apportées suite à l'étude v0.3

1. **`E_REJEU` → `E_REPLAY` (5 occurrences corrigées dans `tcc.py`).** L'incohérence de libellé relevée en §12 était réelle : le journal anti-rejeu TCC et la spec RAIL décrivent le même concept. Libellé normatif : **`E_REPLAY`**. La table d'erreurs TCC est namespacée par ailleurs (`E_VERSION`, `E_PROFIL`, `E_OPCODE`, `E_SESSION`, `E_TAILLE`, `E_CRC`, `E_REPLAY`, `E_FORMAT`), sans collision avec les codes RAIL.
2. Les canaux de publication Drive/VPS ne contiennent pas encore v1.1 ni TCC v0.1 : constat exact de l'étude. Les pièces vivent pour l'instant dans les canvases de la conversation de travail ; le poussage vers le dossier Drive `13-coord-rail` et le repo VPS reste à décider par le pilote.

## 3. Commandes exécutées et résultats

```
$ python3 coord_rail.py
Ran 20 tests in 0.002s
OK

$ python3 tcc.py
Ran 14 tests in 0.001s
OK
```

Interprétateur : Python 3.12.14, module standard uniquement (`zlib`, `struct`, `uuid`, `unittest`).

## 4. Vecteurs byte-exact couverts

**TCC v0.1** (vecteurs de l'étude §7.6, tous implémentés) :
- trame RAIL profil 0x02, opcode TRAME, en-tête vérifié octet par octet (45 octets fixe + charge + CRC-32) ;
- trame LANG profil 0x01, opcode INFO, charge JSON ;
- enveloppe identique LANG/RAIL hors `PROFILE_ID`, `OPCODE`, `PAYLOAD_FORMAT` (test d'égalité octet par octet) ;
- charge vide ; charge Unicode (accents UTF-8) ; trame étendue 60 000 octets (plafond filaire 65 535) ;
- plafond métier RAIL 5 760 octets (`E_TAILLE`) ;
- erreur de longueur (longueur falsifiée) ; CRC invalide (1 octet altéré → `E_CRC`) ;
- profil inconnu (`0x77` → `E_PROFIL`) ; version inconnue (`0x09` → `E_VERSION`) ;
- session incohérente (`E_SESSION`) ; rejeu (`E_REPLAY`, journal par état) ;
- destination `0` = pair connecté (identité logique, pas de routage) ;
- intégration bout en bout : trame TCC → décodage enveloppe → moteur RAIL → présentation LLM `#1 28 c31f77e2 v1.0` inchangée.

**COORD-RAIL v1.0** : vecteurs de la spec §8 (`#1 28 c31f77e2 v1.0`, `#2 60 5f02056c`, `#5 12 992b9930`, `#6 6 4d56cbdb`, `#7 12 1d72983b`) vérifiés octet par octet dans les tests ; scénario complet §8 rejoué (DEM → REP → AVIS − → CORR → AVIS + → FIN → close) ; stress tests S1-S16 sous-ensemble loopback.

## 5. Conformité aux décisions de l'étude (§12 : état rapporté → état prouvé)

| Choix cité §12 | Preuve |
|---|---|
| profils `LANG=0x01`, `RAIL=0x02` | test `test_vecteur_rail_byte_exact`, `test_profil_inconnu` |
| CRC-32 IEEE commun, périmètre = enveloppe complète | `encode`/`decode`, test `test_crc_invalide` |
| plafond filaire 65 535, métier RAIL 5 760 | tests `test_trame_etendue`, `E_TAILLE` |
| session liée à la connexion, validation `E_SESSION` | test `test_session_incoherente` |
| rejeu contrôlé par état | `Journal`, test `test_rejeu` |
| en-tête RAIL conservé dans la présentation LLM | test `test_trame_tcc_vers_session_rail` |

## 6. Ce qui reste au pilote

1. Pousser v1.1 + TCC v0.1 + ce dossier dans le Drive / repo VPS (décision du pilote).
2. Décisions §11.6 de l'étude (nom définitif du format, adaptation HTTP JSON, identifiants, HELLO).
3. Rupture wire RAIL (§11.2) : retrait du CRC-32 du fil en v2.x après décision — non exécuté ici, conformément à « après décision du pilote ».