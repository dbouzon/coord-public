// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package annuaire

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// Vecteurs d'or generes par le moteur (coordlang.EmpreinteJCS) :
// preuve de parite de l'implementation JCS locale, R1 interdisant
// d'importer le moteur. La parite de bout en bout est en plus prouvee
// par le test E2E contre le vrai bus.
func TestEmpreinteVecteursOr(t *testing.T) {
	cas := []struct {
		nom                        string
		id                         string
		tour                       int64
		depart, arrivee, intention string
		payload                    string
		attendu                    string
	}{
		{
			nom:    "announce-simple",
			id:     "01234567-89ab-cdef-0123-456789abcdef",
			depart: "agent@atelier", arrivee: "coordinatrice@systeme", intention: "DEMANDE",
			payload: `{"extension":"coord.directory.v1","operation":"announce","request_id":"01234567-89ab-cdef-0123-456789abcdef","participant":{"participant_type":"ai_connector","display_name":"Agent A2A","coord_address":"agent@atelier"}}`,
			attendu: "sha256-jcs:23bfa7523ca670dfb0bad0f10f53d4e89eb6a705774faf8628bf13f8c6d367ce",
		},
		{
			nom:    "echappements-crlf-utf8",
			id:     "ffffffff-1111-2222-3333-444444444444",
			tour:   42,
			depart: "agent@atelier", arrivee: "coordinatrice@systeme", intention: "DEMANDE",
			payload: "lignes:\n\tquoté \"x\" \\ backé accent é \x1b esc\r\nfin",
			attendu: "sha256-jcs:015fea9924437cd78e58b14935598756fe8e7f636a949041231b9338e005d7b6",
		},
	}
	for _, c := range cas {
		t.Run(c.nom, func(t *testing.T) {
			if got := empJCS(c.id, c.tour, c.depart, c.arrivee, c.intention, c.payload); got != c.attendu {
				t.Fatalf("empreinte locale %s != attendue %s", got, c.attendu)
			}
		})
	}
}

func configTest(url, jeton string) Config {
	return Config{
		BusURL: url, Jeton: jeton, Adresse: "agent@atelier",
		DisplayName: "Agent A2A test",
		Delai:       2 * time.Second,
		Journal:     func(CategorieErreur, string, string) {},
	}
}

func TestNouveauRefuseConfigInvalide(t *testing.T) {
	if _, err := Nouveau(configTest("https://coord.example", "j")); err == nil {
		t.Fatal("URL non loopback acceptée")
	}
	if _, err := Nouveau(configTest("http://127.0.0.1:1", "")); err == nil {
		t.Fatal("jeton vide accepté")
	}
	cfg := configTest("http://127.0.0.1:1", "j")
	cfg.Adresse = "agent atelier"
	if _, err := Nouveau(cfg); err == nil {
		t.Fatal("adresse invalide acceptée")
	}
}

// busFactice : simule le bus v0.6 cote reponse INFO corrélée.
type busFactice struct {
	mu      sync.Mutex
	paquets []paquetBus
	codeRep string
	corps   string
	jeton   string
}

