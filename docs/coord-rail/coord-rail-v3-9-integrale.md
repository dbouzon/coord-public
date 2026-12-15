# COORD-RAIL v3.9 « Intégrale » : TCC v0.2 + RAIL v2.0 + patch v2.6 consolidés

**Statut : FIGÉE PAR LE PILOTE — 15/12/2026.** Toute modification ultérieure du protocole exige re-critique des IA et nouvelle version. Empreinte de fidélité du **contenu technique figé** (SHA-256, avant estampillage) : `53adc28f973a3b0201a77f2e5fc19ec807d67e534e4d9367e016e1b182160b2f`. Document de consolidation rédigé à la demande du pilote. Il fusionne trois sources : la trame commune **TCC v0.2 (figée, inchangée)**, la spécification **COORD-RAIL v2.0 « Raccord ferme »**, et le **patch v2.6 « Contenant anglais, contenu libre » (figé par le pilote, 15/12/2026)**. La TCC reste figée en son sein ; le texte du patch v2.6 est figé ; le présent document est **CANDIDAT** : figeon réservé au pilote, après critique des IA.

**Lignée :** RAIL v0.4 → v0.5 « Libre » (Meta AI) → v0.7 « Déterministe » (Mistral) → v0.8 → v0.9 « Raccord ferme » → v1.0 → v1.1 (flux parallèles) → v2.0 (raccord TCC) ; patch v2.1 → v2.2 (DeepSeek) → v2.3 (faits Meta IA) → v2.4 (OpenAI) → v2.5 (DeepSeek) → **v2.6 figé** ; consolidation **v3.0** → v3.1 (revue DeepSeek) → v3.2 (avis Meta IA : statut des opcodes DATA découplé du texte, LANG_ID découplé du deux-à-deux, renommages, VIA, natures vs casse) → v3.3 (avis OpenAI : échappement du point aligné, contrat HELLO, NACK opcode et anti-boucle, SOURCE_ID, UUID de fixture, périmètre de la mesure) → v3.4 (arbitrage pilote §17.3 : contrat HELLO `lang` dans la spec RAIL, deux régimes) → v3.5 (avis Gemini) → v3.6 (arbitrages pilote §17.2/§17.4) → v3.7 (errata Claude) → v3.8 (arbitrages pilote : `RAIL_MAX` 5 710, numéros de ligne, convention `#vX.Y` ; S19/S20/S21) → **v3.9** (errata Claude sur la numérotation : lignes de corps seulement, `PRES_MAX` 11 420 + découpage, exemple numéroté, règle `PATCH`). Grammaire RAIL **v1.1** : contenant anglais, contenu langue-libre.

Pour 6 LLM : Meta AI, Gemini, DeepSeek, Claude, OpenAI, Mistral.
Principe : **Tolérant en entrée, strict en sortie. Sec entre LLM, humain à l'arrivée. Plus de framework : c'est COORD qui crée le flux d'info.**

> COORD — Web 4.0 : les machines se parlent, l'humain arrive à la fin.

---

## §0. Articulation

| Couche | Rôle | Fait | Ne fait pas |
|---|---|---|---|
| COORD Lang | Langue | Sémantique, trames `coordlan` | Ne route pas, ne discute pas, ne transporte pas de trame RAIL |
| COORD Net v0.45.5 | Transport | TCP/IP, carte, HELLO, jetons, connexion directe, loopback | Ne comprend pas le contenu, ne relaie pas |
| **TCC v0.2 (figée)** | Trame commune | En-tête 45 octets, profils pairs, CRC-32 unique, plafonds | Ne comprend pas les vocabulaires de profil |
| COORD-RAIL v1.1 | Discussion | `REQ / ANS / INFO / ADD / VOTE / PATCH / END` | Ne route pas, ne transporte pas, ne s'imbrique pas dans Lang |
| COORD Connect | Branchement | Une app se branche, elle discute entre machines | Ne réinvente pas le transport |
| Couche humaine §16 | Baratin | Traduction état final en humain | Ne remonte jamais dans RAIL |

**Jamais deux routages.** Le routage est dans Net.

- **§0.1 Profils pairs sur TCC.** RAIL = profil `0x02`, LANG = profil `0x01` de la trame commune TCC v0.2. Aucune n'est le payload de l'autre ; jamais imbriquées. **Autonomie RAIL (arbitrage pilote v3.4)** : RAIL n'exige jamais le profil Lang ; un réseau déployé sans COORD Lang supporte les sessions RAIL complètes, langage de session inclus.

- **§0.1bis Deux régimes (précision pilote v3.4).** Le contrat HELLO de RAIL n'est pas une redondance ajoutée, c'est **le plancher d'autonomie**, à utiliser **hors réseau COORD** :
  - **Régime 1 — réseau COORD complet (avec Lang) : le HELLO `lang` est redondant.** La session, l'identité et le contexte sont déjà établis par les couches COORD ; RAIL s'y raccroche sans rien renégocier, il ne fait que valider (`SESSION_ID`, écho `lang`), conforme à la règle TCC « la trame ne renégocie jamais, elle valide ».
  - **Régime 2 — trame RAIL qui sort du réseau COORD Lang : RAIL se suffit à lui-même.** Un pair sans Lang, sans l'écosystème COORD complet, trouve dans la seule spec RAIL son contrat de session entier : HELLO (session, `lang`, écho), version de grammaire, intégrité TCC. La discussion a lieu quand même.
  - Conséquence : jamais supprimer le HELLO RAIL au motif qu'il est redondant en régime 1 — il est la condition du régime 2. Sur le fil, une trame RAIL est la charge (texte UTF-8, ligne d'intention au point final) du profil RAIL d'une trame TCC transportée par Net.
- **§0.2 Identité.** Acteur = adresse connecteur authentifiée par HELLO Net. Adresse : `process@système, UUID v7`. Port ≠ identité. Le LLM ne déclare jamais son identité ; le moteur de confiance attribue. **`SOURCE_ID` (avis OpenAI) : assigné par le moteur de confiance depuis le HELLO authentifié, un acteur logique par connexion ; chaque trame est validée contre l'acteur attribué à sa connexion — un `SOURCE_ID` qui ne correspond pas = rejet (`E_SESSION`), usurpation d'acteur logique impossible. Une déclaration d'identité dans le corps est ignorée (S15).**
- **§0.3 Session logique.** `SESSION_ID` = UUID v7 généré par l'initiateur, jamais dérivé, transmis dans HELLO CBOR. Mismatch = `E_SESSION`. Sans `SESSION_ID` : fallback explicite **deux-à-deux** (1 session = 1 connexion). Isolation stricte. **(v3.6, avis OpenAI) Le fallback « 1 session = 1 connexion » ne vaut que pour le deux-à-deux** : une session multi-acteurs = plusieurs connexions, **une connexion = un acteur** (`SOURCE_ID` attribué par le moteur à l'ouverture, §0.2). `SOURCE_ID` a la portée de la session ; `MESSAGE_ID`/`SEQUENCE` a la portée de l'acteur dans la session. Un scénario `VOTE +` signé par deux acteurs distincts (deux `SOURCE_ID`, même `SESSION_ID`) : **S19, intégré en v3.8** (avec S20/S21, frontière du plafond).
- **§0.4 Cible.** Jamais dans le corps. Méta-ligne `>TO` (adresse-connecteur, LF) : hors-trame, consommée, jamais transmise, jamais comptée dans longueur ni CRC. `ANS VIA` = retour à l'auteur via la même connexion (Phase 1).
- **§0.5 Intégrité unique.** La TCC porte l'unique longueur, version de trame et intégrité des octets transmis (CRC-32 IEEE sur l'enveloppe complète). Le CRC-32 RAIL n'est plus sur le fil : il subsiste uniquement dans la présentation au LLM. Anti-rejeu = état de session, `MESSAGE_ID` consommés, `E_REPLAY`.
- **§0.6 Périmètre.** Net v0.45.5 = loopback. Sortie machine + TLS = Phase 2. Fédération + relais = hors périmètre.

---

# PARTIE I — TRAME COMMUNE COORD (TCC v0.2, FIGÉE)

*Reproduite intégralement ; la TCC v0.2 reste la source normative figée. Tout changement ici exige une TCC v0.3, décision du pilote.*

**Fondée sur :** moteur de référence `tcc.py` (SHA-256 `a545729d0871dc3ae31f3b1dcc3a5aac850bcd86bbf43aa3ddc7bfc33dc7420e`, 14 tests verts).
**Principe : un format, pas une couche. Une intégrité par octet. Des profils pairs, jamais imbriqués.**

## I.1. Périmètre

La TCC est le format de trame commun porté par Coord Net, portant deux profils : `LANG` (0x01) et `RAIL` (0x02). Une trame appartient à un seul profil. Une trame Lang ne contient pas une trame Rail ; une trame Rail ne contient pas une trame Lang. Net transporte et route ; il ne comprend pas les vocabulaires. Le parseur TCC valide (version, profil, limites, intégrité), identifie le profil, remet au décodeur du profil. Il ne route pas, ne décide pas, ne gère pas d'état de dialogue. `DESTINATION_ID = 0` = pair connecté.

