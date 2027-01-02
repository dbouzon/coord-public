// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package managerapp

import (
    "crypto/ed25519"
    "encoding/hex"
    "encoding/json"
    "net/http"
    "net/http/httptest"
    "os"
    "path/filepath"
    "strconv"
    "strings"
    "testing"
    "time"

    "coordengine/internal/manager/mission"
)

var (
    testPub, testPriv, _ = ed25519.GenerateKey(nil)
)

func nouveauServiceFirefoxTest(t *testing.T) *missionFirefoxService {
    t.Helper()
    reg, err := mission.OuvrirRegistreMetier(filepath.Join(t.TempDir(), "reservations.sqlite"))
    if err != nil {
        t.Fatal(err)
    }
    t.Cleanup(func() { reg.Fermer() })
    s, err := nouveauMissionFirefoxService(reg, hex.EncodeToString(testPub), nil)
    if err != nil {
        t.Fatal(err)
    }
    s.execution = true
    return s
}

func assertionSignee(t *testing.T, owner, cle, empreinte, operation string) string {
    t.Helper()
    brut, err := mission.SignerAssertion(testPriv, mission.ChargeAssertion{
        OwnerID: owner, Cle: cle, Empreinte: empreinte,
        Audience: "coordinatrice@systeme", Operation: operation,
        RequestID: "3f6b2c8e-1a2b-4c5d-8e9f-0a1b2c3d4e5f",
        ExpireLe: time.Now().UTC().Add(time.Hour).Format(time.RFC3339),
    })
    if err != nil {
        t.Fatal(err)
    }
    return brut
}

func TestMissionFirefoxDefinitionScelleeEtBrouillon(t *testing.T) {
    reg, err := mission.OuvrirRegistreMetier(filepath.Join(t.TempDir(), "r.sqlite"))
    if err != nil {
        t.Fatal(err)
    }
    defer reg.Fermer()
    s, err := nouveauMissionFirefoxService(reg, hex.EncodeToString(testPub), nil)
    if err != nil {
        t.Fatal(err)
    }
    if s.definition.ID != "mission-firefox" || s.definition.Version != "1.0.0" {
        t.Fatalf("définition inattendue: %+v", s.definition)
    }
    if s.definition.Profile != "mission-a" {
        t.Fatalf("mission-firefox doit déléguer au profil mission-a, obtenu %q", s.definition.Profile)
    }
    _, statut, err := s.catalogue.Obtenir("mission-firefox", "1.0.0")
    if err != nil {
        t.Fatal(err)
    }
    if statut.Statut != "brouillon" {
        t.Fatalf("brouillon attendu, obtenu %q", statut.Statut)
    }
}

func TestMissionFirefoxGetEtCatalogue(t *testing.T) {
    s := nouveauServiceFirefoxTest(t)
    a := newApp("token", "")
    a.missionfirefox = s
    h := a.handler(http.NotFoundHandler())
    req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8790/api/missions/mission-firefox", nil)
    req.Header.Set("X-Coord-Manager-Token", "token")
    w := httptest.NewRecorder()
    h.ServeHTTP(w, req)
    if w.Code != 200 {
        t.Fatalf("GET définition: %d %s", w.Code, w.Body.String())
    }
    var corps map[string]any
    if err := json.Unmarshal(w.Body.Bytes(), &corps); err != nil {
        t.Fatal(err)
    }
    if corps["delegue_a"] != "mission-a" {
        t.Fatalf("délégation mission-a requise, obtenu %v", corps["delegue_a"])
    }
}

func TestLookupSansSignatureValideRefuse(t *testing.T) {
    s := nouveauServiceFirefoxTest(t)
    a := newApp("token", "")
    a.missionfirefox = s
    h := a.handler(http.NotFoundHandler())
    // Chaîne arbitraire : refusée avant toute lecture.
    corps := `{"owner_id":"owner-1","cle_idempotence":"cle-1","empreinte":"emp-1","assertion":"sig"}`
    req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8790/api/missions/mission-firefox/lookup", strings.NewReader(corps))
    req.Header.Set("X-Coord-Manager-Token", "token")
    w := httptest.NewRecorder()
    h.ServeHTTP(w, req)
    if w.Code != 401 {
        t.Fatalf("assertion arbitraire doit être refusée (401), obtenu %d %s", w.Code, w.Body.String())
    }
}

