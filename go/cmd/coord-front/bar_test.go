// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Tests M-COORD-BAR-01 : type de mission « bar » — validation fail-closed
// de la création (thème, participants 3..5 distincts et connus, plafond),
// tour de table déterministe, troncature à 100 mots, POSTE_REFUSE (type
// inconnu, cible inexistante, auto-citation), TOUR_PASSE, plafond de
// postes, fermeture pilote, synthèse neutre non comptée. Le moteur du bar
// tourne ici sur le script factice (aucun appel réseau, 0 €) ; les tests
// de validation ne font AUCUN appel moteur.
package main

import (
	"strings"
	"testing"
)

// configBar : compte alice en démo, fournisseurs CONNUS mais aucune
// clé active : le bar joue le script factice déterministe (0 €, aucun
// réseau). Les noms restent valides pour la création (fournisseurs()).
func configBar() config {
	cfg := configTest(compteConf{Nom: "alice", Demo: true})
	cfg.Console = consoleConf{Activer: true}
	return cfg
}

// corpsBar : corps POST /api/projets d'une mission bar valide.
func corpsBar() map[string]any {
	return map[string]any{
		"id": "bar-test", "niveau": "avance", "type": "bar",
		"theme":        "Les IA vont-elles remplacer les développeurs ?",
		"participants": []string{"mistral", "openai", "mistral_codage"},
	}
}

// creerBar : crée la mission bar et renvoie la réponse.
func creerBar(t *testing.T, c *client, corps map[string]any) (int, map[string]any) {
	t.Helper()
	statut, m, _ := c.req(t, "POST", "/api/projets", corps)
	return statut, m
}

// TestBarT1Creation : validations de création (T1, T1a, T1b, T1c) et
// champs servis par l'historique.
func TestBarT1Creation(t *testing.T) {
	g, srv := gatewayTest(t, configBar())
	_ = g
	c := clientSub(t, g, srv, "alice", "sub-bar")

	// T1 : création valide, 3 participants.
	statut, m := creerBar(t, c, corpsBar())
	if statut != 201 {
		t.Fatalf("T1 : attendu 201, reçu %d %v", statut, m)
	}
	bar, ok := m["bar"].(map[string]any)
	if !ok || bar["etat"] != barEtatFerme || bar["plafond"] != float64(barPlafondDefaut) {
		t.Fatalf("T1 : état bar inattendu : %v", m)
	}

	// T1a : 2 participants refusés.
	x := corpsBar()
	x["id"] = "bar-t1a"
	x["participants"] = []string{"mistral", "openai"}
	statut, m, _ = c.req(t, "POST", "/api/projets", x)
	if statut != 400 || m["code"] != "BAR_PARTICIPANTS_INVALIDES" {
		t.Fatalf("T1a : attendu 400 BAR_PARTICIPANTS_INVALIDES, reçu %d %v", statut, m)
	}

	// T1a : 6 participants refusés.
	x = corpsBar()
	x["id"] = "bar-t1a6"
	x["participants"] = []string{"a", "b", "c", "d", "e", "f"}
	statut, m, _ = c.req(t, "POST", "/api/projets", x)
	if statut != 400 || m["code"] != "BAR_PARTICIPANTS_INVALIDES" {
		t.Fatalf("T1a : 6 participants, reçu %d %v", statut, m)
	}

	// T1b : doublon refusé.
	x = corpsBar()
	x["id"] = "bar-t1b"
	x["participants"] = []string{"mistral", "mistral", "openai"}
	statut, m, _ = c.req(t, "POST", "/api/projets", x)
	if statut != 400 || m["code"] != "BAR_PARTICIPANTS_INVALIDES" {
		t.Fatalf("T1b : attendu BAR_PARTICIPANTS_INVALIDES, reçu %d %v", statut, m)
	}

	// T1c : participant inconnu refusé.
	x = corpsBar()
	x["id"] = "bar-t1c"
	x["participants"] = []string{"mistral", "openai", "fournisseur-x"}
	statut, m, _ = c.req(t, "POST", "/api/projets", x)
	if statut != 404 || m["code"] != "BAR_PARTICIPANT_INCONNU" {
		t.Fatalf("T1c : attendu 404 BAR_PARTICIPANT_INCONNU, reçu %d %v", statut, m)
	}

	// Thème manquant, thème long, plafond hors bornes.
	x = corpsBar()
	x["id"] = "bar-theme"
	delete(x, "theme")
	statut, m, _ = c.req(t, "POST", "/api/projets", x)
	if statut != 400 || m["code"] != "BAR_THEME_MANQUANT" {
		t.Fatalf("theme manquant : reçu %d %v", statut, m)
	}
	x = corpsBar()
	x["id"] = "bar-theme-long"
	x["theme"] = strings.Repeat("a", 201)
	statut, m, _ = c.req(t, "POST", "/api/projets", x)
	if statut != 400 || m["code"] != "BAR_THEME_LONG" {
		t.Fatalf("theme long : reçu %d %v", statut, m)
	}
	x = corpsBar()
	x["id"] = "bar-plafond"
	x["plafond"] = 5
	statut, m, _ = c.req(t, "POST", "/api/projets", x)
	if statut != 400 || m["code"] != "BAR_PLAFOND_INVALIDE" {
		t.Fatalf("plafond : reçu %d %v", statut, m)
	}

	// T10 : non-régression, création codage inchangée.
	y := map[string]any{"id": "codage-ok", "niveau": "avance", "type": "codage",
		"controleur": "mistral_codage", "redacteur": "openai_codage"}
	statut, m, _ = c.req(t, "POST", "/api/projets", y)
	if statut != 201 {
		t.Fatalf("T10 : création codage attendue 201, reçu %d %v", statut, m)
	}
}

