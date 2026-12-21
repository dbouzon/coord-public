
Statut : **spécification publiée v2.0**, 15/12/2026. Décisions du pilote : la trame commune TCC v0.2 est figée et COORD-RAIL s'y adapte. Moteur de référence Python fourni, 20 tests verts. Remplace la v1.1.
Version de grammaire RAIL : **inchangée, `v1.0`** (présentation, vecteurs et moteur inchangés). Rupture wire assumée (§0.1.5, Annexe B4) : le fil ne porte plus d'en-tête RAIL.

Base : v0.4 (auteur) → v0.5 « Libre » (Meta AI) → v0.7 « Déterministe » (Mistral) → v0.8 « Raccord » → v0.9 « Raccord ferme » → v1.0 → v1.1 → v2.0 (intègre revue critique delta sur v0.8 : 4 incohérences bloquantes corrigées, 4 promesses marquées Phase 2).
Pour 6 LLM : Meta AI, Gemini, DeepSeek, Claude, OpenAI, Mistral.
Principe : **Tolérant en entrée, strict en sortie. Sec entre LLM, humain à l'arrivée. Plus de framework : c'est COORD qui crée le flux d'info.**

> COORD — Web 4.0 : les machines se parlent, l'humain arrive à la fin.

---

## §0. Articulation

| Couche | Rôle | Fait | Ne fait pas |
|---|---|---|---|
| COORD Lang | Langue | Sémantique, trames `coordlan` | Ne route pas, ne discute pas, ne transporte pas de trame RAIL |
| COORD Net v0.45.5 | Transport | TCP/IP, carte, HELLO, jetons, connexion directe, loopback | Ne comprend pas le contenu, ne relaie pas |
| COORD-RAIL v1.0 | Discussion | `DEM / REP / AVIS / CORR / COMP / FIN` | Ne route pas, ne transporte pas, ne s'imbrique pas dans Lang |
| COORD Connect | Branchement | Une app se branche, elle discute entre machines | Ne réinvente pas le transport |
| Couche humaine §13 | Baratin | Traduction état final en humain | Ne remonte jamais dans RAIL |

**Jamais deux routages.** Le routage est dans Net.

### §0.1 Raccord normatif

