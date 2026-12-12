// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Tests M-COORD-CREATION-03 : source repo/Drive = PROPOSITION
// optionnelle, jamais bloquante (spec v0.2, issue #38). Une mission
// peut rester en chat : création et cadrage SANS aucune source
// externe (R2, D4, D8). V6 au cadrage : zéro chemin = chat, un seul
// chemin = 400 DOSSIERS_INCOHERENTS, deux chemins = voie existante.
// D9 : la route /api/missions/repertoire n'accepte pas source="chat".
// Serveurs factices loopback uniquement, 0 €.
package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// TestCreation03MissionChat : parcours chat complet (D11 a) — création
// PUIS cadrage d'une mission codage et d'une mission document sans
// AUCUN champ dossier_*, sans appel Drive/GitHub ni association de
// répertoire. Le cadrage est conduit à partir de l'intention.
func TestCreation03MissionChat(t *testing.T) {
	cfg := configCreation()
	g, srv := gatewayTest(t, cfg)
	c := clientSub(t, g, srv, "alice", "sub-chat")
	posERPreuves := func() {
		poserPreuveValide(t, g, "mistral_codage", "", "", "")
		poserPreuveValide(t, g, "openai_codage", "", "", "")
		poserPreuveValide(t, g, "mistral", "", "", "")
		poserPreuveValide(t, g, "openai", "", "", "")
	}
	posERPreuves()

	// Mission CODAGE en chat : 201 puis cadrage SANS dossier (200).
	codage := corpsCreation()
	codage["id"] = "mission-chat-code"
	statut, m, _ := c.req(t, "POST", "/api/projets", codage)
	if statut != 201 {
		t.Fatalf("mission codage en chat : attendu 201, reçu %d %v", statut, m)
	}
	statut, m, _ = c.req(t, "POST", "/api/projets/mission-chat-code/cadrage", map[string]any{})
	if statut != 200 {
		t.Fatalf("cadrage chat codage : attendu 200, reçu %d %v", statut, m)
	}
	if m["etat"] == etatAbandonne || m["etat"] == etatTransmis {
		t.Fatalf("cadrage chat : état inattendu %v", m["etat"])
	}

	// Mission DOCUMENT en chat : 201 puis cadrage SANS dossier (200).
	document := corpsCreation()
	document["id"] = "mission-chat-doc"
	document["type"] = "document"
	document["controleur"] = "mistral"
	document["redacteur"] = "openai"
	statut, m, _ = c.req(t, "POST", "/api/projets", document)
	if statut != 201 {
		t.Fatalf("mission document en chat : attendu 201, reçu %d %v", statut, m)
	}
	statut, m, _ = c.req(t, "POST", "/api/projets/mission-chat-doc/cadrage", map[string]any{})
	if statut != 200 {
		t.Fatalf("cadrage chat document : attendu 200, reçu %d %v", statut, m)
	}

	// Aucune association de répertoire persistée (DEC-2 : le mode chat
	// est l'ABSENCE d'association) — contrôle sur la banque, sans
	// passer par la route répertoire (réservée aux comptes Google).
	if entree := g.repertoires.charger("alice", "mission-chat-doc"); entree != nil {
		t.Fatalf("mission chat : aucune association attendue, reçu %v", entree)
	}
}

// TestCreation03DossiersIncoherents (D11 e) : V6 au cadrage — zéro
// chemin accepté, UN seul chemin rejeté 400 DOSSIERS_INCOHERENTS,
// deux chemins acceptés (voie existante).
func TestCreation03DossiersIncoherents(t *testing.T) {
	cfg := configCreation()
	g, srv := gatewayTest(t, cfg)
	c := clientSub(t, g, srv, "alice", "sub-incoh")
	poserPreuveValide(t, g, "mistral_codage", "", "", "")
	poserPreuveValide(t, g, "openai_codage", "", "", "")

	corps := corpsCreation()
	corps["id"] = "mission-incoh"
	if statut, m, _ := c.req(t, "POST", "/api/projets", corps); statut != 201 {
		t.Fatalf("création : attendu 201, reçu %d %v", statut, m)
	}

	cas := []struct {
		nom    string
		corps  map[string]any
		statut int
		code   string
	}{
		{"zero chemin", map[string]any{}, 200, ""},
		{"entree seule", map[string]any{"dossier_entree": "mission/entrée"}, 400, "DOSSIERS_INCOHERENTS"},
		{"sortie seule", map[string]any{"dossier_sortie": "mission/sortie"}, 400, "DOSSIERS_INCOHERENTS"},
		{"deux chemins", map[string]any{
			"dossier_entree": "mission/entrée", "dossier_sortie": "mission/sortie",
			"dossier_entree_absent": false,
		}, 200, ""},
	}
	for _, cas := range cas {
		t.Run(cas.nom, func(t *testing.T) {
			statut, m, _ := c.req(t, "POST", "/api/projets/mission-incoh/cadrage", cas.corps)
			if statut != cas.statut {
				t.Fatalf("attendu %d, reçu %d %v", cas.statut, statut, m)
			}
			if cas.code != "" && m["code"] != cas.code {
				t.Fatalf("attendu code %s, reçu %v", cas.code, m["code"])
			}
		})
	}
}

// TestCreation03DossiersIncoherentsReel : le rejet 400 est appliqué
// AVANT l'aiguillage — le proxy réel n'est JAMAIS touché pour un
// cadrage incohérent (fail-closed, parité avec la validation de
// création).
func TestCreation03DossiersIncoherentsReel(t *testing.T) {
	appels := 0
	var mu sync.Mutex
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		appels++
		mu.Unlock()
		if r.Method == http.MethodPost && strings.Contains(r.URL.Path, "projets") && !strings.HasSuffix(r.URL.Path, "/cadrage") {
			w.WriteHeader(http.StatusCreated)
		} else {
			w.WriteHeader(http.StatusOK)
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(backend.Close)

	cfg := configTest(compteConf{Nom: "reel", URL: backend.URL, Token: "jeton-test"})
	cfg.Moteurs = configCreation().Moteurs
	cfg.Console = consoleConf{Activer: true}
	g, srv := gatewayTest(t, cfg)
	c := clientSub(t, g, srv, "reel", "sub-reel")
	poserPreuveValide(t, g, "mistral_codage", "", "", "")
	poserPreuveValide(t, g, "openai_codage", "", "", "")

	corps := corpsCreation()
	if statut, _, _ := c.req(t, "POST", "/api/projets", corps); statut != 201 {
		t.Fatalf("création : attendu 201, reçu %d", statut)
	}
	// Création proxifiée : le backend a été touché UNE fois.
	mu.Lock()
	recus := appels
	mu.Unlock()
	if recus != 1 {
		t.Fatalf("backend touché %d fois après la création, attendu 1", recus)
	}

	// Cadrage incohérent : 400 AVANT proxy.
	statut, m, _ := c.req(t, "POST", "/api/projets/mission-crea/cadrage",
		map[string]any{"dossier_entree": "mission/entrée"})
	if statut != 400 || m["code"] != "DOSSIERS_INCOHERENTS" {
		t.Fatalf("attendu 400 DOSSIERS_INCOHERENTS, reçu %d %v", statut, m)
	}
	mu.Lock()
	recus = appels
	mu.Unlock()
	if recus != 1 {
		t.Fatalf("le proxy réel a été touché pour un cadrage refusé (%d appels)", recus)
	}
}
