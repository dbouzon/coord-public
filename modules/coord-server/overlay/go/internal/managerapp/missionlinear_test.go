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

func TestMissionLinearServiceChargeEtBrouillon(t *testing.T) {
    t.Setenv("COORD_MISSION_LINEAR_DB", t.TempDir()+"/linear.db")
	s, err := nouveauMissionLinearService()
    if err != nil {
        t.Fatal(err)
    }
    _, statut, err := s.catalogue.Obtenir("mission-linear", "1.0.0")
    if err != nil {
        t.Fatal(err)
    }
    if statut.Statut != "brouillon" {
        t.Fatalf("la définition doit être enregistrée en brouillon (approbation réservée au pilote), obtenu %q", statut.Statut)
    }
}

func TestMissionLinearGetDefinitionScellee(t *testing.T) {
    t.Setenv("COORD_MISSION_LINEAR_DB", t.TempDir()+"/linear.db")
	s, err := nouveauMissionLinearService()
    if err != nil {
        t.Fatal(err)
    }
    a := newApp("token", "")
    a.missiona = nouveauMissionAJobs("", "")
    a.missionlinear = s
    h := a.handler(http.NotFoundHandler())
    req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8790/api/missions/mission-linear", nil)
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
    if def["id"] != "mission-linear" || def["empreinte"] == "" {
        t.Fatalf("définition scellée attendue: %v", def["id"])
    }
    if corps["disponibilite"] != "brouillon" || corps["execution_disponible"] != false {
        t.Fatalf("disponibilite/execution inattendues: %v", corps)
    }
}

func TestMissionLinearPostValidationEt503(t *testing.T) {
    t.Setenv("COORD_MISSION_LINEAR_DB", t.TempDir()+"/linear.db")
	s, err := nouveauMissionLinearService()
    if err != nil {
        t.Fatal(err)
    }
    a := newApp("token", "")
    a.missiona = nouveauMissionAJobs("", "")
    a.missionlinear = s
    h := a.handler(http.NotFoundHandler())
    poster := func(body string) *httptest.ResponseRecorder {
        req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8790/api/missions/mission-linear", strings.NewReader(body))
        req.Header.Set("X-Coord-Manager-Token", "token")
        w := httptest.NewRecorder()
        h.ServeHTTP(w, req)
        return w
    }
    // Paramètres valides : exécution non configurée par défaut (aucun lancement réel sans pilote).
    valide := `{"type":"mission-linear","organisation":"dbouzon","session":"s1","issue":"COORD-286","texte":"mention","echeance_s":180}`
    if w := poster(valide); w.Code != http.StatusServiceUnavailable {
        t.Fatalf("POST valide doit rendre 503 EXECUTION_NON_CONFIGUREE: %d %s", w.Code, w.Body.String())
    }
    // Paramètres invalides : 400 PARAMETRES_INVALIDES.
    for _, body := range []string{
        `{"type":"mission-vscode","organisation":"dbouzon","session":"s1","issue":"COORD-286","texte":"x"}`,
        `{"type":"mission-linear","organisation":"dbouzon","session":"s1","issue":"COORD-286"}`,
        `{"type":"mission-linear","organisation":" ","session":"s1","issue":"COORD-286","texte":"x"}`,
        `{"type":"mission-linear","organisation":"dbouzon","session":"s1","issue":"COORD-286","texte":"x","inconnu":1}`,
        `{"type":"mission-linear","organisation":"dbouzon","session":"s1","issue":"COORD-286","texte":"x"} extra`,
        `pas-du-json`,
    } {
        if w := poster(body); w.Code != http.StatusBadRequest {
            t.Fatalf("POST %s : 400 attendu, obtenu %d %s", body, w.Code, w.Body.String())
        }
    }
}

func TestMissionLinearSansJeton401(t *testing.T) {
    t.Setenv("COORD_MISSION_LINEAR_DB", t.TempDir()+"/linear.db")
	s, err := nouveauMissionLinearService()
    if err != nil {
        t.Fatal(err)
    }
    a := newApp("token", "")
    a.missionlinear = s
    h := a.handler(http.NotFoundHandler())
    req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8790/api/missions/mission-linear", nil)
    w := httptest.NewRecorder()
    h.ServeHTTP(w, req)
    if w.Code != http.StatusUnauthorized {
        t.Fatalf("jeton requis attendu: %d", w.Code)
    }
}

