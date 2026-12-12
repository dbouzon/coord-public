// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"strings"
	"testing"
)

// Tour 10 : troncature du texte extrait, annoncée aux IA.
func TestTronquerTextePDF(t *testing.T) {
	court := "Bonjour"
	if obtenu := tronquerTextePDF(court); obtenu != court {
		t.Fatalf("texte court modifié : %q", obtenu)
	}
	long := strings.Repeat("a", pdfMaxRunes+100)
	obtenu := tronquerTextePDF(long)
	if got := len([]rune(obtenu)); got <= pdfMaxRunes {
		t.Fatalf("texte long non tronqué : %d caractères", got)
	}
	if !strings.Contains(obtenu, "texte tronqué") {
		t.Fatalf("troncature non signalée : %q", obtenu[:60])
	}
	// Les espaces de tête et de queue sont retirés.
	if obtenu := tronquerTextePDF("  " + court + "  "); obtenu != court {
		t.Fatalf("trim non appliqué : %q", obtenu)
	}
}

// Tour 10 : refus propre des adresses non http(s).
func TestExtraireTextePDFInvalide(t *testing.T) {
	if _, ok := extraireTextePDF("file:///etc/passwd"); ok {
		t.Fatal("adresse file:// acceptée")
	}
	if _, ok := extraireTextePDF(""); ok {
		t.Fatal("adresse vide acceptée")
	}
}
