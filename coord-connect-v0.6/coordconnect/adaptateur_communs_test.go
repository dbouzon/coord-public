// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Recette d'adoption M-COORD-COMMUN-01 J4/T5 : l'adaptateur local expose
// le contrat commun coordcommun.Reprise sur le journal d'appels Connect
// SANS changer le stockage (B2). Invariants du contrat T3 :
// conflit d'empreinte refusé, passage unique RESERVE->EMIS, terminal
// jamais quitté, fail-closed sur identifiants vides. Aucun PASS sans
// exécution : go test ./coordconnect/ -race -count=1
package coordconnect

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	coordcommun "github.com/dbouzon/coord-public/coord-commun-v0.3/coordcommun"
)

func nouvelAdaptateurTest(t *testing.T) coordcommun.Reprise {
	t.Helper()
	j, err := ouvrirJournalAppels(filepath.Join(t.TempDir(), "journal.jsonl"), 4096, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = j.fermer() })
	return &adaptateurReprise{journal: j}
}

// R-ADO-1 : réservation durable, empreinte dérivée de la charge,
// idempotence même empreinte, conflit d'empreinte refusé.
func TestAdo1ReserverConflit(t *testing.T) {
	a := nouvelAdaptateurTest(t)
	charge := []byte(`{"operation":"info"}`)
	empreinte := coordcommun.Empreinte256(charge)
	e, err := a.Reserver("req-1", empreinte, charge, "")
	if err != nil {
		t.Fatal(err)
	}
	if e.Etat != coordcommun.EtatReserve || e.Cle != "req-1" || e.Empreinte != empreinte {
		t.Fatalf("entrée réservation inattendue : %+v", e)
	}
	// Idempotence : même clé, même empreinte = entrée existante rendue.
	e2, err := a.Reserver("req-1", empreinte, charge, "")
	if err != nil {
		t.Fatal(err)
	}
	if e2.CreeLe != e.CreeLe {
		t.Fatal("la réservation idempotente a réécrit l'entrée")
	}
	// Conflit : même clé, autre empreinte = refus.
	if _, err := a.Reserver("req-1", coordcommun.Empreinte256([]byte(`{"operation":"autre"}`)), charge, ""); !errors.Is(err, coordcommun.ErrConflitIdentifiant) {
		t.Fatalf("conflit d'empreinte non refusé : %v", err)
	}
}

// R-ADO-2 : passage unique RESERVE -> EMIS ; re-émission refusée.
func TestAdo2MarquerEmisUnique(t *testing.T) {
	a := nouvelAdaptateurTest(t)
	charge := []byte(`{"operation":"info"}`)
	if _, err := a.Reserver("req-2", coordcommun.Empreinte256(charge), charge, ""); err != nil {
		t.Fatal(err)
	}
	if err := a.MarquerEmis("req-2"); err != nil {
		t.Fatal(err)
	}
	e, err := a.Consulter("req-2")
	if err != nil || e.Etat != coordcommun.EtatEmis {
		t.Fatalf("état après émission : %+v err=%v", e, err)
	}
	if err := a.MarquerEmis("req-2"); !errors.Is(err, coordcommun.ErrTransitionInvalide) {
		t.Fatalf("re-marquage EMIS admis : %v", err)
	}
	if err := a.MarquerEmis("inconnue"); !errors.Is(err, coordcommun.ErrEntreeInconnue) {
		t.Fatalf("clé inconnue admise : %v", err)
	}
}

// R-ADO-3 : terminal jamais quitté ; état non terminal refusé.
func TestAdo3TerminerTerminal(t *testing.T) {
	a := nouvelAdaptateurTest(t)
	charge := []byte(`{"operation":"info"}`)
	if _, err := a.Reserver("req-3", coordcommun.Empreinte256(charge), charge, ""); err != nil {
		t.Fatal(err)
	}
	if err := a.Terminer("req-3", coordcommun.EtatResolu, "ok"); err != nil {
		t.Fatal(err)
	}
	if err := a.Terminer("req-3", coordcommun.EtatEchec, "re-terminé"); !errors.Is(err, coordcommun.ErrEntreeTerminale) {
		t.Fatalf("entrée terminale re-terminée : %v", err)
	}
	if err := a.Terminer("req-3", coordcommun.EtatReserve, "non terminal"); !errors.Is(err, coordcommun.ErrTransitionInvalide) {
		t.Fatalf("état non terminal accepté : %v", err)
	}
}

// R-ADO-4 : EnAttente ne rend que les non terminales ; échéance
// dépassée détectée par le contrat commun (fail-closed).
func TestAdo4EnAttenteEcheance(t *testing.T) {
	a := nouvelAdaptateurTest(t)
	charge := []byte(`{"operation":"info"}`)
	passe := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)
	if _, err := a.Reserver("req-4", coordcommun.Empreinte256(charge), charge, passe); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Reserver("req-5", coordcommun.Empreinte256(charge), charge, ""); err != nil {
		t.Fatal(err)
	}
	if err := a.Terminer("req-5", coordcommun.EtatResolu, "ok"); err != nil {
		t.Fatal(err)
	}
	attente := a.EnAttente()
	if len(attente) != 1 || attente[0].Cle != "req-4" {
		t.Fatalf("EnAttente inattendu : %+v", attente)
	}
	if !coordcommun.EcheanceDepassee(&attente[0]) {
		t.Fatal("échéance passée non détectée")
	}
}

// R-ADO-5 : fail-closed, identifiants vides et clés inconnues refusés.
func TestAdo5FailClosed(t *testing.T) {
	a := nouvelAdaptateurTest(t)
	charge := []byte(`{}`)
	if _, err := a.Reserver("", "e", charge, ""); !errors.Is(err, coordcommun.ErrIdentifiantVide) {
		t.Fatalf("clé vide admise : %v", err)
	}
	if _, err := a.Reserver("k", "  ", charge, ""); !errors.Is(err, coordcommun.ErrEmpreinteVide) {
		t.Fatalf("empreinte vide admise : %v", err)
	}
	if _, err := a.Consulter("absente"); !errors.Is(err, coordcommun.ErrEntreeInconnue) {
		t.Fatalf("consultation inconnue admise : %v", err)
	}
}

// R-ADO-6 : au plus une première émission par clé sous concurrence
// (8 goroutines, une seule passe RESERVE -> EMIS).
func TestAdo6ConcurrenceEmis(t *testing.T) {
	a := nouvelAdaptateurTest(t)
	charge := []byte(`{}`)
	if _, err := a.Reserver("req-6", coordcommun.Empreinte256(charge), charge, ""); err != nil {
		t.Fatal(err)
	}
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		go func() { errs <- a.MarquerEmis("req-6") }()
	}
	passes := 0
	for i := 0; i < 8; i++ {
		if err := <-errs; err == nil {
			passes++
		} else if !errors.Is(err, coordcommun.ErrTransitionInvalide) {
			t.Fatalf("erreur concurrence inattendue : %v", err)
		}
	}
	if passes != 1 {
		t.Fatalf("premières émissions : %d (attendu 1)", passes)
	}
}
