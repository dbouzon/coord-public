// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package mission

import (
	"testing"
)

func TestDefinitionMissionVscodeChargeeEtScellee(t *testing.T) {
	d, err := DefinitionMissionVscode()
	if err != nil {
		t.Fatalf("la définition intégrée doit être valide: %v", err)
	}
	if d.ID != "mission-vscode" || d.Version != "1.0.0" || d.Profile != "vscode" {
		t.Fatalf("identifiants inattendus: %s@%s profil %s", d.ID, d.Version, d.Profile)
	}
	if err := Verifier(d); err != nil {
		t.Fatalf("l'empreinte scellée doit être vérifiable: %v", err)
	}
}

func TestMissionVscodeEntreesValides(t *testing.T) {
	d, err := DefinitionMissionVscode()
	if err != nil {
		t.Fatal(err)
	}
	if err := ValiderEntree(d, map[string]any{"type": "mission-vscode", "tache": "Qualifier le client"}); err != nil {
		t.Fatalf("entrée minimale valide attendue: %v", err)
	}
	if err := ValiderEntree(d, map[string]any{
		"type": "mission-vscode", "tache": "Qualifier le client",
		"depot": "dbouzon/coord", "branche": "main", "consigne": "",
	}); err != nil {
		t.Fatalf("entrée complète valide attendue: %v", err)
	}
}

func TestMissionVscodeEntreesRefusees(t *testing.T) {
	d, err := DefinitionMissionVscode()
	if err != nil {
		t.Fatal(err)
	}
	// La valeur du champ "type" (== "mission-vscode") est contrôlée par la
	// couche service (validerMissionVscode / svcMission) : le sous-ensemble de
	// schéma v1 ne valide que la présence des requis et l'absence de champs
	// inconnus, pas les contraintes de valeur.
	cas := []map[string]any{
		{"tache": "sans type"},
		{"type": "mission-vscode"},
		{"type": "mission-vscode", "tache": "x", "inconnu": 1},
	}
	for i, entree := range cas {
		if err := ValiderEntree(d, entree); err == nil {
			t.Fatalf("entrée %d doit être refusée: %v", i, entree)
		}
	}
}

func TestMissionVscodeEmpreinteStable(t *testing.T) {
	d1, err := DefinitionMissionVscode()
	if err != nil {
		t.Fatal(err)
	}
	d2, err := DefinitionMissionVscode()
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