// TestBarT2TourDeterministe : le tour de table suit l'ordre cyclique
// des participants (T2) et les postes sont comptés (T7 dans T2).
func TestBarT2TourDeterministe(t *testing.T) {
	g, srv := gatewayTest(t, configBar())
	c := clientSub(t, g, srv, "alice", "sub-t2")
	x := corpsBar()
	x["id"] = "bar-t2"
	x["plafond"] = 10
	if statut, m := creerBar(t, c, x); statut != 201 {
		t.Fatalf("création : %d %v", statut, m)
	}
	if statut, m, _ := c.req(t, "POST", "/api/projets/bar-t2/bar/ouvrir", nil); statut != 200 {
		t.Fatalf("ouverture : %d %v", statut, m)
	}
	attendus := []string{"mistral", "openai", "mistral_codage", "mistral", "openai", "mistral_codage"}
	for i, attendu := range attendus {
		statut, m, _ := c.req(t, "POST", "/api/projets/bar-t2/bar/tour", nil)
		if statut != 201 {
			t.Fatalf("tour %d : attendu 201, reçu %d %v", i+1, statut, m)
		}
		poste, _ := m["poste"].(map[string]any)
		if poste == nil || poste["fournisseur"] != attendu {
			t.Fatalf("tour %d : attendu %s, reçu %v", i+1, attendu, m)
		}
		if int(poste["n"].(float64)) != i+1 {
			t.Fatalf("tour %d : numéro de poste attendu %d, reçu %v", i+1, i+1, poste["n"])
		}
	}
	// GET bar : fil complet (T9).
	statut, m, _ := c.req(t, "GET", "/api/projets/bar-t2/bar", nil)
	if statut != 200 {
		t.Fatalf("T9 : GET bar reçu %d", statut)
	}
	if m["etat"] != barEtatOuvert {
		t.Fatalf("T9 : état attendu OUVERT, reçu %v", m["etat"])
	}
	if len(m["postes"].([]any)) != 6 {
		t.Fatalf("T9 : 6 postes attendus, reçu %v", m["postes"])
	}
}