func TestMissionLinearExecutionSimulee(t *testing.T) {
    t.Setenv("COORD_MISSION_LINEAR_EXECUTION", "simulee")
    t.Setenv("COORD_MISSION_LINEAR_DB", t.TempDir()+"/linear.db")
	s, err := nouveauMissionLinearService()
    if err != nil {
        t.Fatal(err)
    }
    _, statut, err := s.catalogue.Obtenir("mission-linear", "1.0.0")
    if err != nil {
        t.Fatal(err)
    }
    if statut.Statut != "approuvee" {
        t.Fatalf("avec autorisation pilote, la définition doit être approuvée, obtenu %q", statut.Statut)
    }
    a := newApp("token", "")
    a.missiona = nouveauMissionAJobs("", "")
    a.missionlinear = s
    h := a.handler(http.NotFoundHandler())
    // GET : exécution disponible et définition approuvée.
    req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8790/api/missions/mission-linear", nil)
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
    if _, err := s.db.Exec("INSERT INTO linear_instances VALUES(?,?,?)", "instance-1", "mission-linear", "1.0.0"); err != nil { t.Fatal(err) }
    if _, err := s.db.Exec("INSERT INTO linear_association VALUES(?,?)", "coord-linear", "instance-1"); err != nil { t.Fatal(err) }
    // POST valide : admission 202 puis consultation d'état avec livrable conforme au schéma de sortie scellé.
    req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8790/api/missions/mission-linear",
        strings.NewReader(`{"type":"mission-linear","organisation":"dbouzon","session":"s1","issue":"COORD-286","texte":"mention","echeance_s":180,"instance_id":"instance-1"}`))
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
    req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8790/api/missions/mission-linear/"+id, nil)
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
    if !ok || resultat["mission_id"] != id || resultat["etat"] != "repondue" || resultat["trace"] == "" || resultat["fin"] == "" {
        t.Fatalf("livrable conforme au schéma de sortie attendu: %v", etat)
    }
    // Consultation d'état sans double exécution : même id, même résultat.
    req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8790/api/missions/mission-linear/"+id, nil)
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
    req = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8790/api/missions/mission-linear",
        strings.NewReader(`{"type":"mission-linear","organisation":"dbouzon","session":"s1","issue":"COORD-286","texte":" "}`))
    req.Header.Set("X-Coord-Manager-Token", "token")
    w = httptest.NewRecorder()
    h.ServeHTTP(w, req)
    if w.Code != http.StatusBadRequest {
        t.Fatalf("POST invalide : 400 attendu, obtenu %d %s", w.Code, w.Body.String())
    }
    // Mission inconnue : 404.
    req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8790/api/missions/mission-linear/00000000000000000000000000000000", nil)
    req.Header.Set("X-Coord-Manager-Token", "token")
    w = httptest.NewRecorder()
    h.ServeHTTP(w, req)
    if w.Code != http.StatusNotFound {
        t.Fatalf("GET inconnu : 404 attendu, obtenu %d", w.Code)
    }
}


func TestMissionLinearAssociationEtReprise(t *testing.T) {
    t.Setenv("COORD_MISSION_LINEAR_DB", t.TempDir()+"/linear.db")
    t.Setenv("COORD_MISSION_LINEAR_EXECUTION", "simulee")
    s, err := nouveauMissionLinearService()
    if err != nil { t.Fatal(err) }
    call := func(method, path, body string) *httptest.ResponseRecorder {
        req := httptest.NewRequest(method, "/api/missions/mission-linear"+path, strings.NewReader(body))
        w := httptest.NewRecorder()
        s.servir(w, req)
        return w
    }
    if w := call("POST", "/instances", `{"id":"instance-1","type":"mission-linear","version":"1.0.0"}`); w.Code != 201 {
        t.Fatalf("création: %d %s",w.Code,w.Body.String())
    }
    if w := call("POST", "/association", `{"connecteur":"coord-linear","instance_id":"absente","type":"mission-linear","version":"1.0.0"}`); w.Code != 404 {
        t.Fatalf("instance inconnue: %d",w.Code)
    }
    if w := call("POST", "/association", `{"connecteur":"coord-linear","instance_id":"instance-1","type":"mission-linear","version":"1.0.0"}`); w.Code != 200 {
        t.Fatalf("association: %d %s",w.Code,w.Body.String())
    }
    req := configMissionLinear{Type:"mission-linear",Organisation:"org",Session:"s1",Issue:"i1",Texte:"test",RequestID:"req-1",InstanceID:"instance-1"}
    id, err := s.executer(req)
    if err != nil || id != "req-1" { t.Fatalf("première exécution: %s %v",id,err) }
    var avant string
    if err := s.db.QueryRow("SELECT resultat FROM linear_jobs WHERE id=?",id).Scan(&avant); err != nil { t.Fatal(err) }
    if err := s.db.Close(); err != nil { t.Fatal(err) }
    s, err = nouveauMissionLinearService()
    if err != nil { t.Fatal(err) }
    defer s.db.Close()
    if w := call("GET","/association",""); w.Code != 200 || !strings.Contains(w.Body.String(),"instance-1") {
        t.Fatalf("association après reprise: %d %s",w.Code,w.Body.String())
    }
    if _, err := s.executer(req); err != nil { t.Fatal(err) }
    var apres string
    if err := s.db.QueryRow("SELECT resultat FROM linear_jobs WHERE id=?",id).Scan(&apres); err != nil || avant != apres {
        t.Fatalf("résultat après reprise différent: %v",err)
    }
    req.Texte = "modifié"
    if _, err := s.executer(req); err != errConflitLinear { t.Fatalf("conflit attendu: %v",err) }
    req.InstanceID = "autre"
    if _, err := s.executer(req); err != errInstanceRefusee { t.Fatalf("instance refusée attendue: %v",err) }
}

func TestMissionsListeInclutMissionLinear(t *testing.T) {
    s, err := nouveauMissionLinearService()
    if err != nil {
        t.Fatal(err)
    }
    a := newApp("token", "")
    a.missionlinear = s
    h := a.handler(http.NotFoundHandler())
    req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8790/api/missions", nil)
    req.Header.Set("X-Coord-Manager-Token", "token")
    w := httptest.NewRecorder()
    h.ServeHTTP(w, req)
    if w.Code != http.StatusOK {
        t.Fatalf("GET /api/missions: %d %s", w.Code, w.Body.String())
    }
    if !strings.Contains(w.Body.String(), `"id":"mission-linear"`) || !strings.Contains(w.Body.String(), `"disponibilite":"brouillon"`) {
        t.Fatalf("mission-linear doit figurer en brouillon dans les missions: %s", w.Body.String())
    }
}
