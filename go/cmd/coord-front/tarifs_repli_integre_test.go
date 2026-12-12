package main

import "testing"

// M-COORD-AZURE-02 : le repli integre ajoute les moteurs Azure absents
// du compte, sans jamais ecraser une declaration du pilote.
func TestTarifsRepliIntegre(t *testing.T) {
	compte := map[string]tarifCompteConf{
		"mistral": {Modele: "mistral-large"},
	}
	m := tarifsAvecRepliIntegre(compte)
	if _, ok := m["mistral"]; !ok {
		t.Fatal("cle du compte perdue")
	}
	for _, cle := range []string{"azure-4o", "azure-mini", "azure-41"} {
		c, ok := m[cle]
		if !ok {
			t.Fatalf("%s absent du repli integre", cle)
		}
		if c.Entree == nil || c.Sortie == nil {
			t.Fatalf("%s sans prix integres", cle)
		}
	}
	// Le compte fait foi : une declaration du pilote prime sur le repli.
	compte2 := map[string]tarifCompteConf{
		"azure-4o": {Modele: "gpt-4o", Entree: tarifPtr(9.99)},
	}
	m2 := tarifsAvecRepliIntegre(compte2)
	if m2["azure-4o"].Entree == nil || *m2["azure-4o"].Entree != 9.99 {
		t.Fatal("la declaration du compte doit primer sur le repli integre")
	}
	// La map passee n est jamais mutee en place.
	if _, ok := compte2["azure-mini"]; ok {
		t.Fatal("compte mute en place")
	}
}
