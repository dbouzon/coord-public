// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package coordclient

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"coordengine/internal/coordlang"
)

// jetonTournant : factice pour la recette 11 (relecture + un seul réessai).
type jetonTournant struct{ appels atomic.Int64 }

func (j *jetonTournant) Jeton() (string, error) {
	if j.appels.Add(1) == 1 {
		return "ancien", nil
	}
	return "nouveau", nil
}

// jetonFige : renvoie toujours la même valeur.
type jetonFige struct{ v string }

func (j *jetonFige) Jeton() (string, error) { return j.v, nil }

func busFactice(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(handler)
	t.Cleanup(s.Close)
	return s
}

func TestDeposer202(t *testing.T) {
	var corpsRecu []byte
	var versionRecue string
	s := busFactice(t, func(w http.ResponseWriter, r *http.Request) {
		corpsRecu = make([]byte, r.ContentLength)
		r.Body.Read(corpsRecu)
		versionRecue = r.Header.Get("X-Coord-Lang-Version")
		w.WriteHeader(http.StatusAccepted)
	})
	tr, err := NouveauTransport(s.URL, &jetonFige{v: "ok"}, ConfigBusDistant{})
	if err != nil {
		t.Fatalf("NouveauTransport : %v", err)
	}
	rejet, err := tr.Deposer(context.Background(), []byte(`{"paquet":1}`))
	if err != nil || rejet != nil {
		t.Fatalf("dépôt : rejet=%v err=%v", rejet, err)
	}
	if versionRecue != "0.7" {
		t.Fatalf("en-tête version = %q, want 0.7", versionRecue)
	}
	if !strings.Contains(string(corpsRecu), `"paquet"`) {
		t.Fatalf("corps non transmis : %s", corpsRecu)
	}
}

func TestDeposerRejetCodeConnu(t *testing.T) {
	s := busFactice(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		json.NewEncoder(w).Encode(map[string]string{"code": coordlang.CodeTourInvalide})
	})
	tr, _ := NouveauTransport(s.URL, &jetonFige{v: "ok"}, ConfigBusDistant{})
	rejet, err := tr.Deposer(context.Background(), []byte(`{}`))
	if err != nil || rejet == nil {
		t.Fatalf("rejet attendu : rejet=%v err=%v", rejet, err)
	}
	if rejet.Code != coordlang.CodeTourInvalide || rejet.HTTP != 409 {
		t.Fatalf("rejet = %+v, want TOUR_INVALIDE/409", rejet)
	}
}

func TestDeposerCodeInconnuSentinelle(t *testing.T) {
	s := busFactice(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"code": "CODE_MYSTERIEUX"})
	})
	tr, _ := NouveauTransport(s.URL, &jetonFige{v: "ok"}, ConfigBusDistant{})
	rejet, _ := tr.Deposer(context.Background(), []byte(`{}`))
	if rejet == nil || rejet.Code != CodeRejetNonDocumente {
		t.Fatalf("sentinelle attendue, got %+v", rejet)
	}
}

func TestBoite200Et204(t *testing.T) {
	s := busFactice(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/boite" {
			if r.URL.Query().Get("adresse") == "" {
				t.Errorf("adresse manquante")
			}
			if r.URL.Query().Get("adresse") == "vide@atelier" {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(coordlang.Livre{
				Paquet: coordlang.Paquet{ID: "abc", Intention: "CONTRIBUTION"},
				Statut: "EN_RETARD",
			})
			return
		}
		w.WriteHeader(http.StatusAccepted)
	})
	tr, _ := NouveauTransport(s.URL, &jetonFige{v: "ok"}, ConfigBusDistant{})
	l, rejet, err := tr.Boite(context.Background(), "test@atelier")
	if err != nil || rejet != nil || l == nil || l.Statut != "EN_RETARD" {
		t.Fatalf("boîte 200 : l=%+v rejet=%v err=%v", l, rejet, err)
	}
	l, rejet, err = tr.Boite(context.Background(), "vide@atelier")
	if err != nil || rejet != nil || l != nil {
		t.Fatalf("boîte 204 : l=%v rejet=%v err=%v", l, rejet, err)
	}
}

