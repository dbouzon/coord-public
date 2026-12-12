package main

import (
	"strings"
	"testing"
)

// M-COORD-LOGOS-05 : chaque fiche porte une URL de logo SVG.
func TestCatalogueLogos(t *testing.T) {
	c := catalogueParDefaut()
	if len(c.Connecteurs) == 0 {
		t.Fatal("catalogue vide")
	}
	for _, f := range c.Connecteurs {
		if !strings.HasPrefix(f.Logo, "/assets/logo-") || !strings.HasSuffix(f.Logo, ".svg") {
			t.Fatalf("%s : logo invalide %q", f.Cle, f.Logo)
		}
		if f.Logo != logoFiche(f) {
			t.Fatalf("%s : logoFiche != Logo", f.Cle)
		}
	}
}