func (b *busFactice) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/paquets", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+b.jeton {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var p paquetBus
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.Header.Get("X-Coord-Lang-Version") != "0.7" {
			w.WriteHeader(http.StatusUnsupportedMediaType)
			return
		}
		b.mu.Lock()
		b.paquets = append(b.paquets, p)
		b.mu.Unlock()
		w.WriteHeader(http.StatusAccepted)
	})
	mux.HandleFunc("/v1/boite", func(w http.ResponseWriter, r *http.Request) {
		b.mu.Lock()
		defer b.mu.Unlock()
		if len(b.paquets) == 0 {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		p := b.paquets[len(b.paquets)-1]
		payload := b.corps
		payload = strings.ReplaceAll(payload, `"request_id":"x"`, `"request_id":"`+p.ID+`"`)
		if payload == "" {
			payload = `{"extension":"` + ExtensionProfil + `","operation":"announce.result","request_id":"` + p.ID + `","code":"` + b.codeRep + `","generated_at":"2026-12-11T12:00:00Z","effective_presence_policy":{"interval_seconds":30,"ttl_seconds":90},"participants":[],"page":{"page_size":0,"next_cursor":null,"complete":true}}`
		}
		rep := paquetBus{ID: "rep-" + p.ID, LangVersion: "0.7", Depart: AdresseTour, Arrivee: p.Depart, Intention: "INFO", Payload: payload}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(livreBus{Paquet: rep, Statut: "normal"})
	})
	mux.HandleFunc("/v1/paquets/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	return mux
}

func TestCycleCompletFactice(t *testing.T) {
	bus := &busFactice{jeton: "jeton-test", codeRep: "OK"}
	srv := httptest.NewServer(bus.handler())
	defer srv.Close()
	cl, err := Nouveau(configTest(srv.URL, "jeton-test"))
	if err != nil {
		t.Fatal(err)
	}
	rep, ea := cl.Announce(context.Background())
	if ea != nil {
		t.Fatalf("announce : %v", ea)
	}
	if rep.Code != "OK" || rep.PresencePolicy.TTLSeconds != 90 {
		t.Fatalf("reponse inattendue : %+v", rep)
	}
	if n := cl.Compteurs().Snapshot()["E2_http"]; n != 0 {
		t.Fatalf("aucune erreur attendue, compteur E2 = %d", n)
	}
	bus.mu.Lock()
	p := bus.paquets[0]
	bus.mu.Unlock()
	if p.Tour != 0 || p.Arrivee != AdresseTour || p.Intention != "DEMANDE" || p.Empreinte == "" {
		t.Fatalf("enveloppe inattendue : %+v", p)
	}
}

func TestErreurE2HTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		w.Write([]byte(`{"erreur":"EMETTEUR_NON_AUTORISE","jeton":"secret-long-1234"}`))
	}))
	defer srv.Close()
	cl, _ := Nouveau(configTest(srv.URL, "secret-long-1234"))
	_, ea := cl.Announce(context.Background())
	if ea == nil || ea.Categorie != ErrHTTP || ea.CodeHTTP != 403 {
		t.Fatalf("E2 attendue : %+v", ea)
	}
	if strings.Contains(ea.Detail, "secret-long-1234") {
		t.Fatal("jeton non expurgé du détail")
	}
	if n := cl.Compteurs().Snapshot()["E2_http"]; n != 1 {
		t.Fatalf("compteur E2 = %d", n)
	}
}

func TestErreurE3ReponseIndecodable(t *testing.T) {
	bus := &busFactice{jeton: "j", codeRep: "OK", corps: "ce-nest-pas-json"}
	srv := httptest.NewServer(bus.handler())
	defer srv.Close()
	cl, _ := Nouveau(configTest(srv.URL, "j"))
	_, ea := cl.Announce(context.Background())
	if ea == nil || ea.Categorie != ErrReponse {
		t.Fatalf("E3 attendue : %+v", ea)
	}
}

func TestErreurE4LogiqueRateLimited(t *testing.T) {
	bus := &busFactice{jeton: "j", codeRep: "RATE_LIMITED", corps: `{"extension":"coord.directory.v1","operation":"announce.result","request_id":"x","code":"RATE_LIMITED","motif":"quota depasse","generated_at":"2026-12-11T12:00:00Z","effective_presence_policy":{"interval_seconds":30,"ttl_seconds":90},"participants":[],"page":{"page_size":0,"next_cursor":null,"complete":true}}`}
	srv := httptest.NewServer(bus.handler())
	defer srv.Close()
	cl, _ := Nouveau(configTest(srv.URL, "j"))
	_, ea := cl.Announce(context.Background())
	if ea == nil || ea.Categorie != ErrLogique || ea.Code != "RATE_LIMITED" {
		t.Fatalf("E4 RATE_LIMITED attendue : %+v", ea)
	}
}

func TestErreurE1Timeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	cfg := configTest(srv.URL, "j")
	cfg.Delai = 250 * time.Millisecond
	cl, _ := Nouveau(cfg)
	_, ea := cl.Announce(context.Background())
	if ea == nil || ea.Categorie != ErrReseau {
		t.Fatalf("E1 attendue : %+v", ea)
	}
}

func TestTroncatureDetail(t *testing.T) {
	long := strings.Repeat("a", 4096)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(long))
	}))
	defer srv.Close()
	cl, _ := Nouveau(configTest(srv.URL, "j"))
	_, ea := cl.Announce(context.Background())
	if ea == nil || len(ea.Detail) > 512+20 {
		t.Fatalf("detail non tronqué : %d", len(ea.Detail))
	}
}
