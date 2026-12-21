
**Statut : spécification figée**, 15/12/2026. Décision du pilote : la TCC v0.2 est gelée ; Coord Lang et Coord Rail s'y raccordent en profils pairs (`COORD-RAIL v2.0` publiée conjointement).
**Fondée sur :** étude de cadrage Trame commune v0.3 (réserves intégrées, amendement §11), moteur de référence `tcc.py` (SHA-256 `a545729d0871dc3ae31f3b1dcc3a5aac850bcd86bbf43aa3ddc7bfc33dc7420e`, 14 tests verts, Python 3.12.14).
**Principe : un format, pas une couche. Une intégrité par octet. Des profils pairs, jamais imbriqués.**

---

## 1. Périmètre

La TCC est le format de trame commun porté par Coord Net, portant deux profils : `LANG` (0x01) et `RAIL` (0x02). Une trame appartient à un seul profil. Une trame Lang ne contient pas une trame Rail ; une trame Rail ne contient pas une trame Lang.

Net transporte et route ; il ne comprend pas les vocabulaires. Le parseur TCC valide (version, profil, limites, intégrité), identifie le profil, remet au décodeur du profil. Il ne route pas, ne décide pas, ne gère pas d'état de dialogue. Les identités `SOURCE_ID`/`DESTINATION_ID` sont logiques : validation et corrélation, jamais une résolution de route. `DESTINATION_ID = 0` = pair connecté.

## 2. Constantes

