// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package mission

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

func ouvrirRegistreTest(t *testing.T) *RegistreMetier {
	t.Helper()
	r, err := OuvrirRegistreMetier(filepath.Join(t.TempDir(), "reservations.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Fermer() })
	return r
}

func TestLookupTrouveApresEnregistrement(t *testing.T) {
	r := ouvrirRegistreTest(t)
	cree, err := r.Enregistrer("owner-1", "cle-1", "emp-1", "job-1", "RUNNING", json.RawMessage(`{"instance_id":"i-1"}`))
	if err != nil || !cree {
		t.Fatalf("enregistrement: cree=%v err=%v", cree, err)
	}
	res, err := r.Lookup("owner-1", "cle-1", "emp-1")
	if err != nil {
		t.Fatal(err)
	}
	if res.Code != LookupTrouve || res.JobID != "job-1" || res.Etat != "RUNNING" {
		t.Fatalf("résultat inattendu: %+v", res)
	}
}

func TestLookupConflitEmpreinte(t *testing.T) {
	r := ouvrirRegistreTest(t)
	if _, err := r.Enregistrer("owner-1", "cle-1", "emp-1", "job-1", "RUNNING", nil); err != nil {
		t.Fatal(err)
	}
	res, err := r.Lookup("owner-1", "cle-1", "emp-2")
	if err != nil {
		t.Fatal(err)
	}
	if res.Code != LookupConflit {
		t.Fatalf("conflit attendu, obtenu %+v", res)
	}
}

func TestLookupInconnuEtIsolation(t *testing.T) {
	r := ouvrirRegistreTest(t)
	if _, err := r.Enregistrer("owner-1", "cle-1", "emp-1", "job-1", "RUNNING", nil); err != nil {
		t.Fatal(err)
	}
	res, _ := r.Lookup("owner-2", "cle-1", "emp-1")
	if res.Code != LookupInconnu {
		t.Fatalf("isolation owner violée: %+v", res)
	}
	res, _ = r.Lookup("owner-1", "cle-2", "emp-1")
	if res.Code != LookupInconnu {
		t.Fatalf("clé inconnue: %+v", res)
	}
}

func TestLookupReconciliationSiMetadonneesIncompletes(t *testing.T) {
	r := ouvrirRegistreTest(t)
	if _, err := r.Enregistrer("owner-1", "cle-1", "emp-1", "", "", nil); err != nil {
		t.Fatal(err)
	}
	res, err := r.Lookup("owner-1", "cle-1", "emp-1")
	if err != nil {
		t.Fatal(err)
	}
	if res.Code != LookupReconciliation {
		t.Fatalf("réconciliation attendue, obtenu %+v", res)
	}
}

func TestReservationSansJobLanceReconciliation(t *testing.T) {
	r := ouvrirRegistreTest(t)
	// Crash après réservation, avant lancement Mission A : job_id vide.
	if _, err := r.Enregistrer("owner-1", "cle-1", "emp-1", "", "RESERVEE", nil); err != nil {
		t.Fatal(err)
	}
	res, err := r.Lookup("owner-1", "cle-1", "emp-1")
	if err != nil {
		t.Fatal(err)
	}
	if res.Code != LookupReconciliation {
		t.Fatalf("crash avant lancement: RECONCILIATION_REQUISE attendu, obtenu %+v", res)
	}
	// Liaison au vrai job Mission A, puis lecture correcte.
	if err := r.DefinirJob("owner-1", "cle-1", "job-reel-1", "RUNNING"); err != nil {
		t.Fatal(err)
	}
	res, _ = r.Lookup("owner-1", "cle-1", "emp-1")
	if res.Code != LookupTrouve || res.JobID != "job-reel-1" {
		t.Fatalf("après liaison: %+v", res)
	}
}

func TestEnregistrementDoubleCleNeReecritPas(t *testing.T) {
	r := ouvrirRegistreTest(t)
	if _, err := r.Enregistrer("owner-1", "cle-1", "emp-1", "job-1", "RUNNING", nil); err != nil {
		t.Fatal(err)
	}
	cree, err := r.Enregistrer("owner-1", "cle-1", "emp-1", "job-2", "RUNNING", nil)
	if err != nil {
		t.Fatal(err)
	}
	if cree {
		t.Fatal("la seconde réservation doit perdre (clé déjà connue)")
	}
	res, _ := r.Lookup("owner-1", "cle-1", "emp-1")
	if res.JobID != "job-1" {
		t.Fatalf("job original attendu, obtenu %+v", res)
	}
}
