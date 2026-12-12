package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// M-COORD-CONNECT-01 : catalogue connecteurs.json, source unique.
// Validation fail-closed, repli intégré, enrichissement de
// /api/console/etat et relecture à chaud.

func TestValiderCatalogue(t *testing.T) {
	if err := validerCatalogue(catalogueParDefaut()); err != nil {
		t.Fatalf("le repli intégré doit être valide : %v", err)
	}
	base := catalogueParDefaut()

	invalide := base
	invalide.Connecteurs[0].Type = "autre"
	if err := validerCatalogue(invalide); err == nil {
		t.Fatal("un type inconnu doit être refusé")
	}

	manque := base
	manque.Connecteurs[0].Specialites = map[string]string{"fr": "x", "en": "y", "de": "z", "es": "w"}
	if err := validerCatalogue(manque); err == nil {
		t.Fatal("une spécialité manquante doit être refusée")
	}

	dup := base
	dup.Connecteurs = append(dup.Connecteurs, dup.Connecteurs[0])
	if err := validerCatalogue(dup); err == nil {
		t.Fatal("un doublon de clé doit être refusé")
	}

	vide := catalogueConf{}
	if err := validerCatalogue(vide); err == nil {
		t.Fatal("un catalogue vide doit être refusé")
	}
}

// TestRegimeCatalogueRepli : sans fichier connecteurs.json, le repli
// intégré sert ; avec un fichier valide, il fait foi ; avec un
// fichier invalide, l'ancien continue (fail-closed).
func TestRegimeCatalogueRepli(t *testing.T) {
	rep := t.TempDir()
	fakeConfig := filepath.Join(rep, "gateway.json")
	os.WriteFile(fakeConfig, []byte("{}"), 0600)
	g := &gateway{cheminConfig: fakeConfig}

	c := g.regimeCatalogue()
	if len(c.Connecteurs) != 25 || c.Connecteurs[0].Cle != "mistral" {
		t.Fatalf("repli intégré attendu (25 fiches), reçu %d", len(c.Connecteurs))
	}

	valide := catalogueParDefaut()
	valide.Connecteurs[0].Nom = "Mistral (catalogue)"
	raw, _ := json.Marshal(valide)
	os.WriteFile(filepath.Join(rep, "connecteurs.json"), raw, 0600)
	// mtime : reculer puis réécrire pour franchir le seuil
	os.Chtimes(filepath.Join(rep, "connecteurs.json"), time.Now().Add(time.Second), time.Now().Add(time.Second))
	c = g.regimeCatalogue()
	if c.Connecteurs[0].Nom != "Mistral (catalogue)" {
		t.Fatalf("le catalogue du fichier doit faire foi, reçu %q", c.Connecteurs[0].Nom)
	}

	// Fail-closed : un fichier invalide ne remplace PAS l'ancien.
	os.WriteFile(filepath.Join(rep, "connecteurs.json"), []byte(`{"connecteurs": [{"cle": "x"}]}`), 0600)
	os.Chtimes(filepath.Join(rep, "connecteurs.json"), time.Now().Add(2*time.Second), time.Now().Add(2*time.Second))
	c = g.regimeCatalogue()
	if c.Connecteurs[0].Nom != "Mistral (catalogue)" {
		t.Fatal("un catalogue invalide ne doit jamais remplacer l'ancien")
	}
}

// TestConsoleEtatEnrichi : chaque carte de /api/console/etat porte
// la fiche du catalogue (nom, site, type, specialites).
func TestConsoleEtatEnrichi(t *testing.T) {
	factice := &serveurFacticeConsole{}
	srv := factice.serveur(t)
	cfg := configConsoleTest(srv.URL)
	g := newGateway(cfg, ".", t.TempDir())
	api := httptest.NewServer(g.routes())
	defer api.Close()
	c := adminClient(t, g, api, true)

	s, m, brut := c.req(t, "GET", "/api/console/etat", nil)
	if s != http.StatusOK {
		t.Fatalf("etat : attendu 200, reçu %d", s)
	}
	cartes, _ := m["fournisseurs"].([]any)
	if len(cartes) == 0 {
		t.Fatal("aucune carte renvoyée")
	}
	premiere, _ := cartes[0].(map[string]any)
	for _, cle := range []string{"fournisseur", "nom", "site", "type", "specialites"} {
		if _, ok := premiere[cle]; !ok {
			t.Fatalf("la carte doit porter la clé catalogue %q", cle)
		}
	}
	if !strings.Contains(brut, "Mistral Raisonnement Textuel") {
		t.Fatal("le nom du catalogue doit apparaître dans /api/console/etat")
	}
	if !strings.Contains(brut, "raisonnement textuel (Mistral Large)") {
		t.Fatal("la spécialité fr du catalogue doit apparaître dans /api/console/etat")
	}
}
