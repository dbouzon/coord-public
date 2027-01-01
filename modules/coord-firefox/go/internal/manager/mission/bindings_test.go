// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package mission

import (
	"strings"
	"testing"
)

func definitionTest(t *testing.T) Definition {
	t.Helper()
	d, err := ParseDefinition([]byte(exempleDefinition))
	if err != nil {
		t.Fatalf("exemple invalide: %v", err)
	}
	return d
}

func revisionExemple() RevisionAffectations {
	return RevisionAffectations{
		ID:                "b1",
		DefinitionID:      "revue-code",
		DefinitionVersion: "1.0.0",
		Affectations: []Affectation{
			{Role: "directeur", Connecteur: "simule", Modele: "dir-v1", RefSecret: "vault:mission/revue-code/directeur", Destinations: []string{"https://api.exemple-ia.invalid/v1"}, Limits: Limits{MaxCalls: 5}},
			{Role: "redacteur", Connecteur: "simule", Modele: "red-v1", RefSecret: "vault:mission/revue-code/redacteur", Destinations: []string{"https://api.exemple-ia.invalid/v1"}, Limits: Limits{MaxCalls: 10}},
			{Role: "evaluateur", Connecteur: "simule", Modele: "eval-v1", RefSecret: "vault:mission/revue-code/evaluateur", Destinations: []string{"https://api.exemple-ia.invalid/v1"}, Limits: Limits{MaxCalls: 5}},
		},
	}
}

func TestAffectationsValides(t *testing.T) {
	d := definitionTest(t)
	d, err := Sceller(d)
	if err != nil {
		t.Fatalf("scellement: %v", err)
	}
	if err := ValiderAffectations(d, revisionExemple()); err != nil {
		t.Fatalf("affectations de l'exemple refusées: %v", err)
	}
}

func TestAffectationRoleInconnuRefuse(t *testing.T) {
	d := definitionTest(t)
	d, _ = Sceller(d)
	r := revisionExemple()
	r.Affectations[2].Role = "intrus"
	if err := ValiderAffectations(d, r); err == nil || !strings.Contains(err.Error(), "REFERENCE_INVALIDE") {
		t.Fatalf("rôle inconnu refusé attendu, obtenu: %v", err)
	}
}

func TestAffectationRoleDupliqueRefuse(t *testing.T) {
	d := definitionTest(t)
	d, _ = Sceller(d)
	r := revisionExemple()
	r.Affectations[1].Role = "directeur"
	if err := ValiderAffectations(d, r); err == nil || !strings.Contains(err.Error(), "AFFECTATION_DUPLIQUEE") {
		t.Fatalf("rôle dupliqué refusé attendu, obtenu: %v", err)
	}
}

func TestSecretBrutRefuse(t *testing.T) {
	d := definitionTest(t)
	d, _ = Sceller(d)
	r := revisionExemple()
	r.Affectations[0].RefSecret = "sk-proj-1234567890"
	if err := ValiderAffectations(d, r); err == nil || !strings.Contains(err.Error(), "SECRET_BRUT") {
		t.Fatalf("secret brut refusé attendu, obtenu: %v", err)
	}
}

func TestDestinationNonHTTPSRefusee(t *testing.T) {
	d := definitionTest(t)
	d, _ = Sceller(d)
	r := revisionExemple()
	r.Affectations[0].Destinations = []string{"http://api.exemple-ia.invalid/v1"}
	if err := ValiderAffectations(d, r); err == nil || !strings.Contains(err.Error(), "DESTINATION_INVALIDE") {
		t.Fatalf("destination http distante refusée attendue, obtenu: %v", err)
	}
}

func TestDestinationLoopbackToleree(t *testing.T) {
	d := definitionTest(t)
	d, _ = Sceller(d)
	r := revisionExemple()
	r.Affectations[0].Destinations = []string{"http://127.0.0.1:9/v1"}
	if err := ValiderAffectations(d, r); err != nil {
		t.Fatalf("destination loopback locale doit être tolérée: %v", err)
	}
}

