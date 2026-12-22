// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package langpythonmem

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"coordengine/internal/coordlang"
)

func racine(t *testing.T) string {
	t.Helper()
	p, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestEmpreintesCroisees(t *testing.T) {
	p := coordlang.Paquet{
		ID:          "00000000-0000-4000-8000-000000000001",
		LangVersion: "0.8", Tour: 9007199254740991,
		Depart: "alice@atelier", Arrivee: "bob@atelier", Intention: "INFO",
		Horodatage: "2026-12-20T12:00:00Z", Payload: "é\r\n🦜",
	}
	attendu, err := coordlang.EmpreinteJCS(p)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("python3", "-c",
		"import sys,json; sys.path.insert(0,sys.argv[1]); import coord_lang; print(coord_lang.empreinte(json.load(sys.stdin)))",
		filepath.Join(racine(t), "coord-lang", "v0.8", "coord-lang-python"))
	cmd.Stdin = bytes.NewReader(raw)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("Python: %v", err)
	}
	if strings.TrimSpace(string(out)) != attendu {
		t.Fatalf("empreintes différentes: Go %s Python %s", attendu, out)
	}
}

func TestHTTPGoVersPython(t *testing.T) {
	dir := t.TempDir()
	cfg := map[string]any{
		"process": map[string][]string{"atelier": {"alice@atelier", "bob@atelier"}},
		"jetons": []map[string]any{
			{"nom": "alice", "departs": []string{"alice@atelier"}},
			{"nom": "bob", "departs": []string{"bob@atelier"}},
		},
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	chemin := filepath.Join(dir, "config.json")
	if err = os.WriteFile(chemin, b, 0600); err != nil {
		t.Fatal(err)
	}
	sessionsPath := filepath.Join(dir, "sessions.json")
	cmd := exec.Command("python3", filepath.Join(racine(t), "coord-lang", "v0.8", "coord-lang-python", "coord_lang.py"),
		"--config", chemin, "--sessions-file", sessionsPath, "--port", "0")
	cmd.Stderr = os.Stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	ligne := make(chan string, 1)
	go func() {
		scanner := bufio.NewScanner(stdout)
		if scanner.Scan() {
			ligne <- scanner.Text()
		} else {
			ligne <- ""
		}
	}()
	var pret string
	select {
	case pret = <-ligne:
	case <-time.After(5 * time.Second):
		t.Fatal("démarrage Python trop long")
	}
	port, err := strconv.Atoi(strings.TrimPrefix(pret, "COORD_LANG_READY "))
	if err != nil || port < 1 {
		t.Fatalf("démarrage Python: %q", pret)
	}
	sessionsRaw, err := os.ReadFile(sessionsPath)
	if err != nil {
		t.Fatal(err)
	}
	var sessions map[string]string
	if err = json.Unmarshal(sessionsRaw, &sessions); err != nil {
		t.Fatal(err)
	}
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	client := &http.Client{Timeout: 5 * time.Second}
	defer client.CloseIdleConnections()
	appel := func(method, path, secret string, body []byte) (int, []byte) {
		t.Helper()
		req, err := http.NewRequest(method, base+path, bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+secret)
		req.Header.Set("X-Coord-Lang-Version", "0.8")
		rep, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer rep.Body.Close()
		data, err := io.ReadAll(rep.Body)
		if err != nil {
			t.Fatal(err)
		}
		return rep.StatusCode, data
	}
	p := coordlang.Paquet{ID: coordlang.NouvelID(), LangVersion: "0.8",
		Tour: 0, Depart: "alice@atelier", Arrivee: "bob@atelier",
		Intention: "INFO", Horodatage: "2026-12-20T12:00:00Z", Payload: "bonjour é"}
	p.Empreinte, err = coordlang.EmpreinteJCS(p)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if status, body := appel("POST", "/v1/paquets", sessions["alice"], raw); status != 202 {
		t.Fatalf("dépôt %d: %s", status, body)
	}
	if status, _ := appel("POST", "/v1/paquets", sessions["alice"], raw); status != 409 {
		t.Fatalf("rejeu: %d", status)
	}
	q := url.QueryEscape(p.Arrivee)
	status, body := appel("GET", "/v1/boite?adresse="+q, sessions["bob"], nil)
	if status != 200 {
		t.Fatalf("boîte: %d %s", status, body)
	}
	var livre struct {
		Paquet coordlang.Paquet `json:"paquet"`
	}
	if err := json.Unmarshal(body, &livre); err != nil {
		t.Fatal(err)
	}
	if livre.Paquet != p || livre.Paquet.VerifierEmpreinte() != nil {
		t.Fatalf("paquet différent: %+v", livre.Paquet)
	}
	if status, _ := appel("POST", "/v1/paquets/"+p.ID+"/ack?adresse="+q, sessions["bob"], nil); status != 200 {
		t.Fatalf("ACK: %d", status)
	}
}

// Le client Python emploie explicitement le contrat historique 0.6.
// Le nouveau contrat 0.8 ne doit pas être accepté silencieusement par Go 0.6.
func TestPythonVersGoHistorique(t *testing.T) {
	b, err := coordlang.NouveauBus(coordlang.Config{DB: filepath.Join(t.TempDir(), "go.db")})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Fermer()
	b.InscrireProcess("atelier", []string{"alice@atelier", "bob@atelier"})
	b.EmettreJeton("alice-test", []string{"alice@atelier"}, time.Time{})
	b.EmettreJeton("bob-test", []string{"bob@atelier"}, time.Time{})
	serveur := httptest.NewServer(coordlang.NouveauServeur(b))
	defer serveur.Close()
	script := `
import sys,json,urllib.request,uuid
sys.path.insert(0,sys.argv[1])
import coord_lang as c
base=sys.argv[2]
p=c.signer(dict(id=str(uuid.uuid4()),lang_version="0.6",tour=0,
 depart="alice@atelier",arrivee="bob@atelier",intention="INFO",
 horodatage="2026-12-20T12:00:00Z",empreinte="",payload="é\r\n🦜"))
def appel(path,secret,data=None,version="0.6",methode=None):
 req=urllib.request.Request(base+path,data=None if data is None else json.dumps(data).encode(),
  headers={"Authorization":"Bearer "+secret,"X-Coord-Lang-Version":version},method=methode)
 with urllib.request.urlopen(req,timeout=5) as r:
  return r.status,r.read()
assert appel("/v1/paquets","alice-test",p)[0]==202
status,raw=appel("/v1/boite?adresse=bob%40atelier","bob-test")
assert status==200 and json.loads(raw)["paquet"]==p
assert appel("/v1/paquets/"+p["id"]+"/ack?adresse=bob%40atelier","bob-test",methode="POST")[0]==200
try:
 appel("/v1/paquets","alice-test",dict(p,lang_version="0.8"),"0.8")
 raise AssertionError("Go 0.6 accepte 0.8")
except urllib.error.HTTPError as e:
 assert e.code==400
`
	cmd := exec.Command("python3", "-c", script,
		filepath.Join(racine(t), "coord-lang", "v0.8", "coord-lang-python"), serveur.URL)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("Python vers Go: %v: %s", err, out)
	}
}
