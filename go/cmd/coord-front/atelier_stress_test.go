// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"fmt"
	"strings"
	"testing"
)

// TestStressParseEtiquette : stress du parse d'etiquette v4.4.3
// (M-COORD-NET-03, stress pilote) : 200 000 lignes variees, accents,
// gras Markdown, tirets, ids accentues, lignes hors format.
func TestStressParseEtiquette(t *testing.T) {
	cibles := []string{"ia_redactrice", "ia_critique", "ia_archiviste"}
	lignes := []string{
		"ia_redactrice : INTEGRE - conforme",
		"ia_rédactrice : **INTÉGRÉ** — conforme",
		"ia_critique : REJETE - chiffres faux",
		"ia_critique : RESERVE sans motif",
		"**ia_archiviste**: RIEN_A_AJOUTER",
		"prose sans etiquette dans cette ligne",
		"ia_redactrice : REJETE - motif avec accents éàü et tirets - multiples",
		"  ia_critique : INTEGRE - espaces de tete",
	}
	const n = 200000
	ok, hors := 0, 0
	var b strings.Builder
	for i := 0; i < n; i++ {
		ligne := lignes[i%len(lignes)]
		id, etq, motif := atelierParseEtiquette(ligne, cibles)
		if id != "" && etq != "" {
			ok++
		} else {
			hors++
		}
		b.WriteString(id + etq + motif)
	}
	const attenduOK = n * 6 / 8
	const attenduHors = n * 2 / 8
	if ok != attenduOK || hors != attenduHors {
		t.Fatalf("comptages inattendus : ok=%d hors=%d", ok, hors)
	}
	fmt.Printf(
		"stress parse etiquette : %d lignes, %d etiquettes decodees, %d hors format\n",
		n, ok, hors)
}
