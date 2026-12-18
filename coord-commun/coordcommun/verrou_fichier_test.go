// Copyright © 2026 Denis Bouzon — licence du dépôt (AGPL-3.0 ou option commerciale).

// Recette du noyau VerrouillerFichier (v0.3.2, adoption verrou A2A,
// M-COORD-COMMUN-01) : fail-closed sur verrou déjà tenu, reprise après
// libération, cohérence avec le contrat AcquerirVerrou.
// go test ./coordcommun/ -race -count=1

//go:build !windows

package coordcommun

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// R-VF-1 : acquisition sur fichier libre, libération, re-acquisition.
func TestRVF1AcquisitionLibre(t *testing.T) {
	chemin := filepath.Join(t.TempDir(), "verrou.lock")
	f, err := os.OpenFile(chemin, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := VerrouillerFichier(f); err != nil {
		t.Fatal(err)
	}
	if err := DeverrouillerFichier(f); err != nil {
		t.Fatal(err)
	}
	if err := VerrouillerFichier(f); err != nil {
		t.Fatal(err)
	}
}

// R-VF-2 : verrou déjà tenu (même fichier, autre descripteur) = erreur
// immédiate, jamais d'attente (fail-closed).
func TestRVF2DejaTenuRefuse(t *testing.T) {
	chemin := filepath.Join(t.TempDir(), "verrou.lock")
	a, err := os.OpenFile(chemin, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if err := VerrouillerFichier(a); err != nil {
		t.Fatal(err)
	}
	b, err := os.OpenFile(chemin, os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if err := VerrouillerFichier(b); err == nil {
		t.Fatal("verrou déjà tenu : acquisition admise")
	}
}

// R-VF-3 : cohérence avec le contrat AcquerirVerrou (même noyau) :
// un verrou tenu par VerrouillerFichier rend AcquerirVerrou refusé
// (ErrVerrouOccupe) et réciproquement.
func TestRVF3CoherenceContrat(t *testing.T) {
	dir := t.TempDir()
	chemin := filepath.Join(dir, "journal.jsonl")
	// Tenu par le contrat (fichier <chemin>.lock).
	v, err := AcquerirVerrou(chemin, "titulaire-test")
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(chemin+".lock", os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := VerrouillerFichier(f); err == nil {
		t.Fatal("verrou tenu par le contrat : noyau admis")
	}
	if err := v.Liberer(); err != nil {
		t.Fatal(err)
	}
	// Tenu par le noyau : le contrat refuse à son tour.
	if err := VerrouillerFichier(f); err != nil {
		t.Fatal(err)
	}
	if _, err := AcquerirVerrou(chemin, "autre"); !errors.Is(err, ErrVerrouOccupe) {
		t.Fatalf("verrou tenu par le noyau : contrat non refusé : %v", err)
	}
	if err := DeverrouillerFichier(f); err != nil {
		t.Fatal(err)
	}
	v2, err := AcquerirVerrou(chemin, "titulaire-test")
	if err != nil {
		t.Fatal(err)
	}
	_ = v2.Liberer()
}