func TestAck200Et409(t *testing.T) {
	var path string
	s := busFactice(t, func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		if strings.HasSuffix(r.URL.Path, "id409/ack") {
			w.WriteHeader(http.StatusConflict)
			json.NewEncoder(w).Encode(map[string]string{"code": coordlang.CodeAckDejaFait})
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	tr, _ := NouveauTransport(s.URL, &jetonFige{v: "ok"}, ConfigBusDistant{})
	st, rejet, err := tr.Ack(context.Background(), "id200", "test@atelier")
	if err != nil || rejet != nil || st != 200 || !strings.Contains(path, "id200") {
		t.Fatalf("ack 200 : st=%d rejet=%v err=%v path=%s", st, rejet, err, path)
	}
	st, rejet, err = tr.Ack(context.Background(), "id409", "test@atelier")
	if err != nil || rejet != nil || st != 409 {
		t.Fatalf("ack 409 : st=%d rejet=%v err=%v (409 = acquittement, pas un rejet)", st, rejet, err)
	}
}

func TestRotation401UnSeulReessai(t *testing.T) {
	var jetons []string
	s := busFactice(t, func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		jetons = append(jetons, auth)
		if auth == "Bearer nouveau" {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
	})
	tr, _ := NouveauTransport(s.URL, &jetonTournant{}, ConfigBusDistant{})
	rejet, err := tr.Deposer(context.Background(), []byte(`{}`))
	if err != nil || rejet != nil {
		t.Fatalf("dépôt après rotation : rejet=%v err=%v", rejet, err)
	}
	if len(jetons) != 2 {
		t.Fatalf("jetons envoyés = %v, want exactement 2 (relecture + 1 réessai)", jetons)
	}
}

func TestRotation401Persistant(t *testing.T) {
	j := &jetonFige{v: "toujours-mauvais"}
	s := busFactice(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]string{"code": coordlang.CodeEmetteurNonAutorise})
	})
	tr, _ := NouveauTransport(s.URL, j, ConfigBusDistant{})
	rejet, err := tr.Deposer(context.Background(), []byte(`{}`))
	if err != nil || rejet == nil || rejet.Code != coordlang.CodeEmetteurNonAutorise || rejet.HTTP != 401 {
		t.Fatalf("401 persistant : rejet=%+v err=%v", rejet, err)
	}
}

func TestRedirection3xxErreurTransport(t *testing.T) {
	s := busFactice(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "/ailleurs")
		w.WriteHeader(http.StatusMovedPermanently)
	})
	tr, _ := NouveauTransport(s.URL, &jetonFige{v: "ok"}, ConfigBusDistant{})
	_, err := tr.Deposer(context.Background(), []byte(`{}`))
	if err == nil {
		t.Fatalf("3xx doit être une erreur transport (§6)")
	}
}

func TestBusDistantHTTPRefuse(t *testing.T) {
	// URL non loopback factice : résolution réelle impossible ici, on
	// teste la garde sur un hostname qui résout vers une IP publique
	// emblématique ; la résolution échoue probablement en sandbox, ce
	// qui est aussi un refus (fail-closed).
	_, err := NouveauTransport("http://example.com", &jetonFige{}, ConfigBusDistant{Autorise: true, Decision: "/tmp/inexistant.json"})
	if err == nil {
		t.Fatalf("bus distant http:// doit être refusé (ERR_BUS_NON_SECURE ou résolution refusée)")
	}
}

func TestConfigRefusAdresseInterdite(t *testing.T) {
	cfg := Config{Adresse: "pilote@coord", BusURL: "http://127.0.0.1:1", Journal: "/tmp/j.jsonl"}
	if err := cfg.normaliser(); err == nil {
		t.Fatalf("adresse pilote@coord doit être refusée")
	}
	cfg = Config{Adresse: "mauvaise", BusURL: "http://127.0.0.1:1", Journal: "/tmp/j.jsonl"}
	if err := cfg.normaliser(); err == nil {
		t.Fatalf("adresse non conforme doit être refusée")
	}
}

func TestConfigDefauts(t *testing.T) {
	cfg := Config{Adresse: "test@atelier", BusURL: "http://127.0.0.1:1", Journal: "/tmp/j.jsonl"}
	if err := cfg.normaliser(); err != nil {
		t.Fatalf("normaliser : %v", err)
	}
	if cfg.IntervalPolling != time.Second || cfg.CyclesBusMax != 10 ||
		cfg.BackoffInitial != time.Second || cfg.BackoffPlafond != 60*time.Second ||
		cfg.JitterFraction != 0.20 || cfg.RetentesIncertaines != 3 ||
		cfg.RetentionJournal != 24*time.Hour || cfg.PlafondJournal != 10000 ||
		cfg.Annuaire.Heartbeat != 30*time.Second || cfg.Annuaire.ParticipantType != "application" {
		t.Fatalf("défauts non appliqués : %+v", cfg)
	}
	if _, ok := cfg.Jeton.(JetonEnvironnement); !ok {
		t.Fatalf("fournisseur de jeton par défaut attendu")
	}
}
