// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Tests COORD-C (SPEC-RESOLUTION-01 v0.3) : parsing des étiquettes
// de forme (BLOQUANT/NON_BLOQUANT, TRAITÉ/REJETÉ, synthèse),
// alternance des rôles par cycle, budget et remboursement.
package main

import (
	"strings"
	"testing"
	"time"
)

func TestCoordCEtiquetteLigne(t *testing.T) {
	cas := []struct {
		ligne, etiquette, corps string
	}{
		{"BLOQUANT: coût trop élevé", "BLOQUANT", "coût trop élevé"},
		{"  bloquant:  espaces et casse ", "BLOQUANT", "espaces et casse"},
		{"NON_BLOQUANT: cosmétique", "NON_BLOQUANT", "cosmétique"},
		{"TRAITÉ: 1 passage en file d'attente", "TRAITÉ", "1 passage en file d'attente"},
		{"Traite: 2", "TRAITÉ", "2"},
		{"REJETÉ: 3 motif technique", "REJETÉ", "3 motif technique"},
		{"rejete: 4", "REJETÉ", "4"},
		{"BLOQUANT sans deux-points", "", ""},
		{"AVERTISSEMENT: hors protocole", "", ""},
		{"", "", ""},
	}
	for _, c := range cas {
		e, corps := ccEtiquetteLigne(c.ligne)
		if e != c.etiquette || corps != c.corps {
			t.Errorf("ccEtiquetteLigne(%q) = (%q, %q), attendu (%q, %q)",
				c.ligne, e, corps, c.etiquette, c.corps)
		}
	}
}

func TestCoordCPointsCritique(t *testing.T) {
	texte := "Intro hors étiquette ignorée.\n" +
		"BLOQUANT: le cache Redis n'existe pas en production.\n" +
		"  détail sur plusieurs lignes absorbé.\n" +
		"NON_BLOQUANT: renommer les variables.\n" +
		"BLOQUANT : coût de licence prohibitif.\n"
	b, nb := ccPointsCritique(texte)
	if len(b) != 2 {
		t.Fatalf("2 bloquants attendus, got %d: %q", len(b), b)
	}
	if !strings.Contains(b[0], "Redis") || !strings.Contains(b[0], "absorbé") {
		t.Errorf("corps multi-lignes mal absorbé : %q", b[0])
	}
	if !strings.Contains(b[1], "licence") {
		t.Errorf("espace avant ':' mal toléré : %q", b[1])
	}
	if len(nb) != 1 || !strings.Contains(nb[0], "variables") {
		t.Errorf("1 non-bloquant attendu, got %q", nb)
	}
}

func TestCoordCArbitrage(t *testing.T) {
	texte := "TRAITÉ: 1 ajout d'un fallback mémoire.\n" +
		"REJETÉ: 2 migrer de S3, hors budget.\n" +
		"TRAITÉ: 3 délai réduit à 200 ms.\n"
	if n := ccArbitrage(texte, 3); n != 2 {
		t.Errorf("ccArbitrage = %d traités, attendu 2", n)
	}
}

func TestCoordCSyntheseRestants(t *testing.T) {
	if r := ccSyntheseRestants("SOLUTION RETENUE: file d'attente.\nPLUS AUCUN BLOQUANT."); len(r) != 0 {
		t.Errorf("synthèse sans bloquant, got %q", r)
	}
	r := ccSyntheseRestants("SOLUTION RETENUE: X.\nBLOQUANT: licence.\nBLOQUANT: délai.")
	if len(r) != 2 {
		t.Errorf("2 bloquants restants attendus, got %q", r)
	}
}

func TestCoordCRolesAlternes(t *testing.T) {
	p := &projetDemo{ControleurID: "ctrl", RedacteurID: "redac"}
	prop1, crit1, ep1, ec1 := ccRoles(p, 1)
	prop2, crit2, ep2, ec2 := ccRoles(p, 2)
	if prop1 != "ctrl" || crit1 != "redac" || ep1 != "cadrage" || ec1 != "redaction" {
		t.Errorf("cycle impair : (%s,%s,%s,%s)", prop1, crit1, ep1, ec1)
	}
	if prop2 != "redac" || crit2 != "ctrl" || ep2 != "redaction" || ec2 != "cadrage" {
		t.Errorf("cycle pair : (%s,%s,%s,%s)", prop2, crit2, ep2, ec2)
	}
}

