// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0004-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Tests M-COORD-USERS-01 : fermeture de la page Missions aux
// utilisateurs, verrou d'inactivité 10 minutes (serveur juge), quota
// démo 20 essais, journal des connexions et historique (spec v0.2 §4-§8).
package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"coordengine/internal/clients"
)

// sessionUsers01 : cookie signé avec horodatage contrôlé (verrou
// d'inactivité évalué PAR LE SERVEUR).
func sessionUsers01(cfg config, compte, sub string, age time.Duration) *client {
	ts := strconv.FormatInt(time.Now().Add(-age).Unix(), 10)
	return &client{base: "", token: signerSession(cfg.SecretSession, compte, sub, ts)}
}

// clientUsers01 : client avec base clients active et compte réel.
func clientUsers01(t *testing.T, role string) (config, *gateway, *httptest.Server, *client) {
	t.Helper()
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/projets" {
			_, _ = w.Write([]byte("{\"projets\":[\"mission-alpha\"]}"))
			return
		}
		_, _ = w.Write([]byte("{\"id\":\"mission-alpha\",\"etat\":\"terminee\",\"type\":\"document\",\"instant_utc\":\"2026-12-09T10:00:00Z\",\"contenu\":\"SECRET CLIENT\",\"messages\":[\"SECRET\"]}"))
	}))
	t.Cleanup(backend.Close)
	cfg := configTest(compteConf{Nom: "reel", URL: backend.URL, Token: "jeton-test"})
	cfg.Clients = clientsConf{Activer: true, TarifEntree: 30, TarifSortie: 60, TarifRequete: 1}
	g, srv := gatewayTest(t, cfg)
	sub := "sub-users01"
	if err := g.baseClients.Creer(&clients.Client{Sub: sub, Compte: "reel",
		Cree: time.Now().UTC().Format(time.RFC3339)}); err != nil {
		t.Fatal(err)
	}
	if err := g.baseClients.FixerRole(sub, role); err != nil {
		t.Fatal(err)
	}
	c := sessionUsers01(cfg, "reel", sub, 0)
	c.base = srv.URL
	return cfg, g, srv, c
}

func TestUsers02MissionsLectureDiscrete(t *testing.T) {
	// M-COORD-USERS-02 (pilote 09/12/2026) : le role utilisateur voit
	// la LISTE et un RESUME (id, etat, type, instant_utc) ; toute
	// action reste 403 ROLE_INSUFFISANT ; aucun champ sensible ne
	// traverse le filtre serveur.
	cfg, g, srv, c := clientUsers01(t, clients.RoleUtilisateur)
	_ = cfg
	// Liste : lecture discrete autorisee (identifiants seuls).
	if statut, _, brut := c.req(t, "GET", "/api/projets", nil); statut != 200 ||
		!strings.Contains(brut, "mission-alpha") {
		t.Fatalf("utilisateur liste : attendu 200 avec identifiants, reçu %d %s", statut, brut)
	}
	// Detail : resume filtre, aucun secret ne fuit.
	statut, _, brut := c.req(t, "GET", "/api/projets/mission-alpha", nil)
	if statut != 200 {
		t.Fatalf("utilisateur resume : attendu 200, reçu %d %s", statut, brut)
	}
	for _, attendu := range []string{"mission-alpha", "terminee"} {
		if !strings.Contains(brut, attendu) {
			t.Fatalf("resume : champ attendu manquant (%s) : %s", attendu, brut)
		}
	}
	for _, interdit := range []string{"SECRET CLIENT", "messages", "contenu"} {
		if strings.Contains(brut, interdit) {
			t.Fatalf("resume : FUITE du champ interdit %s : %s", interdit, brut)
		}
	}
	// Actions : toujours refusees (fail-closed, controle serveur).
	for _, cas := range []struct{ methode, chemin string }{
		{"POST", "/api/projets"},
		{"POST", "/api/projets/mission-alpha/cadrage"},
		{"POST", "/api/projets/mission-alpha/transmettre"},
		{"DELETE", "/api/projets/mission-alpha"},
	} {
		if statut, brut := func() (int, string) {
			s, _, b := c.req(t, cas.methode, cas.chemin, map[string]any{})
			return s, b
		}(); statut != 403 || !strings.Contains(brut, "ROLE_INSUFFISANT") {
			t.Fatalf("utilisateur %s %s : attendu 403 ROLE_INSUFFISANT, reçu %d %s",
				cas.methode, cas.chemin, statut, brut)
		}
	}
	// Gestionnaire : detail COMPLET (aucun filtrage).
	sub := "sub-users01"
	if err := g.baseClients.FixerRole(sub, clients.RoleGestionnaire); err != nil {
		t.Fatal(err)
	}
	c2 := sessionUsers01(cfg, "reel", sub, 0)
	c2.base = srv.URL
	statut, _, brut = c2.req(t, "GET", "/api/projets/mission-alpha", nil)
	if statut != 200 || !strings.Contains(brut, "SECRET CLIENT") {
		t.Fatalf("gestionnaire : attendu detail complet 200, reçu %d %s", statut, brut)
	}
}

