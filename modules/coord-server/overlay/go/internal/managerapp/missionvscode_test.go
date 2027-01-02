// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package managerapp

import (
    "encoding/json"
    "net/http"
    "net/http/httptest"
    "strings"
    "testing"
)

func TestMissionVscodeServiceChargeEtBrouillon(t *testing.T) {
    s, err := nouveauMissionVscodeService()
    if err != nil {
        t.Fatal(err)
    }
    _, statut, err := s.catalogue.Obtenir("mission-vscode", "1.0.0")
    if err != nil {
        t.Fatal(err)
    }
    if statut.Statut != "brouillon" {
        t.Fatalf("la définition doit être enregistrée en brouillon (approbation réservée au pilote), obtenu %q", statut.Statut)
    }
}

func TestMissionVscodeGetDefinitionScellee(t *testing.T) {
    s, err := nouveauMissionVscodeService()
    if err != nil {
        t.Fatal(err)
    }
    a := newApp("token", "")
    a.missiona = nouveauMissionAJobs("", "")
    a.missionvscode = s
    h := a.handler(http.NotFoundHandler())
    req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8790/api/missions/mission-vscode", nil)
    req.Header.Set("X-Coord-Manager-Token", "token")
    w := httptest.NewRecorder()
    h.ServeHTTP(w, req)
    if w.Code != http.StatusOK {
        t.Fatalf("GET definition: %d %s", w.Code, w.Body.String())
    }
    var corps map[string]any
    if err := json.Unmarshal(w.Body.Bytes(), &corps); err != nil {
        t.Fatal(err)
    }
    def := corps["definition"].(map[string]any)
    if def["id"] != "mission-vscode" || def["empreinte"] == "" {
        t.Fatalf("définition scellée attendue: %v", def["id"])
    }
    if corps["disponibilite"] != "brouillon" || corps["execution_disponible"] != false {
        t.Fatalf("disponibilite/execution inattendues: %v", corps)
    }
}

func TestMissionVscodePostValidationEt503(t *testing.T) {
    s, err := nouveauMissionVscodeService()
    if err != nil {
        t.Fatal(err)
    }
    a := newApp("token", "")
    a.missiona = nouveauMissionAJobs("", "")
    a.missionvscode = s
    h := a.handler(http.NotFoundHandler())
    poster := func(body string) *httptest.ResponseRecorder {
        req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8790/api/missions/mission-vscode", strings.NewReader(body))
        req.Header.Set("X-Coord-Manager-Token", "token")
        w := httptest.NewRecorder()
        h.ServeHTTP(w, req)
        return w
    }
    // Paramètres valides : exécution non configurée par défaut (aucun lancement réel sans pilote).
    if w := poster(`{"type":"mission-vscode","tache":"Qualifier","depot":"dbouzon/coord"}`); w.Code != http.StatusServiceUnavailable {
        t.Fatalf("POST valide doit rendre 503 EXECUTION_NON_CONFIGUREE: %d %s", w.Code, w.Body.String())
    }
    // Paramètres invalides : 400 PARAMETRES_INVALIDES.
    for _, body := range []string{
        `{"type":"mission-a","tache":"x"}`,
        `{"type":"mission-vscode"}`,
        `{"type":"mission-vscode","tache":"  "}`,
        `{"type":"mission-vscode","tache":"x","inconnu":1}`,
        `{"type":"mission-vscode","tache":"x"} extra`,
        `pas-du-json`,
    } {
        if w := poster(body); w.Code != http.StatusBadRequest {
            t.Fatalf("POST %s : 400 attendu, obtenu %d %s", body, w.Code, w.Body.String())
        }
    }
}

func TestMissionVscodeSansJeton401(t *testing.T) {
    s, err := nouveauMissionVscodeService()
    if err != nil {
        t.Fatal(err)
    }
    a := newApp("token", "")
    a.missionvscode = s
    h := a.handler(http.NotFoundHandler())
    req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8790/api/missions/mission-vscode", nil)
    w := httptest.NewRecorder()
    h.ServeHTTP(w, req)
    if w.Code != http.StatusUnauthorized {
        t.Fatalf("jeton requis attendu: %d", w.Code)
    }
}