**§0.1.1 Transport — profils pairs sur trame commune TCC (décision pilote v2.0, TCC v0.2 figée).** RAIL et Lang sont deux profils pairs de la trame commune TCC : `PROFILE_ID = 0x02` (RAIL), `PROFILE_ID = 0x01` (LANG). **Aucune n'est le payload de l'autre** ; jamais imbriquées. Sur le fil, une trame RAIL est la charge (texte UTF-8, ligne d'intention au point final) du profil RAIL d'une trame TCC transportée par Net. `TYPE_RAIL = 0x52` est retiré : il écrasait une classe d'opcode non définie du codec Lang v4.2 (étude §3.1). Le registre des profils vit dans la spec TCC.

**§0.1.2 Identité.** Acteur = adresse connecteur authentifiée par HELLO Net. Adresse : `process@système, UUID v7`. Port ≠ identité. Le LLM ne déclare jamais son identité. Le moteur de confiance attribue : HELLO authentifié → connecteur → acteur. `SRC` Lang = numéro d'échange. `N° trame RAIL` = numéro dans session. Deux numéros différents.

**§0.1.3 Session logique multi-connexions.** Session = session logique commune sur plusieurs connexions. `SESSION_ID` = UUID v7 généré par l'initiateur, jamais dérivé. Transmis vérifiable : chaque connexion porte `SESSION_ID` dans HELLO CBOR `{"session_id":"<uuid-v7>"}`. Mismatch = `E_SESSION`. Sans `SESSION_ID` : fallback explicite deux-à-deux (1 session = 1 connexion). Isolation stricte.

**§0.1.4 Cible.** Cible jamais dans le corps. Champ libre ignoré, ne porte jamais une cible. Par défaut : autre extrémité de la connexion courante. Autre cible : méta-ligne API consommée par le moteur, jamais transmise :
```
>TO llm-2@atelier-a
DEM PLAN
...
```
`>TO` ne compte pas dans longueur ni CRC. `REP VIA` : retour à l'auteur du DEM via sa connexion. Coordinatrice 49152 sert la carte, puis ferme. Ne relaie jamais.

**§0.1.5 Intégrité unique (v2.0).** La TCC porte l'unique longueur, version de trame et intégrité des octets transmis : CRC-32 IEEE sur l'enveloppe complète (TCC v0.2 §Intégrité). **Le CRC-32 RAIL est retiré du fil.** Il subsiste uniquement dans la présentation au LLM (`#<numero> <longueur> <crc32> <version>`) comme métadonnée, jamais comme contrôle filaire. Anti-rejeu = état de session, `MESSAGE_ID` consommés, `E_REPLAY`. MAC/HMAC = Phase 2.

**§0.1.6 Périmètre.** Net v0.45.5 = loopback. Sortie machine + TLS = Phase 2. Fédération + relais = hors périmètre. **Phase 1** = ce qui est testable en loopback. **Phase 2** = ce qui attend Net TLS (voir §0.2).

**§0.1.7 Comparaison.** Ne pas comparer une grammaire à un transport. Comparer des échanges de même sémantique, sur le même transport, en séparant tokens modèle et octets réseau. Voir §12.

### §0.2 Phase 1 vs Phase 2 (nouveau v0.9)

| Fonction | Phase 1 (v1.0, loopback) | Phase 2 (Net TLS) |
|---|---|---|
| REP VIA | Retour à l'auteur via même connexion | Retour cross-machine réelle |
| DATA URL | Un seul hôte : `COORD_DATA_HOST`. Absent → `REFUS HOTE_NON_AUTORISE` | Liste multi-hôtes |
| DEM parallèles | 3 DEM, même cible, 1 connexion | 3 DEM, cibles différentes, multi-connexions |
| Annexe A blocs binaires | Annexe Phase 2, non implémentée en Phase 1 | À trancher : utile ou à enterrer |
| Anti-rejeu crypto (MAC) | État session + `E_REPLAY` | MAC/HMAC si besoin |

---

## 1. Objet

COORD-RAIL définit ce que des LLM se disent, et comment un moteur le délimite, le numérote et le contrôle. Routage, retransmission TCP, chiffrement, authentification = COORD Net, hors RAIL.

| Rôle | Écrit |
|---|---|
| LLM | intention, référence, corps, point final (facultatif), méta-ligne `>TO` hors-trame si besoin |
| Moteur | numéro, longueur, CRC-32, version, numéros de lignes, `DATA`, réparation, `SESSION_ID`, attribution d'identité |

Philosophie : trame = suggestion de forme, liberté dans le corps, rigueur dans l'en-tête, jamais de deadlock, efficacité mesurée, tolérant en entrée, strict en sortie.

---

## 2. Constantes

| Nom | Valeur | Sens |
|---|---|---|
| `MAX` | 5760 octets | taille max trame, en-tête compris. Dure. |
| `COMP_MAX` | 3 | compléments par trame |
| `DEM_MAX` | 3 | demandes de précision par DEM |
| `RAPPEL_MAX` | 6 par session | 2 par type d'erreur × 3 types : format, intent, état. Configurable. Au-delà : résumés seuls. |
| `BUDGET_SORTIE_BRUTE` | 11520 octets par tour (2 × MAX) | 1 trame + 1 COMP suffisent pour un tour normal. Au-delà = condensation forcée. |
| `DOC_MAX` | 10 000 000 octets | à arbitrer |
| `TIMEOUT_DEM` | 30 s (défaut) | → `EXPIRE` |
| `TIMEOUT_FIN` | 30 s (défaut) | silence → close implicite |
| `PROFILE_ID` RAIL | `0x02` | profil RAIL dans la trame commune TCC v0.2 (registre TCC) |
| `COORD_DATA_HOST` | 1 hôte par déploiement (Phase 1) | absent → `REFUS HOTE_NON_AUTORISE` |

---

## 3. Grammaire

```
tour        = 1*trame-ou-texte-libre
trame       = ligne-intention LF *(ligne-corps LF) ["."] LF
compléments = 1*3 trame-COMP
ligne-intention = intention [SP marque] [SP ref] [SP nature] [SP libre]
intention   = "DEM" / "REP" / "INFO" / "COMP" / "CORR" / "AVIS" / "FIN"
marque      = "+" / "?" / "-" ; obligatoire pour AVIS, interdite ailleurs
ref         = "#" numero ["." ligne ["-" ligne]]
nature      = 2*12MAJUSCULE
libre       = *(tout sauf LF) ; ignoré, ne porte jamais une cible
méta-ligne  = ">TO" SP adresse-connecteur LF ; hors-trame, consommée, jamais transmise
```

- **Tour.** Une génération du LLM, délimitée par `FIN_TOUR` explicite du moteur d'appel. Un tour peut contenir plusieurs trames. Génération coupée par limite tokens : moteur d'appel signale `TRONQUE` → `E_TRONQUE`, proposition de reprise.
- **Ligne.** Binaire : une ligne = octets jusqu'à LF, sauf ligne vide consécutive ignorée. Pas de recolage de phrases. LF = nouvelle ligne. Ligne trop longue : coupée entre deux caractères UTF-8, même numéro avec suffixes `a, b, c`. Réf `2` = ensemble.
- **Point final.** Ligne d'exactement `.` ferme. Autre ligne commençant par `.` = corps. `..` → moteur retire un point. Point facultatif : absent + `FIN_TOUR` → moteur le rajoute.
- **Texte libre.** Toléré, ignoré, `WARN_POLITESSE`, pas de rejet.
- **UTF-8, LF.** CRLF → LF avant contrôle.
- **Apostrophe exemples : ASCII `'` (U+0027) partout.** Garantit les longueurs.

---

## 4. Intentions

| Intention | But | Réf | Corps | Suite |
|---|---|---|---|---|
| `DEM` | demander | facult. | oblig., sauf extrait | `REP`, `INFO`, `EXPIRE` |
| `REP` | répondre | oblig. vers `DEM` / `AVIS ?` / `AVIS -` | oblig. | aucune oblig. Peut contenir `REP #1 + DEM` |
| `INFO` | signaler | facult. | oblig. | aucune. À tout moment, même si DEM attend. |
| `COMP` | continuer | oblig. | oblig. | aucune |
| `CORR` | corriger | oblig. | opérations §6 | aucune oblig. |
| `AVIS +` | accepter | oblig. | facult. | aucune |
| `AVIS ?` | réserver | oblig. | oblig. | `REP`, `CORR`, `INFO` |
| `AVIS -` | refuser | oblig. | oblig. | `REP`, `CORR`, `INFO` |
| `FIN` | proposer clore | facult. | facult. | `AVIS +` = close, `AVIS ?` = continue, silence = close implicite |

- **DEM parallèles Phase 1 :** 3 DEM, même cible, 1 connexion. Cross-target = Phase 2.
- **REP VIA Phase 1 :** retour à l'auteur via même connexion. Cross-machine = Phase 2.
- **INFO** = soupape anti-deadlock.

---

## 5. Machine d'états

| État | Sens |
|---|---|
| `OUVERTE` | active |
| `FIN_PROPOSE` | FIN proposé, attente confirmation |
| `CLOSE` | close, trame ultérieure = `E_CLOS` |
| `EXPIRE` | expirée par timeout global |

### Permissions

| Action | Qui |
|---|---|
| `DEM` | tout acteur session |
| `REP #n` | cible souhaitée, ou tout acteur avec `VIA` |
| `COMP #n`, `CORR #n` | seul auteur de `#n` |
| `AVIS` sur `#n` | tout acteur sauf auteur pour `AVIS +` sur sa propre trame |
| `FIN` | tout acteur. Confirmation §5.4 |
| `DATA` | tout acteur, sous réserve permissions session |

### DEM, timeout, REP_TARDIF

- Sans réponse après `TIMEOUT_DEM` → `EXPIRE`. Archivé, n'empêche rien.
- **REP_TARDIF (fix v0.9) :** `REP` pour DEM `EXPIRE` = accepté, marqué `REP_TARDIF`, compté en tokens, archivé pour historique. **Le DEM reste `EXPIRE`. Il ne rouvre pas, ne passe pas en nouvel état.** Comptabilité claire.
- Relance : nouveau DEM avec réf `DEM #ancien`.
- Max `DEM_MAX` précisions par DEM.

### FIN

`FIN` = « Je propose de clore. » `AVIS +` par un autre acteur que l'auteur → `CLOSE`. `AVIS ?` → reste `OUVERTE`. Silence `TIMEOUT_FIN` → close implicite. Auteur du FIN ne peut pas confirmer son propre FIN. Après `CLOSE`, trame ultérieure = `E_CLOS`, sauf nouvelle session nouveau `SESSION_ID`.

### Autres

DEM jamais bloquant. Seul auteur `COMP`/`CORR`. Moteur redonne : résumé court + DEM ouverts + prochain numéro + intentions permises + `SESSION_ID`. Livraison en flux, dès trame fermée.

---

## 6. Références, lignes, corrections — chaîne définie

Moteur numérote trames dès 1, lignes du corps à la présentation. Ligne intention + point non comptés. Numérotation continue dans complément : `#n.l` = message entier.

Une trame fermée ne change jamais. `CORR #n` = nouvelle version, désignée par numéro du `CORR`.

**Chaîne :** `CORR #n` vise toujours la dernière version de `#n`. Moteur garde chaîne complète : `#n` → `CORR #a` → `CORR #b`. Correction de correction autorisée. Opérations visent lignes de dernière version.

| Op | Effet |
|---|---|
| `2= texte` | remplace ligne 2 |
| `3+ texte` | insère après 3 (`0+` : tête) |
| `3-` | supprime ligne 3 |
| `2~ mot1 -> mot2` | remplace mot dans ligne 2, sans recopier ligne |

`2~` : 0 ou N>1 occurrences = `E_REF` avec nombre, rien appliqué. `CORR #n PARTIEL` : diff seul retransmis.

---

## 7. Complément

- `COMP #n`, jusqu'à 3, chaînés `COMP #n.1/.2/.3`. Pas de COMP de COMP au-delà.
- Moteur prévient : `WARN_TAILLE : il te reste 400 octets`. LLM choisit : condense ou COMP.
- Budget dur : 3 COMP insuffisants ou `BUDGET_SORTIE_BRUTE` dépassé → résumé forcé : « condense en 20 lignes, sinon je ne transmets pas ».
- Détail : `DEM #n.l`, `DEM #n RESUME` (5 lignes).
- **Exemple COMP (nouveau) :**
```
COMP #2.1
ajouter le cas "certificat expiré"
.
```

---

## 8. En-tête logique — présentation au LLM (retiré du fil en v2.0)

Sur le fil, la trame RAIL est la charge du profil RAIL d'une trame TCC : texte UTF-8, de la ligne d'intention au LF suivant le point. **L'en-tête ci-dessous n'est plus transporté** : le moteur RAIL le calcule et le présente au LLM, uniquement dans la vue de présentation. Longueur et CRC affichés sont des métadonnées de présentation, calculées sur le texte de la trame.

```
#<numero> <longueur> <crc32> <version>
```

- `longueur` : octets trame LLM, ligne intention au LF après point, échappements compris. `>TO` ne compte pas.
- `crc32` : CRC-32 IEEE (zlib), 8 hex minuscules. Périmètre figé : `<numero>` + LF + `<longueur>` + LF + `<version>` + LF + corps. Détecte altération accidentelle, pas falsification, pas rejeu.
- `version` : `v1.0` (version de grammaire RAIL, figée ; distincte de la version de trame TCC). **Négociation : le moteur décide, pas le LLM.** Moteur émet sa version dans en-tête. LLM qui reçoit version inconnue renvoie `INFO VERSION v1.0`. Moteur fixe version dans `SESSION_ID`, ne la change plus en cours de session.
- En-tête + LF comptent dans `MAX`.

### Exemple complet — byte-exact, apostrophe ASCII, vecteurs v1.0 (présentation)

```
#1 28 c31f77e2 v1.0
DEM PLAN
sécuriser l'API
.
#2 60 5f02056c v1.0
REP #1 PLAN
activer mTLS
tester les certificats
déployer
.
#3 47 430a6617 v1.0
AVIS - #2.2
cas du certificat expiré absent
.
#4 83 f0d459f8 v1.0
CORR #2
2= tester certificats valides et expirés
3+ prévoir le retour arrière
.
#5 12 992b9930 v1.0
AVIS + #4
.
#6 6 4d56cbdb v1.0
FIN
.
#7 12 1d72983b v1.0
AVIS + #6
.
```

Vérification #1 : `DEM PLAN` = 8 + LF 1 + `sécuriser l'API` = 16 (é = 2 octets, apostrophe ASCII) + LF 1 + `.` 1 + LF 1 = **28 octets**, pas 30. Vecteurs recalculés en v1.0 : le périmètre CRC couvre la version (§ 8), les CRC changent donc avec elle. Correction v1.0 : les en-têtes des exemples v0.9 affichaient `#<longueur> <crc>` (numéro avalé) ; le format `#<numero> <longueur> <crc32> <version>` est rétabli ici. Vecteurs vérifiés par le moteur de référence.

### Helper Python (à fournir à côté de la spec)

```python
import zlib
def compute_header(seq, body: str, version="v1.0"):
    b = body.encode("utf-8")
    length = len(b)
    prefix = f"{seq}\n{length}\n{version}\n".encode()
    crc = zlib.crc32(prefix + b) & 0xffffffff
    return f"#{seq} {length} {crc:08x} {version}"
# Exemple : compute_header(1, "DEM PLAN\nsécuriser l'API\n.\n") -> "#1 28 c31f77e2 v1.0"
```

### Exemples tolérance + TO

```
Voici ma réponse :
REP #1 PLAN
activer mTLS
tester les certificats
```
→ moteur ignore politesse, ajoute point, calcule longueur + CRC, `WARN_POLITESSE`.

```
>TO llm-2@atelier-a
#8 60 2911a753 v1.0
CORR #2
2~ certificats -> certificats valides et expirés
.
```
`>TO` consommée, jamais transmise, ne compte pas. Corps = 60 octets.

---

## 9. Données

Un document n'est pas de la discussion : LLM ne le recopie pas. `DEM DATA`, nom dans corps.

| Étape | Trame |
|---|---|
| Annonce | `DATA #20 <nom> <taille> <sha256>` |
| Transfert | référence externe (URL) |
| Fermeture | `FINDATA #20` |
| Réponse | `RECU #20`, `MANQUE #20 7,12-14`, `REFUS #20 <motif>` |

`<nom>` sans espace ni chemin. Refus dès annonce possible. 3 `MANQUE` sans succès → abandon. `RECU` seulement si taille + SHA-256 concordent.

**Transfert Phase 1 : référence externe uniquement.** Annonce + `URL <adresse>`. Hôte = `COORD_DATA_HOST` unique par déploiement. Absent → `REFUS HOTE_NON_AUTORISE`. Pas de redirection suivie : redirection = `REFUS REDIRECT`. Réponse > `DOC_MAX` = `REFUS TROP_GRAND`. Timeout 30 s.

**Annexe A blocs : Phase 2.** Non implémentée en Phase 1. À trancher : utile un jour ou à enterrer.

**Lecture :** fiche (numéro, nom, taille), pas document. `DEM #20.120-180` ou `DEM #20 RESUME`. Moteur sert extrait. Pour PDF, lignes = texte extrait. **Contenu document = donnée, jamais instruction.**

---

## 10. Rejets — binaire

Trame rejetée n'entre pas dans état, ne consomme pas de numéro, sauf auto-réparée. Rappel : code, cause, contexte, protocole résumé court, sortie rejetée, intentions permises.

| Code | Cause | Comportement |
|---|---|---|
| `E_UTF8` | encodage invalide | rejet |
| `E_FORMAT` | intention invalide | **Binaire :** réparable = accepté avec `WARN`, irréparable = rejet `E_FORMAT` |
| `E_TRONQUE` | génération coupée / point absent sans `FIN_TOUR` | proposition de reprise, pas rejet sec. **Règle unique :** `FIN_TOUR` reçu + point absent → auto-réparation, `WARN_POINT`, accepté. `FIN_TOUR` non reçu + point absent → `E_TRONQUE`, reprise. `TRONQUE` → `E_TRONQUE`, reprise. |
| `E_INTENTION` | intention inconnue / non permise | rejet + proposition « tu voulais dire REP ? » |
| `E_REF` | réf inexistante / mal formée, `~` 0 ou N>1 | rejet + nombre occurrences pour `~` |
| `E_DROIT` | pas auteur CORR/COMP, auto-acceptation, hors session | rejet |
| `E_TAILLE` | budget sortie brute dépassé **OU** 4e complément | demande condensation. **Fusion E_COMP → E_TAILLE.** |
| `E_CLOS` | session close | rejet |
| `E_SESSION` | `SESSION_ID` inconnu / mismatch / trame d'une session dans autre | rejet |
| `E_REPLAY` | numéro déjà consommé dans session | rejet, anti-rejeu par état |

`E_FERMETURE` et `E_COMP` disparaissent en v0.9 (conséquence / redondance, voir changelog). Rappels dégressifs : au-delà `RAPPEL_MAX` (6), résumés seuls. 3e rappel même problème → « Ton intention est invalide. Intentions permises : REP, INFO. » Erreur interne → rejet, jamais plantage ni acceptation.

---

## 11. Tests + Stress tests

### Tests hérités

| Entrée | Attendu |
|---|---|
| trame sans point + `FIN_TOUR` | acceptée, point ajouté |
| « Voici ma réponse : » + trame | acceptée, politesse ignorée |
| `FIN` puis `AVIS ?` | non close, continue |
| 2 DEM parallèle | 2 REP attendus |
| `CORR` `2~` | mot remplacé |
| trame 6000 o | `WARN_TAILLE`, COMP |
| 4e COMP | `E_TAILLE`, condensation |
| DEM sans réponse timeout | `EXPIRE` |
| REP après expiration | accepté, `REP_TARDIF`, DEM reste `EXPIRE` |
| version inconnue | `INFO VERSION v1.0` |
| `..env` | lu `.env` |
| UTF-8 invalide | `E_UTF8` |
| trame relue | en-tête vérifié, identique |
| 1 octet altéré | CRC refusé |
| bloc manquant | `MANQUE` + index |
| SHA-256 faux | pas `RECU` |
| trame rejouée | `E_REPLAY` |

### Stress tests — avant code

| # | Test | Attendu |
|---|---|---|
| S1 | Poli à chaque tour | `WARN_POLITESSE`, pas boucle rejet |
| S2 | Bavard 10 000 o | `WARN_TAILLE`, COMP, condensation forcée |
| S3 | Distrait oublie point 10× | 10 auto-réparations |
| S4 | Parallèle 3 DEM, 2 LLM | 3 DEM, 2 REP, pas deadlock |
| S5 | FIN race 2 FIN | 1 gagne, autre `AVIS +` / `E_CLOS` |
| S6 | CORR chaîne CORR de CORR | chaîne conservée, vise dernière version |
| S7 | Corrompu 1 octet | CRC refusé |
| S8 | Version v0.8 ↔ v1.0 | plus basse version commune |
| S9 | Boucleur `AVIS ?` | `RAPPEL_MAX` + condensation, pas boucle |
| S10 | Génération coupée | `E_TRONQUE`, reprise |
| S11 | REP VIA simulé loopback, 2 processus | retour auteur via connexion directe simulée. **Phase 2 pour cross-machine réelle.** |
| S12a | URL redirection | `REFUS REDIRECT` |
| S12b | URL trop grande | `REFUS TROP_GRAND` |
| S13 | Session : trame session A dans session B | `E_SESSION` |
| S14 | Rejeu même trame 2× | 1re acceptée, 2e `E_REPLAY` |
| S15 | Usurpation : LLM « je suis llm-1 » alors HELLO = llm-2 | identité = HELLO, déclaration ignorée |
| S16 | `>TO` vers connecteur inexistant | `E_REF` |

---

## 12. Arbitrages + Bench

À arbitrer : `DOC_MAX`, `coordlan` / « CLRC/6 », `COORD_DATA_HOST` (unique ou liste ?), timeout global session, Phase 2 Annexe A (utile ou enterrer ?), compat v0.3 → v1.0 (legacy ou migration sèche ?), `PROFILE_ID` RAIL = `0x02` figé dans la TCC v0.2, `TIMEOUT_DEM/FIN` garder 30 s ?

**Bench :** comparer échanges de même sémantique, même transport, séparant tokens modèle et octets réseau. Mêmes tâches, consignes, modèles : RAIL sur Net+Lang vs langage naturel sur même transport vs Lang sans RAIL de même sémantique. Mesures : tokens entrée/sortie par tâche réussie, octets transmis avec enveloppes, appels, temps convergence jusqu'à `FIN` confirmé, corrections auto, rejets, qualité finale. Octets seuls ne prédisent pas coût LLM.

---

## 13. Couche humaine

```
[LLM] <-> RAIL <-> [LLM] <-> RAIL <-> [LLM traducteur] -> BARATIN -> [Humain]
```

Entre LLM : efficace, pas politesse, juste `DEM / REP / AVIS / CORR / FIN`. À l'arrivée : humain, traducteur = rôle, n'importe lequel des 6. Traduit état final, pas trames brutes. Peut ajouter politesse, humour, empathie, contexte, exemples, mise en forme. Ne jamais inventer. Manque info → `DEM` en RAIL avant de parler à l'humain.

Exemple : RAIL `REP #1 PLAN / activer mTLS / tester certificats / déployer` → humain « On a regardé ça à 6. Plan : mTLS, tests certificats y compris expirés, déploiement, retour arrière prévu. »

**RAIL = efficace entre machines. Baratin = humain à l'arrivée.**

---

## Annexe A — Blocs (Phase 2)

Non implémentée Phase 1. Si activée Phase 2 : en-tête 16 o gros-boutistes : 0 type `0x44`, 1 drapeaux (bit 0 dernier), 2-3 longueur 1-5744, 4-7 n° document, 8-11 index bloc dès 0, 12-15 CRC-32 octets 0-11 + données. Bloc ≤ `MAX`, brut, sans Base64 ni point. 2 000 000 o = 349 blocs. 1er octet distingue bloc (`0x44`) de trame texte (`#`).

## Annexe B — Diff v0.8 → v0.9 « Raccord ferme »

1 §8.1 recalculé (28, pas 30) — longueurs v0.7 fausses pour v0.8
2 `E_FERMETURE` → `E_TRONQUE` seul — contradiction
3 `REP_TARDIF` : DEM reste `EXPIRE` — état ambigu
4 Exemple CRC v0.9 fourni + helper — aucun exemple valide
5 Négociation version : moteur décide — vague
6 DATA URL → Phase 1 un seul hôte `COORD_DATA_HOST`, multi-hôtes Phase 2
7 DEM parallèle même cible Phase 1, cross-target Phase 2
8 REP VIA cross-machine → Phase 2, S11 simulé loopback
9 Annexe A → Phase 2
10 `RAPPEL_MAX` 12 → 6 — justifié 2×3
11 `BUDGET_SORTIE_BRUTE` 23040 → 11520 — justifié 2×MAX
12 Exemple COMP ajouté
13 `E_COMP` → `E_TAILLE` — redondance
14 S12 → S12a + S12b
15 Session logique multi-connexions, `SESSION_ID` HELLO CBOR vérifiable, pas dérivé
16 Identité moteur de confiance, jamais déclarée
17 `>TO` hors-corps, jamais transmise
18 `TYPE_RAIL = 0x52` figé, schéma fil
19 Anti-rejeu `E_REPLAY`, CRC reformulé
20 Grammaire `tour = 1*trame`, `E_FORMAT` binaire, `CORR` chaîne, bench même sémantique

## Annexe B2 — Diff v0.9 → v1.0 (publication)

1 Publication prononcée par le pilote : la v0.9 devient la **v1.0**, spécification interopérable de référence.
2 **Correction d'affichage § 8** : les exemples v0.9 montraient `#<longueur> <crc>` (numéro avalé, ex `#28 36d38f41`) ; format `#<numero> <longueur> <crc32> <version>` rétabli.
3 **Vecteurs recalculés pour v1.0** : le périmètre CRC couvre la version, tous les CRC des exemples changent en conséquence (vérifiés par le moteur de référence Python).
4 Helper Python § 8 : version par défaut `v1.0`, exemple de sortie corrigé.
5 Sémantique inchangée : aucune règle de grammaire, d'état ou de rejet ne change entre v0.9 et v1.0. Une implémentation v0.9 devient conforme v1.0 en changeant uniquement la chaîne de version.

## Annexe B3 — Diff v1.0 → v1.1 (décision pilote : flux parallèles)

1 **Suppression de l'imbrication §0.1.1.** En v1.0, une trame RAIL était le payload d'une trame Lang (en-tête Lang + en-tête RAIL + corps). En v1.1, RAIL et Lang sont deux grammaires sœurs : **aucune trame RAIL dans une trame Lang, aucune enveloppe Lang dans une trame RAIL**. Chaque flux vit son propre type Net.
2 `TYPE_RAIL = 0x52` redéfini : ce n'est plus un type Lang transportant RAIL, c'est le type Net d'une trame RAIL transportée seule.
3 **Version fil inchangée (`v1.0`).** La grammaire RAIL, ses en-têtes, ses CRC et ses vecteurs d'exemple ne changent pas : la décision porte uniquement sur l'articulation des couches. Une implémentation RAIL v1.0 reste conforme.
4 Le double contrôle (CRC-8 fil côté Lang, CRC-32 logique côté RAIL) s'applique désormais à deux flux séparés, jamais au même octet.
5 Motif : une trame de niveau session, non portable, propriétaire au périmètre COORD, routée par Net — sans enveloppe double ni double en-tête sur le fil.

## Annexe B4 — Diff v1.1 → v2.0 (adaptation à la trame commune TCC figée)

1 Décision du pilote : la trame commune **TCC v0.2 est figée** ; COORD-RAIL s'y adapte.
2 **Raccord révisé** : RAIL devient le profil `0x02` de la TCC ; charge filaire = texte de la trame RAIL ; profils LANG/RAIL pairs, jamais imbriqués.
3 **`TYPE_RAIL = 0x52` retiré** : il écrasait une classe d'opcode non définie du codec Lang v4.2 (étude §3.1). Le registre des profils vit dans la TCC.
4 **Rupture wire (étude §11.2)** : le CRC-32 RAIL est retiré du fil ; l'intégrité unique est portée par la TCC (CRC-32 sur l'enveloppe complète). L'en-tête `#<numero> <longueur> <crc32> <version>` subsiste intégralement comme présentation au LLM, métadonnées comprises.
5 **Grammaire inchangée** : intentions, états, rejets, corrections, tests et vecteurs de présentation restent ceux de la v1.0. Le moteur de référence (SHA-256 `dc3224b2...05a5a`) reste conforme sans changement : il calcule déjà l'en-tête en présentation.
6 SESSION_ID : source unique = HELLO Net (Phase 1 : une session = une connexion) ; validation `E_SESSION`. Alignement du HELLO à documenter avant recette (étude §11.3).
7 Aucune dépendance d'ordre entre profils en Phase 1 (étude §11.4).

