// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Recette M-COORD-MODE-LOCAL-DRIVE-01 : Drive FACTICE (jeton, listage,
// téléchargement simulés, vraie clé RSA générée dans le test), 0 €.
// Chaque refus fail-closed doit se produire AVANT tout appel moteur.

package main

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// facticeDOCX : conteneur zip minimal avec du texte.
func facticeDOCX(texte string) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("word/document.xml")
	fmt.Fprintf(w, `<?xml version="1.0"?><w:document xmlns:w="ns"><w:body><w:p><w:r><w:t>%s</w:t></w:r></w:p></w:body></w:document>`, texte)
	zw.Close()
	return buf.Bytes()
}

// facticeDrive : serveur simulant le jeton OAuth et l'API Drive v3.
func facticeDrive(t *testing.T, jetons *int) *httptest.Server {
	t.Helper()
	contenus := map[string][]byte{
		"f1": []byte("NOTE LOCALE FACTICE."),
		"f2": facticeDOCX("TEXTE DOCX FACTICE"),
		"f3": []byte("contenu-binaire-non-extractible"),
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			*jetons++
			_ = r.ParseForm()
			if r.Form.Get("grant_type") == "" || r.Form.Get("assertion") == "" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "FACTICE", "expires_in": 3600})
			return
		}
		if r.Header.Get("Authorization") != "Bearer FACTICE" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/drive/v3/files" {
			_ = json.NewEncoder(w).Encode(map[string]any{"files": []map[string]any{
				{"id": "f0", "name": "sous-dossier", "mimeType": "application/vnd.google-apps.folder"},
				{"id": "f1", "name": "note.txt", "mimeType": "text/plain", "size": "19"},
				{"id": "f2", "name": "doc.docx", "mimeType": "application/vnd.openxmlformats-officedocument.wordprocessingml.document", "size": "200"},
				{"id": "f3", "name": "image.pdf", "mimeType": "application/pdf", "size": "31"},
				{"id": "f4", "name": "virus.exe", "mimeType": "application/octet-stream", "size": "5"},
			}})
			return
		}
		if strings.HasPrefix(r.URL.Path, "/drive/v3/files/") && r.URL.Query().Get("alt") == "media" {
			id := strings.TrimPrefix(r.URL.Path, "/drive/v3/files/")
			c, ok := contenus[id]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_, _ = w.Write(c)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// facticeCleService : vraie clé RSA + SA JSON dans un fichier temporaire.
func facticeCleService(t *testing.T, tokenURI string) string {
	t.Helper()
	cle, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKCS8PrivateKey(cle)
	pemCle := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	sa := map[string]string{
		"client_email": "factice@test.iam.gserviceaccount.com",
		"private_key":  string(pemCle),
		"token_uri":    tokenURI + "/token",
	}
	raw, _ := json.Marshal(sa)
	chemin := filepath.Join(t.TempDir(), "sa.json")
	if err := os.WriteFile(chemin, raw, 0600); err != nil {
		t.Fatal(err)
	}
	return chemin
}

func configDriveTest(t *testing.T, cfg config, srvDrive *httptest.Server) config {
	t.Helper()
	jetons := 0
	srv := facticeDrive(t, &jetons)
	if srvDrive != nil {
		srv = srvDrive
	}
	jetonFactice := 0
	_ = jetonFactice
	cfg.Drive = driveConf{
		Activer:       true,
		CompteService: facticeCleService(t, srv.URL),
		Dossier:       "DOSSIER-TEST",
		Adresse:       srv.URL,
	}
	return cfg
}

func postJSON(t *testing.T, srv *httptest.Server, chemin string, corps map[string]any) (int, map[string]any) {
	t.Helper()
	raw, _ := json.Marshal(corps)
	resp, err := http.Post(srv.URL+chemin, "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	lu, _ := io.ReadAll(resp.Body)
	var sortie map[string]any
	if err := json.Unmarshal(lu, &sortie); err != nil {
		t.Fatalf("réponse non JSON : %s", lu)
	}
	return resp.StatusCode, sortie
}

func TestDriveScanFactice(t *testing.T) {
	var mu sync.Mutex
	appels := 0
	urlLLM := facticeEtude(t, &appels, &mu)
	cfg := configMoteursTest(compteConf{Nom: "alice", Demo: true, DossierDrive: t.TempDir()}, urlLLM.URL, 50)
	cfg = configDriveTest(t, cfg, nil)
	_, srv := gatewayTest(t, cfg)

	statut, corps := postJSON(t, srv, "/api/modelocal/drive/scan", map[string]any{})
	if statut != http.StatusOK {
		t.Fatalf("statut %d, corps %+v", statut, corps)
	}
	if corps["nb"] != float64(3) {
		t.Fatalf("attendu 3 fichiers (liste blanche : txt, docx, pdf ; exe et dossier ignorés), obtenu %v", corps["nb"])
	}
	fichiers, _ := corps["fichiers"].([]any)
	if len(fichiers) != 3 {
		t.Fatalf("fichiers %+v", fichiers)
	}
	premier, _ := fichiers[0].(map[string]any)
	if premier["nom"] != "note.txt" || premier["lu"] != true {
		t.Fatalf("note.txt doit être lue : %+v", premier)
	}
	mu.Lock()
	if appels != 0 {
		t.Fatalf("scan = 0 appel moteur attendu, obtenu %d", appels)
	}
	mu.Unlock()
}

func TestDriveEntretienSourceDrive(t *testing.T) {
	var mu sync.Mutex
	appels := 0
	derniere := ""
	urlLLM := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		appels++
		raw, _ := io.ReadAll(r.Body)
		derniere = string(raw)
		mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]any{"content": "REPONSE FACTICE"}}},
			"usage":   map[string]any{"prompt_tokens": 7, "completion_tokens": 5},
		})
	}))
	t.Cleanup(urlLLM.Close)
	cfg := configMoteursTest(compteConf{Nom: "alice", Demo: true, DossierDrive: t.TempDir()}, urlLLM.URL, 50)
	cfg = configDriveTest(t, cfg, nil)
	_, srv := gatewayTest(t, cfg)

	statut, corps := postJSON(t, srv, "/api/modelocal/entretien", map[string]any{
		"id_moteur":   "anthropic",
		"source":      "drive",
		"description": "description navigateur à ignorer",
		"message":     "Bonjour, cadrons l'étude.",
	})
	if statut != http.StatusOK {
		t.Fatalf("statut %d, corps %+v", statut, corps)
	}
	mu.Lock()
	corpsLLM := derniere
	appelsF := appels
	mu.Unlock()
	if appelsF != 1 {
		t.Fatalf("1 appel moteur attendu, obtenu %d", appelsF)
	}
	if !strings.Contains(corpsLLM, "NOTE LOCALE FACTICE") || !strings.Contains(corpsLLM, "TEXTE DOCX FACTICE") {
		t.Fatalf("le prompt doit contenir les contenus extraits du Drive : %.200s", corpsLLM)
	}
	if strings.Contains(corpsLLM, "description navigateur à ignorer") {
		t.Fatal("la description navigateur doit être ignorée en source drive")
	}
}

