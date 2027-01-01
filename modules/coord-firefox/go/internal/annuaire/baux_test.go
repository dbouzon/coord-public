// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Tests du contrat commun : politique (refus par défaut) et baux
// (SPEC-COORD-ANNUAIRE-01 §4, §6, §8, §10). Horloge injectée, allocateur
// factice ; aucun secret, aucun port réel.

package annuaire

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

// allocateurFactice : compte les allocations et attribue des ports fictifs.
type allocateurFactice struct {
	mu       sync.Mutex
	appels   int
	prochain int
	liberes  []string
	refuser  bool
}

func (f *allocateurFactice) AllouerListener(cible, profil, usage string) (Endpoint, uint64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.refuser {
		return Endpoint{}, 0, fmt.Errorf("plage épuisée")
	}
	f.appels++
	f.prochain++
	return Endpoint{Host: "127.0.0.1", Port: 49152 + f.prochain}, uint64(f.appels), nil
}

func (f *allocateurFactice) LibererListener(cible, profil, usage string, generation uint64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.liberes = append(f.liberes, fmt.Sprintf("%s|%d", cible, generation))
}

// annuaireTest : annuaire en mémoire avec horloge contrôlée, politique et
// allocateur factice.
type horlogeTest struct {
	mu  sync.Mutex
	now time.Time
}

func (h *horlogeTest) Horloge() time.Time {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.now
}

func (h *horlogeTest) Avancer(d time.Duration) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.now = h.now.Add(d)
}

func nouvelAnnuaireTest(t *testing.T) (*Annuaire, *horlogeTest, *allocateurFactice) {
	t.Helper()
	h := &horlogeTest{now: time.Date(2026, 12, 17, 18, 0, 0, 0, time.UTC)}
	a := Nouveau().AvecHorloge(h.Horloge)
	alloc := &allocateurFactice{prochain: 0}
	a.AvecAllocateur(alloc)
	pol := NouvellePolitique()
	pol.Definir("agent@process", &Droits{
		Lecture:   true,
		Partage:   true,
		Connexion: map[string]map[string]bool{"coord-annuaire@manager": {ProfilLang: true, ProfilRail: true}},
	})
	pol.Definir("dedie@process", &Droits{
		Lecture:       true,
		Partage:       true,
		CreationDedie: true,
		Connexion:     map[string]map[string]bool{"coord-annuaire@manager": {ProfilRail: true}},
	})
	a.DefinirPolitique(pol)
	if err := a.Inscrire("service", "coord-annuaire@manager", "Annuaire"); err != nil {
		t.Fatal(err)
	}
	if err := a.Inscrire("ai_connector", "agent@process", "Agent"); err != nil {
		t.Fatal(err)
	}
	return a, h, alloc
}

func TestPolitiqueRefusParDefaut(t *testing.T) {
	pol := NouvellePolitique()
	if pol.PeutLire("inconnu@x") || pol.PeutConnecter("inconnu@x", "c@m", ProfilLang) || pol.PeutUtiliser("inconnu@x", UsageShared) {
		t.Fatal("refus par défaut violé")
	}
	pol.Definir("a@x", &Droits{Lecture: true, Partage: true, Connexion: map[string]map[string]bool{"c@m": {ProfilLang: true}}})
	if !pol.PeutLire("a@x") || !pol.PeutConnecter("a@x", "c@m", ProfilLang) {
		t.Fatal("droit attendu absent")
	}
	if pol.PeutConnecter("a@x", "c@m", ProfilRail) {
		t.Fatal("profil non autorisé doit être refusé")
	}
	if pol.PeutUtiliser("a@x", UsageDedie) {
		t.Fatal("dedicated sans droit supplémentaire doit être refusé")
	}
	pol.Revoquer("a@x")
	if pol.PeutLire("a@x") {
		t.Fatal("révocation non appliquée")
	}
}

