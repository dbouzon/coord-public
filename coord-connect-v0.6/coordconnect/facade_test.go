// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Recettes T5 / R8 : régression de la façade coord-connectd (PR #82) sur
// le NOUVEAU transport CNET/TCC/LANG (mode service, option 1 du CR T1).
// Banc réel in-process : coordinatrice loopback, connecteur « coord »
// (service d'appel en écho, admission INFO incluse), connecteur
// « atelier » servant mcp@atelier dont le ServiceAppel EST la façade,
// session sortante de la façade (identité unique mcp@atelier), client
// appelant app@coord. Aucun PASS sans exécution :
// go test ./coordconnect/ -race -count=1
package coordconnect

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	lang "github.com/dbouzon/coord-public/coord-connect-v0.6/internal/coordlang"
	rail "github.com/dbouzon/coord-public/coord-connect-v0.6/internal/coordrail"

	_ "modernc.org/sqlite" // driver du registre d'appels
)

const (
	jetonFaçadeTest   = "JETON-FACADE-TEST"
	secretServiceBanc = "jeton-lang-service-banc-mcp"
)

// bancFaçade : coordinatrice + connecteur de dépôt (echo) + connecteur
// servant mcp@atelier via la façade + vraie session de la façade.
type bancFaçade struct {
	cfg     Config
	coordC  Carte
	mcpC    Carte
	journal string
}