func TestDriveEtudeFactice(t *testing.T) {
	var mu sync.Mutex
	appels := 0
	urlLLM := facticeEtude(t, &appels, &mu)
	cfg := configMoteursTest(compteConf{Nom: "alice", Demo: true, DossierDrive: t.TempDir()}, urlLLM.URL, 50)
	cfg = configDriveTest(t, cfg, nil)
	_, srv := gatewayTest(t, cfg)

	statut, corps := postJSON(t, srv, "/api/modelocal/etude-drive", map[string]any{
		"id_moteur": "anthropic",
	})
	if statut != http.StatusOK {
		t.Fatalf("statut %d, corps %+v", statut, corps)
	}
	trace, _ := corps["trace"].(map[string]any)
	if trace["fichiers"] != float64(3) {
		t.Fatalf("trace inattendue : %+v", trace)
	}
	mu.Lock()
	if appels != 1 {
		t.Fatalf("1 appel moteur attendu, obtenu %d", appels)
	}
	mu.Unlock()
}

func TestDriveInactif(t *testing.T) {
	var mu sync.Mutex
	appels := 0
	urlLLM := facticeEtude(t, &appels, &mu)
	cfg := configMoteursTest(compteConf{Nom: "alice", Demo: true, DossierDrive: t.TempDir()}, urlLLM.URL, 50)
	_, srv := gatewayTest(t, cfg)
	for _, chemin := range []string{"/api/modelocal/drive/scan", "/api/modelocal/etude-drive"} {
		statut, corps := postJSON(t, srv, chemin, map[string]any{"id_moteur": "anthropic"})
		if statut != http.StatusServiceUnavailable || corps["code"] != "DRIVE_INACTIF" {
			t.Fatalf("attendu 503 DRIVE_INACTIF pour %s, obtenu %d %+v", chemin, statut, corps)
		}
	}
	statut, corps := postJSON(t, srv, "/api/modelocal/entretien", map[string]any{
		"id_moteur": "anthropic", "source": "drive", "message": "bonjour",
	})
	if statut != http.StatusServiceUnavailable || corps["code"] != "DRIVE_INACTIF" {
		t.Fatalf("attendu 503 DRIVE_INACTIF, obtenu %d %+v", statut, corps)
	}
	mu.Lock()
	defer mu.Unlock()
	if appels != 0 {
		t.Fatalf("0 appel attendu, obtenu %d", appels)
	}
}