func TestCoordCBudget(t *testing.T) {
	c := &ccEtatResolution{}
	for i := 0; i < ccBudgetAppels; i++ {
		if !c.ccConsommer() {
			t.Fatalf("consommation %d refusée avant le plafond %d", i, ccBudgetAppels)
		}
	}
	if c.ccConsommer() {
		t.Error("coupe dure ineffective : appel accepté au-delà du plafond")
	}
	c.ccRembourser() // échec technique
	if c.budget != ccBudgetAppels-1 {
		t.Errorf("remboursement attendu budget=%d, got %d", ccBudgetAppels-1, c.budget)
	}
	if !c.ccConsommer() {
		t.Error("appel refusé après remboursement")
	}
}

func TestCoordCSourceSansDocuments(t *testing.T) {
	c := &ccEtatResolution{}
	if s := c.ccSourceEncapsulee(); !strings.Contains(s, "Aucune documentation") {
		t.Errorf("mention documents optionnels absente : %q", s)
	}
	c.source, c.resume = "doc complet", true
	s := c.ccSourceEncapsulee()
	if !strings.HasPrefix(s, "<source>") || !strings.Contains(s, "TRONQUÉE") {
		t.Errorf("encapsulation source incorrecte : %q", s)
	}
}

func TestCoordCStatutsSansBandeauCrash(t *testing.T) {
	// Note front v0.2 : le bandeau « INCOMPLET — CRASH » est totalement
	// absent de COORD-C ; INCOMPLET seul couvre timeout/budget/cycles.
	for _, s := range []string{ccStatutValidee, ccStatutIncomplet, ccStatutAttentePilote} {
		if strings.Contains(s, "CRASH") {
			t.Errorf("statut %s contient CRASH (interdit en COORD-C)", s)
		}
	}
	if ccStatutAttentePilote != "ATTENTE_PILOTE" {
		t.Errorf("statut escalade = %q", ccStatutAttentePilote)
	}
}

func TestCoordCConstantesSpec(t *testing.T) {
	if ccBudgetAppels != 20 || ccMaxCycles != 6 || ccCycleEscalade != 4 {
		t.Errorf("constantes spec v0.3 modifiées : budget=%d cycles=%d escalade=%d",
			ccBudgetAppels, ccMaxCycles, ccCycleEscalade)
	}
	if ccTimeoutGlobal != 12*time.Minute {
		t.Errorf("timeout global = %v, attendu 12 min", ccTimeoutGlobal)
	}
}

func TestCoordCRepriseDecisionsPilote(t *testing.T) {
	fil := []chatMsgDemo{
		{ID: 1, Auteur: "SYSTEME", Texte: "ATTENTE_PILOTE — 1 point(s) BLOQUANT"},
		{ID: 2, Auteur: "PILOTE", Texte: "  On garde Redis.  "},
		{ID: 3, Auteur: "REDACTEUR", Texte: "pris en compte"},
		{ID: 4, Auteur: "PILOTE", Texte: ""},
	}
	d := ccDecisionsPilote(fil, 1)
	if len(d) != 1 || d[0] != "On garde Redis." {
		t.Errorf("decisions = %q, attendu [On garde Redis.]", d)
	}
	if d := ccDecisionsPilote(fil, 4); len(d) != 0 {
		t.Errorf("aucune decision attendue apres l id 4, got %q", d)
	}
}

func TestCoordCRelectureEtatPersiste(t *testing.T) {
	// JSON => float64 / []any : relecture tolérante (ccNombre/ccListe).
	if n := ccNombre(float64(4)); n != 4 {
		t.Errorf("ccNombre(float64) = %d", n)
	}
	if n := ccNombre(6); n != 6 {
		t.Errorf("ccNombre(int) = %d", n)
	}
	if l := ccListe([]any{"a", "b", 3}); len(l) != 2 || l[0] != "a" || l[1] != "b" {
		t.Errorf("ccListe([]any) = %q", l)
	}
	if l := ccListe([]string{"x"}); len(l) != 1 || l[0] != "x" {
		t.Errorf("ccListe([]string) = %q", l)
	}
}