// TestBarT3T4T5Regles : troncature 100 mots (T3), type inconnu et
// cibles invalides refusées sans compter de poste (T4, T5).
func TestBarT3T4T5Regles(t *testing.T) {
	// T3 : troncature moteur.
	long := strings.Repeat("mot ", 150)
	t3, tronque := barTronquerDetail(long, barMaxMotsPoste)
	if !tronque || len(strings.Fields(t3)) != barMaxMotsPoste {
		t.Fatalf("T3 : troncature attendue à %d mots, reçu %d mots (tronque=%v)",
			barMaxMotsPoste, len(strings.Fields(t3)), tronque)
	}
	court, tronque2 := barTronquerDetail("un deux trois", barMaxMotsPoste)
	if tronque2 || court != "un deux trois" {
		t.Fatalf("T3 : texte court ne doit pas être tronqué")
	}

	// T4 : type inconnu → POSTE_REFUSE (moteur factice, aucun réseau).
	p := &projetDemo{Bar: &barEtatDemo{Etat: barEtatOuvert, Plafond: 10,
		Participants: []string{"a", "b", "c"}, Theme: "t"}}
	sortie := "{\"type\": \"bavardage\", \"cible\": null, \"texte\": \"salut\"}"
	var reqT4 struct {
		Type  string
		Cible *int
		Texte string
	}
	_ = reqT4
	poste, evenement := barMoteurTest(p, "a", sortie)
	if poste != nil || evenement != "POSTE_REFUSE" {
		t.Fatalf("T4 : attendu POSTE_REFUSE, reçu %v %v", poste, evenement)
	}
	// Cible inexistante (T5).
	poste, evenement = barMoteurTest(p, "a",
		"{\"type\": \"contradiction\", \"cible\": 9, \"texte\": \"non\"}")
	if poste != nil || evenement != "POSTE_REFUSE" {
		t.Fatalf("T5 cible inexistante : reçu %v %v", poste, evenement)
	}
	// Auto-citation (T5) : poste n°1 de a contredit par a.
	p.Bar.Postes = []posteBar{{N: 1, Fournisseur: "a", Type: "AVIS", Texte: "x"}}
	poste, evenement = barMoteurTest(p, "a",
		"{\"type\": \"contradiction\", \"cible\": 1, \"texte\": \"non\"}")
	if poste != nil || evenement != "POSTE_REFUSE" {
		t.Fatalf("T5 auto-citation : reçu %v %v", poste, evenement)
	}
	// Contradiction valide : comptée, cible d'un autre.
	poste, evenement = barMoteurTest(p, "b",
		"{\"type\": \"contradiction\", \"cible\": 1, \"texte\": \"je nuance\"}")
	if poste == nil || evenement != "POSTE_EMIS" || poste.Cible != 1 {
		t.Fatalf("T5 contradiction valide : reçu %v %v", poste, evenement)
	}
}

// barMoteurTest : exécute barAppeler sur un moteur factice minimal.
func barMoteurTest(p *projetDemo, fournisseur, sortie string) (*posteBar, string) {
	m := &moteurDemo{}
	ancien := barScriptPoste
	barScriptPoste = func(*projetDemo, string) string { return sortie }
	defer func() { barScriptPoste = ancien }()
	return m.barAppeler(p, fournisseur)
}

// TestBarT6TourPasse : fournisseur muet (sortie vide) → TOUR_PASSE,
// non compté, le bar continue (T6).
func TestBarT6TourPasse(t *testing.T) {
	p := &projetDemo{Bar: &barEtatDemo{Etat: barEtatOuvert, Plafond: 10,
		Participants: []string{"a", "b", "c"}, Theme: "t"}}
	p.Bar.Postes = []posteBar{{N: 1, Fournisseur: "b", Type: "AVIS", Texte: "x"}}
	poste, evenement := barMoteurTest(p, "a", "")
	if poste != nil || evenement != "TOUR_PASSE" {
		t.Fatalf("T6 : attendu TOUR_PASSE, reçu %v %v", poste, evenement)
	}
}

