// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package managerapp

import (
    "encoding/json"
    "io"
    "net/http"
    "net/http/httptest"
    "os"
    "path/filepath"
    "strings"
    "testing"
)

// TestPackParcoursManager uses the real HTTP handler and simulated mission.
// No provider key or external network is required.
func TestPackParcoursManager(t *testing.T) {
    t.Setenv("COORD_MISSION_VSCODE_EXECUTION", "simulee")
    svc, err := nouveauMissionVscodeService()
    if err != nil { t.Fatal(err) }
    cat, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "catalogue", "api.json"))
    if err != nil { t.Fatal(err) }
    catalogue := filepath.Join(t.TempDir(), "api.json")
    if err := os.WriteFile(catalogue, cat, 0600); err != nil { t.Fatal(err) }
    app := newApp("test-session", "")
    app.apiCatalogue = catalogue
    app.missionvscode = svc
    server := httptest.NewServer(app.handler(http.NotFoundHandler()))
    defer server.Close()

    request := func(method, path, body, token string, want int) []byte {
        t.Helper()
        req, err := http.NewRequest(method, server.URL+path, strings.NewReader(body))
        if err != nil { t.Fatal(err) }
        if token != "" { req.Header.Set("X-Coord-Manager-Token", token) }
        resp, err := server.Client().Do(req)
        if err != nil { t.Fatal(err) }
        defer resp.Body.Close()
        data, err := io.ReadAll(resp.Body)
        if err != nil { t.Fatal(err) }
        if resp.StatusCode != want { t.Fatalf("%s %s: HTTP %d, attendu %d", method, path, resp.StatusCode, want) }
        return data
    }
    request("GET", "/api/openapi/catalogue", "", "", 401)
    if !strings.Contains(strings.ToLower(string(request("GET", "/api/openapi/catalogue", "", "test-session", 200))), "mistral") {
        t.Fatal("catalogue sans fournisseur attendu")
    }
    if !strings.Contains(string(request("GET", "/api/missions", "", "test-session", 200)), "mission-vscode") {
        t.Fatal("mission-vscode absente")
    }
    request("GET", "/api/missions/mission-vscode", "", "test-session", 200)
    request("POST", "/api/missions/mission-vscode", `{"type":"mission-vscode","tache":""}`, "test-session", 400)
    raw := request("POST", "/api/missions/mission-vscode", `{"type":"mission-vscode","tache":"Vérifier le pack"}`, "test-session", 202)
    var job struct { ID string `json:"id"` }
    if err := json.Unmarshal(raw, &job); err != nil || job.ID == "" { t.Fatal("identifiant de mission absent") }
    raw = request("GET", "/api/missions/mission-vscode/"+job.ID, "", "test-session", 200)
    var result struct { Etat string `json:"etat"`; Resultat map[string]any `json:"resultat"` }
    if err := json.Unmarshal(raw, &result); err != nil || result.Etat != "TERMINEE" || len(result.Resultat) == 0 {
        t.Fatal("livrable simulé absent")
    }
    request("GET", "/api/network", "", "test-session", 200)
}
