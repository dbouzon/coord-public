// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Recette M-COORD-MODE-LOCAL-ENTRETIEN-01 : discussion SIMULEE sur
// serveur factice loopback (0 €). Chaque refus fail-closed doit se
// produire AVANT tout appel moteur : le factice compte les appels et
// le test vérifie 0 appel sur chaque refus.

package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func postEntretien(t *testing.T, srv *httptest.Server, req map[string]any) (int, map[string]any) {
	t.Helper()
	corps, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.Post(srv.URL+"/api/modelocal/entretien", "application/json", bytes.NewReader(corps))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	lu, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	var sortie map[string]any
	if err := json.Unmarshal(lu, &sortie); err != nil {
		t.Fatalf("réponse non JSON : %s", lu)
	}
	return resp.StatusCode, sortie
}

func TestEntretienSimuleBoutEnBout(t *testing.T) {
	var mu sync.Mutex
	appels := 0
	url := facticeEtude(t, &appels, &mu)
	cfg := configMoteursTest(compteConf{Nom: "alice", Demo: true, DossierDrive: t.TempDir()}, url.URL, 50)
	_, srv := gatewayTest(t, cfg)

	statut, corps := postEntretien(t, srv, map[string]any{
		"id_moteur":   "anthropic",
		"description": "3 fichiers, 12 345 octets : a.md (1 200), b.txt (45), rapport.pdf (11 100)",
		"historique":  []map[string]any{{"role": "ia", "contenu": "Bonjour, décrivons le répertoire."}},
		"message":     "Oui, lis tout le répertoire.",
	})
	if statut != http.StatusOK {
		t.Fatalf("statut %d, corps %+v", statut, corps)
	}
	if !strings.Contains(corps["reponse"].(string), "SYNTHESE FACTICE COORD") {
		t.Fatalf("réponse inattendue : %v", corps["reponse"])
	}
	trace, _ := corps["trace"].(map[string]any)
	if trace["moteur"] != "anthropic" || trace["jetons_entree"] != float64(7) {
		t.Fatalf("trace inattendue : %+v", trace)
	}
	mu.Lock()
	if appels != 1 {
		t.Fatalf("appels factice = %d, attendu 1", appels)
	}
	mu.Unlock()
}

func TestEntretienEntreeInvalide(t *testing.T) {
	var mu sync.Mutex
	appels := 0
	url := facticeEtude(t, &appels, &mu)
	cfg := configMoteursTest(compteConf{Nom: "alice", Demo: true, DossierDrive: t.TempDir()}, url.URL, 50)
	_, srv := gatewayTest(t, cfg)
	resp, err := http.Post(srv.URL+"/api/modelocal/entretien", "application/json", strings.NewReader("pas json"))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var corps map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&corps)
	if resp.StatusCode != http.StatusBadRequest || corps["code"] != "ENTREE_INVALIDE" {
		t.Fatalf("attendu 400 ENTREE_INVALIDE, obtenu %d %+v", resp.StatusCode, corps)
	}
	mu.Lock()
	defer mu.Unlock()
	if appels != 0 {
		t.Fatalf("0 appel attendu, obtenu %d", appels)
	}
}

func TestEntretienMessageVide(t *testing.T) {
	var mu sync.Mutex
	appels := 0
	url := facticeEtude(t, &appels, &mu)
	cfg := configMoteursTest(compteConf{Nom: "alice", Demo: true, DossierDrive: t.TempDir()}, url.URL, 50)
	_, srv := gatewayTest(t, cfg)
	statut, corps := postEntretien(t, srv, map[string]any{"id_moteur": "anthropic", "message": "   "})
	if statut != http.StatusBadRequest || corps["code"] != "ENTREE_VIDE" {
		t.Fatalf("attendu 400 ENTREE_VIDE, obtenu %d %+v", statut, corps)
	}
	mu.Lock()
	defer mu.Unlock()
	if appels != 0 {
		t.Fatalf("0 appel attendu, obtenu %d", appels)
	}
}

func TestEntretienMoteurManquant(t *testing.T) {
	var mu sync.Mutex
	appels := 0
	url := facticeEtude(t, &appels, &mu)
	cfg := configMoteursTest(compteConf{Nom: "alice", Demo: true, DossierDrive: t.TempDir()}, url.URL, 50)
	_, srv := gatewayTest(t, cfg)
	statut, corps := postEntretien(t, srv, map[string]any{"message": "bonjour"})
	if statut != http.StatusBadRequest || corps["code"] != "MOTEUR_INACTIF" {
		t.Fatalf("attendu 400 MOTEUR_INACTIF, obtenu %d %+v", statut, corps)
	}
	mu.Lock()
	defer mu.Unlock()
	if appels != 0 {
		t.Fatalf("0 appel attendu, obtenu %d", appels)
	}
}

func TestEntretienMoteurInactif(t *testing.T) {
	var mu sync.Mutex
	appels := 0
	url := facticeEtude(t, &appels, &mu)
	cfg := configMoteursTest(compteConf{Nom: "alice", Demo: true, DossierDrive: t.TempDir()}, url.URL, 50)
	_, srv := gatewayTest(t, cfg)
	statut, corps := postEntretien(t, srv, map[string]any{"id_moteur": "moteur-inconnu", "message": "bonjour"})
	if statut != http.StatusServiceUnavailable || corps["code"] != "MOTEUR_INACTIF" {
		t.Fatalf("attendu 503 MOTEUR_INACTIF, obtenu %d %+v", statut, corps)
	}
	mu.Lock()
	defer mu.Unlock()
	if appels != 0 {
		t.Fatalf("0 appel attendu, obtenu %d", appels)
	}
}

func TestEntretienHistoriquePlafond(t *testing.T) {
	var mu sync.Mutex
	appels := 0
	url := facticeEtude(t, &appels, &mu)
	cfg := configMoteursTest(compteConf{Nom: "alice", Demo: true, DossierDrive: t.TempDir()}, url.URL, 50)
	_, srv := gatewayTest(t, cfg)
	histo := make([]map[string]any, 61)
	for i := range histo {
		histo[i] = map[string]any{"role": "pilote", "contenu": "x"}
	}
	statut, corps := postEntretien(t, srv, map[string]any{
		"id_moteur": "anthropic", "message": "bonjour", "historique": histo,
	})
	if statut != http.StatusRequestEntityTooLarge || corps["code"] != "PLAFOND_ENTREE" {
		t.Fatalf("attendu 413 PLAFOND_ENTREE, obtenu %d %+v", statut, corps)
	}
	mu.Lock()
	defer mu.Unlock()
	if appels != 0 {
		t.Fatalf("0 appel attendu, obtenu %d", appels)
	}
}

func TestEntretienMessagePlafond(t *testing.T) {
	var mu sync.Mutex
	appels := 0
	url := facticeEtude(t, &appels, &mu)
	cfg := configMoteursTest(compteConf{Nom: "alice", Demo: true, DossierDrive: t.TempDir()}, url.URL, 50)
	_, srv := gatewayTest(t, cfg)
	statut, corps := postEntretien(t, srv, map[string]any{
		"id_moteur": "anthropic", "message": strings.Repeat("a", 20_001),
	})
	if statut != http.StatusRequestEntityTooLarge || corps["code"] != "PLAFOND_ENTREE" {
		t.Fatalf("attendu 413 PLAFOND_ENTREE, obtenu %d %+v", statut, corps)
	}
	mu.Lock()
	defer mu.Unlock()
	if appels != 0 {
		t.Fatalf("0 appel attendu, obtenu %d", appels)
	}
}
