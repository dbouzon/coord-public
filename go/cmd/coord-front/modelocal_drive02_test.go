// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Recette M-COORD-MODE-LOCAL-DRIVE-02 : dépôt du livrable en DOCX sur
// Drive FACTICE (0 €, aucun appel réel). Vérifie : le scope du jeton
// passe à auth/drive uniquement avec dossier de sortie, le DOCX reçu
// est relisible par mlDriveTexteDOCX, et un refus de dépôt ne fait
// jamais perdre le livrable (retourné en téléchargement).

package main

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type temoinsDepot struct {
	mu         sync.Mutex
	assertions []string
	corps      []byte
	depots     int
	refuser    bool
}

func facticeDriveDepot(t *testing.T, et *temoinsDepot) *httptest.Server {
	t.Helper()
	contenus := map[string][]byte{
		"f1": []byte("NOTE LOCALE FACTICE."),
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			et.mu.Lock()
			_ = r.ParseForm()
			et.assertions = append(et.assertions, r.Form.Get("assertion"))
			et.mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "FACTICE", "expires_in": 3600})
			return
		}
		if r.Header.Get("Authorization") != "Bearer FACTICE" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/drive/v3/files" {
			_ = json.NewEncoder(w).Encode(map[string]any{"files": []map[string]any{
				{"id": "f1", "name": "note.txt", "mimeType": "text/plain", "size": "19"},
			}})
			return
		}
		if strings.HasPrefix(r.URL.Path, "/drive/v3/files/") && r.URL.Query().Get("alt") == "media" {
			c, _ := io.ReadAll(r.Body)
			_, _ = w.Write(contenus[strings.TrimPrefix(r.URL.Path, "/drive/v3/files/")])
			_ = c
			return
		}
		if strings.HasPrefix(r.URL.Path, "/upload/drive/v3/files") {
			et.mu.Lock()
			et.depots++
			corps, _ := io.ReadAll(r.Body)
			et.corps = corps
			refuser := et.refuser
			et.mu.Unlock()
			if refuser {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "DEPOT-1", "name": "depot"})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func scopeAssertion(t *testing.T, assertion string) string {
	t.Helper()
	parts := strings.Split(assertion, ".")
	if len(parts) != 3 {
		t.Fatalf("assertion non JWT : %s", assertion)
	}
	charge, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatalf("charge illisible : %v", err)
	}
	var claims struct {
		Scope string `json:"scope"`
	}
	if err := json.Unmarshal(charge, &claims); err != nil {
		t.Fatalf("claims non JSON : %v", err)
	}
	return claims.Scope
}

func TestDriveEtudeDeposeDocxFactice(t *testing.T) {
	var mu sync.Mutex
	appels := 0
	urlLLM := facticeEtude(t, &appels, &mu)
	et := &temoinsDepot{}
	srvDrive := facticeDriveDepot(t, et)
	cfg := configMoteursTest(compteConf{Nom: "alice", Demo: true, DossierDrive: t.TempDir()}, urlLLM.URL, 50)
	cfg.Drive = driveConf{
		Activer:       true,
		CompteService: facticeCleService(t, srvDrive.URL),
		Dossier:       "DOSSIER-ENTREE",
		DossierSortie: "DOSSIER-SORTIE",
		Adresse:       srvDrive.URL,
	}
	_, srv := gatewayTest(t, cfg)

	statut, corps := postJSON(t, srv, "/api/modelocal/etude-drive", map[string]any{"id_moteur": "anthropic"})
	if statut != http.StatusOK {
		t.Fatalf("statut %d, corps %+v", statut, corps)
	}
	livrable, _ := corps["livrable_drive"].(map[string]any)
	if livrable == nil || livrable["id"] != "DEPOT-1" || !strings.HasPrefix(livrable["nom"].(string), "ANALYSE-") {
		t.Fatalf("livrable_drive inattendu : %+v", livrable)
	}
	et.mu.Lock()
	defer et.mu.Unlock()
	if et.depots != 1 {
		t.Fatalf("1 dépôt attendu, obtenu %d", et.depots)
	}
	if !strings.Contains(string(et.corps), "DOSSIER-SORTIE") {
		t.Fatalf("dossier de sortie absent des métadonnées : %s", et.corps)
	}
	if texte := mlDriveTexteDOCX(et.corps); !strings.Contains(texte, "SYNTHESE FACTICE COORD") {
		t.Fatalf("DOCX déposé illisible : %q", texte)
	}
	if len(et.assertions) == 0 || scopeAssertion(t, et.assertions[0]) != mlDriveScopeEcriture {
		t.Fatalf("scope attendu %s, assertions %+v", mlDriveScopeEcriture, et.assertions)
	}
}

func TestDriveDepotRefusePerteLivrable(t *testing.T) {
	var mu sync.Mutex
	appels := 0
	urlLLM := facticeEtude(t, &appels, &mu)
	et := &temoinsDepot{}
	et.refuser = true
	srvDrive := facticeDriveDepot(t, et)
	cfg := configMoteursTest(compteConf{Nom: "alice", Demo: true, DossierDrive: t.TempDir()}, urlLLM.URL, 50)
	cfg.Drive = driveConf{
		Activer:       true,
		CompteService: facticeCleService(t, srvDrive.URL),
		Dossier:       "DOSSIER-ENTREE",
		DossierSortie: "DOSSIER-SORTIE",
		Adresse:       srvDrive.URL,
	}
	_, srv := gatewayTest(t, cfg)

	statut, corps := postJSON(t, srv, "/api/modelocal/etude-drive", map[string]any{"id_moteur": "anthropic"})
	if statut != http.StatusOK {
		t.Fatalf("statut %d, corps %+v", statut, corps)
	}
	if corps["livrable_contenu_base64"] == nil {
		t.Fatalf("livrable perdu sur refus de dépôt : %+v", corps)
	}
	erreur, _ := corps["drive_erreur"].(map[string]any)
	if erreur == nil || erreur["code"] != "DRIVE_REFUS" {
		t.Fatalf("drive_erreur attendu : %+v", corps["drive_erreur"])
	}
}

func TestDriveSansDossierSortieScopeLectureSeule(t *testing.T) {
	var mu sync.Mutex
	appels := 0
	urlLLM := facticeEtude(t, &appels, &mu)
	et := &temoinsDepot{}
	srvDrive := facticeDriveDepot(t, et)
	cfg := configMoteursTest(compteConf{Nom: "alice", Demo: true, DossierDrive: t.TempDir()}, urlLLM.URL, 50)
	cfg.Drive = driveConf{
		Activer:       true,
		CompteService: facticeCleService(t, srvDrive.URL),
		Dossier:       "DOSSIER-ENTREE",
		Adresse:       srvDrive.URL,
	}
	_, srv := gatewayTest(t, cfg)

	statut, corps := postJSON(t, srv, "/api/modelocal/etude-drive", map[string]any{"id_moteur": "anthropic"})
	if statut != http.StatusOK {
		t.Fatalf("statut %d, corps %+v", statut, corps)
	}
	if corps["livrable_drive"] != nil {
		t.Fatalf("aucun dépôt attendu sans dossier de sortie : %+v", corps["livrable_drive"])
	}
	et.mu.Lock()
	defer et.mu.Unlock()
	if et.depots != 0 {
		t.Fatalf("0 dépôt attendu, obtenu %d", et.depots)
	}
	if len(et.assertions) == 0 || scopeAssertion(t, et.assertions[0]) != mlDriveScope {
		t.Fatalf("scope lecture seule attendu, assertions %+v", et.assertions)
	}
}
