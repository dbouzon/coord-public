// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Tests M-COORD-I18N-01 : routes linguistiques serveur.
package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestAnalyserTableLangue : les 5 tables réelles front/js/langues
// doivent se parser (commentaires retirés, virgules finales tolérées)
// et contenir les clés marketing utilisées par les pages traduites.
func TestAnalyserTableLangue(t *testing.T) {
	dir := frontDirTest(t)
	for _, l := range languesSEO {
		table, err := analyserTableLangue(filepath.Join(dir, "js", "langues", l+".js"))
		if err != nil {
			t.Fatalf("table %s illisible : %v", l, err)
		}
		for _, cle := range []string{"connexion.guide.intro", "presentation.h1",
			"presentation.bloc1.titre", "presentation.cycle1", "apropos.titre",
			"tarifs.titre", "tarifs.indicatif", "tarifs.maj"} {
			if table[cle] == "" {
				t.Fatalf("table %s : clé %s absente ou vide", l, cle)
			}
		}
	}
}

// TestRetirerCommentairesJS : les commentaires sont retirés hors
// chaînes, les échappements respectés.
func TestRetirerCommentairesJS(t *testing.T) {
	src := "/* bloc */ { \"a//b\" : \"c/*d*/\" , } // fin"
	got := retirerCommentairesJS(src)
	want := " { \"a//b\" : \"c/*d*/\" , } "
	if strings.TrimSpace(got) != strings.TrimSpace(want) {
		t.Fatalf("retirerCommentairesJS : obtenu %q, attendu %q", got, want)
	}
}

// TestAnalyserCheminLangue : table de cas du routeur.
func TestAnalyserCheminLangue(t *testing.T) {
	cas := []struct {
		chemin       string
		langue, page string
		ok           bool
	}{
		{"/en", "en", "", true},
		{"/en/", "en", "/", false}, // slash géré par la 301 avant
		{"/en/presentation", "en", "/presentation", true},
		{"/zh/tarifs", "zh", "/tarifs", true},
		{"/fr", "fr", "", true},
		{"/fr/apropos", "fr", "/apropos", true},
		{"/en/creation", "", "", false}, // page hors périmètre SEO
		{"/xx", "", "", false},          // langue inconnue
		{"/engineering", "", "", false}, // préfixe non langue
	}
	for _, c := range cas {
		langue, page, ok := analyserCheminLangue(c.chemin)
		if ok != c.ok || (ok && (langue != c.langue || page != c.page)) {
			t.Fatalf("%s : obtenu (%q,%q,%v), attendu (%q,%q,%v)",
				c.chemin, langue, page, ok, c.langue, c.page, c.ok)
		}
	}
}

// TestRoutesLangueRedirections : 301 unique vers l'URL sans slash
// final, /fr vers l'URL nue française.
func TestRoutesLangueRedirections(t *testing.T) {
	rechargerLanguesSEO()
	g := &gateway{frontDir: frontDirTest(t)}
	cas := map[string]string{
		"/en/":              "/en",
		"/en/presentation/": "/en/presentation",
		"/fr":               "/",
		"/fr/presentation":  "/presentation",
		"/fr/tarifs":        "/tarifs",
	}
	for chemin, cible := range cas {
		req := httptest.NewRequest("GET", chemin, nil)
		rec := httptest.NewRecorder()
		g.servirFront(rec, req)
		if rec.Code != http.StatusMovedPermanently {
			t.Fatalf("%s : 301 attendue, reçu %d", chemin, rec.Code)
		}
		if rec.Header().Get("Location") != cible {
			t.Fatalf("%s : Location %q, attendu %q", chemin, rec.Header().Get("Location"), cible)
		}
	}
	// Hors périmètre : 404 explicite, pas de coquille SPA.
	req := httptest.NewRequest("GET", "/en/creation", nil)
	rec := httptest.NewRecorder()
	g.servirFront(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("/en/creation : 404 attendu, reçu %d", rec.Code)
	}
}

