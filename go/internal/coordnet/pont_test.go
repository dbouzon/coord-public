// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordnet

import "testing"

func testAdresse(node string) Adresse {
	return Adresse{NetworkID: "coord", OrganizationID: "anhydra", NodeID: node, ServiceID: "ia_redactrice@atelier-01"}
}

func TestEstRoleProcess(t *testing.T) {
	if !EstRoleProcess("ia_critique@atelier-01") {
		t.Fatal("role@process valide refuse")
	}
	for _, ko := range []string{"gpt-4o", "ia_critique", "@atelier", "ia_critique@", "UPPER@atelier-01"} {
		if EstRoleProcess(ko) {
			t.Fatalf("adresse invalide acceptee : %s", ko)
		}
	}
}

func TestAnnuaire(t *testing.T) {
	ann := NouvelAnnuaire()
	adr := Adresse{NetworkID: "coord", OrganizationID: "anhydra", NodeID: "coord-a", ServiceID: "ia_redactrice@atelier-01"}
	if err := ann.Enregistrer("ia_redactrice@atelier-01", adr); err != nil {
		t.Fatal("enregistrement valide refuse :", err)
	}
	if err := ann.Enregistrer("invalide", adr); err == nil {
		t.Fatal("adresse abregee invalide acceptee")
	}
	if err := ann.Enregistrer("ia_critique@atelier-01", Adresse{NetworkID: "coord", NodeID: "coord-b", ServiceID: "autre"}); err == nil {
		t.Fatal("ServiceID != role@process accepte")
	}
	res, err := ann.Resoudre("ia_redactrice@atelier-01")
	if err != nil || res.NodeID != "coord-a" {
		t.Fatal("resolution attendue vers coord-a :", res, err)
	}
	if _, err := ann.Resoudre("ia_archiviste@atelier-01"); err != ErrAdresseInconnue {
		t.Fatal("adresse inconnue doit echouer (ADRESSE_INCONNUE)")
	}
	if _, ok := ann.Consulter("ia_redactrice@atelier-01"); !ok {
		t.Fatal("consutation (DEMANDE annuaire) doit reussir")
	}
}

func TestEmpreinteLocale(t *testing.T) {
	a := EmpreinteLocale("id1", "tour1", "d@a", "r@a", "CONTRIBUTION", "texte")
	b := EmpreinteLocale("id1", "tour1", "d@a", "r@a", "CONTRIBUTION", "texte")
	if a != b || len(a) != 64 {
		t.Fatal("empreinte non deterministe ou mal formee")
	}
	// Canonicalisation : CRLF normalise en LF (v0.5.3 12.1).
	c := EmpreinteLocale("id1", "tour1", "d@a", "r@a", "CONTRIBUTION", "texte\r\nfin")
	ref := EmpreinteLocale("id1", "tour1", "d@a", "r@a", "CONTRIBUTION", "texte\nfin")
	if c != ref {
		t.Fatal("CRLF doit etre normalise en LF avant hachage")
	}
	// Anti-replay : un champ different => empreinte differente.
	d := EmpreinteLocale("id2", "tour1", "d@a", "r@a", "CONTRIBUTION", "texte")
	if d == a {
		t.Fatal("id different doit donner une empreinte differente")
	}
}

func TestNouveauPaquetLocal(t *testing.T) {
	id := "018f6a1e-9c3b-7a2d-8e4f-1a2b3c4d6e01"
	loc, err := NouveauPaquetLocal(id, "tour-1", "ia_redactrice@atelier-01", "ia_critique@atelier-01", IntentionContribution, "charge", "2026-12-10T23:00:00Z")
	if err != nil {
		t.Fatal("paquet local valide refuse :", err)
	}
	if loc.Empreinte == "" {
		t.Fatal("empreinte absente")
	}
	// Intention hors vocabulaire ferme : fail-closed.
	if _, err := NouveauPaquetLocal(id, "tour-1", "ia_redactrice@atelier-01", "ia_critique@atelier-01", "URGENT", "x", "h"); err == nil {
		t.Fatal("intention hors vocabulaire acceptee")
	}
	// GOUVERNANCE IA -> IA : interdit (SEC-01, v0.5.3 5.2).
	if _, err := NouveauPaquetLocal(id, "tour-1", "ia_redactrice@atelier-01", "ia_critique@atelier-01", IntentionGouvernance, "x", "h"); err != ErrGouvernanceInterdit {
		t.Fatal("GOUVERNANCE inter-IA doit etre refuse")
	}
	// GOUVERNANCE vers coordinatrice : permis.
	if _, err := NouveauPaquetLocal(id, "tour-1", "ia_redactrice@atelier-01", "coordinatrice@systeme", IntentionGouvernance, "x", "h"); err != nil {
		t.Fatal("GOUVERNANCE vers coordinatrice doit etre permis :", err)
	}
}

