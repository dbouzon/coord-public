// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package facade

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"coordengine/internal/coordlang"
	"coordengine/pkg/coordclient"
)

// transportFactice : enregistre les dépôts, ne délivre rien (recette 16).
type transportFactice struct {
	mu      sync.Mutex
	depots  []coordlang.Paquet
	koDepot bool // true = erreur transport (BUS_INDISPONIBLE)
}

func (t *transportFactice) Deposer(ctx context.Context, octets []byte) (*coordclient.ErreurRejet, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.koDepot {
		return nil, errTransportFactice{}
	}
	var p coordlang.Paquet
	if err := json.Unmarshal(octets, &p); err != nil {
		return nil, err
	}
	t.depots = append(t.depots, p)
	return nil, nil
}
func (t *transportFactice) Boite(ctx context.Context, adresse string) (*coordlang.Livre, *coordclient.ErreurRejet, error) {
	return nil, nil, nil // 204 : rien à livrer
}
func (t *transportFactice) Ack(ctx context.Context, id, adresse string) (int, *coordclient.ErreurRejet, error) {
	return 200, nil, nil
}
func (t *transportFactice) Revalider() error { return nil }

type errTransportFactice struct{}

func (errTransportFactice) Error() string { return "tunnel coupé (test)" }

func (t *transportFactice) nbDepots() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.depots)
}

// nouveauTest : facade complète sur transport factice + serveur HTTP éphémère.
func nouveauTest(t *testing.T) (*Facade, *transportFactice, *httptest.Server) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("COORD_JETON_BUS_FACADE", "jeton-bus-facade-secret")
	t.Setenv("COORD_JETON_MCP", "jeton-mcp-secret-1234")
	cfg := Config{
		Adresse:   "facade@coord-connectd",
		BusURL:    "http://127.0.0.1:1",
		Journal:   filepath.Join(dir, "journal.jsonl"),
		DB:        filepath.Join(dir, "facade.db"),
		ArriveeT2: "agent@coord-agent",
		Jeton:     coordclient.JetonEnvironnement{Variable: "COORD_JETON_BUS_FACADE"},
		Identites: []IdentiteFacade{{ID: "vps-mcp", JetonEnv: "COORD_JETON_MCP"}},
	}
	tr := &transportFactice{}
	cfg.Transport = tr
	f, err := Nouvelle(cfg)
	if err != nil {
		t.Fatalf("Nouvelle : %v", err)
	}
	t.Cleanup(f.Fermer)
	srv := httptest.NewServer(f.Handler())
	t.Cleanup(srv.Close)
	return f, tr, srv
}

// appel : requête HTTP authentifiée vers la facade.
func appel(t *testing.T, srv *httptest.Server, methode, chemin, cle, corps string) (int, []byte) {
	t.Helper()
	return appelJeton(t, srv, methode, chemin, cle, corps, "jeton-mcp-secret-1234")
}

func appelJeton(t *testing.T, srv *httptest.Server, methode, chemin, cle, corps, jeton string) (int, []byte) {
	t.Helper()
	var corpsReq io.Reader
	if corps != "" {
		corpsReq = strings.NewReader(corps)
	}
	req, err := http.NewRequest(methode, srv.URL+chemin, corpsReq)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+jeton)
	if corps != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if cle != "" {
		req.Header.Set("Idempotency-Key", cle)
	}
	rep, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer rep.Body.Close()
	b, _ := io.ReadAll(rep.Body)
	return rep.StatusCode, b
}

var corpsDemande = `{"type_demande":"INFERENCE","charge":{"texte":"ping"}}`

// T1.1 : nominal — POST 202, paquet visible sur le bus, réponse corrélée.
func TestNominal(t *testing.T) {
	f, tr, srv := nouveauTest(t)
	statut, corps := appel(t, srv, "POST", "/demandes", "cle-1", corpsDemande)
	if statut != 202 {
		t.Fatalf("statut %d : %s", statut, corps)
	}
	var rep map[string]any
	json.Unmarshal(corps, &rep)
	rid, _ := rep["request_id"].(string)
	if rid == "" {
		t.Fatalf("request_id absent : %s", corps)
	}
	if tr.nbDepots() != 1 {
		t.Fatalf("dépôts = %d, attendu 1", tr.nbDepots())
	}
	tr.mu.Lock()
	p := tr.depots[0]
	tr.mu.Unlock()
	if p.Arrivee != "agent@coord-agent" || p.Intention != "DEMANDE" {
		t.Fatalf("paquet mal adressé : %+v", p)
	}
	var charge map[string]any
	if err := json.Unmarshal([]byte(p.Payload), &charge); err != nil {
		t.Fatalf("payload non JSON : %v", err)
	}
	if charge["request_id"] != rid {
		t.Fatalf("corrélation perdue : %s != %s", charge["request_id"], rid)
	}
	// Réponse bus corrélée -> GET reponse 200
	payloadReponse, _ := json.Marshal(map[string]any{
		"request_id": rid, "reponse": map[string]string{"contenu": "pong"}})
	if err := f.correler(string(payloadReponse)); err != nil {
		t.Fatal(err)
	}
	statut, corps = appel(t, srv, "GET", "/demandes/"+rid+"/reponse", "", "")
	if statut != 200 || !strings.Contains(string(corps), "pong") {
		t.Fatalf("reponse %d : %s", statut, corps)
	}
	statut, corps = appel(t, srv, "GET", "/demandes/"+rid+"/etat", "", "")
	if statut != 200 || !strings.Contains(string(corps), "terminee") {
		t.Fatalf("etat %d : %s", statut, corps)
	}
}