// TestBarT7T8CycleComplet : plafond atteint → FERMETURE et refus des
// tours suivants (T7) ; fermeture pilote conservant les postes (T8) ;
// synthèse non comptée (T7b).
func TestBarT7T8CycleComplet(t *testing.T) {
	g, srv := gatewayTest(t, configBar())
	c := clientSub(t, g, srv, "alice", "sub-t7")
	x := corpsBar()
	x["id"] = "bar-t7"
	x["plafond"] = barPlafondMin // 10 postes
	if statut, m := creerBar(t, c, x); statut != 201 {
		t.Fatalf("création : %d %v", statut, m)
	}
	if statut, m, _ := c.req(t, "POST", "/api/projets/bar-t7/bar/ouvrir", nil); statut != 200 {
		t.Fatalf("ouverture : %d %v", statut, m)
	}
	for i := 0; i < barPlafondMin; i++ {
		statut, m, _ := c.req(t, "POST", "/api/projets/bar-t7/bar/tour", nil)
		if statut != 201 {
			t.Fatalf("tour %d : reçu %d %v", i+1, statut, m)
		}
	}
	// T7 : le 10e poste a basculé le bar en FERMETURE ; le 11e tour
	// est refusé proprement (aucun poste émis au-delà du plafond).
	statut, m, _ := c.req(t, "POST", "/api/projets/bar-t7/bar/tour", nil)
	if statut != 409 || m["code"] != "ACTION_INTERDITE" {
		t.Fatalf("T7 : attendu 409 ACTION_INTERDITE (FERMETURE), reçu %d %v", statut, m)
	}
	// T7b : synthèse non comptée, orchestrateur.
	statut, m, _ = c.req(t, "POST", "/api/projets/bar-t7/bar/synthese", nil)
	if statut != 201 {
		t.Fatalf("T7b : synthèse attendue 201, reçu %d %v", statut, m)
	}
	syn, _ := m["synthese"].(map[string]any)
	if syn == nil || syn["type"] != "SYNTHESE" || syn["fournisseur"] != "orchestrateur" {
		t.Fatalf("T7b : synthèse inattendue : %v", m)
	}

	// T8 : mission séparée, fermeture pilote.
	x = corpsBar()
	x["id"] = "bar-t8"
	if statut, m := creerBar(t, c, x); statut != 201 {
		t.Fatalf("création T8 : %d %v", statut, m)
	}
	c.req(t, "POST", "/api/projets/bar-t8/bar/ouvrir", nil)
	c.req(t, "POST", "/api/projets/bar-t8/bar/tour", nil)
	statut, m, _ = c.req(t, "POST", "/api/projets/bar-t8/bar/fermer", nil)
	if statut != 200 || m["etat"] != barEtatFermeture {
		t.Fatalf("T8 : fermeture attendue FERMETURE, reçu %d %v", statut, m)
	}
	if len(m["postes"].([]any)) != 1 {
		t.Fatalf("T8 : 1 poste conservé attendu, reçu %v", m["postes"])
	}
	// Plus aucun tour possible.
	statut, m, _ = c.req(t, "POST", "/api/projets/bar-t8/bar/tour", nil)
	if statut != 409 || m["code"] != "ACTION_INTERDITE" {
		t.Fatalf("T8 : tour après fermeture attendu 409 ACTION_INTERDITE, reçu %d %v", statut, m)
	}
}

