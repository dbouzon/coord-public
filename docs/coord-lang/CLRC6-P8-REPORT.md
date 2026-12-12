# CLRC6-P8-REPORT — Test de gel complet (P8) et correction A_CORRIGER (P8b)

Lot **P8** de la mission M-COORD-LANG-GEL-01 (issue dbouzon/coord#97). Fichier : `go/internal/clrc6/gel_test.go` (4 tests).

## Historique
- Version initiale fusionnée : commit 708d4d3 (merge 3bf6dbf, PR #9).
- Réception du pilote : verdict **A_CORRIGER** (comment 7658498134) — le traiteur distant ne recevait pas l'opcode réel de la trame (déduit du payload par le harnais).
- Correction livrée et fusionnée : PR coord-public#10, merge `4084ff6`. La version archivée ici est la version corrigée (gel_test.go md5 `275310fe`).

## Correction (P8b)
1. `TraiteurDistant` devient `func(op Opcode, e *Enveloppe) ([]byte, error)` ; `servir` passe `t.Opcode`. `deduireOpcode` supprimé.
2. Deux vecteurs de mismatch E_OPCODE : local (CRIT:OBS portant `t=pass` → rejet `E_OPCODE`, phase inchangée) et distant TLS (même mismatch → `E_OPCODE`, session fermée fail-closed, mission intacte, `E_OPCODE` tracé dans l'audit).
3. Finaux de ligne restaurés sur `sidecar.go`, `sidecar_test.go`, `vecteurs_test.go` (perte dans les blobs GitHub antérieurs).

## Périmètre (inchangé)
Rejou des scénarios **flow01**, **mvps01**, **oa81** sur le codec CLRC/6, plus sessions locale et distante concurrentes dans la même mission.

## Tests
1. **TestGelFlow01** (sessions locales) : cycle nominal N/R/V/X/I/P ; declare-sans-pass `E_STATE` ; mismatch E_OPCODE ; pass par l'auteur du plan `E_ROLE` ; close-sans-recv_ack `E_STATE` ; toute transition après CLOTURE `E_STATE` ; chaîne d'audit vérifiée.
2. **TestGelMvps01** (voûte via codec) : `E_ROLE` non-pilote ; hors plafond `E_POLICY` sans mutation ; réservation partielle interdite ; cycle réserver/régler avec libération ; règlement hors réservation `E_PAYLOAD` ; épuisement exact `EXHAUSTED` ; idempotence ; conflit `E_CONFLICT`.
3. **TestGelOa81** (TLS 1.3 mutuel) : verdict_nok → recv_ack refusé → nouveau cycle (f2/pf2) → verdict_ok ; doublon (i, q) à contenu identique → réponse enregistrée renvoyée, effet non rejoué ; vecteur de mismatch E_OPCODE.
4. **TestGelSessionsConcurrentes** : pilote + exécutant locaux, réceptionnaire distant TLS ; battements concurrents ; transitions entrelacées ; chaîne d'audit vérifiée.

## Fail-closed
Tout rejet métier répond `ERR reject` avec la seule référence d'erreur ; les codes internes restent dans le journal d'audit. Hors réseau, aucune clé, 0 EUR.

## Vérifications (VPS, go1.27.4, après correction, sur main `9450a85`)
- gofmt clean, `go vet ./internal/clrc6/` EXIT 0
- `go test ./internal/clrc6/ -count=1 -race` : **PASS**
- Empreintes (fusionnées) : gel_test.go `275310fe`, session_distant.go `43f73da1`
