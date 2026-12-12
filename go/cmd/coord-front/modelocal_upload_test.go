// Copyright \u00a9 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Recette M-COORD-MODE-LOCAL-UPLOAD-01 : \u00e9tudes SIMULEES sur serveur
// factice loopback (0 \u20ac). Chaque refus fail-closed doit se produire
// AVANT tout appel moteur : le factice compte les appels et le test
// v\u00e9rifie 0 appel sur chaque refus.

package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// facticeEtude : moteur factice OpenAI-compatible ; compte les appels.
func facticeEtude(t *testing.T, appels *int, mu *sync.Mutex) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		*appels++
		mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]any{"content": "SYNTHESE FACTICE COORD"}}},
			"usage":   map[string]any{"prompt_tokens": 7, "completion_tokens": 5},
		})
	}))
	t.Cleanup(srv.Close)
	return srv
}

func postEtude(t *testing.T, srv *httptest.Server, moteur string, fichiers map[string][]byte) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if moteur != "" {
		if err := mw.WriteField("id_moteur", moteur); err != nil {
			t.Fatal(err)
		}
	}
	for nom, contenu := range fichiers {
		fw, err := mw.CreateFormFile("fichiers", nom)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fw.Write(contenu); err != nil {
			t.Fatal(err)
		}
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	resp, err := http.Post(srv.URL+"/api/modelocal/etude", mw.FormDataContentType(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	corps, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	var sortie map[string]any
	if err := json.Unmarshal(corps, &sortie); err != nil {
		t.Fatalf("r\u00e9ponse non JSON : %s", corps)
	}
	return resp.StatusCode, sortie
}

func TestEtudeSimuleeBoutEnBout(t *testing.T) {
	var mu sync.Mutex
	appels := 0
	url := facticeEtude(t, &appels, &mu)
	cfg := configMoteursTest(compteConf{Nom: "alice", Demo: true, DossierDrive: t.TempDir()}, url.URL, 50)
	_, srv := gatewayTest(t, cfg)

	statut, corps := postEtude(t, srv, "anthropic", map[string][]byte{
		"notes.md":      []byte("Point 1 : le canal est navigable."),
		"brouillon.txt": []byte("Brouillon de lettre."),
	})
	if statut != http.StatusOK {
		t.Fatalf("statut %d, corps %+v", statut, corps)
	}
	if corps["livrable_nom"] != "ANALYSE.md" {
		t.Fatalf("livrable_nom inattendu : %v", corps["livrable_nom"])
	}
	b64, _ := corps["livrable_contenu_base64"].(string)
	livrable, err := base64.StdEncoding.DecodeString(b64)
	if err != nil || !strings.Contains(string(livrable), "SYNTHESE FACTICE COORD") {
		t.Fatalf("livrable inattendu : %q err=%v", b64, err)
	}
	trace, _ := corps["trace"].(map[string]any)
	if trace["moteur"] != "anthropic" || trace["fichiers"] != float64(2) {
		t.Fatalf("trace inattendu : %+v", trace)
	}
	if trace["jetons_entree"] != float64(7) || trace["jetons_sortie"] != float64(5) {
		t.Fatalf("jetons manquants dans la trace : %+v", trace)
	}
	mu.Lock()
	if appels != 1 {
		t.Fatalf("appels factice = %d, attendu 1", appels)
	}
	mu.Unlock()
}

func TestEtudeEntreeVide(t *testing.T) {
	var mu sync.Mutex
	appels := 0
	url := facticeEtude(t, &appels, &mu)
	cfg := configMoteursTest(compteConf{Nom: "alice", Demo: true, DossierDrive: t.TempDir()}, url.URL, 50)
	_, srv := gatewayTest(t, cfg)
	statut, corps := postEtude(t, srv, "anthropic", nil)
	if statut != http.StatusBadRequest || corps["code"] != "ENTREE_VIDE" {
		t.Fatalf("attendu 400 ENTREE_VIDE, obtenu %d %+v", statut, corps)
	}
	mu.Lock()
	defer mu.Unlock()
	if appels != 0 {
		t.Fatalf("0 appel attendu, obtenu %d", appels)
	}
}

func TestEtudeTypeRefuse(t *testing.T) {
	var mu sync.Mutex
	appels := 0
	url := facticeEtude(t, &appels, &mu)
	cfg := configMoteursTest(compteConf{Nom: "alice", Demo: true, DossierDrive: t.TempDir()}, url.URL, 50)
	_, srv := gatewayTest(t, cfg)
	statut, corps := postEtude(t, srv, "anthropic", map[string][]byte{
		"virus.exe": []byte{0x4D, 0x5A, 1, 2, 3},
	})
	if statut != http.StatusUnsupportedMediaType || corps["code"] != "TYPE_REFUSE" {
		t.Fatalf("attendu 415 TYPE_REFUSE, obtenu %d %+v", statut, corps)
	}
	mu.Lock()
	defer mu.Unlock()
	if appels != 0 {
		t.Fatalf("0 appel attendu, obtenu %d", appels)
	}
}

func TestEtudePlafondFichiers(t *testing.T) {
	var mu sync.Mutex
	appels := 0
	url := facticeEtude(t, &appels, &mu)
	cfg := configMoteursTest(compteConf{Nom: "alice", Demo: true, DossierDrive: t.TempDir()}, url.URL, 50)
	_, srv := gatewayTest(t, cfg)
	fichiers := map[string][]byte{}
	for i := 0; i < 51; i++ {
		fichiers["f"+string(rune('a'+i%26))+string(rune('0'+i/26))+".txt"] = []byte("x")
	}
	statut, corps := postEtude(t, srv, "anthropic", fichiers)
	if statut != http.StatusRequestEntityTooLarge || corps["code"] != "PLAFOND_ENTREE" {
		t.Fatalf("attendu 413 PLAFOND_ENTREE, obtenu %d %+v", statut, corps)
	}
	mu.Lock()
	defer mu.Unlock()
	if appels != 0 {
		t.Fatalf("0 appel attendu, obtenu %d", appels)
	}
}

func TestEtudeFichierTropGrand(t *testing.T) {
	var mu sync.Mutex
	appels := 0
	url := facticeEtude(t, &appels, &mu)
	cfg := configMoteursTest(compteConf{Nom: "alice", Demo: true, DossierDrive: t.TempDir()}, url.URL, 50)
	_, srv := gatewayTest(t, cfg)
	statut, corps := postEtude(t, srv, "anthropic", map[string][]byte{
		"gros.txt": bytes.Repeat([]byte("a"), 20<<20+1),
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

func TestEtudeMoteurInactif(t *testing.T) {
	var mu sync.Mutex
	appels := 0
	url := facticeEtude(t, &appels, &mu)
	cfg := configMoteursTest(compteConf{Nom: "alice", Demo: true, DossierDrive: t.TempDir()}, url.URL, 50)
	_, srv := gatewayTest(t, cfg)
	statut, corps := postEtude(t, srv, "moteur-inconnu", map[string][]byte{"a.txt": []byte("x")})
	if statut != http.StatusServiceUnavailable || corps["code"] != "MOTEUR_INACTIF" {
		t.Fatalf("attendu 503 MOTEUR_INACTIF, obtenu %d %+v", statut, corps)
	}
	mu.Lock()
	defer mu.Unlock()
	if appels != 0 {
		t.Fatalf("0 appel attendu, obtenu %d", appels)
	}
}

func TestEtudeBinaireDecritSansDeveloppement(t *testing.T) {
	var mu sync.Mutex
	appels := 0
	url := facticeEtude(t, &appels, &mu)
	cfg := configMoteursTest(compteConf{Nom: "alice", Demo: true, DossierDrive: t.TempDir()}, url.URL, 50)
	_, srv := gatewayTest(t, cfg)
	pdf := append([]byte("%PDF-1.4 "), bytes.Repeat([]byte{0x42}, 100)...)
	statut, corps := postEtude(t, srv, "anthropic", map[string][]byte{"doc.pdf": pdf})
	if statut != http.StatusOK {
		t.Fatalf("attendu 200, obtenu %d %+v", statut, corps)
	}
	trace, _ := corps["trace"].(map[string]any)
	if trace["fichiers"] != float64(1) {
		t.Fatalf("trace inattendu : %+v", trace)
	}
	mu.Lock()
	defer mu.Unlock()
	if appels != 1 {
		t.Fatalf("1 appel attendu, obtenu %d", appels)
	}
}

func TestEtudePromptTropGrand(t *testing.T) {
	var mu sync.Mutex
	appels := 0
	url := facticeEtude(t, &appels, &mu)
	cfg := configMoteursTest(compteConf{Nom: "alice", Demo: true, DossierDrive: t.TempDir()}, url.URL, 50)
	_, srv := gatewayTest(t, cfg)
	statut, corps := postEtude(t, srv, "anthropic", map[string][]byte{
		"gros.txt": bytes.Repeat([]byte("texte "), 100_000),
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
