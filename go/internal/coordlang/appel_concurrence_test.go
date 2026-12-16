// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordlang

// Recettes de concurrence du registre d'appel (SPEC-COORD-LANG-APPEL-01 §3,
// écarts de revue PR #120) : purge concurrente vs enregistrement, écriture
// terminale sur zéro ligne, purge des appels en cours.

import (
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func regTest(t *testing.T) *RegistreAppels {
	t.Helper()
	reg, err := OuvrirRegistreAppels(filepath.Join(t.TempDir(), "appels.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reg.Fermer() })
	return reg
}

// Écart 1 : purge concurrente d'une clé expirée — l'entrelacement
// check-tombstone / insert ne doit jamais recréer la ligne. Invariant
// testé en boucle sous -race : une clé purgée répond toujours expiré=true,
// jamais créé=true.
func TestEnregistrerPurgerConcurrents(t *testing.T) {
	reg := regTest(t)
	reg.Retention = 50 * time.Millisecond
	// le hook widen la fenêtre entre le contrôle de tombstone et l'insert ;
	// avec BEGIN IMMEDIATE, la purge concurrente attend la fin de la transaction.
	reg.HookApresCheckExpiré = func() { time.Sleep(5 * time.Millisecond) }
	for i := 0; i < 30; i++ {
		cle := fmt.Sprintf("req-%d", i)
		if _, créé, _, err := reg.Enregistrer("d", cle, "emp-"+cle, "2026-12-16T12:00:00Z"); err != nil || !créé {
			t.Fatalf("it %d : création initiale créé=%v err=%v", i, créé, err)
		}
		// ligne terminale : seule une ligne SUCCEEDED/FAILED est éligible à la purge
		if err := reg.Terminer("d", cle, AppelRéussi, `{"ok":true}`, ""); err != nil {
			t.Fatalf("it %d : %v", i, err)
		}
		time.Sleep(80 * time.Millisecond) // la ligne vieillit au-delà de la rétention
		var wg sync.WaitGroup
		wg.Add(2)
		var n int64
		var errP error
		go func() { defer wg.Done(); n, errP = reg.Purger(time.Now()) }()
		var créé2, expiré2 bool
		var errE error
		go func() {
			defer wg.Done()
			_, créé2, expiré2, errE = reg.Enregistrer("d", cle, "emp-"+cle, "2026-12-16T13:00:00Z")
		}()
		wg.Wait()
		if errP != nil || errE != nil {
			t.Fatalf("it %d : purge err=%v, enregistrer err=%v", i, errP, errE)
		}
		if créé2 {
			t.Fatalf("it %d : une clé purgée a été recréée (créé=true) malgré la tombstone", i)
		}
		if expiré2 && n == 0 {
			t.Fatalf("it %d : tombstone lue sans purge effectuée", i)
		}
		// après coup, la clé répond toujours expiré, jamais recréée
		_, créé3, expiré3, err := reg.Enregistrer("d", cle, "emp-"+cle, "2026-12-16T14:00:00Z")
		if err != nil || créé3 || !expiré3 {
			t.Fatalf("it %d : post-purge créé=%v expiré=%v err=%v", i, créé3, expiré3, err)
		}
	}
}

// Écart 2a : Terminer sur une clé absente (ou déjà terminale) échoue —
// un UPDATE à zéro ligne ne doit pas annoncer une persistance réussie.
func TestTerminerZeroLigne(t *testing.T) {
	reg := regTest(t)
	if err := reg.Terminer("d", "inconnu", AppelRéussi, `{}`, ""); err == nil {
		t.Fatal("Terminer sur clé absente : aucune erreur")
	}
	if _, créé, _, _ := reg.Enregistrer("d", "r", "e", "2026-12-16T12:00:00Z"); !créé {
		t.Fatal("création attendue")
	}
	if err := reg.Terminer("d", "r", AppelRéussi, `{"ok":true}`, ""); err != nil {
		t.Fatalf("premier Terminer : %v", err)
	}
	if err := reg.Terminer("d", "r", AppelÉchoué, "", "X"); err == nil {
		t.Fatal("second Terminer sur ligne déjà terminale : aucune erreur")
	}
}

// Écart 2b : la purge protège les appels en cours (ACCEPTED/RUNNING) ;
// seules les lignes terminales partent en tombstone.
func TestPurgerProtegeAppelsEnCours(t *testing.T) {
	reg := regTest(t)
	reg.Retention = 50 * time.Millisecond
	if _, créé, _, _ := reg.Enregistrer("d", "run", "e1", "2026-12-16T12:00:00Z"); !créé {
		t.Fatal("création attendue")
	}
	if ok, err := reg.PasserRunning("d", "run"); err != nil || !ok {
		t.Fatalf("passage RUNNING : ok=%v err=%v", ok, err)
	}
	if _, créé, _, _ := reg.Enregistrer("d", "acc", "e2", "2026-12-16T12:00:00Z"); !créé {
		t.Fatal("création attendue")
	}
	if _, créé, _, _ := reg.Enregistrer("d", "ok", "e3", "2026-12-16T12:00:00Z"); !créé {
		t.Fatal("création attendue")
	}
	if err := reg.Terminer("d", "ok", AppelRéussi, `{"ok":true}`, ""); err != nil {
		t.Fatal(err)
	}
	time.Sleep(80 * time.Millisecond)
	n, err := reg.Purger(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("purge : n=%d, attendu 1 (seule la ligne terminale)", n)
	}
	if _, connu, _ := reg.Consulter("d", "run"); !connu {
		t.Fatal("appel RUNNING purgé malgré la protection")
	}
	if _, connu, _ := reg.Consulter("d", "acc"); !connu {
		t.Fatal("appel ACCEPTED purgé malgré la protection")
	}
	if _, connu, _ := reg.Consulter("d", "ok"); connu {
		t.Fatal("ligne terminale encore active après purge")
	}
}
