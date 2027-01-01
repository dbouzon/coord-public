package coordrail

import (
	"strings"
	"testing"

	"coordengine/internal/annuaire"
)

// Lot C : adaptateur Rail DIRECTORY (SPEC-COORD-ANNUAIRE-01 §7).
// Le service commun est exercé à droits identiques Lang/Rail (recette R3).

type allocateurFactice struct{ prochain int }

func (f *allocateurFactice) AllouerListener(cible, profil, usage string) (annuaire.Endpoint, uint64, error) {
	f.prochain++
	return annuaire.Endpoint{Host: "127.0.0.1", Port: 49153 + f.prochain}, 1, nil
}

func (f *allocateurFactice) LibererListener(cible, profil, usage string, generation uint64) {}

func annuaireLotC(t *testing.T) *annuaire.Annuaire {
	t.Helper()
	a := annuaire.Nouveau().AvecAllocateur(&allocateurFactice{})
	pol := annuaire.NouvellePolitique()
	pol.Definir("agent@process", &annuaire.Droits{
		Lecture:   true,
		Partage:   true,
		Connexion: map[string]map[string]bool{"coord-annuaire@manager": {annuaire.ProfilLang: true, annuaire.ProfilRail: true}},
	})
	a.DefinirPolitique(pol)
	if err := a.Inscrire("service", "coord-annuaire@manager", "Annuaire"); err != nil {
		t.Fatal(err)
	}
	return a
}

func TestDirectoryConnectionRequestRail(t *testing.T) {
	a := annuaireLotC(t)
	corps := `{"extension":"coord.directory.rail.v1","request_id":"dc-1","operation":"connection.request","target":"coord-annuaire@manager","profile":"rail","usage":"shared","requested_ttl_seconds":90}`
	ans, ok := TraiterDirectory(a, corps, "dc-1", "agent@process")
	if !ok || !strings.Contains(ans, annuaire.CodeOK) || !strings.Contains(ans, "allocation_id") || !strings.Contains(ans, ExtensionRail) {
		t.Fatalf("ANS inattendu : %s", ans)
	}
	if strings.Contains(ans, annuaire.Extension+`"`) && !strings.Contains(ans, ExtensionRail) {
		t.Fatal("l extension rail doit être reflétée")
	}
}

func TestDirectoryMemeDecisionQueLangR3(t *testing.T) {
	a := annuaireLotC(t)
	corps := `{"extension":"coord.directory.rail.v1","request_id":"dc-2","operation":"hello"}`
	ansRail, _ := TraiterDirectory(a, corps, "dc-2", "agent@process")
	corpsLang := `{"extension":"coord.directory.v1","operation":"hello","request_id":"dc-3"}`
	ansLang, _ := a.TraiterDemande(corpsLang, "dc-3", "agent@process")
	if (strings.Contains(ansRail, annuaire.CodeOK)) != (strings.Contains(ansLang, annuaire.CodeOK)) {
		t.Fatalf("R3 : même décision attendue à droits identiques ; rail=%s lang=%s", ansRail, ansLang)
	}
	if !strings.Contains(ansRail, "participants") {
		t.Fatalf("le registre doit être visible : %s", ansRail)
	}
}

func TestDirectoryRefusExtensionLang(t *testing.T) {
	a := annuaireLotC(t)
	corps := `{"extension":"coord.directory.v1","operation":"hello","request_id":"dc-4"}`
	ans, _ := TraiterDirectory(a, corps, "dc-4", "agent@process")
	if !strings.Contains(ans, annuaire.CodeInvalidRequest) {
		t.Fatalf("l extension Lang est refusée sur DIRECTORY, reçu : %s", ans)
	}
}

func TestDirectoryCorpsMultiLigneRefuse(t *testing.T) {
	a := annuaireLotC(t)
	corps := "{\"extension\":\"coord.directory.rail.v1\",\"operation\":\"hello\"}\n{}"
	ans, _ := TraiterDirectory(a, corps, "dc-5", "agent@process")
	if !strings.Contains(ans, annuaire.CodeInvalidRequest) {
		t.Fatalf("corps multi-ligne doit être refusé, reçu : %s", ans)
	}
}

func TestPresentateurs(t *testing.T) {
	if PresentateurREQ("coord-annuaire@manager") != ">TO coord-annuaire@manager\nREQ DIRECTORY\n." {
		t.Fatal("présentateur REQ")
	}
	if !strings.HasPrefix(PresentateurANS(1, "DIRECTORY"), "ANS #1 VIA DIRECTORY") {
		t.Fatal("présentateur ANS")
	}
}