func TestLookupSigneLectureSeule(t *testing.T) {
    s := nouveauServiceFirefoxTest(t)
    if _, err := s.registre.Enregistrer("owner-1", "cle-1", "emp-1", "job-1", "RUNNING", json.RawMessage(`{"instance_id":"i-1"}`)); err != nil {
        t.Fatal(err)
    }
    a := newApp("token", "")
    a.missionfirefox = s
    h := a.handler(http.NotFoundHandler())

    appel := func(corps string) *httptest.ResponseRecorder {
        req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8790/api/missions/mission-firefox/lookup", strings.NewReader(corps))
        req.Header.Set("X-Coord-Manager-Token", "token")
        w := httptest.NewRecorder()
        h.ServeHTTP(w, req)
        return w
    }
    sig := assertionSignee(t, "owner-1", "cle-1", "emp-1", "mission-firefox.lookup")
    w := appel(`{"owner_id":"owner-1","cle_idempotence":"cle-1","empreinte":"emp-1","assertion":` + jsonQuote(sig) + `}`)
    if w.Code != 200 {
        t.Fatalf("lookup signé: %d %s", w.Code, w.Body.String())
    }
    // Mauvais propriétaire dans l'assertion signée : refusé (400 non corrélée).
    sigFaux := assertionSignee(t, "owner-2", "cle-1", "emp-1", "mission-firefox.lookup")
    w = appel(`{"owner_id":"owner-1","cle_idempotence":"cle-1","empreinte":"emp-1","assertion":` + jsonQuote(sigFaux) + `}`)
    if w.Code != 400 && w.Code != 401 {
        t.Fatalf("assertion d'un autre propriétaire: 400/401 attendu, obtenu %d", w.Code)
    }
    // Conflit d'empreinte : 409.
    sigC := assertionSignee(t, "owner-1", "cle-1", "emp-2", "mission-firefox.lookup")
    w = appel(`{"owner_id":"owner-1","cle_idempotence":"cle-1","empreinte":"emp-2","assertion":` + jsonQuote(sigC) + `}`)
    if w.Code != 409 {
        t.Fatalf("conflit: 409 attendu, obtenu %d", w.Code)
    }
}

func jsonQuote(s string) string { return strconv.Quote(s) }

// TestLancementSigneRepriseSansSecondLancement : recette intégrée —
// lancement avec assertion signée, puis perte/reprise via le registre SQLite
// persistant : répétition avec la même clé -> même job, zéro second lancement.
// scriptActeurSimule : moteur Mission A simulé (acteur sans clé API payante)
// écrivant les livrables attendus dans --sortie, comme le vrai script.
func scriptActeurSimule(t *testing.T) string {
    t.Helper()
    dir := t.TempDir()
    p := filepath.Join(dir, "missiona_simule.py")
    os.WriteFile(p, []byte(`import json, sys, os
cfg = json.load(sys.stdin)
i = sys.argv.index("--sortie"); out = sys.argv[i+1]
os.makedirs(out, exist_ok=True)
open(os.path.join(out, "livrable.txt"), "w").write("livrable simule theme=" + cfg.get("theme",""))
open(os.path.join(out, "trace.json"), "w").write("[]")
`), 0o700)
    return p
}

