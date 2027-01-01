package annuaire

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	annuairecommun "coordengine/internal/annuaire"
)

// Lot E : assemblage Manager (SPEC-COORD-ANNUAIRE-01 §3, §11 étape F).

type allocateurTest struct{ n int }

func (f *allocateurTest) AllouerListener(cible, profil, usage string) (annuairecommun.Endpoint, uint64, error) {
	f.n++
	return annuairecommun.Endpoint{Host: "127.0.0.1", Port: 49160 + f.n}, uint64(f.n), nil
}

func (f *allocateurTest) LibererListener(cible, profil, usage string, generation uint64) {}

func configTest() Config {
	return Config{
		Service: "coord-annuaire@manager",
		Participants: []ConfigParticipant{
			{Type: "service", Adresse: "coord-annuaire@manager", Nom: "Annuaire"},
			{Type: "ai_connector", Adresse: "agent@process", Nom: "Agent", Profil: annuairecommun.ProfilRail},
		},
		Droits: map[string]annuairecommun.Droits{
			"agent@process": {
				Lecture:   true,
				Partage:   true,
				Connexion: map[string]map[string]bool{"coord-annuaire@manager": {annuairecommun.ProfilRail: true}},
			},
		},
	}
}

func TestDemarrerProvisionneEtAutorise(t *testing.T) {
	s, err := Démarrer(configTest(), &allocateurTest{})
	if err != nil {
		t.Fatalf("démarrage : %v", err)
	}
	defer s.Arrêter()
	reg := s.Registre()
	corps := `{"extension":"coord.directory.rail.v1","request_id":"e-1","operation":"connection.request","target":"coord-annuaire@manager","profile":"rail","usage":"shared"}`
	rep, _ := reg.TraiterDemande(strings.Replace(corps, "coord.directory.rail.v1", "coord.directory.v1", 1), "e-1", "agent@process")
	if !strings.Contains(rep, annuairecommun.CodeOK) || !strings.Contains(rep, "allocation_id") {
		t.Fatalf("droits provisionnés attendus, reçu : %s", rep)
	}
}

func TestRedemarrageInvalideBauxAncienneGeneration(t *testing.T) {
	dir := t.TempDir()
	chemin := filepath.Join(dir, "annuaire.db")
	cfg := configTest()
	cfg.Chemin = chemin
	s1, err := Démarrer(cfg, &allocateurTest{})
	if err != nil {
		t.Fatal(err)
	}
	b, ea := s1.Registre().DemanderBail("e-2", "agent@process", "coord-annuaire@manager", annuairecommun.ProfilRail, annuairecommun.UsageShared, 0)
	if ea != nil {
		t.Fatalf("bail refusé : %v", ea)
	}
	if err := s1.Arrêter(); err != nil {
		t.Fatal(err)
	}
	s2, err := Démarrer(cfg, &allocateurTest{})
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Arrêter()
	// le bail de l ancienne génération est refusé (§10, epoch)
	if ea := s2.Registre().LibererBail("agent@process", b.AllocationID); ea == nil {
		t.Fatal("un bail d ancienne génération doit être refusé après redémarrage")
	} else if ea.Code != annuairecommun.CodeNotFound && ea.Code != "ALLOCATION_EXPIRED" {
		t.Logf("code observé : %s", ea.Code)
	}
}

func TestSauverRestaurerConfiguration(t *testing.T) {
	dir := t.TempDir()
	cfgChemin := filepath.Join(dir, "config.json")
	s, err := Démarrer(configTest(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SauverConfiguration(cfgChemin); err != nil {
		t.Fatalf("sauvegarde : %v", err)
	}
	_ = s.Arrêter()
	raw, err := os.ReadFile(cfgChemin)
	if err != nil {
		t.Fatal(err)
	}
	cfg2, err := DecoderConfig(raw)
	if err != nil {
		t.Fatalf("restauration : %v", err)
	}
	s2, err := Démarrer(cfg2, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Arrêter()
}

func TestDecoderConfigStrict(t *testing.T) {
	if _, err := DecoderConfig([]byte(`{"inconnu":1}`)); err == nil {
		t.Fatal("champ inconnu doit être refusé")
	}
	if _, err := DecoderConfig([]byte(`{}`)); err != nil {
		t.Fatalf("config minimale valide : %v", err)
	}
}

// TestRedemarrageReconcilieProfilConfigure : le profil CONFIGURE prime sur
// l etat persiste (reception A_CORRIGER de la PR #169, point 2). Un
// participant deja inscrit dont le profil a change dans la configuration
// doit suivre la configuration au redemarrage.
func TestRedemarrageReconcilieProfilConfigure(t *testing.T) {
	dir := t.TempDir()
	chemin := filepath.Join(dir, "annuaire.db")
	cfg := configTest()
	cfg.Chemin = chemin
	s1, err := Démarrer(cfg, &allocateurTest{})
	if err != nil {
		t.Fatal(err)
	}
	if err := s1.Arrêter(); err != nil {
		t.Fatal(err)
	}
	// la configuration change le profil du participant persiste : rail -> lang
	cfg.Participants[1].Profil = annuairecommun.ProfilLang
	s2, err := Démarrer(cfg, &allocateurTest{})
	if err != nil {
		t.Fatalf("redemarrage avec profil change : %v", err)
	}
	defer s2.Arrêter()
	repRail, _ := s2.Registre().TraiterDemande(`{"extension":"coord.directory.v1","request_id":"e-3","operation":"hello","filters":{"profiles":["rail"]}}`, "e-3", "agent@process")
	if strings.Contains(repRail, `"coord_address":"agent@process"`) {
		t.Fatalf("profil rail revoque : le participant ne doit plus apparaitre, recu : %s", repRail)
	}
	repLang, _ := s2.Registre().TraiterDemande(`{"extension":"coord.directory.v1","request_id":"e-4","operation":"hello","filters":{"profiles":["lang"]}}`, "e-4", "agent@process")
	if !strings.Contains(repLang, `"coord_address":"agent@process"`) {
		t.Fatalf("profil lang attendu apres reconciliation, recu : %s", repLang)
	}
}

// TestDemarrerProfilInvalideEchoue : une configuration portant un profil
// inconnu doit faire echouer le demarrage (fail-closed), pas etre ignoree
// (reception A_CORRIGER de la PR #169, point 2).
func TestDemarrerProfilInvalideEchoue(t *testing.T) {
	cfg := configTest()
	cfg.Participants[1].Profil = "bogus"
	if _, err := Démarrer(cfg, &allocateurTest{}); err == nil {
		t.Fatal("un profil inconnu dans la configuration doit faire echouer le demarrage")
	}
}