// T1.2 : en cours -> 202 sans contenu ; inconnu -> 404 ; jeton non déclaré -> 401.
func TestReponsesEtErreursLecture(t *testing.T) {
	_, _, srv := nouveauTest(t)
	_, corps := appel(t, srv, "POST", "/demandes", "cle-2", corpsDemande)
	var rep map[string]any
	json.Unmarshal(corps, &rep)
	rid, _ := rep["request_id"].(string)
	statut, _ := appel(t, srv, "GET", "/demandes/"+rid+"/reponse", "", "")
	if statut != 202 {
		t.Fatalf("en cours = %d, attendu 202", statut)
	}
	statut, _ = appel(t, srv, "GET", "/demandes/inconnu/etat", "", "")
	if statut != 404 {
		t.Fatalf("inconnu = %d, attendu 404", statut)
	}
	// Un jeton non déclaré ne voit rien de plus (fail-closed, aucune divulgation).
	statut, _ = appelJeton(t, srv, "GET", "/demandes/"+rid+"/etat", "", "",
		"jeton-autre-secret")
	if statut != 401 {
		t.Fatalf("jeton inconnu = %d, attendu 401", statut)
	}
}

// T1.3 : authentification — sans jeton, jeton invalide.
func TestAuthentification(t *testing.T) {
	_, _, srv := nouveauTest(t)
	statut, _ := appelJeton(t, srv, "POST", "/demandes", "c", corpsDemande, "")
	if statut != 401 {
		t.Fatalf("sans jeton = %d, attendu 401", statut)
	}
	statut, _ = appelJeton(t, srv, "POST", "/demandes", "c", corpsDemande, "mauvais")
	if statut != 401 {
		t.Fatalf("mauvais jeton = %d, attendu 401", statut)
	}
}

// T1.4 : limites — corps > 64 Ko, Idempotency-Key absente/trop longue,
// type_demande absent.
func TestLimitesCorps(t *testing.T) {
	_, _, srv := nouveauTest(t)
	gros := `{"type_demande":"X","charge":"` + strings.Repeat("a", 70*1024) + `"}`
	statut, _ := appel(t, srv, "POST", "/demandes", "c1", gros)
	if statut != 400 {
		t.Fatalf("corps 70 Ko = %d, attendu 400", statut)
	}
	statut, _ = appel(t, srv, "POST", "/demandes", "", corpsDemande)
	if statut != 400 {
		t.Fatalf("sans clé = %d, attendu 400", statut)
	}
	statut, _ = appel(t, srv, "POST", "/demandes", strings.Repeat("k", 129), corpsDemande)
	if statut != 400 {
		t.Fatalf("clé 129 = %d, attendu 400", statut)
	}
	statut, _ = appel(t, srv, "POST", "/demandes", "c2", `{"charge":{}}`)
	if statut != 400 {
		t.Fatalf("sans type_demande = %d, attendu 400", statut)
	}
}

// T1.5 : idempotence — même clé/corps = même request_id sans second dépôt ;
// même clé/corps différent = 409 sans dépôt.
func TestIdempotence(t *testing.T) {
	_, tr, srv := nouveauTest(t)
	_, corps1 := appel(t, srv, "POST", "/demandes", "idem", corpsDemande)
	_, corps2 := appel(t, srv, "POST", "/demandes", "idem", corpsDemande)
	var r1, r2 map[string]any
	json.Unmarshal(corps1, &r1)
	json.Unmarshal(corps2, &r2)
	if r1["request_id"] != r2["request_id"] {
		t.Fatalf("redélivrance : %s != %s", r1["request_id"], r2["request_id"])
	}
	if tr.nbDepots() != 1 {
		t.Fatalf("dépôts = %d, attendu 1", tr.nbDepots())
	}
	statut, _ := appel(t, srv, "POST", "/demandes", "idem",
		`{"type_demande":"INFERENCE","charge":{"texte":"AUTRE"}}`)
	if statut != 409 {
		t.Fatalf("conflit = %d, attendu 409", statut)
	}
	if tr.nbDepots() != 1 {
		t.Fatalf("dépôt émis après conflit : %d", tr.nbDepots())
	}
}