| Nom | Valeur | Sens |
|---|---|---|
| `FRAME_VERSION` | `0x01` | version de trame, indépendante des versions de profil |
| `PROFILE_ID` | `LANG=0x01`, `RAIL=0x02` | registre des profils (c'est ici que vit le registre, plus dans Lang v4.x ni dans RAIL) |
| `HEADER_LEN` | 45 octets | en-tête fixe, CRC non compris |
| `CRC_LEN` | 4 octets | CRC-32 IEEE gros-boutiste |
| `TCC_WIRE_MAX` | 65 535 octets | plafond filaire commun (charge) |
| Plafonds métier | RAIL : 5 760 octets de trame ; LANG : borné par `TCC_WIRE_MAX` | chaque profil garde son plafond, inférieur ou égal au plafond filaire |

Formats de charge (`PAYLOAD_FORMAT`) : `0x01` texte UTF-8, `0x02` JSON UTF-8, `0x03` CBOR, `0x04` binaire. Le format est explicite : **aucune bascule implicite selon la longueur**.

Opcodes, namespacés par profil :

| Profil | Opcodes |
|---|---|
| LANG | `CONTRIBUTION=0x01`, `VERDICT=0x02`, `DEMANDE=0x03`, `INFO=0x04`, `ECHEC_TECHNIQUE=0x05`, `GOUVERNANCE=0x06` |
| RAIL | `TRAME=0x01`, `DATA=0x02`, `FINDATA=0x03`, `RECU=0x04`, `MANQUE=0x05`, `REFUS=0x06` |

## 3. Schéma binaire (gros-boutiste)

| Décalage | Champ | Taille | Sens |
|---|---|---|---|
| 0 | `FRAME_VERSION` | 1 | `0x01` |
| 1 | `PROFILE_ID` | 1 | profil, registre §2 |
| 2 | `FLAGS` | 1 | `0x00` réservé en v0.2 |
| 3 | `OPCODE` | 1 | interprété dans l'espace du profil |
| 4-7 | `SEQUENCE` | u32 | ordre dans la session |
| 8-15 | `MESSAGE_ID` | u64 | identifiant de paquet, unique ; anti-rejeu par état |
| 16-31 | `SESSION_ID` | 16 | UUID ; `00…00` = pas de session (deux-à-deux) |
| 32-35 | `SOURCE_ID` | u32 | identité logique (registre COORD) |
| 36-39 | `DESTINATION_ID` | u32 | `0` = pair connecté |
| 40 | `PAYLOAD_FORMAT` | 1 | registre §2 |
| 41-44 | `PAYLOAD_LENGTH` | u32 | octets de charge |
| 45..45+n | `PAYLOAD` | n | charge du profil |
| 45+n..49+n | `CRC32` | u32 | **CRC-32 IEEE des octets 0 à 44 puis de la charge** — unique intégrité par octet transmis |

## 4. Règles normatives

1. `SESSION_ID` : une seule source de vérité, le HELLO Net (Phase 1 : une session = une connexion TCP). La trame ne renégocie jamais ; elle ne fait que valider. Tout écart = `E_SESSION`. L'alignement du HELLO Net v0.45.5 est à documenter avant recette du profil RAIL.
2. Intégrité : la TCC est l'unique source de longueur, version de trame et intégrité. Le CRC détecte les altérations accidentelles ; il n'authentifie pas, ne protège pas du rejeu. Authentification et MAC = Phase 2. Anti-rejeu = état de session, `MESSAGE_ID` consommés, `E_REPLAY`.
3. Aucune dépendance d'ordre entre profils en Phase 1 : une opération Lang ne dépend pas de l'exécution préalable d'une opération Rail, et inversement.
4. Politique de compatibilité déterministe : aucune trame invalide n'est décodée « au mieux ». Chaque anomalie produit un code, rien d'autre.
5. Le profil RAIL transporte le texte de la trame RAIL (ligne d'intention au LF suivant le point, UTF-8). L'en-tête logique RAIL `#<numero> <longueur> <crc32> <version>` est calculé par le moteur RAIL comme présentation au LLM ; il n'est pas sur le fil (COORD-RAIL v2.0 §8).
6. Version de trame indépendante des versions de profil ; fixées en début de session, inchangées en cours de session.
7. Les vecteurs et commandes de conformité sont exigés avant tout verdict `PASS` (SHA du moteur, commande, sortie).

## 5. Codes d'erreur

| Code | Cause | Comportement |
|---|---|---|
| `E_VERSION` | version de trame inconnue | rejet |
| `E_PROFIL` | profil inconnu ou non supporté | rejet |
| `E_OPCODE` | opcode inconnu dans l'espace du profil | rejet |
| `E_SESSION` | `SESSION_ID` incohérent avec le HELLO | rejet |
| `E_TAILLE` | plafond filaire ou longueur incohérente | rejet |
| `E_CRC` | intégrité invalide | rejet |
| `E_REPLAY` | `MESSAGE_ID` déjà consommé | rejet |
| `E_FORMAT` | trame tronquée / structure invalide | rejet |

## 6. Vecteurs byte-exact

Produits par le moteur de référence (`tcc.py`, SHA ci-dessus). `SESSION_ID = 0123456789abcdef` répété deux fois. Tous les octets sont vérifiables octet par octet.

### V1 — Trame RAIL (profil 0x02, opcode TRAME, charge = trame RAIL `DEM PLAN / sécuriser l'API / .`)

77 octets au total ; charge 28 octets (é = 2 octets UTF-8, apostrophe ASCII).

```
0000  01 02 00 01 00 00 00 01 a1 b2 c3 d4 e5 f6 07 18
0010  01 23 45 67 89 ab cd ef 01 23 45 67 89 ab cd ef
0020  00 00 00 01 00 00 00 02 01 00 00 00 1c 44 45 4d
0030  20 50 4c 41 4e 0a 73 c3 a9 63 75 72 69 73 65 72
0040  20 6c 27 41 50 49 0a 2e 0a 0a 4d da 6a
```

Lecture : `01` version, `02` profil RAIL, `00` flags, `01` opcode TRAME, `00000001` séquence, `a1b2c3d4e5f60718` message, session 16 octets, `00000001` source, `00000002` destination, `01` UTF-8, `0000001c` = 28 octets, charge, CRC-32 `0a4dda6a`.

### V2 — Trame LANG (profil 0x01, opcode INFO, charge JSON, destination = 0 pair connecté)

105 octets ; charge 56 octets JSON.

```
0000  01 01 00 04 00 00 00 07 18 27 36 45 aa bb cc dd
0010  01 23 45 67 89 ab cd ef 01 23 45 67 89 ab cd ef
0020  00 00 00 01 00 00 00 00 02 00 00 00 38 7b 22 69
0030  6e 74 65 6e 74 69 6f 6e 22 3a 22 49 4e 46 4f 22
0040  2c 22 6f 62 6a 65 74 22 3a 22 61 6e 6e 75 61 69
0050  72 65 22 2c 22 73 65 73 73 69 6f 6e 22 3a 22 6c
0060  69 76 65 22 7d a5 a0 05 03
```

### V3 — Charge vide, sans session (deux-à-deux), destination = pair

49 octets ; charge 0 octet ; `SESSION_ID = 00…00`.

```
0000  01 02 00 01 00 00 00 02 11 22 33 44 55 66 77 88
0010  00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00
0020  00 00 00 03 00 00 00 00 01 00 00 00 00 f7 e6 b0
0030  cd
```

### Vecteurs négatifs (couverts par les tests du moteur)

| Entrée | Attendu |
|---|---|
| 1 octet de charge altéré | `E_CRC` |
| longueur annoncée falsifiée | `E_TAILLE` ou `E_CRC` |
| profil `0x77` | `E_PROFIL` |
| version `0x09` | `E_VERSION` |
| `SESSION_ID` ≠ session courante | `E_SESSION` |
| même `MESSAGE_ID` rejoué | `E_REPLAY` |
| charge 60 000 octets | acceptée (≤ 65 535) |
| trame RAIL > 5 760 octets | `E_TAILLE` (plafond métier) |
| trame coupée | `E_FORMAT` |
| enveloppe LANG/RAIL identiques hors profil/opcode/format | égalité octet par octet (test) |

## 7. Commandes de conformité

```
$ python3 tcc.py        # 14 tests TCC
Ran 14 tests in 0.001s
OK
$ python3 coord_rail.py # 20 tests RAIL v1.0
Ran 20 tests in 0.002s
OK
```

## 8. Décisions tenues / restantes

Tenues (décision du pilote, cette version) : registre de profils TCC (`0x52` retiré), CRC-32 IEEE unique, plafonds filaire/métier, session = connexion (Phase 1), en-tête RAIL en présentation, opcodes namespacés, `E_REPLAY` harmonisé.
Restantes : nom définitif du format (TCC proposé), adaptation HTTP JSON historique (v0.6) requise ou non en production, représentation des identités de registre (u32 proposé), alignement HELLO Net, compat v4.x (adaptateur explicite recommandé), Annexe blocs (Phase 2).

## Annexe — Historique

- v0.1 : moteur de référence, 14 tests, profils pairs, vecteurs internes.
- v0.2 : **figée**. Harmonisation `E_REJEU` → `E_REPLAY` (revue OpenAI v0.3 §12), vecteurs hexadécimaux publiés, registres et règles normatifs consolidés, raccord COORD-RAIL v2.0.