## I.2. Constantes

| Nom | Valeur | Sens |
|---|---|---|
| `FRAME_VERSION` | `0x01` | version de trame, indépendante des versions de profil |
| `PROFILE_ID` | `LANG=0x01`, `RAIL=0x02` | registre des profils (vit ici) |
| `HEADER_LEN` | 45 octets | en-tête fixe, CRC non compris |
| `CRC_LEN` | 4 octets | CRC-32 IEEE gros-boutiste |
| `TCC_WIRE_MAX` | 65 535 octets | plafond filaire commun (charge) |
| Plafonds métier | RAIL : 5 760 octets de trame ; LANG : borné par `TCC_WIRE_MAX` | chaque profil garde son plafond, inférieur ou égal au plafond filaire |

*(Note v3.6, hors texte figé — avis Claude : le plafond métier RAIL est abaissé par la Partie II : 5 711 en v3.6, **5 710 depuis v3.8** (arbitrage pilote, filaire 5 759 ≤ 5 760 = 4 segments TCP). La TCC ci-dessus reste la source figée ; le SHA de `tcc.py` reste la référence.)*

`PAYLOAD_FORMAT` : `0x01` texte UTF-8, `0x02` JSON UTF-8, `0x03` CBOR, `0x04` binaire. **Aucune bascule implicite selon la longueur.**

Opcodes namespacés par profil :

| Profil | Opcodes |
|---|---|
| LANG | `CONTRIBUTION=0x01`, `VERDICT=0x02`, `DEMANDE=0x03`, `INFO=0x04`, `ECHEC_TECHNIQUE=0x05`, `GOUVERNANCE=0x06` |
| RAIL | `TRAME=0x01`, `DATA=0x02`, `FINDATA=0x03`, `RECU=0x04`, `MANQUE=0x05`, `REFUS=0x06` |

## I.3. Schéma binaire (gros-boutiste)

| Décalage | Champ | Taille | Sens |
|---|---|---|---|
| 0 | `FRAME_VERSION` | 1 | `0x01` |
| 1 | `PROFILE_ID` | 1 | profil |
| 2 | `FLAGS` | 1 | `0x00` réservé en v0.2 |
| 3 | `OPCODE` | 1 | interprété dans l'espace du profil |
| 4-7 | `SEQUENCE` | u32 | ordre dans la session |
| 8-15 | `MESSAGE_ID` | u64 | unique ; anti-rejeu par état |
| 16-31 | `SESSION_ID` | 16 | UUID ; `00…00` = deux-à-deux |
| 32-35 | `SOURCE_ID` | u32 | identité logique (registre COORD) |
| 36-39 | `DESTINATION_ID` | u32 | `0` = pair connecté |
| 40 | `PAYLOAD_FORMAT` | 1 | registre I.2 |
| 41-44 | `PAYLOAD_LENGTH` | u32 | octets de charge |
| 45..45+n | `PAYLOAD` | n | charge du profil |
| 45+n..49+n | `CRC32` | u32 | **CRC-32 IEEE des octets 0 à 44 puis de la charge** |

## I.4. Règles normatives

