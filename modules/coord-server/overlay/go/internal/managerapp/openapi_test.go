// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package managerapp

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPublicCatalogue(t *testing.T) {
	path := filepath.Join(t.TempDir(), "catalogue.json")
	write := func(s string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(s), 0600); err != nil { t.Fatal(err) }
	}
	for _, s := range []string{"{", `{"catalogue":"other","apis":[]}`, `{"catalogue":"coord-api","apis":[{}]}`, strings.Repeat("x", (4<<20)+1)} {
		write(s)
		if _, ok := readPublicCatalogue(path); ok { t.Fatal("invalid catalogue accepted") }
	}
	write(`{"catalogue":"coord-api","apis":[{"cle":"demo","nom":"Demo","secret":"excluded","tarifs_publics":{"entree_usd_par_million_jetons":null}}]}`)
	a := newApp("test-token", "")
	a.apiCatalogue = path
	h := a.handler(http.NotFoundHandler())
	for _, token := range []string{"", "test-token"} {
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/openapi/catalogue", nil)
		req.Header.Set("X-Coord-Manager-Token", token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if token == "" && w.Code != http.StatusUnauthorized { t.Fatal("missing authentication") }
		if token != "" && (w.Code != 200 || strings.Contains(w.Body.String(), "excluded")) { t.Fatal("invalid response") }
	}
}
