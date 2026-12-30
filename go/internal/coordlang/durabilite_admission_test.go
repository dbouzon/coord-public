// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package coordlang

import (
    "net/http"
    "net/http/httptest"
    "path/filepath"
    "testing"
)

func TestAdmissionTransactionAnnulee(t *testing.T) {
    b := busDeTest(t, filepath.Join(t.TempDir(), "reg.db"))
    defer b.Fermer()
    if _, err := b.reg.db.Exec(`CREATE TRIGGER panne BEFORE INSERT ON livraisons
        BEGIN SELECT RAISE(FAIL, 'panne'); END`); err != nil { t.Fatal(err) }
    p := signer(t, Paquet{ID:"12345678-1234-1234-1234-123456789abc", LangVersion:"0.6",
        Depart:"ia_critique@atelier-01", Arrivee:"ia_verif@atelier-01",
        Intention:IntentionVerdict, Horodatage:"2026-12-11T01:00:00Z", Payload:"test"})
    if _, r := b.Deposer(p,"secret-critique","0.6"); r == nil || r.HTTP != 500 {
        t.Fatalf("echec stockage attendu : %+v",r)
    }
    if _, existe, err := b.reg.EmpreinteDe(p.ID); err != nil || existe {
        t.Fatalf("admission partielle : %v %v",existe,err)
    }
    if _, err := b.reg.db.Exec("DROP TRIGGER panne"); err != nil { t.Fatal(err) }
    if _, r := b.Deposer(p,"secret-critique","0.6"); r != nil { t.Fatalf("reprise : %+v",r) }
    if l,r := b.Boite("ia_verif@atelier-01","secret-verif"); r != nil || l.Paquet.ID != p.ID {
        t.Fatalf("livraison : %+v %+v",l,r)
    }
}

func TestAckDateStableHTTP(t *testing.T) {
    b := busDeTest(t, filepath.Join(t.TempDir(), "reg.db"))
    defer b.Fermer()
    p := signer(t, Paquet{ID:"12345678-1234-1234-1234-123456789abc", LangVersion:"0.6",
        Depart:"ia_critique@atelier-01", Arrivee:"ia_verif@atelier-01",
        Intention:IntentionVerdict, Horodatage:"2026-12-11T01:00:00Z", Payload:"test"})
    if _, r := b.Deposer(p,"secret-critique","0.6"); r != nil { t.Fatal(r) }
    h := NouveauServeur(b)
    req := func() *httptest.ResponseRecorder {
        r := httptest.NewRequest(http.MethodPost,"/v1/paquets/"+p.ID+"/ack?adresse=ia_verif@atelier-01",nil)
        r.Header.Set("Authorization","Bearer secret-verif")
        w := httptest.NewRecorder()
        h.ServeHTTP(w,r)
        return w
    }
    a,c := req(),req()
    if a.Code != 200 || c.Code != 200 || a.Header().Get("X-Coord-Ack-Le") == "" ||
       a.Header().Get("X-Coord-Ack-Le") != c.Header().Get("X-Coord-Ack-Le") {
        t.Fatalf("ACK incoherent : %d %d",a.Code,c.Code)
    }
}