func TestMissionVscodeExecutionSimulee(t *testing.T) {
    t.Setenv("COORD_MISSION_VSCODE_EXECUTION", "simulee")
    s, err := nouveauMissionVscodeService()
    if err != nil {
        t.Fatal(err)
    }
    _, statut, err := s.catalogue.Obtenir("mission-vscode", "1.0.0")
    if err != nil {
        t.Fatal(err)
    }
    if statut.Statut != "approuvee" {
        t.Fatalf("avec autorisation pilote, la définition doit être approuvée, obtenu %q", statut.Statut)
    }
    a := newApp("token", "")
    a.missiona = nouveauMissionAJobs("", "")
    a.missionvscode = s
    h := a.handler(http.NotFoundHandler())
    // GET : exécution disponible et définition approuvée.
    req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8790/api/missions/mission-vscode", nil)
    req.Header.Set("X-Coord-Manager-Token", "token")
    w := httptest.NewRecorder()
    h.ServeHTTP(w, req)
    var corps map[string]any
    if err := json.Unmarshal(w.Body.Bytes(), &corps); err != nil {
        t.Fatal(err)
    }
    if corps["execution_disponible"] != true || corps["disponibilite"] != "approuvee" {
        t.Fatalf("GET: execution_disponible=true et approuvee attendus: %v", corps)
    }
    // POST valide : admission 202 puis consultation d'état avec livrable conforme au schéma de sortie scellé.
    req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8790/api/missions/mission-vscode",
        strings.NewReader(`{"type":"mission-vscode","tache":"Qualifier le pack 0.7.0","depot":"dbouzon/coord"}`))
    req.Header.Set("X-Coord-Manager-Token", "token")
    w = httptest.NewRecorder()
    h.ServeHTTP(w, req)
    if w.Code != http.StatusAccepted {
        t.Fatalf("POST valide : 202 attendu, obtenu %d %s", w.Code, w.Body.String())
    }
    var admission map[string]string
    if err := json.Unmarshal(w.Body.Bytes(), &admission); err != nil {
        t.Fatal(err)
    }
    id := admission["id"]
    if id == "" {
        t.Fatal("identifiant de mission absent")
    }
    req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8790/api/missions/mission-vscode/"+id, nil)
    req.Header.Set("X-Coord-Manager-Token", "token")
    w = httptest.NewRecorder()
    h.ServeHTTP(w, req)
    if w.Code != http.StatusOK {
        t.Fatalf("GET état: 200 attendu, obtenu %d %s", w.Code, w.Body.String())
    }
    var etat map[string]any
    if err := json.Unmarshal(w.Body.Bytes(), &etat); err != nil {
        t.Fatal(err)
    }
    if etat["etat"] != "TERMINEE" {
        t.Fatalf("état TERMINEE attendu: %v", etat)
    }
    resultat, ok := etat["resultat"].(map[string]any)
    if !ok || resultat["mission_id"] != id || resultat["rapport"] == "" || resultat["fin"] == "" {
        t.Fatalf("livrable conforme au schéma de sortie attendu: %v", etat)
    }
    // Consultation d'état sans double exécution : même id, même résultat.
    req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8790/api/missions/mission-vscode/"+id, nil)
    req.Header.Set("X-Coord-Manager-Token", "token")
    w = httptest.NewRecorder()
    h.ServeHTTP(w, req)
    var etat2 map[string]any
    if err := json.Unmarshal(w.Body.Bytes(), &etat2); err != nil {
        t.Fatal(err)
    }
    if etat2["resultat"].(map[string]any)["fin"] != resultat["fin"] {
        t.Fatalf("consultation d'état sans double exécution: fin identique attendue")
    }
    // Paramètres invalides toujours 400 même en mode exécution.
    req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8790/api/missions/mission-vscode",
        strings.NewReader(`{"type":"mission-vscode","tache":"  "}`))
    req.Header.Set("X-Coord-Manager-Token", "token")
    w = httptest.NewRecorder()
    h.ServeHTTP(w, req)
    if w.Code != http.StatusBadRequest {
        t.Fatalf("POST invalide : 400 attendu, obtenu %d %s", w.Code, w.Body.String())
    }
    // Mission inconnue : 404.
    req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8790/api/missions/mission-vscode/00000000000000000000000000000000", nil)
    req.Header.Set("X-Coord-Manager-Token", "token")
    w = httptest.NewRecorder()
    h.ServeHTTP(w, req)
    if w.Code != http.StatusNotFound {
        t.Fatalf("GET inconnu : 404 attendu, obtenu %d", w.Code)
    }
}

func TestMissionANonRegressionRoute(t *testing.T) {
    a := newApp("token", "")
    a.missiona = nouveauMissionAJobs("", "")
    h := a.handler(http.NotFoundHandler())
    req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8790/api/missions/missiona", nil)
    req.Header.Set("X-Coord-Manager-Token", "token")
    w := httptest.NewRecorder()
    h.ServeHTTP(w, req)
    if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "mission-a") {
        t.Fatalf("route missiona non régressée attendue: %d %s", w.Code, w.Body.String())
    }
}
