// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Tests M-COORD-DEBAT-FLUIDE-01 : le débat joue HORS du verrou moteur
// (des minutes d'appels IA ne figent plus le site) — pendant un
// débat, les lectures restent fluides et les écritures sont refusées
// sans attendre. Script factice déterministe, 0 €, aucun réseau.
package main

import (
	"testing"
)

func TestDebatHorsVerrouMoteur(t *testing.T) {
	g, srv := gatewayTest(t, configAtelier())
	c := clientSub(t, g, srv, "alice", "sub-fluide")

	if s, m, _ := c.req(t, "POST", "/api/projets", corpsAtelier()); s != 201 {
		t.Fatalf("création : reçu %d %v", s, m)
	}
	moteur := g.demos["alice"]
	if moteur == nil {
		t.Fatal("moteur démo absent")
	}
	// Débat « en cours » : drapeau posé comme pendant les appels IA.
	moteur.avMu.Lock()
	moteur.occupes["sub-fluide/atelier-test"] = true
	moteur.avancement["sub-fluide/atelier-test"] = []chatMsgDemo{{ID: 1,
		Mission: "atelier-test", Auteur: chatRoleSysteme,
		Texte: "Atelier lancé", Statut: "RECU"}}
	moteur.avMu.Unlock()

	// Lectures fluides pendant le débat.
	if s, _, _ := c.req(t, "GET", "/api/projets/atelier-test", nil); s != 200 {
		t.Fatalf("projet pendant débat : reçu %d", s)
	}
	if s, _, _ := c.req(t, "GET", "/api/projets/atelier-test/chat/messages?curseur=0", nil); s != 200 {
		t.Fatalf("messages pendant débat : reçu %d", s)
	}
	if s, _, _ := c.req(t, "GET", "/api/projets/atelier-test/chat/debat/avancement?curseur=0", nil); s != 200 {
		t.Fatalf("avancement pendant débat : reçu %d", s)
	}
	// Écritures refusées SANS attendre derrière le débat.
	if s, m, _ := c.req(t, "POST", "/api/projets/atelier-test/cadrage", map[string]any{}); s != 409 ||
		m["code"] != "MISSION_OCCUPEE" {
		t.Fatalf("cadrage pendant débat : reçu %d %v", s, m)
	}
	if s, m, _ := c.req(t, "DELETE", "/api/projets/atelier-test", nil); s != 409 ||
		m["code"] != "MISSION_OCCUPEE" {
		t.Fatalf("suppression pendant débat : reçu %d %v", s, m)
	}
	if s, m, _ := c.req(t, "POST", "/api/projets/atelier-test/chat/debat", map[string]any{}); s != 409 ||
		m["code"] != "OPERATION_DEJA_FAITE" {
		t.Fatalf("double débat : reçu %d %v", s, m)
	}

	// Fin du débat : tout redevient possible.
	moteur.avMu.Lock()
	delete(moteur.occupes, "sub-fluide/atelier-test")
	moteur.avMu.Unlock()
	if s, m, _ := c.req(t, "POST", "/api/projets/atelier-test/chat/debat", map[string]any{}); s != 200 {
		t.Fatalf("débat après libération : reçu %d %v", s, m)
	}
}
