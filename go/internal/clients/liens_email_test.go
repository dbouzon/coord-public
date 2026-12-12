// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Tests M-COORD-AUTH-EMAIL-01 : table liens_email (usage unique,
// expiration, un seul jeton actif par adresse, garde 1/5 min, plafond
// horaire, purge 24 h, jeton JAMAIS en clair).
package clients

import (
	"testing"
	"time"
)

func baseLiensTest(t *testing.T) *Base {
	t.Helper()
	b, err := Ouvrir(t.TempDir() + "/clients.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { b.Fermer() })
	return b
}

func TestLiensEmailAllerRetour(t *testing.T) {
	b := baseLiensTest(t)
	if err := b.CreerLien("hash-1", "a@example.fr", time.Now().Add(15*time.Minute)); err != nil {
		t.Fatal(err)
	}
	email, err := b.ConsommerLien("hash-1")
	if err != nil || email != "a@example.fr" {
		t.Fatalf("consommation impossible : %q %v", email, err)
	}
	// Usage unique.
	if _, err := b.ConsommerLien("hash-1"); err != ErrLienInconnu {
		t.Fatalf("double consommation acceptée : %v", err)
	}
	// Inconnu.
	if _, err := b.ConsommerLien("hash-x"); err != ErrLienInconnu {
		t.Fatalf("hash inconnu accepté : %v", err)
	}
}

func TestLiensEmailExpiration(t *testing.T) {
	b := baseLiensTest(t)
	if err := b.CreerLien("hash-e", "a@example.fr", time.Now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := b.ConsommerLien("hash-e"); err != ErrLienInconnu {
		t.Fatalf("lien expiré consommé : %v", err)
	}
}

func TestLiensEmailUnSeulActifParAdresse(t *testing.T) {
	b := baseLiensTest(t)
	if err := b.CreerLien("hash-1", "a@example.fr", time.Now().Add(15*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := b.CreerLien("hash-2", "a@example.fr", time.Now().Add(15*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := b.ConsommerLien("hash-1"); err != ErrLienInconnu {
		t.Fatalf("lien précédent non invalidé : %v", err)
	}
	if _, err := b.ConsommerLien("hash-2"); err != nil {
		t.Fatalf("lien récent refusé : %v", err)
	}
	// Les autres adresses ne sont pas touchées.
	if err := b.CreerLien("hash-3", "b@example.fr", time.Now().Add(15*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := b.ConsommerLien("hash-3"); err != nil {
		t.Fatalf("autre adresse invalidée à tort : %v", err)
	}
}

func TestLiensEmailLienRecent(t *testing.T) {
	b := baseLiensTest(t)
	if err := b.CreerLien("hash-r", "a@example.fr", time.Now().Add(15*time.Minute)); err != nil {
		t.Fatal(err)
	}
	recent, err := b.LienRecent("a@example.fr", 5*time.Minute)
	if err != nil || !recent {
		t.Fatalf("lien récent non vu : %v %v", recent, err)
	}
	recent, err = b.LienRecent("b@example.fr", 5*time.Minute)
	if err != nil || recent {
		t.Fatalf("lien récent fantôme : %v %v", recent, err)
	}
}

func TestLiensEmailCompterEtPurger(t *testing.T) {
	b := baseLiensTest(t)
	// Un lien PÉRIMÉ (expiré depuis > 24 h) : purgé par PurgerLiens.
	if err := b.CreerLien("hash-v", "v@example.fr", time.Now().Add(-25*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := b.CreerLien("hash-n", "n@example.fr", time.Now().Add(15*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := b.PurgerLiens(24 * time.Hour); err != nil {
		t.Fatal(err)
	}
	n, err := b.CompterLiens(time.Now().Add(-time.Hour))
	if err != nil || n != 1 {
		t.Fatalf("comptage après purge : %d %v", n, err)
	}
	if _, err := b.ConsommerLien("hash-v"); err != ErrLienInconnu {
		t.Fatalf("lien purgé consommable : %v", err)
	}
}

func TestLiensEmailJetonJamaisClair(t *testing.T) {
	b := baseLiensTest(t)
	jeton := "JETON-SECRET-EN-CLAIR"
	if err := b.CreerLien("hash-"+jeton, "a@example.fr", time.Now().Add(15*time.Minute)); err != nil {
		t.Fatal(err)
	}
	// Le clair du JETON ne doit jamais servir de clé : seul le hash
	// (fourni par le gateway) consomme le lien.
	if _, err := b.ConsommerLien(jeton); err != ErrLienInconnu {
		t.Fatalf("le jeton clair a servi de clé : %v", err)
	}
	if _, err := b.ConsommerLien("hash-" + jeton); err != nil {
		t.Fatalf("le hash fourni doit consommer : %v", err)
	}
}