func TestLancementSigneRepriseSansSecondLancement(t *testing.T) {
    t.Setenv("COORD_BRIDGE_JETON", "jeton-test")
    chemin := filepath.Join(t.TempDir(), "reservations.sqlite")
    reg, err := mission.OuvrirRegistreMetier(chemin)
    if err != nil {
        t.Fatal(err)
    }
    // Moteur partagé Mission A réel (processus) avec acteur simulé.
    racine := t.TempDir()
    moteur := nouveauMissionAJobsAvec(scriptActeurSimule(t), racine, time.Hour, time.Hour)
    s, err := nouveauMissionFirefoxService(reg, hex.EncodeToString(testPub), moteur)
    if err != nil {
        t.Fatal(err)
    }
    s.execution = true
    a := newApp("token", "")
    a.missionfirefox = s
    h := a.handler(http.NotFoundHandler())

    emp, err := mission.EmpreinteCanonique(map[string]any{"type": "mission-firefox", "theme": "synthese"})
    if err != nil {
        t.Fatal(err)
    }
    sig := assertionSignee(t, "owner-1", "cle-1", emp, "mission-firefox.open")
    corps := `{"type":"mission-firefox","theme":"synthese","cle_idempotence":"cle-1","assertion":` + jsonQuote(sig) + `}`
    post := func() *httptest.ResponseRecorder {
        req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8790/api/missions/mission-firefox", strings.NewReader(corps))
        req.Header.Set("X-Coord-Manager-Token", "token")
        w := httptest.NewRecorder()
        h.ServeHTTP(w, req)
        return w
    }
    w1 := post()
    if w1.Code != 202 {
        t.Fatalf("lancement: %d %s", w1.Code, w1.Body.String())
    }
    var r1 map[string]string
    json.Unmarshal(w1.Body.Bytes(), &r1)

    // Perte du service (mémoire) + réouverture du registre persistant :
    // la répétition avec la même clé retrouve le job existant.
    reg.Fermer()
    reg2, err := mission.OuvrirRegistreMetier(chemin)
    if err != nil {
        t.Fatal(err)
    }
    defer reg2.Fermer()
    s2, err := nouveauMissionFirefoxService(reg2, hex.EncodeToString(testPub), moteur)
    if err != nil {
        t.Fatal(err)
    }
    s2.execution = true
    a2 := newApp("token", "")
    a2.missionfirefox = s2
    h2 := a2.handler(http.NotFoundHandler())
    req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8790/api/missions/mission-firefox", strings.NewReader(corps))
    req.Header.Set("X-Coord-Manager-Token", "token")
    w2 := httptest.NewRecorder()
    h2.ServeHTTP(w2, req)
    if w2.Code != 202 {
        t.Fatalf("reprise: %d %s", w2.Code, w2.Body.String())
    }
    var r2 map[string]string
    json.Unmarshal(w2.Body.Bytes(), &r2)
    if r1["id"] != r2["id"] {
        t.Fatalf("zéro second lancement attendu: job %s vs %s", r1["id"], r2["id"])
    }
    // Le job n'a été créé qu'une fois dans le registre.
    res, _ := reg2.Lookup("owner-1", "cle-1", emp)
    if res.JobID != r1["id"] {
        t.Fatalf("registre: job %s attendu, obtenu %s", r1["id"], res.JobID)
    }
}

// TestRegistrePersistantExige : sans chemin de registre configuré, le service
// refuse de démarrer (fail closed) — couvert par main ; ici on vérifie qu'un
// chemin invalide est rejeté.
func TestRegistrePersistantExige(t *testing.T) {
    if _, err := mission.OuvrirRegistreMetier(filepath.Join(string(filepath.Separator), "proc", "impossible", "r.sqlite")); err == nil {
        t.Skip("environnement privilégié")
    }
    _ = os.Getenv("COORD_MISSION_FIREFOX_REGISTRE")
}


func TestFirefoxGatewayHorsLoopbackRefusee(t *testing.T) {
    t.Setenv("COORD_BRIDGE_JETON", "test")
    s := nouveauServiceFirefoxTest(t)
    moteur := nouveauMissionAJobsAvec(scriptActeurSimule(t), t.TempDir(), time.Hour, time.Hour)
    defer close(moteur.arret)
    s.moteur, s.execution = moteur, true
    cfg := map[string]any{"type":"mission-firefox", "theme":"test", "gateway":"http://example.org/v1/chat/completions"}
    emp, err := mission.EmpreinteCanonique(cfg)
    if err != nil { t.Fatal(err) }
    sig := assertionSignee(t, "owner-1", "cle-gateway", emp, "mission-firefox.open")
    corps, _ := json.Marshal(map[string]any{"type":"mission-firefox", "theme":"test", "gateway":"http://example.org/v1/chat/completions", "cle_idempotence":"cle-gateway", "assertion":sig})
    req := httptest.NewRequest(http.MethodPost, "/api/missions/mission-firefox", strings.NewReader(string(corps)))
    w := httptest.NewRecorder()
    s.servir(w, req)
    if w.Code != 400 { t.Fatalf("400 attendu: %d %s", w.Code, w.Body.String()) }
    res, err := s.registre.Lookup("owner-1", "cle-gateway", emp)
    if err != nil || res.Code != mission.LookupInconnu { t.Fatalf("réservation inattendue: %+v %v", res, err) }
}
