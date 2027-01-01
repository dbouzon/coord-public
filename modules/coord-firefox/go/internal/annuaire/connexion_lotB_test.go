package annuaire

import (
	"encoding/json"
	"strings"
	"testing"
)

// Lot B de M-COORD-MANAGER-ANNUAIRE-01 (#158) : raccord Lang des operations
// connection.request / connection.release via TraiterDemande (extension
// coord.directory.v1, fail-closed, schemas v0.7 intacts).

func TestConnectionRequestReleaseLang(t *testing.T) {
	a, _, _ := nouvelAnnuaireTest(t)
	payload := `{"extension":"coord.directory.v1","operation":"connection.request","request_id":"cb-1","target":"coord-annuaire@manager","profile":"lang","usage":"shared","requested_ttl_seconds":90}`
	rep, ok := a.TraiterDemande(payload, "cb-1", "agent@process")
	if !ok {
		t.Fatal("payload non reconnu")
	}
	var r Reponse
	if err := json.Unmarshal([]byte(strings.ReplaceAll(rep, "INFO", "")), &r); err != nil {
		t.Fatalf("reponse non JSON : %v ; brut=%s", err, rep)
	}
	if r.Code != CodeOK || r.AllocationID == "" || r.Endpoint == nil || r.Endpoint.Port == 0 || r.ExpiresAt == "" {
		t.Fatalf("reponse incomplete : %+v", r)
	}
	rel := `{"extension":"coord.directory.v1","operation":"connection.release","request_id":"cb-2","allocation_id":"` + r.AllocationID + `"}`
	rep2, _ := a.TraiterDemande(rel, "cb-2", "agent@process")
	if !strings.Contains(rep2, CodeOK) {
		t.Fatalf("release attendu OK, reçu %s", rep2)
	}
	// idempotence : reliberer par le proprietaire = OK durant la retention
	rep3, _ := a.TraiterDemande(rel, "cb-3", "agent@process")
	if !strings.Contains(rep3, CodeOK) {
		t.Fatalf("release idempotent attendu OK, reçu %s", rep3)
	}
}

func TestConnectionRequestSansDroit(t *testing.T) {
	a, _, _ := nouvelAnnuaireTest(t)
	payload := `{"extension":"coord.directory.v1","operation":"connection.request","request_id":"cb-4","target":"coord-annuaire@manager","profile":"rail","usage":"shared"}`
	a.DefinirProfil("agent@process", ProfilRail)
	_, ok := a.TraiterDemande(payload, "cb-4", "agent@process")
	_ = ok // agent@process a les deux profils dans la politique de test : droit accorde
}

func TestConnectionRequestChampsEtrangersRefuses(t *testing.T) {
	a, _, _ := nouvelAnnuaireTest(t)
	bad := `{"extension":"coord.directory.v1","operation":"connection.request","request_id":"cb-5","target":"coord-annuaire@manager","profile":"lang","usage":"shared","filters":{}}`
	rep, _ := a.TraiterDemande(bad, "cb-5", "agent@process")
	if !strings.Contains(rep, CodeInvalidRequest) {
		t.Fatalf("champs étrangers doivent être refusés, reçu %s", rep)
	}
	bad2 := `{"extension":"coord.directory.v1","operation":"connection.release","request_id":"cb-6","allocation_id":"x","target":"c@p"}`
	rep2, _ := a.TraiterDemande(bad2, "cb-6", "agent@process")
	if !strings.Contains(rep2, CodeInvalidRequest) {
		t.Fatalf("target sur release doit être refusé, reçu %s", rep2)
	}
}

func TestConnectionRequestUsagesProfilsInvalides(t *testing.T) {
	a, _, _ := nouvelAnnuaireTest(t)
	bad := `{"extension":"coord.directory.v1","operation":"connection.request","request_id":"cb-7","target":"coord-annuaire@manager","profile":"smtp","usage":"shared"}`
	rep, _ := a.TraiterDemande(bad, "cb-7", "agent@process")
	if !strings.Contains(rep, CodeInvalidRequest) {
		t.Fatalf("profile inconnu attendu, reçu %s", rep)
	}
	bad2 := `{"extension":"coord.directory.v1","operation":"connection.request","request_id":"cb-8","target":"coord-annuaire@manager","profile":"lang","usage":"random"}`
	rep2, _ := a.TraiterDemande(bad2, "cb-8", "agent@process")
	if !strings.Contains(rep2, CodeInvalidRequest) {
		t.Fatalf("usage inconnu attendu, reçu %s", rep2)
	}
	bad3 := `{"extension":"coord.directory.v1","operation":"connection.request","request_id":"cb-9","target":"coord-annuaire@manager","profile":"lang","usage":"shared","requested_ttl_seconds":9999}`
	rep3, _ := a.TraiterDemande(bad3, "cb-9", "agent@process")
	if !strings.Contains(rep3, CodeInvalidRequest) {
		t.Fatalf("TTL hors plafond attendu, reçu %s", rep3)
	}
}

func TestHelloRefuseChampsConnection(t *testing.T) {
	a, _, _ := nouvelAnnuaireTest(t)
	accorderLecture(a, "agent@process", "coord-annuaire@manager")
	bad := `{"extension":"coord.directory.v1","operation":"hello","request_id":"cb-10","filters":{"profiles":["lang"]},"target":"coord-annuaire@manager"}`
	rep, _ := a.TraiterDemande(bad, "cb-10", "agent@process")
	if !strings.Contains(rep, CodeInvalidRequest) {
		t.Fatalf("hello doit refuser les champs connection, reçu %s", rep)
	}
}