func TestDemanderBailOK(t *testing.T) {
	a, h, alloc := nouvelAnnuaireTest(t)
	b, ea := a.DemanderBail("req-1", "agent@process", "coord-annuaire@manager", ProfilLang, UsageShared, 0)
	if ea != nil {
		t.Fatalf("refus inattendu : %v", ea)
	}
	if len(b.AllocationID) != 32 {
		t.Fatalf("allocation_id doit faire 128 bits hex, reçu %q", b.AllocationID)
	}
	if b.Endpoint.Port == 0 {
		t.Fatal("aucun endpoint publié")
	}
	if d := b.ExpiresAt.Sub(h.Horloge()); d != 90*time.Second {
		t.Fatalf("TTL défaut 90 s attendu, reçu %v", d)
	}
	if alloc.appels != 1 {
		t.Fatalf("allocateur appelé %d fois", alloc.appels)
	}
}

func TestDemanderBailTTLPlafond(t *testing.T) {
	a, h, _ := nouvelAnnuaireTest(t)
	b, ea := a.DemanderBail("req-1", "agent@process", "coord-annuaire@manager", ProfilRail, UsageShared, 9999)
	if ea != nil {
		t.Fatalf("refus inattendu : %v", ea)
	}
	if d := b.ExpiresAt.Sub(h.Horloge()); d != 300*time.Second {
		t.Fatalf("TTL plafonné à 300 s attendu, reçu %v", d)
	}
}

func TestDemanderBailCibleInvisible(t *testing.T) {
	a, _, _ := nouvelAnnuaireTest(t)
	_, ea := a.DemanderBail("req-1", "agent@process", "invisible@x", ProfilLang, UsageShared, 90)
	if ea == nil || ea.Code != CodeNotFound {
		t.Fatalf("NOT_FOUND attendu, reçu %v", ea)
	}
}

func TestDemanderBailSansDroit(t *testing.T) {
	a, _, _ := nouvelAnnuaireTest(t)
	_, ea := a.DemanderBail("req-1", "inconnu@x", "coord-annuaire@manager", ProfilLang, UsageShared, 90)
	if ea == nil || ea.Code != CodeNotAuthorized {
		t.Fatalf("NOT_AUTHORIZED attendu, reçu %v", ea)
	}
	_, ea = a.DemanderBail("req-1", "agent@process", "coord-annuaire@manager", ProfilLang, UsageDedie, 90)
	if ea == nil || ea.Code != CodeNotAuthorized {
		t.Fatalf("dedicated sans droit attendu NOT_AUTHORIZED, reçu %v", ea)
	}
}

func TestDemanderBailInvalide(t *testing.T) {
	a, _, _ := nouvelAnnuaireTest(t)
	if _, ea := a.DemanderBail("", "agent@process", "coord-annuaire@manager", ProfilLang, UsageShared, 90); ea == nil || ea.Code != CodeInvalidRequest {
		t.Fatalf("request_id vide : INVALID_REQUEST attendu, reçu %v", ea)
	}
	if _, ea := a.DemanderBail("r", "agent@process", "coord-annuaire@manager", "inconnu", UsageShared, 90); ea == nil || ea.Code != CodeInvalidRequest {
		t.Fatalf("profil inconnu : INVALID_REQUEST attendu, reçu %v", ea)
	}
}

func TestDemanderBailSansAllocateur(t *testing.T) {
	a, _, _ := nouvelAnnuaireTest(t)
	a2 := Nouveau()
	a2.DefinirPolitique(a.Politique())
	if err := a2.Inscrire("service", "coord-annuaire@manager", "Annuaire"); err != nil {
		t.Fatal(err)
	}
	_, ea := a2.DemanderBail("r", "agent@process", "coord-annuaire@manager", ProfilLang, UsageShared, 90)
	if ea == nil || ea.Code != CodeResourceExhausted {
		t.Fatalf("RESOURCE_EXHAUSTED attendu sans allocateur, reçu %v", ea)
	}
}

