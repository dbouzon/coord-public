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

const testSHA = "4e8438d1197a58459a010642914d774c6334d02a"

func TestAccessControl(t *testing.T) {
	a := newApp("test-token", "")
	h := a.handler(http.NotFoundHandler())
	for _, tc := range []struct {
		name, host, origin, token string
		want int
	}{
		{"missing token", "127.0.0.1:8790", "", "", 401},
		{"bad token", "127.0.0.1:8790", "", "wrong", 401},
		{"foreign host", "attacker.example", "", "test-token", 403},
		{"foreign origin", "127.0.0.1:8790", "http://attacker.example", "test-token", 403},
		{"valid", "127.0.0.1:8790", "http://127.0.0.1:8790", "test-token", 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8790/api/state", nil)
			req.Host = tc.host
			req.Header.Set("Origin", tc.origin)
			req.Header.Set("X-Coord-Manager-Token", tc.token)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if w.Code != tc.want { t.Fatalf("got %d want %d", w.Code, tc.want) }
		})
	}
}

func TestInventoryValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "inventory.json")
	a := newApp("token", path)
	for _, tc := range []struct { data, status string }{
		{"[]", "declare"},
		{ `[{"id":"engine","version":"v1","commit":"` + testSHA + `"}]`, "declare"},
		{ `[{"id":"unknown","version":"v1","commit":"` + testSHA + `"}]`, "invalide"},
		{ `[{"id":"engine","version":"v1","commit":"bad"}]`, "invalide"},
		{"null", "invalide"},
		{"{", "invalide"},
	} {
		if err := os.WriteFile(path, []byte(tc.data), 0600); err != nil { t.Fatal(err) }
		_, status := a.readInventory()
		if status != tc.status { t.Errorf("%s: got %s want %s", tc.data, status, tc.status) }
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)
func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSync(t *testing.T) {
	a := newApp("token", "")
	a.githubToken = "private-test-token"
	a.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "api.github.com" || r.Header.Get("Authorization") != "Bearer private-test-token" {
			t.Fatal("invalid upstream request")
		}
		return &http.Response{StatusCode:200, Body:io.NopCloser(strings.NewReader(`{"sha":"`+testSHA+`"}`)), Header:make(http.Header)}, nil
	})
	w := httptest.NewRecorder()
	a.sync(w, httptest.NewRequest(http.MethodPost, "/api/sync", nil))
	if w.Code != 200 || a.remoteSHA != testSHA { t.Fatalf("sync failed: %s", w.Body.String()) }
	w = httptest.NewRecorder()
	a.state(w)
	if strings.Contains(w.Body.String(), "private-test-token") { t.Fatal("secret leaked") }
	var state map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &state); err != nil { t.Fatal(err) }
	if state["remote_commit"] != testSHA { t.Fatal("commit absent") }
}

func TestInvalidSync(t *testing.T) {
	a := newApp("token", "")
	a.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode:200, Body:io.NopCloser(strings.NewReader(`{"sha":"bad"}`)), Header:make(http.Header)}, nil
	})
	w := httptest.NewRecorder()
	a.sync(w, httptest.NewRequest(http.MethodPost, "/api/sync", nil))
	if w.Code != 502 || a.remoteSHA != "" { t.Fatal("invalid commit accepted") }
}

func TestInvalidPort(t *testing.T) {
	for _, p := range []int{0, -1, 65536} {
		if got := probePort(p); got.Status != "inconnu" { t.Errorf("port %d: %+v", p, got) }
	}
}