func TestDepotLocal(t *testing.T) {
	p := Paquet{
		Version: Version,
		ID:      "018f6a1e-9c3b-7a2d-8e4f-1a2b3c4d6e01",
		Passage: "tour-1",
		De:      Adresse{NetworkID: "coord", OrganizationID: "anhydra", NodeID: "coord-a", ServiceID: "ia_redactrice@atelier-01"},
		Vers:    Adresse{NetworkID: "coord", OrganizationID: "anhydra", NodeID: "coord-b", ServiceID: "ia_critique@atelier-01"},
		Genre:   "tour1",
		Corps:   "charge utile",
	}
	loc, err := DepotLocal(p, IntentionContribution, "2026-12-10T23:00:00Z")
	if err != nil {
		t.Fatal("depot local valide refuse :", err)
	}
	if loc.Depart != "ia_redactrice@atelier-01" || loc.Arrivee != "ia_critique@atelier-01" {
		t.Fatal("adresses locales incoherentes")
	}
	if loc.Empreinte != EmpreinteLocale(loc.ID, loc.Tour, loc.Depart, loc.Arrivee, loc.Intention, loc.Payload) {
		t.Fatal("empreinte locale incoherente")
	}
	// ServiceID hors forme role@process : fail-closed (v0.5.4 13.2.1).
	p.Vers.ServiceID = "critique-01"
	if _, err := DepotLocal(p, IntentionContribution, "h"); err == nil {
		t.Fatal("ServiceID non role@process accepte")
	}
	// GOUVERNANCE arrive sur une IA : refuse au depot.
	p.Vers.ServiceID = "ia_critique@atelier-01"
	if _, err := DepotLocal(p, IntentionGouvernance, "h"); err != ErrGouvernanceInterdit {
		t.Fatal("GOUVERNANCE arrive sur une IA doit etre refuse")
	}
}

func TestSortieLocale(t *testing.T) {
	ann := NouvelAnnuaire()
	if err := ann.Enregistrer("ia_critique@atelier-01", Adresse{NetworkID: "coord", OrganizationID: "anhydra", NodeID: "coord-b", ServiceID: "ia_critique@atelier-01"}); err != nil {
		t.Fatal(err)
	}
	id := "018f6a1e-9c3b-7a2d-8e4f-1a2b3c4d6e01"
	loc, err := NouveauPaquetLocal(id, "tour-1", "ia_redactrice@atelier-01", "ia_critique@atelier-01", IntentionContribution, "charge", "h")
	if err != nil {
		t.Fatal(err)
	}
	em := Adresse{NetworkID: "coord", OrganizationID: "anhydra", NodeID: "coord-a", ServiceID: "ia_redactrice@atelier-01"}
	net, err := SortieLocale(loc, ann, em, "tour1", "")
	if err != nil {
		t.Fatal("sortie locale valide refuse :", err)
	}
	if net.Vers.NodeID != "coord-b" || net.Vers.ServiceID != "ia_critique@atelier-01" || net.De.NodeID != "coord-a" {
		t.Fatal("routage canonique incoherent")
	}
	if net.Corps != "charge" || net.Genre != "tour1" {
		t.Fatal("charge ou genre incoherents")
	}
	// Empreinte falsifiee : fail-closed.
	loc.Empreinte = "0000"
	if _, err := SortieLocale(loc, ann, em, "tour1", ""); err != ErrEmpreinteInvalide {
		t.Fatal("empreinte falsifiee doit etre refuse")
	}
	// Arrivee inconnue : ADRESSE_INCONNUE.
	loc2, _ := NouveauPaquetLocal(id, "t", "ia_redactrice@atelier-01", "ia_archiviste@atelier-01", IntentionContribution, "x", "h")
	if _, err := SortieLocale(loc2, ann, em, "tour1", ""); err != ErrAdresseInconnue {
		t.Fatal("adresse inconnue doit echouer")
	}
	// Emetteur incoherent avec le depart : ErrDeInterdit.
	loc.Empreinte = EmpreinteLocale(loc.ID, loc.Tour, loc.Depart, loc.Arrivee, loc.Intention, loc.Payload)
	if _, err := SortieLocale(loc, ann, Adresse{NetworkID: "coord", NodeID: "coord-a", ServiceID: "autre@atelier-01"}, "tour1", ""); err != ErrDeInterdit {
		t.Fatal("emetteur incoherent doit etre refuse")
	}
	// Genre de transport inconnu : fail-closed.
	loc.Empreinte = EmpreinteLocale(loc.ID, loc.Tour, loc.Depart, loc.Arrivee, loc.Intention, loc.Payload)
	if _, err := SortieLocale(loc, ann, em, "spam", ""); err == nil {
		t.Fatal("genre inconnu accepte")
	}
}