func TestRequestIDIdempotenceEtConflit(t *testing.T) {
	a, _, _ := nouvelAnnuaireTest(t)
	b1, ea := a.DemanderBail("req-1", "agent@process", "coord-annuaire@manager", ProfilLang, UsageShared, 90)
	if ea != nil {
		t.Fatal(ea)
	}
	b2, ea := a.DemanderBail("req-1", "agent@process", "coord-annuaire@manager", ProfilLang, UsageShared, 90)
	if ea != nil {
		t.Fatal(ea)
	}
	if b1.AllocationID != b2.AllocationID {
		t.Fatal("répétition identique doit retourner le même bail")
	}
	_, ea = a.DemanderBail("req-1", "agent@process", "coord-annuaire@manager", ProfilRail, UsageShared, 90)
	if ea == nil || ea.Code != CodeConflict {
		t.Fatalf("contenu différent : CONFLICT attendu, reçu %v", ea)
	}
}

func TestBailPartageListener(t *testing.T) {
	a, _, alloc := nouvelAnnuaireTest(t)
	b1, _ := a.DemanderBail("r1", "agent@process", "coord-annuaire@manager", ProfilLang, UsageShared, 90)
	b2, _ := a.DemanderBail("r2", "agent@process", "coord-annuaire@manager", ProfilLang, UsageShared, 90)
	if alloc.appels != 1 {
		t.Fatalf("listener shared réutilisé : 1 allocation attendue, %d reçues", alloc.appels)
	}
	if b1.Endpoint != b2.Endpoint {
		t.Fatal("même endpoint partagé attendu")
	}
	if b1.AllocationID == b2.AllocationID {
		t.Fatal("identités de session distinctes exigées")
	}
}

func TestLibererBail(t *testing.T) {
	a, _, _ := nouvelAnnuaireTest(t)
	b, _ := a.DemanderBail("r1", "agent@process", "coord-annuaire@manager", ProfilLang, UsageShared, 90)
	if ea := a.LibererBail("autre@x", b.AllocationID); ea == nil || ea.Code != CodeNotAuthorized {
		t.Fatalf("non-propriétaire : NOT_AUTHORIZED attendu, reçu %v", ea)
	}
	if ea := a.LibererBail("agent@process", "inconnu"); ea == nil || ea.Code != CodeNotFound {
		t.Fatalf("allocation inconnue : NOT_FOUND attendu, reçu %v", ea)
	}
	if ea := a.LibererBail("agent@process", b.AllocationID); ea != nil {
		t.Fatalf("libération propriétaire refusée : %v", ea)
	}
	if ea := a.LibererBail("agent@process", b.AllocationID); ea != nil {
		t.Fatalf("libération idempotente doit retourner OK, reçu %v", ea)
	}
	if _, ea := a.VerifierBail(b.AllocationID, "agent@process", "coord-annuaire@manager", ProfilLang); ea == nil || ea.Code != CodeAllocationExpired {
		t.Fatalf("bail libéré : ALLOCATION_EXPIRED attendu au HELLO, reçu %v", ea)
	}
}

func TestBailExpiration(t *testing.T) {
	a, h, _ := nouvelAnnuaireTest(t)
	b, _ := a.DemanderBail("r1", "agent@process", "coord-annuaire@manager", ProfilLang, UsageShared, 90)
	h.Avancer(91 * time.Second)
	if _, ea := a.VerifierBail(b.AllocationID, "agent@process", "coord-annuaire@manager", ProfilLang); ea == nil || ea.Code != CodeAllocationExpired {
		t.Fatalf("bail expiré : ALLOCATION_EXPIRED attendu, reçu %v", ea)
	}
	_, ea := a.DemanderBail("r1", "agent@process", "coord-annuaire@manager", ProfilLang, UsageShared, 90)
	if ea == nil || ea.Code != CodeAllocationExpired {
		t.Fatalf("request_id après expiration : ALLOCATION_EXPIRED attendu, reçu %v", ea)
	}
	b2, ea := a.DemanderBail("r2", "agent@process", "coord-annuaire@manager", ProfilLang, UsageShared, 90)
	if ea != nil {
		t.Fatal(ea)
	}
	if b2.AllocationID == b.AllocationID {
		t.Fatal("nouvelle allocation ne doit jamais réutiliser l'identité d'une session existante")
	}
}

