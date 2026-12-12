// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Recettes du montage de l'annuaire v0.7 (M-COORD-HUB-T3-01, #87, spec
// §9 T3) : persistance, redémarrage, portes fail-closed d'activation.
package main

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

// TestMemoireAdmiseDraft : sans chemin, l'annuaire EN MÉMOIRE reste admis
// en mode draft uniquement (recette nominale, §9 T2).
func TestMemoireAdmiseDraft(t *testing.T) {
	dir, fermer, err := monterAnnuaire(false,
		map[string]string{"0.6": "frozen", "0.7": "draft"}, configAnnuaire{})
	if err != nil {
		t.Fatalf("mode draft sans chemin doit être admis : %v", err)
	}
	defer fermer()
	if err := dir.Inscrire("application", "agent@coord-agent", "coord-agent"); err != nil {
		t.Fatalf("inscription : %v", err)
	}
}

// TestRefusHorsDraftSansChemin : v0.7 hors draft sans persistance = refus
// explicite (fail closed), avant toute écoute.
func TestRefusHorsDraftSansChemin(t *testing.T) {
	if _, _, err := monterAnnuaire(false,
		map[string]string{"0.6": "frozen", "0.7": "pending"}, configAnnuaire{}); err == nil {
		t.Fatal("v0.7 pending sans chemin doit être refusé")
	}
}

// TestRefusProductionSansChemin : production sans annuaire persistant =
// refus explicite (fail closed).
func TestRefusProductionSansChemin(t *testing.T) {
	if _, _, err := monterAnnuaire(true,
		map[string]string{"0.6": "frozen"}, configAnnuaire{}); err == nil {
		t.Fatal("production sans chemin doit être refusé")
	}
}

// TestVersionsIncoherentes : valeurs inconnues ou production sans frozen
// = refus explicite.
func TestVersionsIncoherentes(t *testing.T) {
	if err := validerVersions07(false, map[string]string{"0.7": "brouillon"}); err == nil {
		t.Fatal("état de version inconnu doit être refusé")
	}
	if err := validerVersions07(true, map[string]string{"0.6": "frozen", "0.7": "draft"}); err == nil {
		t.Fatal("production avec v0.7 draft doit être refusé")
	}
	if err := validerVersions07(true, map[string]string{"0.6": "frozen", "0.7": "frozen"}); err != nil {
		t.Fatalf("production avec v0.7 frozen doit être admis : %v", err)
	}
}

// TestPersistantRedemarrage : inscription -> fermeture -> remontage : la
// fiche SURVIT (write-through §6 incrément 5), preuve de restauration.
func TestPersistantRedemarrage(t *testing.T) {
	chemin := filepath.Join(t.TempDir(), "annuaire.db")
	cfg := configAnnuaire{Chemin: chemin}
	versions := map[string]string{"0.6": "frozen", "0.7": "frozen"}

	dir, fermer, err := monterAnnuaire(true, versions, cfg)
	if err != nil {
		t.Fatalf("montage persistant : %v", err)
	}
	if err := dir.Inscrire("application", "agent@coord-agent", "coord-agent"); err != nil {
		t.Fatalf("inscription : %v", err)
	}
	fermer()

	// Recette de redémarrage : le remontage relit les fiches persistées.
	_, fermer2, err := monterAnnuaire(true, versions, cfg)
	if err != nil {
		t.Fatalf("remontage : %v", err)
	}
	defer fermer2()

	db, err := sql.Open("sqlite", chemin)
	if err != nil {
		t.Fatalf("sqlite : %v", err)
	}
	defer db.Close()
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM directory_participant "+
		"WHERE coord_address = ?", "agent@coord-agent").Scan(&n); err != nil {
		t.Fatalf("lecture fiche : %v", err)
	}
	if n != 1 {
		t.Fatalf("fiche perdue au redémarrage : %d", n)
	}
}
