// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Recettes T3 : journal d'appels, reprise et idempotence. Interruptions
// simulées AVANT émission (RESERVE orphelin), APRÈS admission (EMIS) et
// réémission de la même clé (jamais de seconde exécution côté service,
// contrat SPEC-COORD-LANG-APPEL-01). Aucun PASS sans exécution :
// go test ./coordconnect/ -race -count=1
package coordconnect

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	lang "github.com/dbouzon/coord-public/coord-connect/v0.6/internal/coordlang"
	rail "github.com/dbouzon/coord-public/coord-connect/v0.6/internal/coordrail"

	_ "modernc.org/sqlite" // driver du registre d'appels
)

// bancSession : banc réel in-process avec service d'appel à compteur
// d'exécutions et registre d'appels exposé pour les états RUNNING
// préparés (interruption côté service entre effet et persistance).
type bancSession struct {
	cfg      Config
	carte    Carte
	reg      *lang.RegistreAppels
	appels   *int32
	journal  string
	echecSvc string // opération dont le service rend un code d'erreur
}

func nouveauBancSession(t *testing.T) *bancSession {
	t.Helper()
	dir := t.TempDir()
	jetonBrut := []byte("jeton-machine-atelier-b-0123456789abcdef")
	coord := rail.NouvelleCoordinatrice("atelier-a", rail.Jetons{"atelier-b": jetonBrut})

	bus, err := lang.NouveauBus(lang.Config{DB: filepath.Join(dir, "reg.sqlite")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = bus.Fermer() })
	bus.InscrireProcess("coord", []string{"coord@atelier-a"})
	bus.EmettreJeton("jeton-lang-service-banc", []string{"app@coord"}, time.Time{})

	reg, err := lang.OuvrirRegistreAppels(filepath.Join(dir, "appels.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reg.Fermer() })

	var compteur int32
	b := &bancSession{reg: reg, appels: &compteur, journal: filepath.Join(dir, "journal.jsonl")}
	e, err := coord.Enregistrer("coord", "coord@atelier-a", "coord-connect", "")
	if err != nil {
		t.Fatal(err)
	}
	e.AdaptateurAppel = rail.NouveauAdaptateurAppel(bus, reg, func(demandeur string, appel lang.ChargeAppel) (json.RawMessage, string) {
		atomic.AddInt32(b.appels, 1)
		if appel.Operation == b.echecSvc {
			return nil, "ERREUR_BANC"
		}
		return json.RawMessage(`{"echo":"` + appel.Operation + `","demandeur":"` + demandeur + `"}`), ""
	}, "jeton-lang-service-banc")
	go func() { _ = rail.ServirConnecteur(e) }()

	chemin := filepath.Join(dir, "jeton-machine")
	if err := os.WriteFile(chemin, jetonBrut, 0o600); err != nil {
		t.Fatal(err)
	}
	b.cfg = Config{Host: "127.0.0.1", Machine: "atelier-b", JetonChemin: chemin}
	b.carte = Carte{Nom: e.Nom, Adresse: e.Adresse, Type: e.Type, Octet: e.Octet, Port: e.Port}
	return b
}

func (b *bancSession) ouvrir(t *testing.T) *Session {
	t.Helper()
	s, err := OuvrirSession(b.cfg, b.carte, "app@coord", b.journal)
	if err != nil {
		t.Fatalf("ouvrir session : %v", err)
	}
	t.Cleanup(s.Fermer)
	return s
}

// insérerEntrée : écrit une entrée directement dans le journal (simulation
// d'un crash du client à un état donné), puis ferme le journal.
func insérerEntrée(t *testing.T, chemin, etat, requestID, arrivee string, charge json.RawMessage, deadline string) {
	t.Helper()
	j, err := ouvrirJournalAppels(chemin, 4096, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if err := j.reserver(requestID, arrivee, charge, deadline); err != nil {
		t.Fatal(err)
	}
	e := j.lire(requestID)
	e.Etat = etat
	if err := j.transition(e); err != nil {
		t.Fatal(err)
	}
	if err := j.fermer(); err != nil {
		t.Fatal(err)
	}
}

func chargeEcho(requestID string) json.RawMessage {
	raw, _ := json.Marshal(lang.ChargeAppel{
		Type: lang.TypeCallV1, RequestID: requestID, Operation: "demo.echo",
		Params: json.RawMessage(`{"x":1}`), DeadlineAt: time.Now().UTC().Add(time.Minute).Format(time.RFC3339),
	})
	return raw
}

// R5a : appel journalisé de bout en bout, entrée RESOLU, une exécution.
func TestSessionAppelRésolu(t *testing.T) {
	b := nouveauBancSession(t)
	s := b.ouvrir(t)
	res, err := s.Appel("coord@atelier-a", "demo.echo", json.RawMessage(`{"x":1}`), time.Minute)
	if err != nil {
		t.Fatalf("appel : %v", err)
	}
	if res.Status != lang.AppelRéussi {
		t.Fatalf("statut inattendu : %+v", res)
	}
	if n := atomic.LoadInt32(b.appels); n != 1 {
		t.Fatalf("exécutions : %d, 1 attendu", n)
	}
	e := s.journal.lire(res.RequestID)
	if e == nil || e.Etat != etatRésolu {
		t.Fatalf("état journal attendu RESOLU : %+v", e)
	}
}

// R5b : coupure AVANT émission (RESERVE orphelin) : la reprise rejoue,
// le service exécute exactement une fois.
func TestRepriseReserveOrphelin(t *testing.T) {
	b := nouveauBancSession(t)
	rid := nouveauID()
	insérerEntrée(t, b.journal, etatReserve, rid, "coord@atelier-a", chargeEcho(rid),
		time.Now().UTC().Add(time.Minute).Format(time.RFC3339))
	s := b.ouvrir(t)
	issues, err := s.Reprendre()
	if err != nil {
		t.Fatalf("reprendre : %v", err)
	}
	if len(issues) != 1 || issues[0].Status != lang.AppelRéussi {
		t.Fatalf("issues inattendues : %+v", issues)
	}
	if n := atomic.LoadInt32(b.appels); n != 1 {
		t.Fatalf("exécutions : %d, 1 attendu", n)
	}
	if e := s.journal.lire(rid); e == nil || e.Etat != etatRésolu {
		t.Fatalf("état journal attendu RESOLU : %+v", e)
	}
}

// R5c : coupure APRÈS admission (EMIS) : la reprise ré-émet la même clé,
// le service ne ré-exécute PAS (réponse enregistrée), entrée RESOLU.
func TestRepriseEmisSansRéexécution(t *testing.T) {
	b := nouveauBancSession(t)
	s := b.ouvrir(t)
	res, err := s.Appel("coord@atelier-a", "demo.echo", json.RawMessage(`{"x":1}`), time.Minute)
	if err != nil {
		t.Fatalf("appel initial : %v", err)
	}
	// Simulation d'un crash après admission : l'entrée repasse EMIS
	// (le résultat a été lu puis perdu par le processus).
	e := s.journal.lire(res.RequestID)
	e.Etat = etatEmis
	if err := s.journal.transition(e); err != nil {
		t.Fatal(err)
	}
	issues, err := s.Reprendre()
	if err != nil {
		t.Fatalf("reprendre : %v", err)
	}
	if len(issues) != 1 || issues[0].Status != lang.AppelRéussi {
		t.Fatalf("issues inattendues : %+v", issues)
	}
	if n := atomic.LoadInt32(b.appels); n != 1 {
		t.Fatalf("exécutions : %d, 1 attendu (aucune ré-exécution)", n)
	}
	if e := s.journal.lire(res.RequestID); e.Etat != etatRésolu {
		t.Fatalf("état journal attendu RESOLU : %s", e.Etat)
	}
}

// R5d : UNKNOWN au-delà de l'échéance (appel RUNNING côté service, sans
// résultat terminal) -> INCERTAIN terminal explicite, sans ré-exécution.
func TestRepriseIncertainAprèsÉchéance(t *testing.T) {
	b := nouveauBancSession(t)
	rid := nouveauID()
	// Appel admis et RUNNING côté service (effet en cours, résultat non
	// persisté) : inscription directe dans le registre d'appels.
	emp, err := lang.EmpreinteAppel("demo.echo", json.RawMessage(`{"x":1}`))
	if err != nil {
		t.Fatal(err)
	}
	passé := time.Now().UTC().Add(-time.Minute).Format(time.RFC3339)
	if _, _, expiré, err := b.reg.Enregistrer("app@coord", rid, emp, passé); err != nil || expiré {
		t.Fatalf("enregistrer : %v expiré=%v", err, expiré)
	}
	if _, err := b.reg.PasserRunning("app@coord", rid); err != nil {
		t.Fatal(err)
	}
	insérerEntrée(t, b.journal, etatEmis, rid, "coord@atelier-a", chargeEcho(rid), passé)
	s := b.ouvrir(t)
	issues, err := s.Reprendre()
	if err != nil {
		t.Fatalf("reprendre : %v", err)
	}
	if len(issues) != 1 || issues[0].Status != etatIncertain {
		t.Fatalf("issues inattendues : %+v", issues)
	}
	if n := atomic.LoadInt32(b.appels); n != 0 {
		t.Fatalf("exécutions : %d, 0 attendu (aucune ré-exécution)", n)
	}
	if e := s.journal.lire(rid); e.Etat != etatIncertain {
		t.Fatalf("état journal attendu INCERTAIN : %s", e.Etat)
	}
}

// R5e : même clé, empreinte différente -> REQUEST_CONFLICT, entrée ECHEC
// terminale, sans nouvel appel.
func TestRepriseConflitAppel(t *testing.T) {
	b := nouveauBancSession(t)
	s := b.ouvrir(t)
	res, err := s.Appel("coord@atelier-a", "demo.echo", json.RawMessage(`{"x":1}`), time.Minute)
	if err != nil {
		t.Fatalf("appel initial : %v", err)
	}
	// EMIS avec la même clé mais des params divergents.
	e := s.journal.lire(res.RequestID)
	e.Etat = etatEmis
	e.Charge, _ = json.Marshal(lang.ChargeAppel{
		Type: lang.TypeCallV1, RequestID: res.RequestID, Operation: "demo.echo",
		Params: json.RawMessage(`{"x":2}`), DeadlineAt: time.Now().UTC().Add(time.Minute).Format(time.RFC3339),
	})
	if err := s.journal.transition(e); err != nil {
		t.Fatal(err)
	}
	issues, err := s.Reprendre()
	if err != nil {
		t.Fatalf("reprendre : %v", err)
	}
	if len(issues) != 1 || issues[0].Status != lang.AppelÉchoué || issues[0].Code != lang.CodeConflitAppel {
		t.Fatalf("issues inattendues : %+v", issues)
	}
	if n := atomic.LoadInt32(b.appels); n != 1 {
		t.Fatalf("exécutions : %d, 1 attendu", n)
	}
	if e := s.journal.lire(res.RequestID); e.Etat != etatÉchec {
		t.Fatalf("état journal attendu ECHEC : %s", e.Etat)
	}
}

// Échec applicatif du service : trame ECHEC, entrée ECHEC terminale.
func TestSessionAppelÉchec(t *testing.T) {
	b := nouveauBancSession(t)
	b.echecSvc = "demo.plante"
	s := b.ouvrir(t)
	res, err := s.Appel("coord@atelier-a", "demo.plante", json.RawMessage(`{}`), time.Minute)
	if err != nil {
		t.Fatalf("appel : %v", err)
	}
	if res.Status != lang.AppelÉchoué || res.Code != "ERREUR_BANC" {
		t.Fatalf("issue inattendue : %+v", res)
	}
	if e := s.journal.lire(res.RequestID); e.Etat != etatÉchec {
		t.Fatalf("état journal attendu ECHEC : %s", e.Etat)
	}
}

// Verrou d'instance : deux sessions sur le même journal refusées.
func TestSessionVerrouOccupe(t *testing.T) {
	b := nouveauBancSession(t)
	s := b.ouvrir(t)
	defer s.Fermer()
	if _, err := OuvrirSession(b.cfg, b.carte, "app@coord", b.journal); !errors.Is(err, ErrVerrouOccupe) {
		t.Fatalf("attendu VERROU_OCCUPE, obtenu : %v", err)
	}
}

// Journal non conforme : ouverture refusée (fail-closed, aucune réparation).
func TestSessionJournalInvalide(t *testing.T) {
	b := nouveauBancSession(t)
	if err := os.WriteFile(b.journal, []byte("pas du json\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OuvrirSession(b.cfg, b.carte, "app@coord", b.journal); !errors.Is(err, ErrJournalInvalide) {
		t.Fatalf("attendu JOURNAL_INVALIDE, obtenu : %v", err)
	}
}

// Dernière ligne tronquée (crash avant fsync) : ignorée, ouverture OK.
func TestSessionJournalLigneTronquée(t *testing.T) {
	b := nouveauBancSession(t)
	rid := nouveauID()
	insérerEntrée(t, b.journal, etatRésolu, rid, "coord@atelier-a", chargeEcho(rid),
		time.Now().UTC().Add(time.Minute).Format(time.RFC3339))
	f, err := os.OpenFile(b.journal, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(`{"schema_version":1,"request_id":"tr`); err != nil { // sans \n
		t.Fatal(err)
	}
	f.Close()
	s := b.ouvrir(t)
	if got := len(s.EnAttente()); got != 0 {
		t.Fatalf("entrées en attente : %d, 0 attendu", got)
	}
	if e := s.journal.lire(rid); e == nil || e.Etat != etatRésolu {
		t.Fatalf("l'entrée RESOLU doit survivre : %+v", e)
	}
}

// Concurrence : appels parallèles distincts sur une même session.
func TestSessionAppelsConcurrents(t *testing.T) {
	b := nouveauBancSession(t)
	s := b.ouvrir(t)
	const n = 4
	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errs[i] = s.Appel("coord@atelier-a", "demo.echo", json.RawMessage(`{"x":1}`), time.Minute)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("appel %d : %v", i, err)
		}
	}
	if got := atomic.LoadInt32(b.appels); got != n {
		t.Fatalf("exécutions : %d, %d attendus", got, n)
	}
	if restants := len(s.EnAttente()); restants != 0 {
		t.Fatalf("entrées en attente : %d, 0 attendu", restants)
	}
}