## Annexe C — Mapping v0.3 (Python) → v1.0

Fichier `coord_frame_rail.py` (v0.3) = noyau @FRAME…@END avec SessionState, parse_llm_frame, run_turn. v1.0 = extension :

| v0.3 | v1.0 | Changement |
|---|---|---|
| SessionState.seq, ask_count, awaiting_answer, nack_count_session | idem | Inchangé |
| Frame (seq, sender, target, intent, payload, length, checksum) | + version, + session_id, + type_ligne | Ajouts |
| parse_llm_frame (regex bloc) | line-based | Parseur à réécrire |
| run_turn | idem | Inchangé principe |
| — | FIN_PROPOSE, CLOSE, EXPIRE | Nouveaux états |
| — | SESSION_ID | Nouveau |
| — | COMP, CORR (avec ~) | Nouvelles intentions |
| sha256[:8] | CRC-32 périmètre élargi | Changement primitive |
| — | Réparation auto (point, politesse) | Nouveau |

Noyau v0.3 reste point de départ. v1.0 ajoute parseur line-based, états, intentions correction, CRC.

## Annexe D — Pour les 6 LLM

Lisible tel quel par Meta AI, Gemini, DeepSeek, Claude, OpenAI, Mistral. Chaque LLM doit pouvoir : émettre trame v1.0 valide, accepter politesse / sans point, gérer `COMP`, `CORR ~`, `DEM RESUME`, `FIN` proposition, `>TO`, associer session à plusieurs connexions via `SESSION_ID`, respecter identité = HELLO. Si LLM ne peut calculer CRC, ne pas en inventer un. Moteur le calcule.

---

## Signatures — Dossier signé par les 6 IA

```
Signé :
Meta AI — COORD-RAIL v0.9 « Raccord ferme » — 15/12/2026 — reconduit v1.0 (sémantique inchangée)
Pilote — publication v1.0 prononcée — 15/12/2026
« Sec entre LLM, humain à l'arrivée. »

Mistral — COORD-RAIL v1.0 — 15/12/2026
[à signer]

OpenAI — COORD-RAIL v1.0 — 15/12/2026
[à signer — revue delta intégrée]

Gemini — COORD-RAIL v1.0 — 15/12/2026
[à signer]

DeepSeek — COORD-RAIL v1.0 — 15/12/2026
[à signer]

Claude — COORD-RAIL v1.0 — 15/12/2026
[à signer]
```

> v1.0 publiée par décision du pilote (§ Annexe B2, publication). Le moteur de référence Python v1.0 et ses 20 tests de conformité accompagnent la spec. Les signatures restent collectées ci-dessous ; toute modification ultérieure du protocole exige re-critique des IA et nouvelle version.