// TestBarAvisPilote : M-COORD-BAR-02 — le pilote poste son avis dans
// le fil (≤ 100 caractères), sans consommer de tour d'IA ; refus nets
// hors OUVERT, texte trop long, genre inconnu, contradiction sans
// cible ou cible inexistante.
func TestBarAvisPilote(t *testing.T) {
	g, srv := gatewayTest(t, configBar())
	_ = g
	c := clientSub(t, g, srv, "alice", "sub-bar-pilote")

	corps := corpsBar()
	corps["id"] = "bar-pilote"
	if statut, m := creerBar(t, c, corps); statut != 201 {
		t.Fatalf("creation : attendu 201, reçu %d %v", statut, m)
	}
	// Avis refusé hors OUVERT (fail-closed).
	statut, m, _ := c.req(t, "POST", "/api/projets/bar-pilote/bar/avis",
		map[string]any{"type": "avis", "texte": "trop tot"})
	if statut != 409 || m["code"] != "ACTION_INTERDITE" {
		t.Fatalf("hors OUVERT : attendu 409 ACTION_INTERDITE, reçu %d %v", statut, m)
	}
	c.req(t, "POST", "/api/projets/bar-pilote/bar/ouvrir", nil)
	// Genre inconnu : POSTE_REFUSE.
	statut, m, _ = c.req(t, "POST", "/api/projets/bar-pilote/bar/avis",
		map[string]any{"type": "hesitation", "texte": "bof"})
	if statut != 400 || m["code"] != "POSTE_REFUSE" {
		t.Fatalf("genre inconnu : attendu 400 POSTE_REFUSE, reçu %d %v", statut, m)
	}
	// Texte de 101 caractères : AVIS_TROP_LONG.
	long := strings.Repeat("a", 101)
	statut, m, _ = c.req(t, "POST", "/api/projets/bar-pilote/bar/avis",
		map[string]any{"type": "avis", "texte": long})
	if statut != 400 || m["code"] != "AVIS_TROP_LONG" {
		t.Fatalf("101 caracteres : attendu 400 AVIS_TROP_LONG, reçu %d %v", statut, m)
	}
	// Contradiction sans cible : POSTE_REFUSE.
	statut, m, _ = c.req(t, "POST", "/api/projets/bar-pilote/bar/avis",
		map[string]any{"type": "contradiction", "texte": "pas daccord"})
	if statut != 400 || m["code"] != "POSTE_REFUSE" {
		t.Fatalf("contradiction sans cible : attendu 400 POSTE_REFUSE, reçu %d %v", statut, m)
	}
	// Avis valide de 100 caractères exactement : poste n°1, acteur pilote,
	// et le tour d'IA suivant reprend bien au premier participant.
	texte := strings.Repeat("b", 100)
	statut, m, _ = c.req(t, "POST", "/api/projets/bar-pilote/bar/avis",
		map[string]any{"type": "avis", "texte": texte})
	if statut != 201 {
		t.Fatalf("avis valide : attendu 201, reçu %d %v", statut, m)
	}
	poste, ok := m["poste"].(map[string]any)
	if !ok || poste["n"] != float64(1) || poste["fournisseur"] != "pilote" || poste["type"] != "AVIS" {
		t.Fatalf("avis valide : poste inattendu : %v", m)
	}
	// Un tour d'IA : le poste pilote est passé en contexte (script factice
	// deterministe : le tour fonctionne et produit le poste n°2).
	statut, m, _ = c.req(t, "POST", "/api/projets/bar-pilote/bar/tour", nil)
	if statut != 201 {
		t.Fatalf("tour apres avis : attendu 201, reçu %d %v", statut, m)
	}
	bar, ok := m["bar"].(map[string]any)
	if !ok || len(bar["postes"].([]any)) != 2 {
		t.Fatalf("tour apres avis : attendu 2 postes, reçu %v", m)
	}
	// Contradiction valide du pilote verson poste n°2.
	statut, m, _ = c.req(t, "POST", "/api/projets/bar-pilote/bar/avis",
		map[string]any{"type": "contradiction", "cible": 2, "texte": "pas si sur"})
	if statut != 201 {
		t.Fatalf("contradiction valide : attendu 201, reçu %d %v", statut, m)
	}
	// Auto-contradiction permise pour le pilote (humain).
	statut, m, _ = c.req(t, "POST", "/api/projets/bar-pilote/bar/avis",
		map[string]any{"type": "contradiction", "cible": 1, "texte": "je me reprends"})
	if statut != 201 {
		t.Fatalf("auto-contradiction pilote : attendu 201, reçu %d %v", statut, m)
	}
	// Cible inexistante : POSTE_REFUSE.
	statut, m, _ = c.req(t, "POST", "/api/projets/bar-pilote/bar/avis",
		map[string]any{"type": "contradiction", "cible": 99, "texte": "vise loin"})
	if statut != 400 || m["code"] != "POSTE_REFUSE" {
		t.Fatalf("cible inexistante : attendu 400 POSTE_REFUSE, reçu %d %v", statut, m)
	}
}

// TestNomAutoBar (pilote 04/12) : le nom du thème du chat inter-IA
// (mission bar) est auto-généré par Coord, 16 caractères max, dérivé
// du thème, unique par sous-client (suffixe -2, -3...), repli "bar".
func TestNomAutoBar(t *testing.T) {
	cfg := configMoteursTest(compteConf{Nom: "alice", Demo: true, DossierDrive: t.TempDir()}, "", 50)
	g, _ := gatewayTest(t, cfg)
	m := g.demos["alice"]
	n1 := m.nomAutoBar("sub", "Les IA vont-elles remplacer les développeurs ?")
	if n1 != "les-ia-vont-elle" {
		t.Fatalf("slug du thème attendu (16 car.), reçu %q", n1)
	}
	m.projets[n1] = &projetDemo{ID: n1}
	n2 := m.nomAutoBar("sub", "Les IA vont-elles remplacer les développeurs ?")
	if n2 == n1 || len(n2) > 16 || !strings.HasPrefix(n2, "les-ia-vont-") {
		t.Fatalf("collision : suffixe attendu sous 16 car., reçu %q", n2)
	}
	if n3 := m.nomAutoBar("sub", ""); n3 != "bar" {
		t.Fatalf("repli bar attendu, reçu %q", n3)
	}
}
