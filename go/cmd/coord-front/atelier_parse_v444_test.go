// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package main

// v4.4.4 (INC-1, campagne v2 10/12/2026, decision pilote) : la spec v0.5.4.1
// alignee sur le code - RIEN_A_AJOUTER et ECHEC_TECHNIQUE sont reserves au
// tour de verification. Dans un tour de contribution, le parse les traite
// comme non etiquetes (fail-closed), jamais comme verdict.

import "testing"

func TestParseRienAAjouterHorsVerificationV444(t *testing.T) {
	cibles := []string{"ia_redactrice", "ia_critique", "ia_archiviste"}
	cas := []struct {
		ligne string
	}{
		{"ia_archiviste : RIEN_A_AJOUTER"},
		{"ia_archiviste : rien_a_ajouter - rien a dire"},
		{"ia_redactrice : ECHEC_TECHNIQUE"},
	}
	for _, c := range cas {
		id, etq, motif := atelierParseEtiquette(c.ligne, cibles)
		if etq != "" {
			t.Fatalf("ligne %q -> etiquette=%q (attendu vide, reserve au tour de verification)", c.ligne, etq)
		}
		if id == "" || motif == "" {
			t.Fatalf("ligne %q -> id=%q motif=%q (id conserve, motif explicite attendu)", c.ligne, id, motif)
		}
	}
}

func TestParseVerdictsContributionV444(t *testing.T) {
	cibles := []string{"ia_redactrice", "ia_critique", "ia_archiviste"}
	cas := []struct {
		ligne, id, etq string
	}{
		{"ia_archiviste : INTEGRE - conforme", "ia_archiviste", "INTEGRE"},
		{"ia_rédactrice : **REJETÉ** — hors sujet", "ia_redactrice", "REJETE"},
		{"ia_critique : RESERVE sans motif", "ia_critique", "RESERVE"},
	}
	for _, c := range cas {
		id, etq, _ := atelierParseEtiquette(c.ligne, cibles)
		if id != c.id || etq != c.etq {
			t.Fatalf("ligne %q -> id=%q etq=%q (attendu %q/%q)", c.ligne, id, etq, c.id, c.etq)
		}
	}
}