func TestUsers01InactiviteServeurJuge(t *testing.T) {
	cfg := configTest(compteConf{Nom: "demo", Demo: true})
	_, srv := gatewayTest(t, cfg)
	// Cookie frais : session valide.
	c := sessionUsers01(cfg, "demo", "sub-inact", 0)
	c.base = srv.URL
	if statut, _, _ := c.req(t, "GET", "/api/session", nil); statut != 200 {
		t.Fatalf("session fraîche : attendu 200, reçu %d", statut)
	}
	// Cookie de 11 minutes : LE SERVEUR refuse (401 SESSION_EXPIREE),
	// même si le front n'a rien vu (spec §5, Q4 : aucune exception).
	c2 := sessionUsers01(cfg, "demo", "sub-inact", 11*time.Minute)
	c2.base = srv.URL
	if statut, _, brut := c2.req(t, "GET", "/api/session", nil); statut != 401 ||
		!strings.Contains(brut, "SESSION_EXPIREE") {
		t.Fatalf("inactivité : attendu 401 SESSION_EXPIREE, reçu %d %s", statut, brut)
	}
	// Cookie de 9 minutes : encore valide (le TTL glissant repousse).
	c3 := sessionUsers01(cfg, "demo", "sub-inact", 9*time.Minute)
	c3.base = srv.URL
	if statut, _, _ := c3.req(t, "GET", "/api/session", nil); statut != 200 {
		t.Fatalf("9 minutes : attendu 200, reçu %d", statut)
	}
}

func TestUsers01QuotaDemo(t *testing.T) {
	cfg := configClients()
	g, srv := gatewayTest(t, cfg)
	sub := "sub-quota-demo"
	if err := g.baseClients.Creer(&clients.Client{Sub: sub, Compte: "demo",
		Cree: time.Now().UTC().Format(time.RFC3339)}); err != nil {
		t.Fatal(err)
	}
	// Fail-closed : sans provision, AUCUN essai démo (spec §8 : quota
	// absent => cible 0 => refus serveur 429 QUOTA_DEMO_EPUISE).
	c := sessionUsers01(cfg, "demo", sub, 0)
	c.base = srv.URL
	if statut, _, brut := c.req(t, "POST", "/api/projets",
		map[string]any{"id": "d-0", "intention": "test"}); statut != 429 ||
		!strings.Contains(brut, "QUOTA_DEMO_EPUISE") {
		t.Fatalf("sans provision : attendu 429 QUOTA_DEMO_EPUISE, reçu %d %s", statut, brut)
	}
	// Provision 2 : deux essais consommés, le troisième refusé (429).
	if err := g.baseClients.ProvisionnerQuotaDemo(sub, 2); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if statut, _, _ := c.req(t, "POST", "/api/projets",
			map[string]any{"id": "d-" + strconv.Itoa(i+2), "intention": "test"}); statut != 201 {
			t.Fatalf("essai démo %d : attendu 201", i+1)
		}
	}
	if statut, _, brut := c.req(t, "POST", "/api/projets",
		map[string]any{"id": "d-depasse", "intention": "test"}); statut != 429 ||
		!strings.Contains(brut, "QUOTA_DEMO_EPUISE") {
		t.Fatalf("quota démo : attendu 429 QUOTA_DEMO_EPUISE, reçu %d %s", statut, brut)
	}
	if n, _, _ := g.baseClients.EtatQuotaDemo(sub); n != 2 {
		t.Fatalf("consommé attendu 2, reçu %d", n)
	}
}