// monterFaçade : la façade est créée AVANT le banc (son Service est
// branché dans le connecteur « atelier »), la session est ouverte APRÈS
// (le connecteur de dépôt doit exister pour se raccorder).
func monterFaçade(t *testing.T, délai time.Duration) (*FaçadeMCP, *httptest.Server, *bancFaçade) {
	t.Helper()
	dir := t.TempDir()
	jetonBrut := []byte("jeton-machine-atelier-b-0123456789abcdef")
	chemin := filepath.Join(dir, "jeton-machine")
	if err := os.WriteFile(chemin, jetonBrut, 0o600); err != nil {
		t.Fatal(err)
	}
	journal := filepath.Join(dir, "journal.jsonl")

	f := NouvelleFaçadeMCP(nil, "mcp@atelier", jetonFaçadeTest, délai)
	t.Cleanup(f.Arreter)

	coord := rail.NouvelleCoordinatrice("atelier-a", rail.Jetons{"atelier-b": jetonBrut})
	bus, err := lang.NouveauBus(lang.Config{DB: filepath.Join(dir, "reg.sqlite")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = bus.Fermer() })
	bus.InscrireProcess("coord", []string{"coord@atelier-a"})
	bus.InscrireProcess("atelier", []string{"mcp@atelier"})
	bus.EmettreJeton(secretServiceBanc, []string{"app@coord", "mcp@atelier"}, time.Time{})

	regCoord, err := lang.OuvrirRegistreAppels(filepath.Join(dir, "appels-coord.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = regCoord.Fermer() })
	regMCP, err := lang.OuvrirRegistreAppels(filepath.Join(dir, "appels-mcp.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = regMCP.Fermer() })

	// Connecteur « coord » : echo, admission INFO incluse (adaptateur
	// d'appel seul : il gère lui-même l'admission Lang).
	e1, err := coord.Enregistrer("coord", "coord@atelier-a", "coord-connect", "")
	if err != nil {
		t.Fatal(err)
	}
	e1.AdaptateurAppel = rail.NouveauAdaptateurAppel(bus, regCoord,
		func(demandeur string, appel lang.ChargeAppel) (json.RawMessage, string) {
			return json.RawMessage(`{"echo":"` + appel.Operation + `","demandeur":"` + demandeur + `"}`), ""
		}, secretServiceBanc)
	go func() { _ = rail.ServirConnecteur(e1) }()

	// Connecteur « atelier » : mcp@atelier servi par LA FAÇADE.
	e2, err := coord.Enregistrer("atelier", "mcp@atelier", "coord-connect", "")
	if err != nil {
		t.Fatal(err)
	}
	e2.AdaptateurAppel = rail.NouveauAdaptateurAppel(bus, regMCP, f.Service(), secretServiceBanc)
	go func() { _ = rail.ServirConnecteur(e2) }()

	cfg := Config{Host: "127.0.0.1", Machine: "atelier-b", JetonChemin: chemin}
	b := &bancFaçade{
		cfg:     cfg,
		journal: journal,
		coordC:  Carte{Nom: e1.Nom, Adresse: e1.Adresse, Type: e1.Type, Octet: e1.Octet, Port: e1.Port},
		mcpC:    Carte{Nom: e2.Nom, Adresse: e2.Adresse, Type: e2.Type, Octet: e2.Octet, Port: e2.Port},
	}

	// Vraie session sortante de la façade (identité unique mcp@atelier).
	s, err := OuvrirSession(cfg, b.coordC, "mcp@atelier", journal)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Fermer)
	f.session = s

	srv := httptest.NewServer(f.Mux())
	t.Cleanup(srv.Close)
	return f, srv, b
}

// appelHTTP : requête façade, rend statut + corps décodé.
func appelHTTP(t *testing.T, srv *httptest.Server, méthode, chemin string, corps map[string]string, avecJeton bool) (int, map[string]any) {
	t.Helper()
	var lect []byte
	if corps != nil {
		lect, _ = json.Marshal(corps)
	}
	req, err := http.NewRequest(méthode, srv.URL+chemin, strings.NewReader(string(lect)))
	if err != nil {
		t.Fatal(err)
	}
	if avecJeton {
		req.Header.Set(enteteJeton, jetonFaçadeTest)
	}
	req.Header.Set("Content-Type", "application/json")
	rep, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer rep.Body.Close()
	var m map[string]any
	_ = json.NewDecoder(rep.Body).Decode(&m)
	return rep.StatusCode, m
}

// appelerMCP : client CNET app@coord déposant une DEMANDE sur mcp@atelier
// en goroutine ; verdict rendu sur le canal.
func appelerMCP(t *testing.T, b *bancFaçade) chan string {
	t.Helper()
	r, err := Ouvrir(b.cfg, b.mcpC, "app@coord")
	if err != nil {
		t.Fatal(err)
	}
	out := make(chan string, 1)
	go func() {
		defer r.Fermer()
		_, rep, _, err := r.Appel("mcp@atelier", "mcp.executer", json.RawMessage(`{"tache":"analyse"}`), 10*time.Second)
		if err != nil {
			out <- "ERR:" + err.Error()
			return
		}
		out <- string(rep.Payload)
	}()
	return out
}

// attendrePaquets : sonde /paquets jusqu'à n appels en attente (borné).
func attendrePaquets(t *testing.T, srv *httptest.Server, n int) []any {
	t.Helper()
	limite := time.Now().Add(5 * time.Second)
	for time.Now().Before(limite) {
		_, m := appelHTTP(t, srv, "GET", "/paquets", nil, true)
		if l, ok := m["paquets"].([]any); ok && len(l) >= n {
			return l
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("appels non présentés en temps borné (want %d)", n)
	return nil
}

// TestFacadeRepondre (régression PR #82) : DEMANDE CNET réelle → file →
// /paquets → /repondre → le demandeur reçoit SUCCEEDED avec le résultat exact.
func TestFacadeRepondre(t *testing.T) {
	_, srv, b := monterFaçade(t, time.Minute)
	fin := appelerMCP(t, b)

	liste := attendrePaquets(t, srv, 1)
	p0 := liste[0].(map[string]any)
	if p0["demandeur"] != "app@coord" || p0["operation"] != "mcp.executer" {
		t.Fatalf("appel présenté incorrect : %v", p0)
	}
	id := p0["id"].(string)
	s, m := appelHTTP(t, srv, "POST", "/repondre", map[string]string{"id": id, "payload": `{"reponse":"ok"}`}, true)
	if s != 202 {
		t.Fatalf("/repondre statut %d : %v", s, m)
	}
	pl := <-fin
	var charge struct {
		Status string          `json:"status"`
		Result json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal([]byte(pl), &charge); err != nil {
		t.Fatalf("trame retour illisible : %v (%s)", err, pl)
	}
	if charge.Status != lang.AppelRéussi || string(charge.Result) != `{"reponse":"ok"}` {
		t.Fatalf("résultat inattendu : %s", pl)
	}
}

// TestFacadeSignal (régression PR #82) : /signal LLM_TIMEOUT → le demandeur
// reçoit le code d'erreur, aucun résultat, file vidée.
func TestFacadeSignal(t *testing.T) {
	_, srv, b := monterFaçade(t, time.Minute)
	fin := appelerMCP(t, b)
	liste := attendrePaquets(t, srv, 1)
	id := liste[0].(map[string]any)["id"].(string)

	s, m := appelHTTP(t, srv, "POST", "/signal", map[string]string{"id": id, "code": "LLM_TIMEOUT", "detail": "modèle muet"}, true)
	if s != 202 {
		t.Fatalf("/signal statut %d : %v", s, m)
	}
	pl := <-fin
	var charge struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal([]byte(pl), &charge); err != nil || charge.Code != "LLM_TIMEOUT" {
		t.Fatalf("code inattendu : %v (%s)", err, pl)
	}
	_, mm := appelHTTP(t, srv, "GET", "/paquets", nil, true)
	if l, _ := mm["paquets"].([]any); len(l) != 0 {
		t.Fatalf("appel encore en file après /signal : %v", mm)
	}
}

// TestFacadeJetonEt404 (régression PR #82) : 401 sans jeton (comptés),
// 404 route inconnue, code /signal inconnu 400, /etat cohérent.
func TestFacadeJetonEt404(t *testing.T) {
	_, srv, _ := monterFaçade(t, time.Minute)
	if s, _ := appelHTTP(t, srv, "GET", "/etat", nil, false); s != 401 {
		t.Fatalf("sans jeton /etat : %d, want 401", s)
	}
	if s, _ := appelHTTP(t, srv, "GET", "/paquets", nil, false); s != 401 {
		t.Fatalf("sans jeton /paquets : %d, want 401", s)
	}
	if s, _ := appelHTTP(t, srv, "GET", "/inconnu", nil, true); s != 404 {
		t.Fatalf("route inconnue : %d, want 404", s)
	}
	if s, _ := appelHTTP(t, srv, "POST", "/signal", map[string]string{"id": "x", "code": "MAUVAIS"}, true); s != 400 {
		t.Fatalf("code inconnu : %d, want 400", s)
	}
	_, m := appelHTTP(t, srv, "GET", "/etat", nil, true)
	if m["refus_jeton"].(float64) != 2 {
		t.Fatalf("compteur 401 = %v, want 2", m["refus_jeton"])
	}
	if m["adresse"] != "mcp@atelier" {
		t.Fatalf("état : %v", m)
	}
}

// TestFacadeDeposer (régression PR #82) : dépôt INFO sortant par la façade
// (identité mcp@atelier uniquement), reçu avec id + empreinte ; champs
// inconnus refusés (JSON strict) ; arrivée vide refusée.
func TestFacadeDeposer(t *testing.T) {
	_, srv, _ := monterFaçade(t, time.Minute)
	s, m := appelHTTP(t, srv, "POST", "/deposer", map[string]string{"arrivee": "coord@atelier-a", "payload": "bonjour"}, true)
	if s != 200 {
		t.Fatalf("/deposer statut %d : %v", s, m)
	}
	if m["empreinte"] == "" || m["id"] == "" {
		t.Fatalf("dépôt sans id/empreinte : %v", m)
	}
	if s, _ := appelHTTP(t, srv, "POST", "/deposer", map[string]string{"arrivee": "coord@atelier-a", "payload": "x", "tour": "3"}, true); s != 400 {
		t.Fatalf("champ inconnu : %d, want 400", s)
	}
	if s, _ := appelHTTP(t, srv, "POST", "/deposer", map[string]string{"arrivee": "", "payload": "x"}, true); s != 400 {
		t.Fatalf("arrivée vide : %d, want 400", s)
	}
}

// TestFacadeDelai (régression PR #82) : agent muet au-delà du délai →
// LLM_TIMEOUT rendu au demandeur, file vidée.
func TestFacadeDelai(t *testing.T) {
	_, srv, b := monterFaçade(t, 30*time.Millisecond)
	fin := appelerMCP(t, b)
	attendrePaquets(t, srv, 1)
	pl := <-fin
	var charge struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal([]byte(pl), &charge); err != nil || charge.Code != "LLM_TIMEOUT" {
		t.Fatalf("code inattendu après délai : %v (%s)", err, pl)
	}
	_, mm := appelHTTP(t, srv, "GET", "/paquets", nil, true)
	if l, _ := mm["paquets"].([]any); len(l) != 0 {
		t.Fatalf("appel encore en file après le délai : %v", mm)
	}
}

// TestFacadeRepondreDouble : id inconnu → 404, payload non JSON → 400 ;
// jamais deux décisions pour un même appel.
func TestFacadeRepondreDouble(t *testing.T) {
	_, srv, _ := monterFaçade(t, time.Minute)
	if s, _ := appelHTTP(t, srv, "POST", "/repondre", map[string]string{"id": "inconnu", "payload": "{}"}, true); s != 404 {
		t.Fatalf("id inconnu : %d, want 404", s)
	}
	if s, _ := appelHTTP(t, srv, "POST", "/repondre", map[string]string{"id": "inconnu", "payload": "pas-json"}, true); s != 400 {
		t.Fatalf("payload non JSON : %d, want 400", s)
	}
}

// TestFacadeSecrets (régression PR #82) : aucun secret (jeton façade,
// jeton machine) dans aucune réponse HTTP, erreur ou succès.
func TestFacadeSecrets(t *testing.T) {
	_, srv, b := monterFaçade(t, time.Minute)
	fin := appelerMCP(t, b)
	liste := attendrePaquets(t, srv, 1)
	id := liste[0].(map[string]any)["id"].(string)

	_, e1 := appelHTTP(t, srv, "GET", "/etat", nil, false)
	_, e2 := appelHTTP(t, srv, "GET", "/paquets", nil, true)
	_, e3 := appelHTTP(t, srv, "POST", "/repondre", map[string]string{"id": id, "payload": "{}"}, true)
	for _, e := range []map[string]any{e1, e2, e3} {
		brut, _ := json.Marshal(e)
		if strings.Contains(string(brut), jetonFaçadeTest) || strings.Contains(string(brut), "jeton-machine-atelier-b") {
			t.Fatalf("fuite de secret : %s", brut)
		}
	}
	pl := <-fin
	if strings.Contains(pl, jetonFaçadeTest) {
		t.Fatalf("fuite de secret dans la trame retour : %s", pl)
	}
}

// TestFacadeDecisionConcurrente (retour réception pilote) : /repondre puis
// /signal sur le même appel — la décision est ATOMIQUE : la première gagne,
// la seconde rend 404, le demandeur reçoit exactement le premier verdict.
func TestFacadeDecisionConcurrente(t *testing.T) {
	_, srv, b := monterFaçade(t, time.Minute)
	fin := appelerMCP(t, b)
	liste := attendrePaquets(t, srv, 1)
	id := liste[0].(map[string]any)["id"].(string)

	s1, _ := appelHTTP(t, srv, "POST", "/repondre", map[string]string{"id": id, "payload": `{"reponse":"premiere"}`}, true)
	if s1 != 202 {
		t.Fatalf("première décision : %d, want 202", s1)
	}
	s2, _ := appelHTTP(t, srv, "POST", "/signal", map[string]string{"id": id, "code": "AUTRE"}, true)
	if s2 != 404 {
		t.Fatalf("seconde décision concurrente : %d, want 404", s2)
	}
	pl := <-fin
	var charge struct {
		Status string          `json:"status"`
		Result json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal([]byte(pl), &charge); err != nil ||
		charge.Status != lang.AppelRéussi || string(charge.Result) != `{"reponse":"premiere"}` {
		t.Fatalf("verdict inattendu (double décision ?) : %s", pl)
	}
	_, mm := appelHTTP(t, srv, "GET", "/paquets", nil, true)
	if l, _ := mm["paquets"].([]any); len(l) != 0 {
		t.Fatalf("appel encore en file après décision : %v", mm)
	}
}

// TestFacadeJetonVide (retour réception pilote) : un jeton façade VIDE
// refuse TOUT (fail-closed), avec ou sans en-tête — jamais d'accès sans
// secret, même si le fichier jeton ne contient que des espaces.
func TestFacadeJetonVide(t *testing.T) {
	f := NouvelleFaçadeMCP(nil, "mcp@atelier", "", time.Minute)
	t.Cleanup(f.Arreter)
	srv := httptest.NewServer(f.Mux())
	t.Cleanup(srv.Close)
	if s, _ := appelHTTP(t, srv, "GET", "/etat", nil, false); s != 401 {
		t.Fatalf("jeton vide, sans en-tête : %d, want 401", s)
	}
	if s, _ := appelHTTP(t, srv, "GET", "/etat", nil, true); s != 401 {
		t.Fatalf("jeton vide, avec en-tête : %d, want 401", s)
	}
}

// TestValiderAdresseAPI (retour réception pilote) : l'API façade n'accepte
// QUE le loopback ; toute adresse publique ou mal formée est refusée.
func TestValiderAdresseAPI(t *testing.T) {
	for _, admis := range []string{"127.0.0.1:8087", "[::1]:8087", "localhost:8087"} {
		if err := ValiderAdresseAPI(admis); err != nil {
			t.Fatalf("%q devrait être admis : %v", admis, err)
		}
	}
	for _, refus := range []string{"0.0.0.0:8087", "192.168.1.5:8087", "coord.anhydra.fr:443", "8087", ""} {
		if err := ValiderAdresseAPI(refus); err == nil {
			t.Fatalf("%q devrait être refusé (non loopback)", refus)
		}
	}
}