// T1.6 : limitation de débit — 21e dépôt dans la minute = 429 + Retry-After.
func TestRateLimite(t *testing.T) {
	_, tr, srv := nouveauTest(t)
	for i := 0; i < DepotsParMinute; i++ {
		cle := fmt.Sprintf("cle-%d", i)
		statut, corps := appel(t, srv, "POST", "/demandes", cle, corpsDemande)
		if statut != 202 {
			t.Fatalf("dépôt %d = %d : %s", i, statut, corps)
		}
	}
	req, _ := http.NewRequest("POST", srv.URL+"/demandes", strings.NewReader(corpsDemande))
	req.Header.Set("Authorization", "Bearer jeton-mcp-secret-1234")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "cle-depasse")
	rep, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer rep.Body.Close()
	if rep.StatusCode != 429 {
		t.Fatalf("21e dépôt = %d, attendu 429", rep.StatusCode)
	}
	if ra := rep.Header.Get("Retry-After"); ra == "" {
		t.Fatal("Retry-After absent")
	}
	if tr.nbDepots() != DepotsParMinute {
		t.Fatalf("dépôts bus = %d, attendu %d", tr.nbDepots(), DepotsParMinute)
	}
}

// T1.7 : tunnel coupé — dépôt impossible -> 503 BUS_INDISPONIBLE,
// la demande n'est pas mise en file (retrait idempotence inclus).
func TestBusIndisponible(t *testing.T) {
	_, tr, srv := nouveauTest(t)
	tr.koDepot = true
	statut, corps := appel(t, srv, "POST", "/demandes", "cle-bus", corpsDemande)
	if statut != 503 || !strings.Contains(string(corps), "BUS_INDISPONIBLE") {
		t.Fatalf("tunnel coupé = %d : %s", statut, corps)
	}
	if tr.nbDepots() != 0 {
		t.Fatal("un paquet a été déposé malgré l'échec")
	}
	// Le client peut retenter immédiatement avec la même clé.
	tr.koDepot = false
	statut, _ = appel(t, srv, "POST", "/demandes", "cle-bus", corpsDemande)
	if statut != 202 {
		t.Fatalf("reprise après coupure = %d, attendu 202", statut)
	}
	if tr.nbDepots() != 1 {
		t.Fatalf("dépôts après reprise = %d, attendu 1", tr.nbDepots())
	}
}

// T1.8 : demande expirée -> 410, et la réponse tardive n'écrase rien.
func TestExpiration(t *testing.T) {
	f, _, srv := nouveauTest(t)
	_, corps := appel(t, srv, "POST", "/demandes", "cle-exp", corpsDemande)
	var rep map[string]any
	json.Unmarshal(corps, &rep)
	rid, _ := rep["request_id"].(string)
	// Forcer l'échéance directement dans le magasin (sans attendre 10 min).
	if _, err := f.db.Exec("UPDATE demandes SET expire_at = ? WHERE request_id = ?",
		time.Now().Add(-time.Second).Unix(), rid); err != nil {
		t.Fatal(err)
	}
	statut, _ := appel(t, srv, "GET", "/demandes/"+rid+"/reponse", "", "")
	if statut != 410 {
		t.Fatalf("expirée = %d, attendu 410", statut)
	}
	payloadReponse, _ := json.Marshal(map[string]any{"request_id": rid,
		"reponse": "trop tard"})
	if err := f.correler(string(payloadReponse)); err != nil {
		t.Fatal(err)
	}
	statut, _ = appel(t, srv, "GET", "/demandes/"+rid+"/reponse", "", "")
	if statut != 410 {
		t.Fatalf("réponse tardive acceptée : %d", statut)
	}
}

// T1.9 : redémarrage — les demandes et l'idempotence survivent.
func TestRedemarrage(t *testing.T) {
	f, tr, srv := nouveauTest(t)
	_, corps := appel(t, srv, "POST", "/demandes", "cle-restart", corpsDemande)
	var rep map[string]any
	json.Unmarshal(corps, &rep)
	rid, _ := rep["request_id"].(string)
	dbChemin := f.cfg.DB
	f.Fermer()
	srv.Close()
	os.Setenv("COORD_JETON_BUS_FACADE", "jeton-bus-facade-secret")
	cfg := f.cfg
	tr2 := &transportFactice{}
	cfg.Transport = tr2
	f2, err := Nouvelle(cfg)
	if err != nil {
		t.Fatalf("redémarrage : %v", err)
	}
	defer f2.Fermer()
	srv2 := httptest.NewServer(f2.Handler())
	defer srv2.Close()
	// même clé -> même request_id, aucun nouveau dépôt bus
	req, _ := http.NewRequest("POST", srv2.URL+"/demandes", strings.NewReader(corpsDemande))
	req.Header.Set("Authorization", "Bearer jeton-mcp-secret-1234")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "cle-restart")
	r2, err := srv2.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r2.Body.Close()
	b, _ := io.ReadAll(r2.Body)
	var rep2 map[string]any
	json.Unmarshal(b, &rep2)
	if r2.StatusCode != 202 || rep2["request_id"] != rid {
		t.Fatalf("après redémarrage : %d %s", r2.StatusCode, b)
	}
	if tr2.nbDepots() != 0 {
		t.Fatal("nouveau dépôt bus après redémarrage")
	}
	// l'état est lisible
	statut, _ := appelJeton(t, srv2, "GET", "/demandes/"+rid+"/etat", "", "",
		"jeton-mcp-secret-1234")
	if statut != 202 {
		t.Fatalf("état après redémarrage = %d", statut)
	}
	_ = dbChemin
	_ = tr
}