func TestUsers01JournalEtHistorique(t *testing.T) {
	cfg, g, srv, c := clientUsers01(t, clients.RoleUtilisateur)
	_ = cfg
	sub := "sub-users01"
	// Connexion réussie journalisée (email masqué).
	g.journaliserSucces(sub, "alice@tld.fr", "203.0.113.7:1234")
	// « Mon historique » : son propre historique uniquement.
	if statut, _, brut := c.req(t, "GET", "/api/utilisateur/historique", nil); statut != 200 {
		t.Fatalf("historique : attendu 200, reçu %d", statut)
	} else if !strings.Contains(brut, "SUCCES") {
		t.Fatalf("historique : session SUCCES absente : %s", brut)
	}
	// Journal console : gestionnaire uniquement (Q2).
	if statut, _, _ := c.req(t, "GET", "/api/console/journal", nil); statut != 403 {
		t.Fatalf("journal pour utilisateur : attendu 403, reçu %d", statut)
	}
	if err := g.baseClients.FixerRole(sub, clients.RoleGestionnaire); err != nil {
		t.Fatal(err)
	}
	cg := sessionUsers01(cfg, "reel", sub, 0)
	cg.base = srv.URL
	if statut, _, brut := cg.req(t, "GET", "/api/console/journal", nil); statut != 200 {
		t.Fatalf("journal gestionnaire : attendu 200, reçu %d", statut)
	} else {
		if strings.Contains(brut, "alice@tld.fr") {
			t.Fatal("FUITE : email en clair dans le journal")
		}
		if !strings.Contains(brut, "a***@tld.fr") {
			t.Fatalf("email masqué absent du journal : %s", brut)
		}
	}
	// Déconnexion volontaire : journalisée avec heure de fin.
	if statut, _, _ := cg.req(t, "POST", "/api/deconnexion", nil); statut != 200 {
		t.Fatalf("déconnexion : attendu 200, reçu %d", statut)
	}
	entries, err := g.baseClients.JournalConnexions(50)
	if err != nil {
		t.Fatal(err)
	}
	vu := false
	for _, e := range entries {
		if e.Sub == sub && e.Resultat == "DECONNEXION" && e.FinSession != "" {
			vu = true
		}
	}
	if !vu {
		t.Fatal("déconnexion volontaire non journalisée avec heure de fin")
	}
	// Base distincte : vérification du masquage côté paquet (doublon de
	// contrôle, spec §4 : aucune adresse complète en écriture durable).
	b2, err := clients.Ouvrir(filepath.Join(t.TempDir(), "verif.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer b2.Fermer()
	if err := b2.JournaliserConnexion(clients.EntreeConnexion{
		Moment: "2026-12-09T10:00:00Z", Sub: "s", EmailMasque: "bob@tld.fr",
		Resultat: "SUCCES"}); err != nil {
		t.Fatal(err)
	}
	entries2, _ := b2.JournalConnexions(10)
	if entries2[0].EmailMasque != "b***@tld.fr" {
		t.Fatalf("masquage attendu b***@tld.fr, reçu %q", entries2[0].EmailMasque)
	}
}
