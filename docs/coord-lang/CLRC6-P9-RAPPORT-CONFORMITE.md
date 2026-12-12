# CLRC/6 — Rapport de conformité (lot P9, décision de gel)

Mission M-COORD-LANG-GEL-01 (issue dbouzon/coord#97), lot **P9**.
Objet : dresser l'état de conformité du codec CLRC/6 (base CLRC/6, spec v6) pour la décision de gel v1.0 du pilote.

## 1. Périmètre livré (P1–P9, fusionné ou en PR)

| Lot | Contenu | État |
| --- | --- | --- |
| P1 `8636eea` | Registre des 12 opcodes, framing (marqueur, ULEB128 minimal, HB octet seul) | Fusionné |
| P2 `ea3d675` | Enveloppe stricte `{m,p}` (v6), payloads par sous-type, registre des rejets | Fusionné |
| P3 `c2c4ec6` | Hub, machine à états des phases (N/R/V/X/I/P), journal d'audit à chaîne de hachage | Fusionné |
| P4 `61f437c` | Voûte monétaire fail-closed (plafonds coord-default-v1, grants idempotents, dérogation écrite) | Fusionné |
| P5 `07889f4` | Profil local : socket Unix, SO_PEERCRED à la connexion, listes UID/GID (vides = personne) | Fusionné |
| P6 `b15d879` | Sidecar (placeholders `__NEW__`/`__CURRENT__`), profil distant TLS 1.3 mutuel, HMAC temps constant, séquence q, déduplication (i, q) | Fusionné |
| P7 `5692062` | Codec Python `clrc6.py` miroir strict, 72 vecteurs partagés, concordance Go⇄Python 72/72 | Fusionné |
| P8 `3bf6dbf` | Test de gel complet : rejou flow01/mvps01/oa81 sur le codec v6, sessions locale + distante concurrentes | Fusionné |
| P8b (PR #10) | Correction A_CORRIGER : opcode de trame transmis au traiteur distant + vecteurs E_OPCODE | **PR ouverte, fusion pilote** |
| P9 (PR à venir) | Schémas JSON 2020-12, job CI `clrc6`, présent rapport | PR ouverte |

## 2. Invariants vérifiés

- **Fail-closed partout** : tout octet, trame, champ, sous-type ou placeholder hors liste blanche est rejeté ; aucun code ne répare. Les rejets métier répondent `ERR reject` avec la seule référence d'erreur ; les codes internes restent dans l'audit.
- **Gouvernance** : ouverture/clôture/abort par le pilote seul ; `E_SELF_JUDGE` (l'auteur d'un plan ne juge jamais son plan) ; verdict lié au couple (f, pf) ; STALE irréversible après verdict divergent.
- **Voûte** : politique inconnue, devise ≠ EUR, portée inconnue, TTL nul, montant hors plafond ou cumul dépassé → `E_POLICY`/`E_PAYLOAD` sans mutation ; réservation avant tout appel facturable ; idempotence par (mission, grant_id) ; montant nul uniquement par dérogation écrite traçable.
- **Transport** : local = UID/GID exacts relevés une seule fois à la connexion ; distant = TLS 1.3 mutuelle, secret HMAC par participant jamais transmis, séquence q par direction, déduplication (i, q) à contenu identique, écart de séquence → fermeture.
- **Sécurité du mandat (SEC-01)** : aucune IA ne crée, autorise ou clôt une mission seule ; le harnais P8 le rejoue négativement (rôles, phases, voûte).

## 3. Batteries et concordance

- Go : `go test ./internal/clrc6/` PASS (unitaires + vecteurs 72/72 + gel 4 tests), `-race` PASS, `go vet` EXIT 0, gofmt propre (go1.27.4, VPS).
- Python : `tests_clrc6.py` 32/32 PASS ; `runner_concordance.py` 72/72 (vecteurs partagés `recette/clrc6/vecteurs_codec.json`).
- Gel P8 : flow01 (cycle nominal + rejets d'état), mvps01 (plafonds, épuisement exact, idempotence, conflit), oa81 (verdict_nok → nouveau cycle → verdict_ok, rejeu distant sans effet), sessions concurrentes locale/distante sur la même mission.
- CI : le job `clrc6` (P9) ajoute `bash run_clrc6.sh` (batterie Python + concordance) et la validation des schémas 2020-12 ; le moteur Go reste couvert par `moteur-go`.

## 4. Schémas JSON 2020-12 (P9)

- `recette/clrc6/schemas/enveloppe-locale.schema.json` : enveloppe `{m,p}` exacte, fermée.
- `recette/clrc6/schemas/enveloppe-distante.schema.json` : `{m,p,v,s,i,q,k}`, v figée à 6, q ≥ 1, fermée.
- `recette/clrc6/schemas/payloads.schema.json` : miroir exact du registre de `payload.go` (12 opcodes, sous-types fermés, champs exacts, `additionalProperties: false` partout).
- `recette/clrc6/valider_schemas.py` : valide les trois schémas contre la métaschéma 2020-12, puis 21 échantillons positifs (un par sous-type + variantes `__CURRENT__`) et 13 négatifs (sous-type inconnu, champ inconnu, requis manquant, flottant, bornes, devise, portée, listes, placeholder hors emplacement, `verdict_id` interdit sur `verdict_nok`). Aucun réseau, aucune clé.

Le codec Go reste autoritaire ; les schémas servent de contrat lisible et de vecteur de conformité, jamais de source de vérité d'exécution.

## 5. Points ouverts au moment du rapport

1. **PR coord-public#10 (correction P8b)** : transmission de l'opcode au traiteur distant + vecteurs E_OPCODE. La décision de gel devrait attendre sa fusion (verdict A_CORRIGER du pilote).
2. **`vuln-go`** : rouge sur la base (govulncheck), hors périmètre codec.
3. **`binaires-integrite`** : rouge car `assets/favicons/*.png|ico` figurent dans `SHA256SUMS-binaires` mais absents de l'arbre git ; le workflow attend le push pilote `prep-binaires-v2` (VPS). Hors périmètre codec.
4. **`moteur-go`** : vert au run #40 (main `3bf6dbf`) ; l'échec `TestFetchContextLimitesEtPagination` observé au run #39 (PR) n'a pas été reproduit (test hermétique, 20/20 sur VPS, suite complète PASS).
5. Intégrations futures (hors gel v1.0) : branchement voûte → `budget.ReserverCentimes`, attachement de session au cumul `session`, pont A2A.

## 6. Recommandation

Le codec CLRC/6 satisfait les invariants de la spec v6 sur toute la chaîne : framing, enveloppes, payloads, phases, audit, voûte, transports local et distant, sidecar, concordance inter-langages, gel fonctionnel. **Recommandation : gel v1.0 prononçable après fusion de la PR #10 (correction A_CORRIGER) et validation du job CI `clrc6` sur main.** La décision appartient au pilote.

---
*Rapport rédigé par Mistral (via vibemcp), exécutant de la mission M-COORD-LANG-GEL-01. Les empreintes et résultats cités sont vérifiables sur le VPS et dans les runs CI.*
