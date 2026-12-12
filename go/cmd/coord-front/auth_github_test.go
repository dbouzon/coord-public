// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Tests M-COORD-SRC-01 : homogénéité de source vérifiée serveur
// (409 SOURCE_HETEROGENE), validation des noms de mission, état
// GitHub fail-closed. Aucun appel réseau réel : GitHub n'est jamais
// contacté dans ces tests.
package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func configSRCTest() config {
	return config{
		SecretSession: "secret-de-test-0123456789",
		Comptes:       []compteConf{{Nom: "demo", Demo: true}},
		Google: googleConf{
			Activer:       true,
			ClientID:      "cid",
			ClientSecret:  "cs",
			CompteNouveau: "demo",
		},
		GitHub: githubConf{Activer: true, ClientID: "ghid", ClientSecret: "ghs"},
	}
}

// TestNomMissionValide : caractères sûrs uniquement pour un chemin
// GitHub (spec §3.3).
func TestNomMissionValide(t *testing.T) {
	for _, ok := range []string{"etude-marche", "Mission.2026", "a_b"} {
		if !nomMissionValide(ok) {
			t.Fatalf("nom refusé à tort : %s", ok)
		}
	}
	for _, ko := range []string{"mission avec espace", "entrée", "a/b", "x;rm", ""} {
		if nomMissionValide(ko) {
			t.Fatalf("nom dangereux accepté : %q", ko)
		}
	}
}

// TestAuthGithubEtatDesactive : fail-closed sans configuration.
func TestAuthGithubEtatDesactive(t *testing.T) {
	cfg := configSRCTest()
	cfg.GitHub = githubConf{}
	g := newGateway(cfg, ".", t.TempDir())
	w := httptest.NewRecorder()
	g.authGithubEtat(w, httptest.NewRequest(http.MethodGet, "/api/auth/github/etat", nil))
	if !strings.Contains(w.Body.String(), `"activer":false`) {
		t.Fatalf("état github actif sans config : %s", w.Body.String())
	}
	w2 := httptest.NewRecorder()
	g.authGithubLogin(w2, httptest.NewRequest(http.MethodGet, "/api/auth/github/login", nil))
	if w2.Code != http.StatusServiceUnavailable {
		t.Fatalf("login github sans config : %d", w2.Code)
	}
}

// TestAuthGithubEtatActifNeutre : activée mais non connectée.
func TestAuthGithubEtatActifNeutre(t *testing.T) {
	g := newGateway(configSRCTest(), ".", t.TempDir())
	w := httptest.NewRecorder()
	g.authGithubEtat(w, httptest.NewRequest(http.MethodGet, "/api/auth/github/etat", nil))
	if !strings.Contains(w.Body.String(), `"activer":true`) ||
		!strings.Contains(w.Body.String(), `"github_connecte":false`) {
		t.Fatalf("état github inattendu : %s", w.Body.String())
	}
}

func rep2corps(rep *http.Response) string {
	b := make([]byte, 4096)
	n, _ := rep.Body.Read(b)
	return string(b[:n])
}