// TestPagesLanguesServies : les 20 pages non françaises répondent
// 200 avec canonical auto-référent, hreflang head + en-tête Link,
// cache explicite, jamais de Vary: Accept-Language.
func TestPagesLanguesServies(t *testing.T) {
	rechargerLanguesSEO()
	g := &gateway{frontDir: frontDirTest(t)}
	pages := []string{"", "/presentation", "/engine", "/tarifs", "/apropos"}
	for _, l := range []string{"en", "de", "es", "zh"} {
		for _, page := range pages {
			chemin := "/" + l + page
			req := httptest.NewRequest("GET", chemin, nil)
			rec := httptest.NewRecorder()
			g.servirFront(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s : 200 attendu, reçu %d", chemin, rec.Code)
			}
			corps := rec.Body.String()
			canonique := `<link rel="canonical" href="https://coord.anhydra.fr` + chemin + `">`
			if !strings.Contains(corps, canonique) {
				t.Fatalf("%s : canonical auto-référent absent (%s)", chemin, canonique)
			}
			for _, a := range alternatesLangue(page) {
				balise := `hreflang="` + a.hreflang + `" href="` + a.href + `">`
				if !strings.Contains(corps, balise) {
					t.Fatalf("%s : alternate head %s absent", chemin, balise)
				}
			}
			lien := rec.Header().Get("Link")
			if !strings.Contains(lien, `hreflang="x-default"`) {
				t.Fatalf("%s : en-tête Link sans x-default : %s", chemin, lien)
			}
			attendu := "public, max-age=86400"
			if page == "/tarifs" {
				attendu = "public, max-age=3600"
			}
			if cc := rec.Header().Get("Cache-Control"); cc != attendu {
				t.Fatalf("%s : Cache-Control %q, attendu %q", chemin, cc, attendu)
			}
			if rec.Header().Get("Vary") == "Accept-Language" {
				t.Fatalf("%s : Vary: Accept-Language ne doit jamais être servi", chemin)
			}
			if !strings.Contains(corps, `class="langues-seo"`) {
				t.Fatalf("%s : liens de langues crawlables absents", chemin)
			}
		}
	}
}

// TestPageTarifsLangueContenu : la grille est calculée comme
// pageTarifs (mêmes replis) avec les libellés traduits.
func TestPageTarifsLangueContenu(t *testing.T) {
	rechargerLanguesSEO()
	g := &gateway{frontDir: frontDirTest(t)}
	g.tarifsCompte = map[string]tarifCompteConf{
		"groq": {Modele: "llama-3.1-8b-instant"},
	}
	g.grilleMarche = map[string]map[string][2]float64{
		"groq": {"llama-3.1-8b-instant": {0.05, 0.08}},
	}
	// majMarche = maintenant : la grille reste fraiche (peremption a 7 j)
	// quel que soit le jour d'execution du test. Le comportement de
	// peremption en production (tarifs.go / i18n.go) est inchange.
	maj := time.Now().UTC().Add(-time.Minute)
	g.majMarche = maj
	p := g.pageTarifsLangue("en")
	if p.titre == "" || !strings.Contains(p.titre, "COORD by COORD") {
		t.Fatalf("titre traduit absent : %q", p.titre)
	}
	if !strings.Contains(p.contenu, "groq") {
		t.Fatalf("connecteur groq absent du rendu")
	}
	if !strings.Contains(p.contenu, "0.05") || !strings.Contains(p.contenu, "0.08") {
		t.Fatalf("prix de la grille absents du rendu")
	}
	if !strings.Contains(p.contenu, maj.Format(time.RFC3339)) {
		t.Fatalf("date de mise à jour RFC 3339 absente")
	}
	if strings.Contains(p.contenu, "{date}") {
		t.Fatalf("jeton {date} non substitué")
	}
}

// TestCoherenceSitemapLangues : le sitemap statique couvre les 25
// URL et porte exactement les mêmes alternates que le serveur.
func TestCoherenceSitemapLangues(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(frontDirTest(t), "sitemap.xml"))
	if err != nil {
		t.Fatalf("sitemap illisible : %v", err)
	}
	s := string(raw)
	pages := []string{"", "/presentation", "/engine", "/tarifs", "/apropos"}
	for _, page := range pages {
		for _, l := range languesSEO {
			if !strings.Contains(s, `<loc>`+urlLanguePage(l, page)+`</loc>`) {
				t.Fatalf("sitemap : loc %s absent", urlLanguePage(l, page))
			}
		}
		for _, a := range alternatesLangue(page) {
			for _, l := range languesSEO {
				bloc := urlLanguePage(l, page)
				i := strings.Index(s, `<loc>`+bloc+`</loc>`)
				fin := strings.Index(s[i:], `</url>`)
				if !strings.Contains(s[i:i+fin], a.hreflang) {
					t.Fatalf("sitemap : alternate %s absent du bloc %s", a.hreflang, bloc)
				}
			}
		}
	}
	if strings.Count(s, "<loc>") != 25 {
		t.Fatalf("sitemap : %d loc, 25 attendus", strings.Count(s, "<loc>"))
	}
}