func TestRevisionViseMauvaiseVersionRefusee(t *testing.T) {
	d := definitionTest(t)
	d, _ = Sceller(d)
	r := revisionExemple()
	r.DefinitionVersion = "2.0.0"
	if err := ValiderAffectations(d, r); err == nil || !strings.Contains(err.Error(), "REFERENCE_INVALIDE") {
		t.Fatalf("révision visant une autre version refusée attendue, obtenu: %v", err)
	}
}

func TestCatalogueCycleBrouillonApprouveeRevoquee(t *testing.T) {
	c := NouveauCatalogue()
	d := definitionTest(t)
	if err := c.CreerDefinition(d); err != nil {
		t.Fatalf("création: %v", err)
	}
	st, err2 := statut(c, "revue-code", "1.0.0")
	if err2 != nil {
		t.Fatalf("obtention: %v", err2)
	}
	if st.Statut != StatutBrouillon {
		t.Fatalf("création => brouillon attendu, obtenu %s", st.Statut)
	}
	// Une version approuvée ne peut pas être réactivée après révocation
	// (spec §14), et une version révoquée ne peut pas non plus être
	// approuvée : la course import/révocation est bloquée par l'état.
	if err := c.Approuver("revue-code", "1.0.0", "admin-test"); err != nil {
		t.Fatalf("approbation: %v", err)
	}
	if err := c.Revoquer("revue-code", "1.0.0", "admin-test", "critère interne"); err != nil {
		t.Fatalf("révocation: %v", err)
	}
	if err := c.Approuver("revue-code", "1.0.0", "admin-test"); err == nil || !strings.Contains(err.Error(), "INVALID_STATE") {
		t.Fatalf("ré-approbation après révocation refusée attendue, obtenu: %v", err)
	}
	if err := c.Revoquer("revue-code", "1.0.0", "admin-test", "encore"); err == nil || !strings.Contains(err.Error(), "INVALID_STATE") {
		t.Fatalf("double révocation refusée attendue, obtenu: %v", err)
	}
	// Le contenu immuable reste consultable pour l'audit (spec §14).
	dArch, _, err := c.Obtenir("revue-code", "1.0.0")
	if err != nil {
		t.Fatalf("contenu révoqué doit rester consultable: %v", err)
	}
	if err := Verifier(dArch); err != nil {
		t.Fatalf("empreinte du contenu révoqué: %v", err)
	}
}

func TestCatalogueDoublonRefuse(t *testing.T) {
	c := NouveauCatalogue()
	d := definitionTest(t)
	if err := c.CreerDefinition(d); err != nil {
		t.Fatalf("création: %v", err)
	}
	if err := c.CreerDefinition(d); err == nil || !strings.Contains(err.Error(), "CONFLICT_REQUEST_ID") {
		t.Fatalf("doublon refusé attendu, obtenu: %v", err)
	}
	// Une nouvelle version ne remplace jamais la précédente (spec §3).
	d2 := definitionTest(t)
	d2.Version = "1.1.0"
	if err := c.CreerDefinition(d2); err != nil {
		t.Fatalf("nouvelle version: %v", err)
	}
	if _, _, err := c.Obtenir("revue-code", "1.0.0"); err != nil {
		t.Fatalf("l'ancienne version doit rester présente: %v", err)
	}
}

func TestCatalogueApprobationExigeBrouillon(t *testing.T) {
	c := NouveauCatalogue()
	d := definitionTest(t)
	if err := c.CreerDefinition(d); err != nil {
		t.Fatalf("création: %v", err)
	}
	if err := c.Approuver("revue-code", "1.0.0", "admin-test"); err != nil {
		t.Fatalf("première approbation: %v", err)
	}
	if err := c.Approuver("revue-code", "1.0.0", "admin-test"); err == nil || !strings.Contains(err.Error(), "INVALID_STATE") {
		t.Fatalf("double approbation refusée attendue, obtenu: %v", err)
	}
}

func statut(c *Catalogue, id, version string) (StatutDisponibiliteInfo, error) {
	_, st, err := c.Obtenir(id, version)
	return st, err
}
