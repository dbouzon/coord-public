# Raccord Coord Lang v4.2 → TCC v0.2 — adaptateur v1.0 (CANDIDAT)

**Statut : CANDIDAT** (décisions A1..A7 soumises à validation des deux IA avant figeon ; fusion réservée au pilote). 15/12/2026.
**Fondé sur :** « Langage Inter-IA v4.2 (prête à coder) » (M-COORD-LAN-01, Drive 01-Specifications) et « TCC v0.2 — Trame Commune COORD, spécification figée ». Moteur de référence : `tcc/lang_tcc.py`.
**Objet :** définir l'adaptateur EXPLICITE qui raccorde la trame Coord Lang v4.2 sur le profil LANG (0x01) de la TCC. La v4.2 n'est pas modifiée ; la TCC n'est pas modifiée ; le raccord est un traducteur.

---

## 1. Rappel des deux trames

**v4.2 (§1 de sa spec)** : 5 octets d'en-tête `VER|FLAGS, SRC, DST, OPCODE CLASSE|OP, LEN` (6 avec `LEN_H` si F1=1) + charge + CRC-8 (poly 0x07). Bascule implicite : charge ≤ 15 octets = hexadécimal brut, ≥ 16 = CBOR.

**TCC v0.2 (profil LANG)** : en-tête fixe 45 octets + charge + CRC-32 IEEE. `PROFILE_ID = 0x01`, `PAYLOAD_FORMAT` explicite, opcodes namespacés LANG (`CONTRIBUTION 0x01, VERDICT 0x02, DEMANDE 0x03, INFO 0x04, ECHEC_TECHNIQUE 0x05, GOUVERNANCE 0x06`).

## 2. Décisions de raccord

### A1 — Identités
- `SRC` (1 o) → `SOURCE_ID` u32, valeur de l'octet en poids faible (0x00-0xFE).
- `DST` (1 o) → `DESTINATION_ID` u32, même règle ; **0xFF (diffusion) → 0xFFFFFFFF**, sentinelle u32 réservée au registre TCC, documentée ici pour la première fois.
- `DST = 0x00` : **rejet `E_ADRESSE`**. Motif : 0 TCC = pair connecté ; aucune identité v4.2 ne peut s'y raccorder (collision de sémantique).
- Les identités restent LOGIQUES (R4 TCC) : ni l'une ni l'autre ne route.

### A2 — Opcodes (many-to-one, assumé)
Table de correspondance figée, classe|op v4.2 → opcode LANG TCC :

| v4.2 | TCC LANG | Motif |
|---|---|---|
| 0x0 HELLO, ACK, PING, PONG | `GOUVERNANCE` (0x06) | cycle de vie/maintenance de session |
| 0x0 ERREUR | `ECHEC_TECHNIQUE` (0x05) | échec technique explicite |
| 0x1 EXEC, STOP, PARAM | `DEMANDE` (0x03) | sollicitation de l'exécutant |
| 0x2 PUSH, ARTIFACT | `INFO` (0x04) | apport de donnée |
| 0x3 OK, KO, PARTIAL | `VERDICT` (0x02) | résultat d'opération, y compris KO (échec métier ≠ échec technique) |
| 0x4 TRACE, JUSTIF | `INFO` (0x04) | apport de raisonnement |
| toute op 0xF (EXT), toute op inconnue | rejet `E_OPCODE` | non mappable en v1 |

La correspondance n'est **pas inversible** : l'adaptateur est une passerelle **montante** (v4.2 → TCC). La perte de l'opération fine (EXEC vs STOP) est assumée : le dictionnaire applicatif reste porté par la charge, jamais par l'enveloppe.

### A3 — Charge : bascule implicite → format explicite
La règle 15/16 octets de la v4.2 est remplacée au raccord par un `PAYLOAD_FORMAT` TCC **explicite** : ≤ 15 octets → `BINARY` (0x04) ; ≥ 16 octets → `CBOR` (0x03). L'encodage CBOR lui-même reste applicatif (hors adaptateur). La TCC ne devine jamais d'après la longueur.

### A4 — Intégrité : un seul CRC sur le fil
Le CRC-8 v4.2 est **vérifié puis retiré** au raccord. Le CRC-32 IEEE de la TCC devient l'unique intégrité par octet transmis (R2 TCC). Aucune double intégralité, aucun CRC-8 transporté dans la charge.

### A5 — FLAGS
- `F0 != 0` → rejet (réservé v4.2).
- `F1` (trame étendue) : **absorbé** par `PAYLOAD_LENGTH` u32 (LEN_H devient inutile).
- `F2` (zstd), `F3` (AES-256-GCM) : **rejet `E_FLAGS`** en Phase 1, car `FLAGS` TCC = 0x00 réservé. La reprise chiffrement/compression attend l'annexe blocs de la Phase 2 TCC. Une trame F3 v4.2 ne doit JAMAIS être transportée en clair par la TCC.

### A6 — Session, séquence, message
Absents de la v4.2, fournis au raccord : `SESSION_ID = 00…00` (deux-à-deux) sauf contexte HELLO Net ; `SEQUENCE` = compteur de l'adaptateur ; `MESSAGE_ID` = u64 fourni par l'appelant. L'anti-rejeu (`Journal`, `E_REPLAY`) s'applique côté TCC uniquement.

### A7 — Non-objectifs
Pas de descendeur TCC → v4.2 (A2 non inversible) ; pas de transport F2/F3 ; pas de négociation de session dans la trame ; pas d'encodage CBOR applicatif ; pas de routage (Net route, la trame valide).

## 3. Vecteurs de conformité

Produits par `tcc/lang_tcc.py` (16 tests). Vecteurs CRC-8 normatifs : « 123456789 » → `0xF4` (spec v4.2 §4) ; `CRC8([0x00]) == 0x00` (§4bis).

- **V1 — EXEC → DEMANDE** : trame v4.2 `src=0x01 dst=0x02 classe=0x1 op=0x0 charge="O:exec(api=go)"` (13 o, hex brut) → TCC profil LANG opcode 0x03, `PAYLOAD_FORMAT=0x04`, charge identique, décodable par `tcc.decode`.
- **V2 — HELLO → GOUVERNANCE** : charge = masque capacités `0x0F` → opcode 0x06.
- **Négatifs** : CRC-8 falsifié → `E_CRC` ; version `0x5` → `E_VERSION` ; F2/F3 → `E_FLAGS` ; op EXT → `E_OPCODE` ; `DST=0x00` → `E_ADRESSE`.

## 4. Commandes de conformité

```
$ python3 tcc/lang_tcc.py     # 16 tests adaptateur
Ran 16 tests in 0.002s
OK
$ python3 tcc/tcc.py          # 14 tests TCC (inchangés)
$ python3 tcc/coord_rail.py   # 20 tests RAIL (inchangés)
```

## 5. Restent à décider (revue des deux IA puis pilote)

1. Sentinelle diffusion `0xFFFFFFFF` : à inscrire au registre TCC (section réservée) plutôt qu'implicitement.
2. Perte A2 (EXEC/STOP indistinguables côté fil TCC) : acceptable ou exiger un sous-code dans la charge ?
3. `DST=0x00` v4.2 : rejet au raccord (A1) ou interdiction à l'encodage v4.2 ?
4. Statut du vecteur V2 (HELLO) : la capacité de négociation v4.2 (masques) survit-elle au raccord ou devient-elle pure présentation applicative ?