func TestRevocationInvalidateBaux(t *testing.T) {
	a, _, _ := nouvelAnnuaireTest(t)
	if err := a.Inscrire("ai_connector", "victime@process", "Victime"); err != nil {
		t.Fatal(err)
	}
	a.Politique().Definir("victime@process", &Droits{
		Lecture: true, Partage: true,
		Connexion: map[string]map[string]bool{"coord-annuaire@manager": {ProfilLang: true}},
	})
	b, ea := a.DemanderBail("r1", "victime@process", "coord-annuaire@manager", ProfilLang, UsageShared, 90)
	if ea != nil {
		t.Fatal(ea)
	}
	if ea := a.RevoquerParticipant("victime@process"); ea != nil {
		t.Fatal(ea)
	}
	if _, ea := a.VerifierBail(b.AllocationID, "victime@process", "coord-annuaire@manager", ProfilLang); ea == nil {
		t.Fatal("bail révoqué : refus attendu au HELLO")
	}
	if _, ea := a.DemanderBail("r2", "victime@process", "coord-annuaire@manager", ProfilLang, UsageShared, 90); ea == nil || ea.Code != CodeNotAuthorized {
		t.Fatalf("droits révoqués : NOT_AUTHORIZED attendu, reçu %v", ea)
	}
}

func TestBauxConcurrence(t *testing.T) {
	a, _, alloc := nouvelAnnuaireTest(t)
	const n = 32
	ids := make([]string, n)
	var wg sync.WaitGroup
	errs := make([]*ErreurAnnuaire, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			b, ea := a.DemanderBail(fmt.Sprintf("r%d", i), "agent@process", "coord-annuaire@manager", ProfilLang, UsageShared, 90)
			if ea == nil {
				ids[i] = b.AllocationID
			} else {
				errs[i] = ea
			}
		}(i)
	}
	wg.Wait()
	vus := map[string]bool{}
	for i := 0; i < n; i++ {
		if errs[i] != nil {
			t.Fatalf("refus inattendu : %v", errs[i])
		}
		if vus[ids[i]] {
			t.Fatal("allocation_id dupliqué en concurrence")
		}
		vus[ids[i]] = true
	}
	if alloc.appels != 1 {
		t.Fatalf("deux demandes concurrentes ne doivent pas créer deux listeners shared : %d allocations", alloc.appels)
	}
}

func TestPersistanceBauxEtEpoch(t *testing.T) {
	chemin := t.TempDir() + "/annuaire.db"
	a, err := Ouvrir(chemin)
	if err != nil {
		t.Fatal(err)
	}
	alloc := &allocateurFactice{}
	a.AvecAllocateur(alloc)
	pol := NouvellePolitique()
	pol.Definir("agent@process", &Droits{Lecture: true, Partage: true,
		Connexion: map[string]map[string]bool{"coord-annuaire@manager": {ProfilLang: true}}})
	a.DefinirPolitique(pol)
	if err := a.Inscrire("service", "coord-annuaire@manager", "Annuaire"); err != nil {
		t.Fatal(err)
	}
	b, ea := a.DemanderBail("r1", "agent@process", "coord-annuaire@manager", ProfilLang, UsageShared, 90)
	if ea != nil {
		t.Fatal(ea)
	}
	if err := a.Fermer(); err != nil {
		t.Fatal(err)
	}
	// Redémarrage : les baux de l'ancienne génération sont invalidés.
	a2, err := Ouvrir(chemin)
	if err != nil {
		t.Fatal(err)
	}
	defer a2.Fermer()
	if _, ea := a2.VerifierBail(b.AllocationID, "agent@process", "coord-annuaire@manager", ProfilLang); ea == nil {
		t.Fatal("bail de l'ancienne génération doit être invalidé au redémarrage")
	}
	if a2.epoch != a.epoch+1 {
		t.Fatalf("epoch incrémenté attendu : %d -> %d", a.epoch, a2.epoch)
	}
	// La fiche, elle, est rechargée.
	if _, ea := a2.DemanderBail("r9", "agent@process", "coord-annuaire@manager", ProfilLang, UsageShared, 90); ea != nil {
		t.Logf("nouveau bail après redémarrage refusé (allocateur absent) : %v", ea)
	}
}
