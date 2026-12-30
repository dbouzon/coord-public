// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package mission

import (
	"testing"
)

func TestDefinitionMissionLinearChargeeEtScellee(t *testing.T) {
	d, err := DefinitionMissionLinear()
	if err != nil {
		t.Fatalf("la définition intégrée doit être valide: %v", err)
	}
	if d.ID != "mission-linear" || d.Version != "1.0.0" || d.Profile != "linear" {
		t.Fatalf("identifiants inattendus: %s@%s profil %s", d.ID, d.Version, d.Profile)
	}
	if err := Verifier(d); err != nil {
		t.Fatalf("l'empreinte scellée doit être vérifiable: %v", err)
	}
}

func TestMissionLinearEntreesValides(t *testing.T) {
	d, err := DefinitionMissionLinear()
	if err != nil {
		t.Fatal(err)
	}
	if err := ValiderEntree(d, map[string]any{
		"type": "mission-linear", "organisation": "dbouzon", "session": "s1",
		"issue": "COORD-286", "texte": "mention",
	}); err != nil {
		t.Fatalf("entrée minimale valide attendue: %v", err)
	}
	if err := ValiderEntree(d, map[string]any{
		"type": "mission-linear", "organisation": "dbouzon", "session": "s1",
		"issue": "COORD-286", "texte": "mention", "echeance_s": 180,
	}); err != nil {
		t.Fatalf("entrée complète valide attendue: %v", err)
	}
}

func TestMissionLinearEntreesRefusees(t *testing.T) {
	d, err := DefinitionMissionLinear()
	if err != nil {
		t.Fatal(err)
	}
	// La valeur du champ "type" (== "mission-linear") est contrôlée par la
	// couche service : le sous-ensemble de schéma v1 ne valide que la présence
	// des requis et l'absence de champs inconnus, pas les contraintes de valeur.
	cas := []map[string]any{
		{"organisation": "dbouzon", "session": "s1", "issue": "COORD-286", "texte": "x"},
		{"type": "mission-linear", "organisation": "dbouzon", "session": "s1", "issue": "COORD-286"},
		{"type": "mission-linear", "organisation": "dbouzon", "session": "s1", "issue": "COORD-286", "texte": "x", "inconnu": 1},
	}
	for i, entree := range cas {
		if err := ValiderEntree(d, entree); err == nil {
			t.Fatalf("entrée %d doit être refusée: %v", i, entree)
		}
	}
}

func TestMissionLinearEmpreinteStable(t *testing.T) {
	d1, err := DefinitionMissionLinear()
	if err != nil {
		t.Fatal(err)
	}
	d2, err := DefinitionMissionLinear()
	if err != nil {
		t.Fatal(err)
	}
	if d1.Empreinte == "" || d1.Empreinte != d2.Empreinte {
		t.Fatalf("empreinte absente ou instable: %q vs %q", d1.Empreinte, d2.Empreinte)
	}
	if len(d1.Empreinte) != 64 {
		t.Fatalf("empreinte SHA-256 hex (64 caractères) attendue, obtenu %q", d1.Empreinte)
	}
}

