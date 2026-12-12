package main

// M-COORD-LANG-IMPL-01 v4.4.3 : regression - un id accentue dans la
// reponse ne doit plus faire perdre l'etiquette (decalage d'octets de
// l'ancien index sans accent).

import "testing"

func TestParseIdAccentueV443(t *testing.T) {
	cibles := []string{"ia_redactrice", "ia_critique", "ia_archiviste"}
	cas := []struct {
		ligne   string
		id, etq string
	}{
		{"ia_rédactrice : INTÉGRÉ - çà et là : raison", "ia_redactrice", "INTEGRE"},
		{"**ia_rédactrice** : INTEGRE - **valide**", "ia_redactrice", "INTEGRE"},
		{"ia_redactrice : INTEGRE - avance la structure", "ia_redactrice", "INTEGRE"},
		{"ia_rédactrice : REJETÉ — hors sujet", "ia_redactrice", "REJETE"},
		{"Éclair préalable : ia_critique : RÉSERVÉ - point", "ia_critique", "RESERVE"},
	}
	for _, c := range cas {
		id, etq, motif := atelierParseEtiquette(c.ligne, cibles)
		if id != c.id || etq != c.etq {
			t.Fatalf("ligne %q -> id=%q etq=%q motif=%q (attendu id=%q etq=%q)", c.ligne, id, etq, motif, c.id, c.etq)
		}
	}
}

func TestIndexSansAccentBornes(t *testing.T) {
	if d, f := atelierIndexSansAccent("ia_rédactrice : INTEGRE", "ia_redactrice"); d != 0 || f != 15 {
		t.Fatalf("index accentue : debut=%d fin=%d (fin = premier octet substantiel suivant, espace absorbe)", d, f)
	}
	if d, f := atelierIndexSansAccent("préfixe ia_redactrice : ok", "ia_redactrice"); d != 9 || f != 23 {
		t.Fatalf("index apres accents : debut=%d fin=%d", d, f)
	}
	if d, f := atelierIndexSansAccent("rien ici", "ia_redactrice"); d != -1 || f != -1 {
		t.Fatalf("absence attendue : %d", d)
	}
	if d, f := atelierIndexSansAccent("ligne", ""); d != -1 || f != -1 {
		t.Fatalf("motif vide : %d", d)
	}
	// occurrence terminale : fin calculee jusqu au bout de ligne
	if d, f := atelierIndexSansAccent("préambule : ia_critique", "ia_critique"); d != 13 || f != 24 {
		t.Fatalf("occurrence terminale : debut=%d fin=%d", d, f)
	}
}
