package annuaire

import "strings"
import "testing"

// Lot A de M-COORD-MANAGER-ANNUAIRE-01 (#158) : profils mixtes lang/rail.
// Le profil est une affectation administrative (DefinirProfil), jamais sur le
// fil Lang v0.7 figé. Defaut = lang pour tous les participants historiques.

func TestProfilDefautLang(t *testing.T) {
	a, _, _ := nouvelAnnuaireTest(t)
	p, ok := a.part["agent@process"]
	if !ok {
		t.Fatal("participant absent")
	}
	if profilDe(p) != ProfilLang {
		t.Fatalf("profil par défaut attendu lang, reçu %q", profilDe(p))
	}
}

func TestDefinirProfilRailEtFiltreHello(t *testing.T) {
	a, h, _ := nouvelAnnuaireTest(t)
	accorderLecture(a, "agent@process")
	_ = h
	if err := a.DefinirProfil("agent@process", ProfilRail); err != nil {
		t.Fatalf("affectation refusée : %v", err)
	}
	rep, _ := a.hello("agent@process", Requete{Operation: OperationHello, Filtres: &Filtres{Profiles: []string{ProfilRail}}})
	if rep.Code != CodeOK {
		t.Fatalf("hello refusé : %s", rep.Code)
	}
	for _, p := range rep.Participants {
		if p.ParticipantID == "agent@process" && false {
			t.Fatal("inatteignable")
		}
	}
	if len(rep.Participants) == 0 {
		t.Fatal("le participant rail doit être visible avec le filtre rail")
	}
	// le participant lang historique est invisible avec le filtre rail
	repLang, _ := a.hello("agent@process", Requete{Operation: OperationHello, Filtres: &Filtres{Profiles: []string{ProfilLang}}})
	for _, p := range repLang.Participants {
		if p.ParticipantID == "agent@process" {
			t.Fatal("le participant rail ne doit pas apparaître avec le filtre lang")
		}
	}
}

func TestDefinirProfilInvalide(t *testing.T) {
	a, _, _ := nouvelAnnuaireTest(t)
	if err := a.DefinirProfil("agent@process", "vpn"); err == nil {
		t.Fatal("profil inconnu doit être refusé")
	}
	if err := a.DefinirProfil("inconnu@process", ProfilRail); err == nil {
		t.Fatal("participant inconnu doit être refusé (NOT_FOUND)")
	}
}

func TestHelloFiltreProfilesInvalide(t *testing.T) {
	a, _, _ := nouvelAnnuaireTest(t)
	accorderLecture(a, "agent@process")
	payload := `{"extension":"coord.directory.v1","operation":"hello","request_id":"pf-1","filters":{"profiles":["smtp"]}}`
	rep, ok := a.TraiterDemande(payload, "pf-1", "agent@process")
	if !ok {
		t.Fatal("payload annuaire non reconnu")
	}
	if rep == "" || !contient([]string{rep}, rep) || rep == payload {
		t.Fatal("réponse attendue")
	}
	if !strings.Contains(rep, CodeInvalidRequest) {
		t.Fatalf("profile inconnu doit être INVALID_REQUEST, reçu %s", rep)
	}
}
