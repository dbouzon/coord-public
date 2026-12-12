// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Tests M-COORD-AUTH-01 : session v2, état OIDC, provisioning,
// garde-fou du répertoire dédié de mission. Aucun appel réseau réel :
// Google n'est jamais contacté (le JWKS n'est pas sollicité ici).
package main

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

// --- Session v2 ---------------------------------------------------------

func TestSessionV2AllersRetours(t *testing.T) {
	v := signerSession("secret-de-test-0123456789", "alice", "sub-123", strconv.FormatInt(time.Now().Unix(), 10))
	nom, sub, _, ok := verifierSession("secret-de-test-0123456789", v)
	if !ok || nom != "alice" || sub != "sub-123" {
		t.Fatalf("session v2 invalide : %v %v %v", nom, sub, ok)
	}
	// Session sans sub (connexion manuelle).
	v = signerSession("secret-de-test-0123456789", "bob", "", strconv.FormatInt(time.Now().Unix(), 10))
	nom, sub, _, ok = verifierSession("secret-de-test-0123456789", v)
	if !ok || nom != "bob" || sub != "" {
		t.Fatalf("session manuelle invalide")
	}
	// Forgery : un autre secret refuse.
	if _, _, _, ok := verifierSession("autre-secret-9876543210abc", v); ok {
		t.Fatalf("session forgée acceptée")
	}
	// Format corrompu refusé.
	if _, _, _, ok := verifierSession("secret-de-test-0123456789", "alice|sub.mac"); ok {
		t.Fatalf("session corrompue acceptée")
	}
}

// --- État OIDC ---------------------------------------------------------

func TestEtatOIDCSubEtNonce(t *testing.T) {
	exp := time.Now().Add(10 * time.Minute)
	v := signerEtat("secret-de-test-0123456789", "sub-9", "nonce-42", exp)
	sub, nonce, ok := verifierEtat("secret-de-test-0123456789", v)
	if !ok || sub != "sub-9" || nonce != "nonce-42" {
		t.Fatalf("état OIDC invalide : %v %v %v", sub, nonce, ok)
	}
	// Expiré : refusé.
	sub, _, ok = verifierEtat("secret-de-test-0123456789",
		signerEtat("secret-de-test-0123456789", "sub-9", "n", time.Now().Add(-time.Minute)))
	if ok || sub != "" {
		t.Fatalf("état expiré accepté")
	}
	// Forgery : refusé.
	if _, _, ok := verifierEtat("mauvais-secret", v); ok {
		t.Fatalf("état forgé accepté")
	}
}

// --- Provisioning ------------------------------------------------------

func configAuthTest() config {
	return config{
		SecretSession: "secret-de-test-0123456789",
		Comptes: []compteConf{
			{Nom: "demo", Demo: true},
			{Nom: "vip", Demo: true},
		},
		Google: googleConf{
			Activer:       true,
			ClientID:      "cid",
			ClientSecret:  "cs",
			CompteNouveau: "demo",
			Correspondance: map[string]string{
				"vip@example.fr": "vip",
			},
		},
	}
}

func TestProvisionnerCompteNouveauEtCorrespondance(t *testing.T) {
	cfg := configAuthTest()
	g := newGateway(cfg, ".", t.TempDir())

	// Première connexion : compte_nouveau.
	u, err := g.provisionner("sub-a", "a@example.fr", "A", "img")
	if err != nil || u.Compte != "demo" {
		t.Fatalf("provisioning défaut : %v %v", u, err)
	}
	// Correspondance email → compte dédié.
	uVip, err := g.provisionner("sub-b", "vip@example.fr", "B", "img")
	if err != nil || uVip.Compte != "vip" {
		t.Fatalf("correspondance ignorée : %v %v", uVip, err)
	}
	// Rattachement par sub au retour : même utilisateur, PAS de doublon.
	u2, err := g.provisionner("sub-a", "a@example.fr", "A", "img")
	if err != nil || u2 != u {
		t.Fatalf("rattachement par sub cassé : %v %v", u2, err)
	}
	// Fail-closed : compte inconnu dans gateway.json.
	cfg2 := configAuthTest()
	cfg2.Google.CompteNouveau = "fantome"
	g2 := newGateway(cfg2, ".", t.TempDir())
	if _, err := g2.provisionner("sub-c", "c@example.fr", "C", "img"); err == nil {
		t.Fatalf("compte fantôme accepté")
	}
	// Fail-closed : aucun compte attribué.
	cfg3 := configAuthTest()
	cfg3.Google.CompteNouveau = ""
	cfg3.Google.Correspondance = nil
	g3 := newGateway(cfg3, ".", t.TempDir())
	if _, err := g3.provisionner("sub-d", "d@example.fr", "D", "img"); err == nil {
		t.Fatalf("provisioning sans compte accepté")
	}
}

// --- Répertoire de mission (garde-fou §3.5) ------------------------------

// --- État Google : fail-closed sans configuration -----------------------

func TestAuthGoogleEtatDesactive(t *testing.T) {
	cfg := configAuthTest()
	cfg.Google.Activer = false
	g := newGateway(cfg, ".", t.TempDir())
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/api/auth/google/etat", nil)
	g.authGoogleEtat(w, r)
	if !strings.Contains(w.Body.String(), `"activer":false`) {
		t.Fatalf("état google actif sans configuration : %s", w.Body.String())
	}
	// La route login répond 503, jamais 200.
	w2 := httptest.NewRecorder()
	g.authGoogleLogin(w2, httptest.NewRequest(http.MethodGet, "/api/auth/google/login", nil))
	if w2.Code != http.StatusServiceUnavailable {
		t.Fatalf("login google sans config : %d", w2.Code)
	}
}
