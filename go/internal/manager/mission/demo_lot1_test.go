// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package mission

import "testing"

// TestDemoLot1 démontre le Lot 1 de la spec v1.2 (§11) : création d'une
// définition, scellement, affectations locales validées, approbation et
// empreinte, sans réseau ni clé. La trace sert de preuve de démonstration.
func TestDemoLot1(t *testing.T) {
	d, err := ParseDefinition([]byte(exempleDefinition))
	if err != nil {
		t.Fatalf("validation de la définition: %v", err)
	}
	d, err = Sceller(d)
	if err != nil {
		t.Fatalf("scellement: %v", err)
	}
	t.Logf("définition scellée: %s@%s empreinte=%s", d.ID, d.Version, d.Empreinte)

	c := NouveauCatalogue()
	if err := c.CreerDefinition(d); err != nil {
		t.Fatalf("création dans le catalogue: %v", err)
	}
	if err := c.Approuver(d.ID, d.Version, "admin-local"); err != nil {
		t.Fatalf("approbation: %v", err)
	}
	_, st, err := c.Obtenir(d.ID, d.Version)
	if err != nil {
		t.Fatalf("consultation: %v", err)
	}
	t.Logf("catalogue: %s@%s statut=%s révision=%d", d.ID, d.Version, st.Statut, st.Revision)

	r := revisionExemple()
	if err := ValiderAffectations(d, r); err != nil {
		t.Fatalf("affectations locales: %v", err)
	}
	t.Logf("révision d'affectations %s: %d rôles résolus, secrets par référence uniquement", r.ID, len(r.Affectations))
	for _, a := range r.Affectations {
		t.Logf("  rôle=%s connecteur=%s modèle=%s secret=%s destinations=%v max_calls=%d",
			a.Role, a.Connecteur, a.Modele, a.RefSecret, a.Destinations, a.Limits.MaxCalls)
	}

	if err := ValiderEntree(d, map[string]any{"source": "extrait"}); err != nil {
		t.Fatalf("entrée de démonstration: %v", err)
	}
	t.Log("entrée de démonstration validée contre input_schema (schémas figés)")
}