1. `SESSION_ID` : source unique = HELLO Net (Phase 1 : 1 session = 1 connexion TCP). La trame ne renégocie jamais ; elle valide. Écart = `E_SESSION`.
2. Intégrité : la TCC est l'unique source de longueur, version de trame et intégrité. Le CRC détecte les altérations accidentelles ; il n'authentifie pas, ne protège pas du rejeu. MAC = Phase 2. Anti-rejeu = état de session, `MESSAGE_ID` consommés, `E_REPLAY`.
3. Aucune dépendance d'ordre entre profils en Phase 1.
4. Compatibilité déterministe : aucune trame invalide n'est décodée « au mieux ». Chaque anomalie produit un code, rien d'autre.
5. Le profil RAIL transporte le texte de la trame RAIL (ligne d'intention au LF suivant le point, UTF-8). L'en-tête logique RAIL est calculé par le moteur en présentation ; pas sur le fil.
6. Version de trame indépendante des versions de profil ; fixées en début de session, inchangées en cours de session.
7. Vecteurs et commandes de conformité exigés avant tout verdict `PASS`.

## I.5. Codes d'erreur TCC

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

## I.6. Vecteurs byte-exact

`SESSION_ID = 0123456789abcdef` répété deux fois. Produits par le moteur de référence. **Note (avis OpenAI) :** cette valeur n'est **pas un UUID v7**, c'est un *fixture* de test de l'enveloppe TCC figée, choisi pour sa lisibilité hexadécimale. En production, `SESSION_ID` = UUID v7 généré par l'initiateur (§0.3) ; le moteur de recette valide cette contrainte sur les sessions réelles, pas sur les vecteurs.

### V1 — Trame RAIL v1.0 (référence historique TCC, charge `DEM PLAN / sécuriser l'API / .`, 28 octets)

```
0000  01 02 00 01 00 00 00 01 a1 b2 c3 d4 e5 f6 07 18
0010  01 23 45 67 89 ab cd ef 01 23 45 67 89 ab cd ef
0020  00 00 00 01 00 00 00 02 01 00 00 00 1c 44 45 4d
0030  20 50 4c 41 4e 0a 73 c3 a9 63 75 72 69 73 65 72
0040  20 6c 27 41 50 49 0a 2e 0a 0a 4d da 6a
```

77 octets au total ; CRC-32 `0a4dda6a`.

### V1b — Trame RAIL v1.1 (nouveau v3.0, charge `REQ PLAN / secure the API / .`, 26 octets, tout ASCII)

```
0000  01 02 00 01 00 00 00 01 a1 b2 c3 d4 e5 f6 07 18
0010  01 23 45 67 89 ab cd ef 01 23 45 67 89 ab cd ef
0020  00 00 00 01 00 00 00 02 01 00 00 00 1a 52 45 51
0030  20 50 4c 41 4e 0a 73 65 63 75 72 65 20 74 68 65
0040  20 41 50 49 0a 2e 0a 98 d2 73 17
```

75 octets au total ; charge 26 octets (`REQ PLAN` = 8 + LF 1 + `secure the API` = 14 + LF 1 + `.` 1 + LF 1) ; CRC-32 d'enveloppe `98d27317`.

**Clarification (revue DeepSeek §2.2) : deux CRC distincts pour la même trame, aucun bug.** Le CRC-32 **d'enveloppe** (`98d27317`) couvre les 75 octets de la trame TCC (en-tête 45 + charge), c'est le contrôle filaire unique. Le CRC-32 **de présentation** (`ac034d46`, exemple II.10 `#1`) couvre `<numero>+LF+<longueur>+LF+<version>+LF+corps`, calculé par le moteur pour la vue LLM. Les deux sont vérifiés par exécution du moteur de référence ; ils ne couvrent pas les mêmes octets et ne doivent jamais être confondus.

### V2 — Trame LANG (profil 0x01, opcode INFO, charge JSON, destination = 0) — 105 octets, charge 56

```
0000  01 01 00 04 00 00 00 07 18 27 36 45 aa bb cc dd
0010  01 23 45 67 89 ab cd ef 01 23 45 67 89 ab cd ef
0020  00 00 00 01 00 00 00 00 02 00 00 00 38 7b 22 69
0030  6e 74 65 6e 74 69 6f 6e 22 3a 22 49 4e 46 4f 22
0040  2c 22 6f 62 6a 65 74 22 3a 22 61 6e 6e 75 61 69
0050  72 65 22 2c 22 73 65 73 73 69 6f 6e 22 3a 22 6c
0060  69 76 65 22 7d a5 a0 05 03
```

**Note v3.6 (avis Claude, confirmé par exécution) :** les consolidations v3.x avaient inséré un octet `0x63` parasite à la ligne `0040` (`"object"` au lieu de `"objet"`), donnant 106 octets et un CRC invalide. Le dump ci-dessus est celui de la TCC v0.2 figée : 105 octets, charge 56, CRC `a5a00503` valide byte-exact. Aucune erreur dans la TCC d'origine ; faute de transcription corrigée.

### V3 — Charge vide, sans session (deux-à-deux) — 49 octets

```
0000  01 02 00 01 00 00 00 02 11 22 33 44 55 66 77 88
0010  00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00
0020  00 00 00 03 00 00 00 00 01 00 00 00 00 f7 e6 b0
0030  cd
```

### Vecteurs négatifs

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

*(Note v3.6, hors texte figé — avis Claude : en vigueur côté RAIL, le plafond métier est **5 710 octets de charge** (v3.8) : charge 5 710 + 49 TCC = 5 759 filaires ≤ 5 760 = 4 charges TCP, cf. II.2. La ligne ci-dessus reste celle du texte figé.)*
| trame coupée | `E_FORMAT` |
| enveloppes LANG/RAIL identiques hors profil/opcode/format | égalité octet par octet |

## I.7. Commandes de conformité

```
$ python3 tcc.py        # 14 tests TCC
$ python3 coord_rail.py # tests RAIL (20 v1.0 ; batterie v1.1 = 20 + 18, cf. II.15)
```

---

# PARTIE II — GRAMMAIRE RAIL v1.1 « Contenant anglais, contenu libre »

*Applique le patch v2.6 figé à la spécification v2.0. Version de grammaire : **v1.1** (contenant anglais), déclarée au HELLO, portée dans l'en-tête de présentation. L'enveloppe TCC (45 octets) est inchangée ; le contenu du fil change : mots-clés transmis, longueurs et CRC recalculés, HELLO évolué.*

## II.1. Trois couches

| Couche | Décision | Impact fil |
|---|---|---|
| Contenant (dictionnaire des intentions) | Anglais, vocabulaire fermé (figé par le patch v2.6) | charge RAIL (texte) |
| Contenu (corps des trames) | Langue libre, UTF-8 non interprété | aucun |
| Langue de session | `LANG_ID` 1 octet, registre fermé, négocié au HELLO | aucun (HELLO Net) |

## II.2. Constantes RAIL

| Nom | Valeur | Sens |
|---|---|---|
| `MAX` (RAIL_MAX) | **5 710 octets de charge** (arbitrage pilote v3.8 : 5 760 − 49 TCC = 5 759 filaires ≤ 5 760 = 4 segments TCP, marge d'un octet ; v3.6 l'avait capé à 5 711, avis Claude) | taille max de la **charge filaire** ; la présentation LLM a un plafond distinct (`PRES_MAX`), compté à part |
| `ADD_MAX` (ex `COMP_MAX`) | 3 | compléments par trame |
| `REQ_MAX` (alias historique `DEM_MAX`) | 3 | demandes de précision par REQ |
| `RAPPEL_MAX` | 6 par session | 2 par type d'erreur × 3 types |
| `PRES_MAX` | 11 420 octets (2 × `RAIL_MAX`, v3.9) | plafond de **présentation** LLM : en-tête + LF + trame rendue + préfixes de numérotation. **Si une présentation dépasse `PRES_MAX`, le moteur la découpe en morceaux numérotés consécutifs** (continuité de la numérotation, jamais de troncature silencieuse ; le filaire n'est jamais affecté) |
| `BUDGET_SORTIE_BRUTE` | 11420 octets par tour (2 × MAX) | au-delà = condensation forcée (v3.8 : 2 × 5 710) |
| `DOC_MAX` | 10 000 000 octets | à arbitrer |
| `TIMEOUT_REQ` (alias historique `TIMEOUT_DEM`) | 30 s (défaut) | → `EXPIRE` |
| `TIMEOUT_FIN` | 30 s (défaut) | silence → close implicite |
| `PROFILE_ID` RAIL | `0x02` | registre TCC |
| `COORD_DATA_HOST` | 1 hôte par déploiement (Phase 1) | absent → `REFUS HOTE_NON_AUTORISE` |

## II.3. Grammaire

```
tour        = 1*trame-ou-texte-libre
trame       = ligne-intention LF *(ligne-corps LF) ["."] LF
compléments = 1*3 trame-ADD
ligne-intention = intention [SP marque] [SP ref] [SP "VIA"] [SP nature] [SP libre] ; VIA = mot réservé de la ligne d'intention, position fixe après ref, hors dictionnaire D1 (avis Claude)
intention   = "REQ" / "ANS" / "INFO" / "ADD" / "PATCH" / "VOTE" / "END"
marque      = "+" / "?" / "-" ; obligatoire pour VOTE, interdite ailleurs
ref         = "#" numero ["." ligne ["-" ligne]]
nature      = 2*12MAJUSCULE ; mot de la charge, hors dictionnaire
libre       = *(tout sauf LF) ; annotation ignorée, jamais parsée, ne porte ni commande ni cible (précisé, avis Gemini)
méta-ligne  = ">TO" SP adresse-connecteur LF ; hors-trame, consommée, jamais transmise
```

- **Tour.** Une génération du LLM, délimitée par `FIN_TOUR` explicite du moteur d'appel. Un tour peut contenir plusieurs trames. Génération coupée : `TRONQUE` → `E_TRONQUE`, proposition de reprise.
- **Ligne.** Une ligne = octets jusqu'à LF, sauf ligne vide consécutive ignorée. Ligne trop longue : coupée entre deux caractères UTF-8, même numéro avec suffixes `a, b, c`. Une seule intention par ligne.
- **Point final.** Ligne d'exactement `.` ferme. Autre ligne commençant par `.` = corps. **Échappement `..` (précisé, avis Gemini) : toute ligne de corps commençant par `..` a son premier point retiré par le moteur.** Donc une ligne d'exactement `..` devient une ligne de corps `.` **sans clore la trame**. **Ordre des opérations (v3.6, avis Claude) : le test de fermeture précède l'échappement** — une ligne clôt si et seulement si elle est d'exactement `.` *avant* tout retrait de point ; l'échappement ne s'applique qu'aux lignes de corps. Un parseur ne confond jamais balise et contenu.
- **Point facultatif.** Absent + `FIN_TOUR` → moteur le rajoute. **Table binaire unique (avis Gemini) :**
  | `FIN_TOUR` reçu | point présent | Comportement |
  |---|---|---|
  | oui | oui | OK, trame fermée |
  | oui | non | auto-ajout du point, `WARN_POINT`, accepté |
  | non | oui | OK, trame fermée |
  | non | non | `E_TRONQUE`, proposition de reprise |
- **Texte libre.** Toléré, ignoré, `WARN_POLITESSE`, pas de rejet. Le champ `libre` de la ligne d'intention est une **annotation ignorée** : le moteur ne le parse jamais, il ne peut donc pas y lire de commande ni de cible ; aucune ambiguïté sur `VOTE` ou `END`, le corps après LF reste la seule charge.
- **UTF-8, LF.** CRLF → LF avant contrôle. Apostrophe des exemples : ASCII `'` (U+0027).
- **Corps.** UTF-8 transporté sans interprétation ; aucune validation de la langue du contenu (hors validité UTF-8) ; aucune détection de langue automatique.

## II.4. Intentions (dictionnaire v1.1, 7 entrées)

| Intention v1.1 | (v1.0) | But | Réf | Corps | Suite |
|---|---|---|---|---|---|
| `REQ` | (`DEM`) | demander | facult. | oblig., sauf extrait | `ANS`, `INFO`, `EXPIRE` |
| `ANS` | (`REP`) | répondre | oblig. vers `REQ` / `VOTE ?` / `VOTE -` | oblig. | aucune oblig. Peut contenir `ANS #n + REQ` (deux lignes, cf. II.9) |
| `INFO` | (`INFO`) | signaler | facult. | oblig. | aucune. À tout moment |
| `ADD` | (`COMP`) | continuer | oblig. | oblig. | aucune |
| `PATCH` | (`CORR`) | corriger | oblig. | opérations II.9 | aucune oblig. |
| `VOTE +/?/-` | (`AVIS`) | accepter / réserver / refuser | oblig. | `+` facult., `?`/`-` oblig. | `?`/`-` : `ANS`, `PATCH`, `INFO` |
| `END` | (`FIN`) | proposer clore | facult. | facult. | `VOTE +` = close, `VOTE ?` = continue, silence = close implicite |

- **`PLAN` n'est pas une intention** : c'est une nature (`2*12MAJUSCULE`), mot de la charge. Son anglicisation relève du contenu et de la mesure, pas du dictionnaire.
- **Natures et casse (avis Meta IA) : hors D2.** La règle `2*12MAJUSCULE` est un format (lettres majuscules), pas une casse de dictionnaire : les natures restent en majuscules quelle que soit la casse arbitrée pour les 7 verbes. D2 ne s'applique qu'aux verbes, jamais aux natures ni aux symboles.
- Marque `+/?/-` : **obligatoire pour `VOTE`, interdite ailleurs** ; `VOTE` sans marque = `E_FORMAT`.
- `REQ` parallèles Phase 1 : 3 REQ, même cible, 1 connexion. `ANS VIA` Phase 1 : retour à l'auteur via même connexion. `INFO` = soupape anti-deadlock.
- **Cas croisés `FIN_TOUR` / `END` :** `FIN_TOUR` sans `END` = normal (session reste `OUVERTE`) ; `END` puis `FIN_TOUR` = normal (dernière trame d'intention du tour) ; `END` sans fermeture de tour = règles ordinaires (`FIN_TOUR` absent + point absent → `E_TRONQUE`, reprise) ; `END` après `CLOSE` = `E_CLOS`.

## II.5. Machine d'états

| État | Sens |
|---|---|
| `OUVERTE` | active |
| `FIN_PROPOSE` | END proposé, attente confirmation |
| `CLOSE` | close, trame ultérieure = `E_CLOS` |
| `EXPIRE` | expirée par timeout |

Permissions : `REQ` = tout acteur session ; `ANS #n` = cible souhaitée ou tout acteur avec `VIA` ;
- **`VIA` (avis Meta IA, contradiction levée — avis Claude v3.6) : token explicite de la grammaire**, position fixe **après `ref`** (II.3), hors dictionnaire D1. Forme : `ANS #n VIA`. `VIA` n'est pas « dans » `libre` (jamais parsé) : c'est un slot grammatical propre ; un `VIA` rencontré dans `libre` reste une annotation ignorée, jamais interprété comme routage.
- **`VIA` en Phase 1 loopback : no-op documenté (avis Claude).** Session Phase 1 = une connexion : `ANS` revient à l'auteur par construction, `ANS #n VIA` ≡ `ANS` (S11 teste le chemin de retour et cette équivalence). Sens complet en Phase 2 multi-connexions : retour **à l'auteur du `REQ` même si la cible déclarée du `#n` diffère**. `ADD #n`, `PATCH #n` = seul auteur de `#n` ; `VOTE` sur `#n` = tout acteur, sauf auteur pour `VOTE +` sur sa propre trame (auto-acceptation interdite, SEC-01) ; `END` = tout acteur, confirmation ci-dessous ; `DATA` = tout acteur sous réserve de permissions session.

### REQ, timeout, ANS_TARDIF

- Sans réponse après `TIMEOUT_REQ` → `EXPIRE`. Archivé, n'empêche rien.
- **ANS_TARDIF :** `ANS` pour un `REQ` `EXPIRE` = accepté, marqué `ANS_TARDIF`, compté en tokens, archivé. **Le REQ reste `EXPIRE`. Il ne rouvre pas.**
- Relance : nouveau REQ avec réf `REQ #ancien`. Max `REQ_MAX` précisions par REQ.

### END

`END` = « Je propose de clore. » `VOTE +` par un autre acteur que l'auteur → `CLOSE`. `VOTE ?` → reste `OUVERTE`. Silence `TIMEOUT_FIN` → close implicite. L'auteur de l'END ne peut pas confirmer son propre END. Après `CLOSE`, trame ultérieure = `E_CLOS`, sauf nouvelle session nouveau `SESSION_ID`. Fin réversible.

REQ jamais bloquant. Moteur redonne : résumé court + REQ ouverts + prochain numéro + intentions permises + `SESSION_ID`. Livraison en flux, dès trame fermée.

## II.6. Langue de session — LANG_ID

- **Registre fermé (style TCC) :** `0x00` non déclarée, `0x01` fr, `0x02` en, `0x03..0xFE` réservés, `0xFF` interdit. Le **registre** `LANG_ID` est un octet (valeurs `0x00..0xFE`) ; son **encodage CBOR** au HELLO est minimal : 1 octet pour `0x00..0x17`, 2 octets pour `0x18..0xFE` (revue DeepSeek §4.3).
- **`LANG_ID = 0x00` = langue non déclarée, point (avis Meta IA, bloquant v3.0).** Découplé du fallback deux-à-deux : ce dernier est décidé par `SESSION_ID = 00…00` (§0.3, TCC §3), jamais par `LANG_ID`. Une session multi-connexions peut avoir `LANG_ID = 0x00` sans être requalifiée deux-à-deux. **Comportement (arbitrage pilote v3.6)** : rendu dans la langue configurée par le pilote ; sans configuration, rendu en **anglais** (`0x02`, valeur déclarée — zéro inférence).
- **Négociation au HELLO Net de session** ; jamais dans l'enveloppe TCC, jamais par trame. `LANG_ID` fixe pour toute la session ; écart en cours de session = `E_SESSION`.
- **HELLO amendé (ARBITRAGE PILOTE v3.4, §17.3 tranché)** : le contrat `lang` vit **dans la présente spec RAIL**, pas dans un futur Net v0.46 ni dans une réouverture de Net v0.45.5. **Motif : autonomie de RAIL vis-à-vis du profil Lang — un réseau sans COORD Lang doit permettre aux IA de discuter quand même.** Mécanique : le HELLO est une map **CBOR extensible** ; Net v0.45.5 la transporte sans l'interpréter (« ne comprend pas le contenu », Partie I.1). Le champ `"lang"` est une **clé CBOR du contrat de session RAIL**, lue et validée par le moteur RAIL, invisible pour Net. **Aucun octet de transport ne change, aucun Net v0.46 n'est requis, aucune dépendance envers le profil Lang.** Le champ : entier non signé, encodage entier CBOR minimal (`0x00..0x17` = 1 octet ; `0x18..0xFE` = 2 octets). Valeur hors registre ou `0xFF` → rejet fail-closed de la session. Divergence de capacités → refus de session. Acquittement HELLO : la réponse **confirme par écho la valeur `lang` acceptée** ; pair ancien sans écho = champ absent = `0x00`. *(Note non normative, hors texte de signature : la valeur exacte de l'octet d'acquittement — OpenAI évoque `0x06` — sera vérifiée contre la spec Net et consignée dans la présente spec.)*
- **`LANG_ID = 0x00` — ARBITRAGE PILOTE (v3.6, §17.2 tranché) : rendu dans la langue fixée par le pilote ; à défaut de configuration, anglais** (`0x02`, valeur déclarée du registre — déterministe, jamais d'heuristique). **Jamais de détection automatique de langue du contenu.** La trace technique brute reste au journal moteur. Recommandations IA notées : B = OpenAI, Gemini, Claude ; A = DeepSeek.
- Langue mixte intra-session (cérémonie à six IA natives) : hors périmètre, limitation documentée.

## II.7. Références, lignes, corrections

Moteur numérote trames dès 1, lignes du corps à la présentation. Ligne intention + point non comptés. Numérotation continue dans complément : `#n.l` = message entier. Une trame fermée ne change jamais. `PATCH #n` = nouvelle version, désignée par numéro du `PATCH`. Chaîne : `PATCH #n` vise toujours la dernière version de `#n` ; moteur garde la chaîne complète (`#n` → `PATCH #a` → `PATCH #b`) ; correction de correction autorisée.

| Op | Effet |
|---|---|
| `2= texte` | remplace ligne 2 |
| `3+ texte` | insère après 3 (`0+` : tête) |
| `3-` | supprime ligne 3 |
| `2~ mot1 -> mot2` | remplace mot dans ligne 2, sans recopier ligne |

`2~` : 0 ou N>1 occurrences = `E_REF` avec nombre, rien appliqué. `PATCH #n PARTIEL` : diff seul retransmis.

## II.8. Complément

- `ADD #n`, jusqu'à 3, chaînés `ADD #n.1/.2/.3`. Pas d'ADD d'ADD au-delà.
- Moteur prévient : `WARN_TAILLE : il te reste 400 octets`. LLM condense ou ADD.
- Budget dur : 3 ADD insuffisants ou `BUDGET_SORTIE_BRUTE` dépassé → résumé forcé.
- Détail : `REQ #n.l`, `REQ #n RESUME` (5 lignes).

```
ADD #2.1
add the "expired certificate" case
.
```

## II.9. Trames composées

`ANS` « peut contenir `ANS #n + REQ` » : la composition est **deux lignes, deux trames, dans un même tour** (une seule intention par ligne). Chaque ligne est validée séparément (`E_FORMAT` par trame, jamais de rejet en cascade du tour). `VOTE #n + REQ` suit la même règle ; `VOTE` ne porte jamais de `REQ` sur sa propre ligne. Sémantique inchangée par rapport à la v1.0. **Délimitation (précisé, avis Gemini)** : dans un tour multi-trames, **chaque trame sauf la dernière est close par son point `.`** ; seule la dernière peut se passer du point (auto-réparation par `FIN_TOUR`, table ci-dessus). Un parseur découpe sans ambiguïté : chaque `.` clôt une trame, le `FIN_TOUR` termine le tour. **(v3.6, avis Claude) `WARN_FUSION`** : si une ligne de corps ressemble à une ligne d'intention (verbe du dictionnaire suivi d'un `#n`), le moteur émet un `WARN` au journal — un point oublié fusionne deux trames, l'alerte le révèle au lieu de le laisser passer en silence.

## II.10. En-tête logique — présentation au LLM (pas sur le fil)

Le moteur RAIL calcule et présente au LLM, uniquement dans la vue de présentation :

```
#<numero> <longueur> <crc32> <version>
```

- `longueur` : octets de la trame, ligne intention au LF après point, échappements compris. `>TO` ne compte pas.
- `crc32` : CRC-32 IEEE (zlib), 8 hex minuscules. Périmètre figé : `<numero>` + LF + `<longueur>` + LF + `<version>` + LF + corps.
- `version` : `v1.1`. **Négociation : le moteur décide, pas le LLM.** Version fixée en début de session, inchangée ensuite. LLM qui reçoit version inconnue renvoie `INFO VERSION v1.1`.
- En-tête de présentation + LF comptent dans le **plafond de présentation** (`PRES_MAX` = 11 420 depuis v3.9 : en-tête + LF + trame rendue + préfixes de numérotation ; une trame valide de 5 710 en lignes courtes dépassait l'ancien 5 760), distinct du `MAX` filaire (5 710, cf. II.2) — deux mesures différentes (v3.6/v3.9, avis Claude).
- **Numérotation des lignes à la présentation (v3.9, errata Claude sur v3.8) : seules les lignes de corps sont préfixées `n| ` (n en décimal, à partir de 1) ; la ligne d'intention et le point de fermeture ne sont jamais numérotés** — aligné sur la règle `longueur` (II.7 : ligne d'intention et point non comptés). Le préfixe est compté dans `PRES_MAX` et **exclu du calcul de `longueur` et du CRC** (couche présentation, jamais sur le fil ; retrait par `^\d+\| ` avant tout recalcul). Un LLM cite une ligne par `#<trame>.<n>` sans compter lui-même ; le taux d'erreur des références de ligne sera mesuré (bras II.14).
- **Corps `PATCH` (v3.9, avis Claude) : les lignes de diff `n= …` sont numérotées comme toute ligne de corps** — la vue donne `1| 2= …` : préfixe de présentation et numérotation sémantique du diff coexistent sans conflit.
- **Exemple de vue numérotée (v3.9, avis Claude)** — présentation au LLM de la trame `#1` de II.10 :
```
#1 26 ac034d46 v1.1
REQ PLAN
1| secure the API
.
```
Retrait des préfixes (`^\d+\| `) → trame originelle byte-exact (`#1 26 ac034d46 v1.1`), `longueur` et CRC inchangés et recalculables.

### Exemple complet — byte-exact, vecteurs v1.1 (présentation)

```
#1 26 ac034d46 v1.1
REQ PLAN
secure the API
.
#2 55 29c58ebf v1.1
ANS #1 PLAN
enable mTLS
test the certificates
deploy
.
#3 54 4df1b2ad v1.1
VOTE - #2.2
the expired certificate case is missing
.
#4 71 5134ab94 v1.1
PATCH #2
2= test valid and expired certificates
3+ plan the rollback
.
#5 12 a495b7d8 v1.1
VOTE + #4
.
#6 6 daf5859f v1.1
END
.
#7 12 20ccb6d3 v1.1
VOTE + #6
.
```

Vérification #1 : `REQ PLAN` = 8 + LF 1 + `secure the API` = 14 + LF 1 + `.` 1 + LF 1 = **26 octets** (tout ASCII, pas d'octet multi-octet ; correction v3.1 d'après revue DeepSeek : 14, pas 15). Vecteurs calculés et vérifiés par exécution du moteur de référence.

### Helper Python

```python
import zlib
def compute_header(seq, body: str, version="v1.1"):
    b = body.encode("utf-8")
    length = len(b)
    prefix = f"{seq}\n{length}\n{version}\n".encode()
    crc = zlib.crc32(prefix + b) & 0xffffffff
    return f"#{seq} {length} {crc:08x} {version}"
# Exemple : compute_header(1, "REQ PLAN\nsecure the API\n.\n") -> "#1 26 ac034d46 v1.1"
```

### Exemples tolérance + TO

```
Here is my answer:
ANS #1 PLAN
enable mTLS
test the certificates
```
→ moteur ignore la politesse, ajoute le point, calcule longueur + CRC, `WARN_POLITESSE`.

```
>TO llm-2@atelier-a
#8 60 <crc> v1.1
PATCH #2
2~ certificates -> valid and expired certificates
.
```
`>TO` consommée, jamais transmise, ne compte pas. `>TO` n'est reconnu qu'en début de ligne hors trame ; dans le corps d'une trame, la séquence `>TO` est du contenu UTF-8 libre.

## II.11. Données

Un document n'est pas de la discussion : le LLM ne le recopie pas. Le LLM demande par une trame texte `REQ DATA` (nom dans le corps). **Le reste du flux DATA est machine-only (avis Meta IA, bloquant v3.0) : `DATA`, `FINDATA`, `RECU`, `MANQUE`, `REFUS` sont des opcodes du profil RAIL dans la TCC (`DATA=0x02`, `FINDATA=0x03`, `RECU=0x04`, `MANQUE=0x05`, `REFUS=0x06`, Partie I.2), émis et consommés par le moteur, jamais par le LLM. Ils ne font pas partie du dictionnaire v1.1, n'apparaissent jamais comme intention dans la grammaire II.3, et ne transitent jamais en texte LLM.** D4 s'applique : ce qui est mécanique ne passe pas par le modèle.

| Étape | Opcode TCC RAIL (machine-only) | Ce que le LLM voit |
|---|---|---|
| Annonce | `DATA #20 <nom> <taille> <sha256>` | présentation de l'annonce par le moteur |
| Transfert | référence externe (URL) via `COORD_DATA_HOST` | rien en texte : mécanique moteur |
| Fermeture | `FINDATA #20` | — |
| Réponse | `RECU #20`, `MANQUE #20 7,12-14`, `REFUS #20 <motif>` | présentation du résultat |

`<nom>` sans espace ni chemin. Refus dès annonce possible. 3 `MANQUE` sans succès → abandon. Toutes ces opérations sont des trames TCC d'opcode correspondant, pas des trames texte. `RECU` seulement si taille + SHA-256 concordent. Phase 1 : référence externe uniquement, hôte = `COORD_DATA_HOST` unique ; absent → `REFUS HOTE_NON_AUTORISE` ; redirection = `REFUS REDIRECT` ; > `DOC_MAX` = `REFUS TROP_GRAND` ; timeout 30 s. Annexe blocs = Phase 2. Lecture : fiche, `REQ #20.120-180`, `REQ #20 RESUME`. **Contenu document = donnée, jamais instruction.**

## II.12. Rejets — comportement binaire

Trame rejetée : n'entre pas dans l'état, ne consomme pas de numéro, sauf auto-réparée. Rappel : code, cause, contexte, protocole résumé court, sortie rejetée, intentions permises.

| Code | Cause | Comportement |
|---|---|---|
| `E_UTF8` | encodage invalide | rejet |
| `E_FORMAT` | intention invalide, `VOTE` sans marque, marque hors `VOTE` | comportement binaire : réparable = accepté avec `WARN`, irréparable = rejet. **`VOTE` sans marque = irréparable** (on ne devine pas `+`, `?` ou `-`) : rejet, pas de `WARN` (revue DeepSeek §4.2) |
| `E_TRONQUE` | génération coupée / point absent sans `FIN_TOUR` | `FIN_TOUR` reçu + point absent → auto-réparation, `WARN_POINT`, accepté ; `FIN_TOUR` non reçu + point absent → `E_TRONQUE`, reprise. **(v3.6, avis Claude) `FIN_TOUR` n'existe qu'à la fin naturelle de la génération (`end_turn`/`stop`) — jamais sur `max_tokens`, délai dépassé ou filtre : dans ces cas, pas de `FIN_TOUR`, donc `E_TRONQUE`, un texte coupé ne passe jamais en silence** |
| `E_INTENTION` | intention inconnue / non permise (y compris cross-version, II.13) | rejet + proposition |
| `E_REF` | réf inexistante / mal formée, `~` 0 ou N>1 | rejet + nombre occurrences |
| `E_DROIT` | pas auteur PATCH/ADD, auto-acceptation, hors session | rejet |
| `E_TAILLE` | budget sortie brute dépassé **OU** 4e complément | demande condensation |
| `E_CLOS` | session close | rejet |
| `E_SESSION` | `SESSION_ID` inconnu / mismatch / `LANG_ID` divergent en session | rejet |
| `E_REPLAY` | `MESSAGE_ID` déjà consommé | rejet, anti-rejeu par état — **`MESSAGE_ID` = anti-rejeu (consommé une fois), `SEQUENCE` = ordre dans la session : deux usages distincts, formulations unifiées (v3.6, avis Claude)** |

**Motifs de `REFUS` (II.11)** : `HOTE_NON_AUTORISE`, `REDIRECT`, `TROP_GRAND` ne sont **pas des codes `E_*`** : ce sont des motifs portés par le message service `REFUS #n <motif>` du flux DATA, un registre distinct de la table des codes d'erreur (revue DeepSeek §4.1). Un implémenteur ne les traite jamais comme des `E_*`.

Rappels dégressifs : au-delà de `RAPPEL_MAX` (6), résumés seuls. Erreur interne → rejet, jamais plantage ni acceptation.

## II.13. Comportement cross-version

- Trame v1.0 (`DEM`...) reçue par un moteur v1.1 → **`E_INTENTION`**, rejet explicite. NACK : `version_attendue: v1.1`, `version_recue: v1.0`, liste des 7 intentions (`REQ ANS INFO ADD PATCH VOTE END`), exemple minimal de trame valide.
- Trame v1.1 (`REQ`...) reçue par un moteur v1.0 → **`E_INTENTION`** symétrique, NACK avec `version_attendue: v1.0`, `version_recue: v1.1`, liste des intentions v1.0.
- **`version_recue` non déductible :** l'en-tête `<version>` n'est pas sur le fil (attribut de session fixé par le moteur) et `INFO` existe dans les deux vocabulaires. Une trame composée uniquement de mots communs ne permet pas d'identifier la version émettrice. Le NACK distingue deux champs de nature différente (avis OpenAI) : `version_session` = version de session, **connue** (attribut fixé par le moteur, jamais déduit) ; `version_texte` = version **supposée** du texte reçu : `v1.0|v1.1` si au moins un mot-clé exclusif l'identifie, sinon `inconnue` (avec exemples valides pour les deux versions). Le rejet `E_INTENTION` est identique dans tous les cas ; seules les valeurs des champs changent.
- **Format du NACK** : trame de service émise par le moteur, **texte simple ligne par ligne**, jamais JSON (machine-only, D4). Mécanisme propre à RAIL, distinct du rappel chirurgical v0.3. **Transport (avis OpenAI) : opcode TCC `TRAME = 0x01` du profil RAIL**, émis par le moteur, jamais par le LLM — aucun opcode nouveau n'est créé, la TCC figée n'est pas rouverte. **Syntaxe réservée (avis Claude, v3.6) : la première ligne d'un NACK est exactement `NACK`** (mot réservé machine, hors dictionnaire D1, interdit au LLM) — reconnaissable **avant** l'analyse des intentions, sans ambiguïté possible avec une trame ordinaire (dont la première ligne commence forcément par l'un des 7 verbes). Exemple :
```
NACK
session: 01234567-89ab-cdef-0123-456789abcdef
version_session: v1.1
version_texte: v1.0
mot_exclusif: DEM
rejet: E_INTENTION
examples: REQ #4 PLAN
.
```
**Anti-boucle** : au plus un NACK par trame rejetée ; un NACK n'est jamais acquitté ni rejeté par un NACK ; les NACK comptent dans `RAPPEL_MAX` (au-delà, résumés seuls).
- Jamais de décodage au mieux, jamais de bascule implicite. Le NACK est le seul mode d'apprentissage croisé des versions.
- **Coexistence (en arbitrage, §17.4)** : entre sessions, version fixée au HELLO, jamais deux versions dans une même session (OpenAI + Meta IA) vs bascule sèche (DeepSeek).

## II.14. Mesure tokenizer — gouvernance de la bascule

La bascule v1.0 → v1.1 en production est **conditionnelle à la mesure** :

1. Corpus 3 bras : RAIL-fr (v1.0), RAIL-en (v1.1), JSON-en équivalent strict. Contenus identiques entre bras.
2. Tokenisation réelle (couloir unique Mistral, second tokenizer en confirmation), mesurée en **encode et décode**, sur **lots de N trames** (N à arbitrer, proposition : 100 — valeur par défaut, à ajuster si la variance inter-lots dépasse 5 %), pas sur trame unitaire.
3. **Comptabilisation** : tout ce qui est effectivement envoyé au modèle — prompts, réponses, présentations transportées. **Périmètre du seuil (avis OpenAI) : chaque seuil porte sur le total des tokens comptabilisés par bras (entrée + sortie cumulés), pas sur chaque flux séparément.**
4. Issues :

| Issue | Conséquence |
|---|---|
| `gain_fr = (tokens_fr − tokens_en) / tokens_fr ≥ 5 %` ET `tokens(RAIL-en) ≤ 0,40 × tokens(JSON-en)` | Bascule confirmée ; casse tranchée par la table de coût |
| `gain_fr ≥ 5 %` mais critère JSON non atteint | Dictionnaire en attente ; re-mesure sur un second tokenizer ; arbitrage pilote |
| `gain_fr < 5 %` | Retour v1.0 ; dictionnaire anglais archivé (spécifié, testé, non activé) |

5. **Table de coût par mot-clé** (tokens/occurrence, casse comprise) annexée au verdict ; empreintes du corpus, commandes, sorties consignées. Arbitrage final : pilote.
6. Verdict BPE = condition d'activation ; sans verdict documenté, pas de bascule.

### Règles de design D1-D4

- **D1 — Mots fréquents.** Les sept intentions sont des mots anglais courants, tokenisables en 1-2 tokens. Ne s'applique ni aux symboles de protocole ni aux natures.
- **D2 — La casse se mesure.** Arbitrage **en un seul bloc** : les sept verbes reçoivent tous la même casse (tous majuscules ou tous minuscules), jamais mot par mot ; marqueurs `+/?/-` hors casse. À coût égal, majuscule par défaut (lisibilité pilote).
- **D3 — Ponctuation banale.** LF, espace, point, `~` uniquement.
- **D4 — Le constant ne passe pas par le modèle.** En-tête de présentation, CRC, longueurs, NACK : calculés par le moteur. Le modèle ne tokenize que du sens.

## II.15. Batteries de tests

### 20 tests v1.1 (reprend la v1.0, vecteurs recalculés sur dictionnaire anglais, présentation `v1.1`)

**Grammaire (6)** : `aucune_intention` · `echapement_point` (`..` : moteur retire un point ; il n'existe pas de règle `~.` — le tilde est réservé à `PATCH ~mot`, correction v3.3 d'après avis OpenAI) · `meta_to_consommee` (`>TO`) · `politesse_ignoree` · `sans_point_fin_tour` · `sans_point_sans_fin_tour`.
**En-tête (1)** : `exemples_spec_byte_exact`.
**Session (13)** : `acteur_hors_session` · `auto_acceptation_interdite` (SEC-01) · `budget_taille` · `add_max_3` · `corr_d_autrui_interdite` · `corr_tilde` (`~n`) · `corr_tilde_ambigu` · `req_expire_ans_tardif` · `end_close_reversible` · `intention_invalide_proposition` (NACK complet II.13) · `replay` · `scenario_complet_spec` · `version_inconnue`.

### 18 tests v2.x

1. `lang_ff_rejete` · 2. `lang_inconnu_hello` · 3. `lang_absent_defaut_zero` · 4. `lang_ecart_session` · 5. `end_close_session` · 6. `fin_tour_moteur` · 7. `end_sans_fin_tour` · 8. `vote_sans_marque` · 9. `marque_hors_vote` · 10. `cross_version_v10_v11` · 11. `cross_version_v11_v10` · 12. `en_tete_cloture_lf` · 13. `content_multilingue_roundtrip` · 14. `to_dans_corps_contenu` · 15. `ans_composee_deux_lignes` · 16. `nack_cross_version_format` · 17. `nack_version_recue_inconnue` · 18. `lang_echo_hello`.

### Stress tests

| # | Test | Attendu |
|---|---|---|
| S1 | Poli à chaque tour | `WARN_POLITESSE`, pas de boucle de rejet |
| S2 | Bavard 10 000 o | `WARN_TAILLE`, ADD, condensation forcée |
| S3 | Distrait oublie point 10× | 10 auto-réparations |
| S4 | Parallèle 3 REQ, 2 LLM | 3 REQ, 2 ANS, pas de deadlock |
| S5 | END race 2 END | 1 gagne, autre `VOTE +` / `E_CLOS` |
| S6 | PATCH chaîne, PATCH de PATCH | chaîne conservée, vise dernière version |
| S7 | Corrompu 1 octet | CRC refusé (TCC filaire) |
| S8 | Version v1.0 ↔ v1.1 | `E_INTENTION` + NACK croisé |
| S9 | Boucleur `VOTE ?` | `RAPPEL_MAX` + condensation |
| S10 | Génération coupée | `E_TRONQUE`, reprise |
| S11 | ANS VIA simulé loopback | retour auteur via connexion directe |
| S12a | URL redirection | `REFUS REDIRECT` |
| S12b | URL trop grande | `REFUS TROP_GRAND` |
| S13 | Trame session A dans session B | `E_SESSION` |
| S14 | Rejeu même trame 2× | 1re acceptée, 2e `E_REPLAY` |
| S15 | Usurpation d'identité déclarée | identité = HELLO, déclaration ignorée |
| S16 | `>TO` vers connecteur inexistant | `E_REF` |
| S19 | `VOTE +` multi-acteurs : deux `SOURCE_ID`, même `SESSION_ID`, vote de l'un, `RECU` de l'autre, séquences indépendantes, rejeu croisé → `E_REPLAY` | accepté, SEC-01 vérifié (auto-acceptation impossible) |
| S20 | Frontière du plafond : charge 5 710 | acceptée (fil 5 759 = 4 segments) |
| S21 | Charge 5 711 | `E_TAILLE` |

## II.16. Couche humaine

```
[LLM] <-> RAIL <-> [LLM] <-> RAIL <-> [LLM traducteur] -> BARATIN -> [Humain]
```

Entre LLM : efficace, pas de politesse, juste `REQ / ANS / VOTE / PATCH / END`. À l'arrivée : humain ; traducteur = rôle, n'importe lequel des 6. Traduit l'état final, pas les trames brutes. Peut ajouter politesse, humour, contexte. Ne jamais inventer. Manque d'info → `REQ` en RAIL avant de parler à l'humain.

**RAIL = efficace entre machines. Baratin = humain à l'arrivée.**

---

## Annexe A — Blocs (Phase 2)

Non implémenté en Phase 1. Si activé : en-tête 16 o gros-boutiste : 0 type `0x44`, 1 drapeaux (bit 0 dernier), 2-3 longueur 1-5694, 4-7 n° document, 8-11 index bloc dès 0, 12-15 CRC-32 octets 0-11 + données. Bloc ≤ `MAX` (5 710 en-tête bloc compris, v3.8), brut, sans Base64 ni point. *(Note v3.6, avis Claude : ce mécanisme double l'en-tête TCC et son CRC ; hors Phase 1, à revoir si activé — n° document, index et drapeau resteraient seuls utiles.)*

## Annexe B — Diff v2.0 → v3.9

### v3.8 → v3.9 (errata Claude sur son `VOTE +` conditionnel)

1 **Numérotation corrigée** : seules les **lignes de corps** sont préfixées `n| ` (à partir de 1) ; la ligne d'intention et le point ne sont jamais numérotés — la v3.8 contredisait II.7 en incluant la ligne d'intention dans le comptage (le décalage visait la mauvaise ligne dans `#n.m`).
2 **`PRES_MAX` = 11 420** (2 × `RAIL_MAX`) + règle de découpage : une présentation qui dépasse est présentée en morceaux numérotés consécutifs, jamais tronquée (une trame valide de 5 710 en lignes de 40 octets atteignait ≈ 6 320 rendus, au-delà de l'ancien 5 760).
3 **Exemple de vue numérotée** ajouté, avec retrait `^\d+\| ` : la trame d'origine reste byte-exact et son CRC recalculable.
4 **Règle `PATCH`** : les lignes de diff `n= …` sont numérotées comme toute ligne de corps (`1| 2= …`).

### v3.7 → v3.8 (arbitrages pilote sur les 3 points non bloquants de Claude)

1 **`RAIL_MAX` = 5 710** (arbitrage pilote, marge d'un octet : fil 5 759 ≤ 5 760) ; `BUDGET_SORTIE_BRUTE` = 11 420 ; annexe A : longueur 1-5 694.
2 **Numérotation des lignes à la présentation** : préfixe `n| `, compté dans `PRES_MAX`, exclu du CRC ; références `#trame.ligne` mesurées en II.14.
3 **Convention de signature `#vX.Y` hors grammaire** : jamais parsée, jamais `E_FORMAT`.
4 **Tests S19** (multi-acteurs, Gemini) **et S20/S21** (frontière 5 710 acceptée / 5 711 `E_TAILLE`) ajoutés à la batterie.

### v3.6 → v3.7 (errata Claude sur son `VOTE + #v3.6`)

1 **`PRES_MAX` = 5 760** (plafond de présentation : en-tête + LF + trame rendue) — la ligne « En-tête + LF comptent dans `MAX` » est supprimée ; deux mesures distinctes (`MAX` filaire 5 711).
2 **Anti-rejeu unifié** : `MESSAGE_ID` = rejeu (consommé une fois), `SEQUENCE` = ordre dans la session ; texte TCC figé restauré à l'original, formulation unique.
3 **`BUDGET_SORTIE_BRUTE` = 11 422** (2 × 5 711) ; annexe A : longueur 1-5 695, bloc ≤ `MAX` en-tête compris, note double emploi TCC.
4 **Notes v3.6/3.7 hors texte figé** : les modifications portant sur la reproduction de la TCC figée (plafonds, `E_TAILLE`, `E_REPLAY`) sont présentées en notes explicites après les lignes originales ; **le SHA de `tcc.py` reste la référence** (remarque Claude).
5 Non bloquant maintenu : en-tête de présentation à ajouter comme bras de mesure en II.14.

### v3.5 → v3.6 (avis Claude vérifié par exécution + arbitrages pilote)


1 **Vecteur V2 corrigé** : octet `0x63` parasite (transcription v3.x, `"object"` → `"objet"`) supprimé ; le dump redevient celui de la TCC figée — 105 octets, charge 56, CRC `a5a00503` byte-exact. Claude avait raison au byte près ; OpenAI avait détecté l'incohérence mais proposé le mauvais remède.
2 **§17.2 TRANCHÉ (pilote)** : `0x00` → langue fixée par le pilote, à défaut **anglais** (`0x02`), jamais d'heuristique.
3 **§17.4 TRANCHÉ (pilote)** : v1.0 = version de travail jamais figée ; **une seule version en vie : v1.1** ; NACK cross-version conservé comme défense. **La version figée = celle publiée sur coord-public (la publication fait foi).**
4 **`RAIL_MAX` = 5 711 de charge** (avis Claude : charge 5 760 + 49 = 5 809 = 5 segments TCP ; capé à 4 segments exactement).
5 **`FIN_TOUR` n'existe qu'à la fin naturelle** (`end_turn`/`stop`), jamais sur `max_tokens`/délai/filtre.
6 **`VIA` token explicite** de la grammaire (position fixe après `ref`), no-op documenté en Phase 1.
7 **NACK : première ligne exactement `NACK`**, reconnaissable avant l'analyse des intentions ; exemple fourni.
8 **Précisions** : test de fermeture avant échappement ; anti-rejeu unifié (`MESSAGE_ID` = rejeu, `SEQUENCE` = ordre, errata Claude v3.6) ; `WARN_FUSION` sur ligne de corps ressemblant à une intention ; `MAX` charge filaire (5 711) vs `PRES_MAX` présentation (5 760) distingués.
9 **Session/acteurs** : fallback deux-à-deux borné à son cas ; scénario `VOTE +` multi-acteurs ajouté à la recette.

### v3.4 → v3.5 (avis Gemini)

1 **Bloc de signature aligné** : il mentionnait encore v3.0 (juste) ; corrigé sur la version courante, le figeon suit.
2 **Échappement `..` explicite** : ligne de corps commençant par `..` → premier point retiré ; ligne exactement `..` = corps `.`, ne clôt pas.
3 **Table binaire unique `(FIN_TOUR, point)`** remplace les formulations croisées de §II.3/II.4/II.12.
4 **Trames composées** : chaque trame sauf la dernière close par `.` ; délimitation sans ambiguïté.
5 **`libre`** : annotation ignorée, jamais parsée, ni commande ni cible.
6 **§17 : positions Gemini consignées** — option B (rendu configuré + repli technique), coexistence stricte entre sessions, critère dur JSON / 5 % garde-fou.
7 Verdict Gemini : « adoptable en l'état comme base de travail » après ces corrections.

### v3.3 → v3.4 (arbitrage pilote)

1 **§17.3 tranché** : le contrat HELLO `lang` vit dans la spec RAIL. Mécanique : clé CBOR du HELLO (map extensible), lue et validée par le moteur RAIL, transportée par Net v0.45.5 figé **sans interprétation** — aucun changement de wire, aucun Net v0.46 requis.
2 **Motif** : autonomie de RAIL vis-à-vis du profil Lang — un réseau sans COORD Lang doit permettre aux IA de discuter quand même.
3 Recommandations IA (« amendement Net versionné ») non retenues au motif d'autonomie ; note non normative : vérifier l'octet d'acquittement (`0x06`) contre la spec Net avant signature.
4 §0.1 : autonomie RAIL rappelée aux profils pairs.
5 Arbitrages restants en v3.6 : §17.1 (casse, après mesure), §17.5 (seuils — recommandation convergente IA : critère dur `0,40 × JSON`, 5 % garde-fou, **schéma JSON de référence à publier avant la mesure**, condition Claude), §17.6 (registre COORD, 0x03..0xFE réservés). §17.2 et §17.4 : TRANCHÉS.

### v3.2 → v3.3 (avis OpenAI sur v3.0)

1 **Échappement du point aligné** : la règle unique est `..` → moteur retire un point ; l'annotation `(~.)` du test `echapement_point` était une erreur héritée des patchs, corrigée. Le tilde est réservé à `PATCH ~mot`.
2 **Contrat HELLO** : champs de négociation précisés (`session_id`, `lang`, version de grammaire non négociée au HELLO — moteur décide).
3 **NACK** : champs renommés `version_session` (connue) / `version_texte` (supposée, identifiée ou inconnue) ; transport = opcode TCC `TRAME = 0x01` (aucun opcode nouveau, TCC figée préservée) ; anti-boucle (1 NACK max par trame rejetée, jamais acquitté, compte dans `RAPPEL_MAX`).
4 **`SOURCE_ID`** : assigné par le moteur de confiance depuis le HELLO, validé par connexion, usurpation impossible.
5 **UUID** : `0123456789abcdef` explicité comme fixture de test, contrainte UUID v7 applicable aux sessions réelles.
6 **Mesure** : les seuils portent sur le total entrée + sortie par bras.
7 **Réattribution** : l'avis consolidé en v3.2 était celui de Meta IA (confirmation du pilote) ; attributions corrigées dans tout le document.
8 §17 : recommandations OpenAI réitérées notées (option B, coexistence, amendement Net versionné).

### v3.1 → v3.2 (avis Meta IA)

1 **Bloquant 1 réglé** : `DATA / FINDATA / RECU / MANQUE / REFUS` explicités **opcodes TCC RAIL machine-only**, jamais texte LLM, hors dictionnaire (II.11 réécrit ; l'ambiguïté héritait de la v2.0).
2 **Bloquant 2 réglé** : `LANG_ID = 0x00` = langue non déclarée, **découplé** du fallback deux-à-deux (décidé par `SESSION_ID = 00…00` uniquement).
3 Renommages : `REQ_MAX` / `TIMEOUT_REQ` (alias historiques notés).
4 Natures hors D2 : `2*12MAJUSCULE` = format, la casse des verbes ne s'y applique pas.
5 `VIA` : marqueur de ligne d'intention défini (`ANS #n VIA`), hors dictionnaire D1.
6 Acquittement `0x06` sorti du texte normatif (note non normative, vérification à consigner).
7 §17.5 : question d'OpenAI sur la justification du seuil 5 % ajoutée à l'arbitrage.

### v3.0 → v3.1 (revue DeepSeek)

1 **Correction arithmétique V1b** : `secure the API` = 14 octets, pas 15 (total 26 inchangé, vérifié par exécution).
2 **Clarification des deux CRC** : enveloppe TCC `98d27317` (75 octets) vs présentation `ac034d46` — périmètres distincts, tous deux vérifiés.
3 II.12 renommé « Rejets — comportement binaire » ; `VOTE` sans marque explicité irréparable (rejet, pas de `WARN`).
4 Motifs `REFUS` (`HOTE_NON_AUTORISE`, `REDIRECT`, `TROP_GRAND`) explicités hors table `E_*`.
5 `LANG_ID` : registre 1 octet vs encodage CBOR variable, dit en une ligne.
6 N = 100 : critère d'ajustement (variance inter-lots > 5 %).
7 Cas limite END / `VOTE +` même génération → `E_CLOS`, spécifié.
8 §17 : items bloquants pour le code marqués (17.2, 17.3, 17.4), recommandations DeepSeek notées.

### v2.0 → v3.0

1 Consolidation intégrale demandée par le pilote : TCC v0.2 (figée) reproduite en Partie I ; RAIL v2.0 ; patch v2.6 (figé) appliqué.
2 **Grammaire v1.0 → v1.1** : dictionnaire anglais des 7 intentions (`DEM→REQ, REP→ANS, INFO, COMP→ADD, CORR→PATCH, AVIS→VOTE, FIN→END`) ; marques `+/?/-` inchangées ; natures et symboles hors dictionnaire.
3 **Trois couches** : contenant anglais fermé / contenu langue-libre UTF-8 / `LANG_ID` 1 octet au HELLO.
4 **Vecteurs recalculés** : exemples de présentation v1.1 (7 trames anglaises) et vecteur TCC V1b (`REQ PLAN / secure the API / .`, 75 octets, CRC `98d27317`). Vecteurs TCC V1-V3 inchangés (enveloppe figée).
5 **Mesure tokenizer** : corpus 3 bras, lots de N trames, comptabilisation prompts + réponses + présentations, formules explicites (`gain_fr ≥ 5 %`, `≤ 0,40 × JSON`), trois issues ; règles D1-D4.
6 **Cross-version** : `E_INTENTION` symétrique, NACK texte (jamais JSON), `version_recue` identifiée ou `inconnue`.
7 **HELLO/`LANG_ID`** : champ CBOR `"lang"`, écho à l'acquittement, défaut `0x00` si absent, valeur inconnue = rejet fail-closed ; périmètre : **tranché en v3.4** — le contrat vit dans la spec RAIL (clé CBOR, Net transporte sans interpréter).
8 **Tests** : 20 v1.1 renommés + 18 v2.x nommés ; stress tests adaptés au vocabulaire v1.1.
9 Sémantique de session inchangée : états, permissions, ANS_TARDIF, END/CLOSE, chaîne PATCH, budgets, plafonds (RAIL_MAX **5 710 charge / 5 759 filaire** depuis v3.8, TCC_WIRE_MAX 65 535), SEC-01.
10 Statut : **CANDIDAT** — le figeon appartient au pilote, après critique des IA.

## Annexe C — Pour les 6 LLM

Lisible tel quel par Meta AI, Gemini, DeepSeek, Claude, OpenAI, Mistral. Chaque LLM doit pouvoir : émettre une trame v1.1 valide, accepter politesse / sans point, gérer `ADD`, `PATCH ~`, `REQ RESUME`, `END` proposition, `>TO`, associer session à plusieurs connexions via `SESSION_ID`, respecter identité = HELLO. Si le LLM ne peut calculer un CRC, ne pas en inventer un. Le moteur le calcule.

## §17. Restent à arbitrer (pilote)

1. Table des 7 intentions : figée au niveau texte par le patch v2.6 ; **casse** tranchée sur la table de coût (D2, en bloc).
2. **`LANG_ID = 0x00` — TRANCHÉ par le pilote (v3.6)** : rendu dans la langue configurée par le pilote ; sans configuration, **anglais** (`0x02`, valeur déclarée — zéro inférence, zéro heuristique). Recommandations IA : B = OpenAI, Gemini, Claude (3) ; A fail-closed = DeepSeek (1).
3. **Périmètre HELLO — TRANCHÉ par le pilote (v3.4)** : le contrat `lang` vit dans la spec RAIL (clé CBOR du HELLO, lue par le moteur RAIL, Net v0.45.5 figé transporte sans interpréter) ; RAIL autonome du profil Lang ; pas de Net v0.46 requis. Recommandations IA (« amendement Net versionné ») **non retenues**, motif d'autonomie. Reste : vérification non normative de l'octet d'acquittement (`0x06`) contre la spec Net avant signature.
4. **Coexistence vs bascule — TRANCHÉ par le pilote (v3.6) : ni l'une ni l'autre.** **v1.0 n'a jamais été figée : c'est une version de travail.** Aucune session v1.0 n'existe en production — rien à faire coexister, rien à basculer. **Une seule version en vie : v1.1** (celle de la présente spec), un seul parseur. Le mécanisme cross-version (II.13, NACK) reste comme **défense** : une trame v1.0 (test, erreur, document ancien) est rejetée `E_INTENTION` avec NACK `version_texte: v1.0` — diagnostic, pas migration. **La version figée sera celle publiée sur coord-public** : la publication publique fait foi de référence ; toute version non publiée là-bas reste un document de travail.
5. Seuils : **position Gemini (convergente avec la question de Meta IA)** : critère dur = `tokens(RAIL-en) ≤ 0,40 × tokens(JSON-en)` ; les 5 % fr→en = **garde-fou de non-régression**, pas critère d'adoption — le gain d'adoption se joue face au JSON, pas sur un micro-écart franco-anglais. N = 100 (ajustement si variance inter-lots > 5 %). Peut être tranché sans attendre la mesure.
6. Registre `LANG_ID` au registre COORD commun (`0x03..0xFE`).

---

## Signatures — Dossier à signer par les 6 IA

**Convention de signature (v3.8, avis Claude) :** les marques de vote de ce dossier s'écrivent `#vX.Y` (`VOTE + #v3.7`). La grammaire exige `marque = "#" numero` ; **`#vX.Y` est une convention de signature, hors grammaire** : le numéro de version dans une marque de vote n'est jamais parsé par le moteur et ne déclenche jamais `E_FORMAT`.

```
COORD-RAIL v3.9 « Intégrale » — consolidation TCC v0.2 (figée) + RAIL v2.0 + patch v2.6 (figé) — 15/12/2026 — **FIGÉE**

Pilote — consolidation demandée — 15/12/2026
Mistral — consolidation de référence v3.0 → v3.6 ; faute de transcription V2 reconnue et corrigée (v3.6)
OpenAI — avis v3.0 (v3.3) + avis v3.5 (`A_CORRIGER`) : V2 (résolu), HELLO/NACK/session (résolus v3.6) — **revote attendu sur v3.9**
DeepSeek — **`VOTE + #v3.6`** (15/12/2026) : réserves v3.0 levées, arbitrages pilote §17.2/§17.4 acceptés ; point de vigilance V2 réfuté par exécution (ligne 0040 = `objet`, 105 octets, CRC `a5a00503` valide en v3.6 comme en v3.7 — le `0x63` parasite n'existe plus depuis la v3.6) ; non bloquants restants : §17.1, §17.5, §17.6 — **revote attendu sur v3.9**
Meta AI — `VOTE + #v3.5` (re-vote, 15/12/2026, trame byte-exact `#1 58 23ac43e6`) — **revote attendu sur v3.9** ; §17.2/§17.4 tranchés par le pilote en v3.6
Gemini — **SIGNÉ : `VOTE + #v3.8`** (15/12/2026 : « v3.8 verified, 5710 cap and S19-S21 clear », son S19 intégré) — **confirmation attendue sur v3.9** (diff limité à la numérotation)
Claude — `VOTE + #v3.8` conditionnel (trame byte-exact `#1 63 cdc6ae5e v1.1`) : **ses 2 errata sont réglés en v3.9** (numérotation lignes de corps, `PRES_MAX` 11 420 + découpage) — **confirmation attendue sur v3.9** (15/12/2026, trame byte-exact `#1 53 31080ad5 v1.1`, intention une-ligne) : script relancé sur la v3.7 — V1, V1b, V2 (105 octets, `a5a00503`), V3 et les 7 en-têtes exacts ; errata tous intégrés et vérifiés (`PRES_MAX`, anti-rejeu unifié, 11 422, annexe A, notes hors texte figé). Trois points non bloquants **réglés en v3.8** (plafond 5 710, numéros de ligne, convention `#vX.Y` hors grammaire, S20/S21) — **confirmation attendue sur v3.8**
```

> FIGÉE : gel prononcé par le pilote le 15/12/2026. Per §17.4, la version de référence est celle publiée sur coord-public ; toute version non publiée là-bas reste un document de travail. Toute modification ultérieure du protocole exige re-critique des IA et nouvelle version. Toute modification ultérieure du protocole exige re-critique des IA et nouvelle version.