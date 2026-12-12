// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Tests M-COORD-DEBAT-REPRISE-01 : débat INTERROMPU (redémarrage du
// serveur pendant un débat, sans handler dans ce process) reprisable
// en mode reprise — les phases déjà jouées ne sont pas rejouées, le
// débat se termine normalement ; débat TERMINE prolongeable d'un tour
// (mode prolongation). Tout en script factice déterministe (0 €).

package main

import (
	"strings"
	"testing"
)

// filContient : cherche un texte dans le fil renvoyé par un POST
// /chat/debat (champ "messages", contenu des messages).
func filContient(m map[string]any, texte string) bool {
	msgs, ok := m["messages"].([]any)
	if !ok {
		return false
	}
	for _, mm := range msgs {
		msg, ok := mm.(map[string]any)
		if !ok {
			continue
		}
		if c, _ := msg["texte"].(string); strings.Contains(c, texte) {
			return true
		}
	}
	return false
}

// TestDebatChatRepriseProlongation : parcours complet du mode
// reprise et du mode prolongation sur une mission de type chat.
func TestDebatChatRepriseProlongation(t *testing.T) {
	g, srv := gatewayTest(t, configAtelier())
	_ = srv
	c := clientSub(t, g, srv, "alice", "sub-rep1")

	corps := map[string]any{"id": "rep-chat", "niveau": "essai", "type": "chat",
		"intention": "Tester la reprise d'un débat interrompu"}
	if s, m, _ := c.req(t, "POST", "/api/projets", corps); s != 201 {
		t.Fatalf("création : reçu %d %v", s, m)
	}
	if s, m, _ := c.req(t, "POST", "/api/projets/rep-chat/chat/ouvrir",
		map[string]any{"directeur": "directeur-essai", "redacteur": "redacteur-essai"}); s != 201 {
		t.Fatalf("ouverture chat : reçu %d %v", s, m)
	}

	// Mode inconnu : 400 fail-closed.
	if s, m, _ := c.req(t, "POST", "/api/projets/rep-chat/chat/debat?mode=xyz",
		map[string]any{}); s != 400 || m["code"] != "MODE_INCONNU" {
		t.Fatalf("mode inconnu : reçu %d %v", s, m)
	}
	// Reprise sans interruption : 409.
	if s, m, _ := c.req(t, "POST", "/api/projets/rep-chat/chat/debat?mode=reprise",
		map[string]any{}); s != 409 || m["code"] != "REPRISE_IMPOSSIBLE" {
		t.Fatalf("reprise sans interruption : reçu %d %v", s, m)
	}

	// Interruption simulée : l'orphelin rechargé serait INTERROMPU.
	mm := g.demos["alice"]
	mm.mu.Lock()
	p := mm.projets["rep-chat"]
	p.Chat.Debat = debatInterrompu
	mm.mu.Unlock()

	// Lancement normal refusé sur un débat interrompu.
	if s, m, _ := c.req(t, "POST", "/api/projets/rep-chat/chat/debat",
		map[string]any{}); s != 409 || m["code"] != "DEBAT_INTERROMPU" {
		t.Fatalf("lancement sur interrompu : reçu %d %v", s, m)
	}

	// Reprise : 200, TERMINE, le fil annonce la reprise et non un
	// nouveau lancement.
	s, m, _ := c.req(t, "POST", "/api/projets/rep-chat/chat/debat?mode=reprise", map[string]any{})
	if s != 200 {
		t.Fatalf("reprise : reçu %d %v", s, m)
	}
	ch, ok := m["etat"].(map[string]any)
	if !ok || ch["debat"] != debatTermine {
		t.Fatalf("reprise : attendu %s, reçu %v", debatTermine, m)
	}
	if !filContient(m, "Débat repris par le pilote") {
		t.Fatalf("reprise : annonce absente du fil : %v", m)
	}
	if filContient(m, "Débat lancé par le pilote") {
		t.Fatalf("reprise : avis initiaux rejoués (annonce de lancement présente)")
	}
	if liv, _ := ch["livrable"].(string); strings.TrimSpace(liv) == "" {
		t.Fatalf("reprise : livrable vide")
	}

	// Prolongation : 200, le fil annonce la prolongation et le
	// rapport est régénéré (état resté TERMINE).
	s, m, _ = c.req(t, "POST", "/api/projets/rep-chat/chat/debat?mode=prolongation", map[string]any{})
	if s != 200 {
		t.Fatalf("prolongation : reçu %d %v", s, m)
	}
	ch, ok = m["etat"].(map[string]any)
	if !ok || ch["debat"] != debatTermine {
		t.Fatalf("prolongation : attendu %s, reçu %v", debatTermine, m)
	}
	if !filContient(m, "Débat prolongé d'un tour par le pilote") {
		t.Fatalf("prolongation : annonce absente du fil")
	}

	// Prolongation impossible sur un débat non terminé : couvert
	// par le 409 REPRISE_IMPOSSIBLE ci-dessus (même garde, mode
	// inverse) ; garde finale : reprise après TERMINE refusée.
	if s, m, _ := c.req(t, "POST", "/api/projets/rep-chat/chat/debat?mode=reprise",
		map[string]any{}); s != 409 || m["code"] != "REPRISE_IMPOSSIBLE" {
		t.Fatalf("reprise après terminé : reçu %d %v", s, m)
	}
}

// TestAtelierRepriseProlongation : idem sur une mission atelier —
// les propositions (Phase A) ne sont pas rejouées en reprise.
func TestAtelierRepriseProlongation(t *testing.T) {
	g, srv := gatewayTest(t, configAtelier())
	c := clientSub(t, g, srv, "alice", "sub-rep2")

	x := corpsAtelier()
	x["id"] = "atelier-rep"
	if s, m, _ := c.req(t, "POST", "/api/projets", x); s != 201 {
		t.Fatalf("création : reçu %d %v", s, m)
	}

	// Interruption simulée.
	mm := g.demos["alice"]
	mm.mu.Lock()
	p := mm.projets["atelier-rep"]
	p.Chat.Debat = debatInterrompu
	if p.Atelier != nil {
		p.Atelier.Etat = "INTERROMPU"
	}
	mm.mu.Unlock()

	if s, m, _ := c.req(t, "POST", "/api/projets/atelier-rep/chat/debat",
		map[string]any{}); s != 409 || m["code"] != "DEBAT_INTERROMPU" {
		t.Fatalf("lancement sur interrompu : reçu %d %v", s, m)
	}

	s, m, _ := c.req(t, "POST", "/api/projets/atelier-rep/chat/debat?mode=reprise", map[string]any{})
	if s != 200 {
		t.Fatalf("reprise atelier : reçu %d %v", s, m)
	}
	ch, ok := m["etat"].(map[string]any)
	if !ok || ch["debat"] != debatTermine {
		t.Fatalf("reprise atelier : attendu %s, reçu %v", debatTermine, m)
	}
	if !filContient(m, "Atelier repris par le pilote") {
		t.Fatalf("reprise atelier : annonce absente du fil")
	}
	if liv, _ := ch["livrable"].(string); strings.TrimSpace(liv) == "" {
		t.Fatalf("reprise atelier : livrable vide")
	}

	s, m, _ = c.req(t, "POST", "/api/projets/atelier-rep/chat/debat?mode=prolongation", map[string]any{})
	if s != 200 {
		t.Fatalf("prolongation atelier : reçu %d %v", s, m)
	}
	if !filContient(m, "Atelier prolongé d'un tour par le pilote") {
		t.Fatalf("prolongation atelier : annonce absente du fil")
	}
}
