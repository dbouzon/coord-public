// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package pilot

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"coordengine/internal/manager/mission"
	"coordengine/internal/missions"
)

func serviceAssertionTest(t *testing.T, jetons string) (*Service, ed25519.PublicKey) {
	t.Helper()
	dir := t.TempDir()
	fJetons := filepath.Join(dir, "jetons.txt")
	if err := os.WriteFile(fJetons, []byte(jetons), 0o600); err != nil {
		t.Fatal(err)
	}
	fCarte := filepath.Join(dir, "carte.json")
	if err := os.WriteFile(fCarte, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
    registre := filepath.Join(dir, "metier.sqlite")
    reg, err := mission.OuvrirRegistreMetier(registre)
    if err != nil { t.Fatal(err) }
    if err := reg.Fermer(); err != nil { t.Fatal(err) }
    t.Setenv("COORD_MISSION_FIREFOX_REGISTRE", registre)
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	fCle := filepath.Join(dir, "cle-privee.hex")
	if err := os.WriteFile(fCle, []byte(hex.EncodeToString(priv)), 0o600); err != nil {
		t.Fatal(err)
	}
	ref, err := missions.Ouvrir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s, err := NouveauService(ref, "", "token-console", "127.0.0.1:0",
		AvecJetonsClientFichier(fJetons), AvecCarteProprietairesFichier(fCarte),
		AvecCleAssertionFichier(fCle))
	if err != nil {
		t.Fatal(err)
	}
	return s, pub
}

func postAssertion(t *testing.T, s *Service, jeton string, corps string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, "/internal/assertion", strings.NewReader(corps))
	if jeton != "" {
		r.Header.Set("X-Coord-Client-Token", jeton)
	}
	w := httptest.NewRecorder()
	s.assertionInterne(w, r)
	return w
}

func TestAssertionInterneJetonInconnuRefuse(t *testing.T) {
	s, _ := serviceAssertionTest(t, "jeton-valide\n")
	w := postAssertion(t, s, "jeton-inconnu", `{"cle_idempotence":"c1","configuration":{"theme":"t"},"operation":"mission-firefox.open"}`)
	if w.Code != 401 || strings.Contains(w.Body.String(), "assertion") {
		t.Fatalf("jeton inconnu: 401 sans assertion attendu, obtenu %d %s", w.Code, w.Body.String())
	}
}

func TestAssertionInterneJetonRevoqueRefuse(t *testing.T) {
	s, _ := serviceAssertionTest(t, "jeton-valide\n") // jeton-ancien absent du fichier = révoqué
	w := postAssertion(t, s, "jeton-ancien", `{"cle_idempotence":"c1","configuration":{"theme":"t"},"operation":"mission-firefox.open"}`)
	if w.Code != 401 {
		t.Fatalf("jeton révoqué: 401 attendu, obtenu %d", w.Code)
	}
}

func TestAssertionInterneProprietaireDivergentRefuse(t *testing.T) {
	s, _ := serviceAssertionTest(t, "jeton-valide\n")
	corps := `{"owner_id":"owner-d-autrui","cle_idempotence":"c1","configuration":{"theme":"t"},"operation":"mission-firefox.open"}`
	w := postAssertion(t, s, "jeton-valide", corps)
	if w.Code != 403 || strings.Contains(w.Body.String(), "assertion") {
		t.Fatalf("owner divergent: 403 sans assertion attendu, obtenu %d", w.Code)
	}
}

func TestAssertionInterneOperationInterditeRefuse(t *testing.T) {
	s, _ := serviceAssertionTest(t, "jeton-valide\n")
	w := postAssertion(t, s, "jeton-valide", `{"cle_idempotence":"c1","configuration":{"theme":"t"},"operation":"mission-a.delete"}`)
	if w.Code != 400 || strings.Contains(w.Body.String(), "assertion") {
		t.Fatalf("opération interdite: 400 sans assertion attendu, obtenu %d", w.Code)
	}
}

func TestAssertionInterneSigneeEtVerifiable(t *testing.T) {
	s, pub := serviceAssertionTest(t, "jeton-valide\n")
	corps := `{"cle_idempotence":"c1","configuration":{"theme":"t","max_messages":8},"operation":"mission-firefox.lookup"}`
    empreinte, err := mission.EmpreinteCanonique(map[string]any{"theme":"t", "max_messages":float64(8)})
    if err != nil { t.Fatal(err) }
    reg, err := mission.OuvrirRegistreMetierExistant(os.Getenv("COORD_MISSION_FIREFOX_REGISTRE"))
    if err != nil { t.Fatal(err) }
    defer reg.Fermer()
    if _, err := reg.Enregistrer(s.proprietaireStable(empreinteJeton("jeton-valide")), "c1", empreinte, "job", "RUNNING", nil); err != nil { t.Fatal(err) }
	w := postAssertion(t, s, "jeton-valide", corps)
	if w.Code != 200 {
		t.Fatalf("signature: 200 attendu, obtenu %d %s", w.Code, w.Body.String())
	}
	var rep map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &rep); err != nil || rep["assertion"] == "" {
		t.Fatalf("assertion absente: %s", w.Body.String())
	}
	owner := s.proprietaireStable(empreinteJeton("jeton-valide"))
	if err := verifierPourTest(pub, rep["assertion"], owner, "mission-firefox.lookup"); err != nil {
		t.Fatalf("assertion émise non vérifiable: %v", err)
	}
}

func verifierPourTest(pub ed25519.PublicKey, brut, owner, op string) error {
	return mission.VerifierAssertion(pub, brut, owner, op, time.Now())
}


func TestAssertionInterneReservationDivergenteRefusee(t *testing.T) {
    s, _ := serviceAssertionTest(t, "jeton-valide\n")
    reg, err := mission.OuvrirRegistreMetierExistant(os.Getenv("COORD_MISSION_FIREFOX_REGISTRE"))
    if err != nil { t.Fatal(err) }
    defer reg.Fermer()
    owner := s.proprietaireStable(empreinteJeton("jeton-valide"))
    if _, err := reg.Enregistrer(owner, "c1", "empreinte-originale", "job", "RUNNING", nil); err != nil { t.Fatal(err) }
    for _, op := range []string{"mission-firefox.open", "mission-firefox.lookup"} {
        corps := `{"cle_idempotence":"c1","configuration":{"theme":"modifie"},"operation":"` + op + `"}`
        w := postAssertion(t, s, "jeton-valide", corps)
        if w.Code != 403 || strings.Contains(w.Body.String(), "assertion") { t.Fatalf("refus attendu: %d %s", w.Code, w.Body.String()) }
    }
}

func TestAssertionInterneCleAutreProprietaireRefusee(t *testing.T) {
    s, _ := serviceAssertionTest(t, "jeton-valide\n")
    reg, err := mission.OuvrirRegistreMetierExistant(os.Getenv("COORD_MISSION_FIREFOX_REGISTRE"))
    if err != nil { t.Fatal(err) }
    defer reg.Fermer()
    if _, err := reg.Enregistrer("autre", "c1", "empreinte", "job", "RUNNING", nil); err != nil { t.Fatal(err) }
    w := postAssertion(t, s, "jeton-valide", `{"cle_idempotence":"c1","configuration":{"theme":"t"},"operation":"mission-firefox.open"}`)
    if w.Code != 403 || strings.Contains(w.Body.String(), "assertion") { t.Fatalf("refus attendu: %d %s", w.Code, w.Body.String()) }
}
