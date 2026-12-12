package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// M-COORD-SEO-02 : routes SPA connues et page rendue pour TOUS les
// visiteurs (crawlers, agents d'IA LLM, navigateurs) — plus aucune
// détection d'User-Agent.

func frontDirTest(t *testing.T) string {
	t.Helper()
	_, fichier, _, _ := runtime.Caller(0)
	dir := filepath.Join(filepath.Dir(fichier), "..", "..", "..", "front")
	if _, err := os.Stat(filepath.Join(dir, "index.html")); err != nil {
		t.Skip("index.html absent du bac à sable de test Go")
	}
	return dir
}

func TestEstRouteSPA(t *testing.T) {
	for _, c := range []string{"/", "/accueil", "/presentation", "/apropos", "/engine", "/creation", "/console", "/mission/xyz"} {
		if !estRouteSPA(c) {
			t.Fatalf("%s devrait être une route SPA", c)
		}
	}
	for _, c := range []string{"/style.css", "/assets/style.css", "/js/app.js", "/robots.txt", "/sitemap.xml", "/api/console/etat"} {
		if estRouteSPA(c) {
			t.Fatalf("%s ne devrait pas être une route SPA", c)
		}
	}
}

// TestServirPageRendue : toute route SPA, quel que soit le
// User-Agent, doit renvoyer la coquille AVEC le contenu réel
// injecté, le titre et la description de la route.
func TestServirPageRendue(t *testing.T) {
	g := &gateway{frontDir: frontDirTest(t)}

	req := httptest.NewRequest("GET", "/engine", nil)
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) Chrome/120.0")
	rec := httptest.NewRecorder()
	g.servirFront(rec, req)
	corps := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("statut %d attendu 200", rec.Code)
	}
	for _, attendu := range []string{
		"<title>Engine — supervision des connecteurs IA | COORD by COORD</title>",
		"Supervision des connecteurs IA",
		"Total connecteurs : 25",
		"contenu-statique",
		"COORD by COORD", // coquille (chrome, scripts, i18n)
	} {
		if !strings.Contains(corps, attendu) {
			t.Fatalf("la page rendue /engine doit contenir : %q", attendu)
		}
	}
	if !strings.Contains(corps, `<link rel="canonical" href="https://coord.anhydra.fr/engine">`) {
		t.Fatal("la page rendue doit porter son canonical")
	}
	// M-COORD-SEO-03 : la coquille embarque coord-seo.js (maintien
	// client des balises en navigation interne SPA).
	if !strings.Contains(corps, "/assets/coord-seo.js?v=") {
		t.Fatal("la page rendue doit embarquer coord-seo.js (M-COORD-SEO-03)")
	}
	if strings.Contains(corps, "cleMoteurNonRenseignee") {
		t.Fatal("aucune clé ne doit apparaître dans le HTML rendu")
	}

	// Même page SANS JavaScript exécuté (lecteur type ChatGPT) : le
	// contenu injecté suffit, et le placeholder de chargement a
	// disparu (l'attribut data-i18n, pas le mot isolé qui figure
	// aussi dans un commentaire d'incident du index.html).
	req2 := httptest.NewRequest("GET", "/presentation", nil)
	rec2 := httptest.NewRecorder()
	g.servirFront(rec2, req2)
	corps2 := rec2.Body.String()
	if !strings.Contains(corps2, "binôme d'intelligences artificielles") ||
		strings.Contains(corps2, `data-i18n="app.chargement"`) {
		t.Fatal("la page rendue /presentation doit contenir le texte réel, plus le placeholder de chargement")
	}
}

// TestServirFrontStatiques : les fichiers hors routes SPA restent
// servis par le FileServer inchangé (assets, robots, sitemap).
func TestServirFrontStatiques(t *testing.T) {
	g := &gateway{frontDir: frontDirTest(t)}
	req := httptest.NewRequest("GET", "/robots.txt", nil)
	rec := httptest.NewRecorder()
	g.servirFront(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Sitemap:") {
		t.Fatalf("robots.txt doit rester servi tel quel (statut %d)", rec.Code)
	}
}

// TestPageTarifs (M-COORD-TARIFS-02) : la route /tarifs est rendue
// côté serveur (titre, table, tri moins cher -> plus cher).
func TestPageTarifs(t *testing.T) {
	g := &gateway{}
	compte := map[string]tarifCompteConf{}
	ch := func(v float64) *float64 { return &v }
	compte["groq"] = tarifCompteConf{Modele: "llama-3.1-8b-instant"}
	compte["openai"] = tarifCompteConf{Modele: "gpt-5", Entree: ch(2), Sortie: ch(12)}
	compte["meta"] = tarifCompteConf{Modele: "inconnu"}
	g.tarifsCompte = compte
	g.grilleMarche = map[string]map[string][2]float64{
		"groq":   {"llama-3.1-8b-instant": {0.05, 0.08}},
		"openai": {"gpt-5": {1.25, 10}},
	}
	g.majMarche = time.Now()
	p := g.pageTarifs()
	if p.titre != "Prix des tokens multi-LLM — COORD by COORD" {
		t.Fatalf("titre inattendu : %s", p.titre)
	}
	iGroq := strings.Index(p.contenu, "groq")
	iOpenai := strings.Index(p.contenu, "openai")
	iMeta := strings.Index(p.contenu, "meta")
	if iGroq == -1 || iOpenai == -1 || iMeta == -1 {
		t.Fatal("connecteur absent du rendu")
	}
	if !(iGroq < iOpenai && iOpenai < iMeta) {
		t.Fatal("tri moins cher au plus cher non respecte (groq < openai < meta)")
	}
	if !strings.Contains(p.contenu, "indisponible") {
		t.Fatal("ligne indisponible absente")
	}
	if !strings.Contains(p.contenu, ">2<") || !strings.Contains(p.contenu, ">12<") {
		t.Fatal("prix compte prioritaire absent")
	}
}

// TestMissionInvisibleRedirigeIndex (M-COORD-MISSION-INDEX-01) : une
// URL /mission/<id> invisible (session absente ou invalide, compte
// inconnu, identifiant vide) redirige vers l index au lieu de servir
// la coquille generique.
func TestMissionInvisibleRedirigeIndex(t *testing.T) {
	g := &gateway{frontDir: frontDirTest(t), cfg: config{SecretSession: "secret-de-test-0123456789"}}
	for _, chemin := range []string{"/mission/hyuib", "/mission/", "/mission/xyz"} {
		req := httptest.NewRequest("GET", chemin, nil)
		rec := httptest.NewRecorder()
		g.servirFront(rec, req)
		if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/" {
			t.Fatalf("%s : 302 vers / attendu, reçu %d %q", chemin, rec.Code, rec.Header().Get("Location"))
		}
	}
	// Session valide mais compte inconnu : invisible aussi.
	req := httptest.NewRequest("GET", "/mission/xyz", nil)
	req.AddCookie(&http.Cookie{Name: cookieSession, Value: signerSession("secret-de-test-0123456789", "personne", "", strconv.FormatInt(time.Now().Unix(), 10))})
	rec := httptest.NewRecorder()
	g.servirFront(rec, req)
	if rec.Code != http.StatusFound {
		t.Fatalf("compte inconnu : 302 attendu, reçu %d", rec.Code)
	}
}

// TestMissionVisibleServie (M-COORD-MISSION-INDEX-01) : le
// proprietaire authentifie d une mission existante continue de
// recevoir la page (deep-link de la SPA apres creation).
func TestMissionVisibleServie(t *testing.T) {
	cfg := configMoteursTest(compteConf{Nom: "alice", Demo: true, DossierDrive: t.TempDir()}, "", 50)
	g, srvGW := gatewayTest(t, cfg)
	g.frontDir = frontDirTest(t)
	c := connecter(t, srvGW, "alice")
	c.req(t, "POST", "/api/projets",
		map[string]any{"id": "vraie", "intention": "test seo", "niveau": "essentiel"})
	s, _, corps := c.req(t, "GET", "/mission/vraie", nil)
	if s != http.StatusOK || !strings.Contains(corps, "COORD by COORD") {
		t.Fatalf("mission visible : 200 attendu, reçu %d", s)
	}
	// Une autre mission du meme compte, inexistante : le client HTTP
	// suit la 302 vers / et recoit l index du site (200).
	s2, _, _ := c.req(t, "GET", "/mission/fantome", nil)
	if s2 != http.StatusOK {
		t.Fatalf("suivi de redirection : 200 attendu après 302, reçu %d", s2)
	}
}

// TestServirPageSEO04 : pages FR servies avec og:image reel, hreflang,
// JSON-LD, twitter:card, et la description de LA page (pas la
// description generique de la coquille - regression M-COORD-SEO-04).
func TestServirPageSEO04(t *testing.T) {
	g := &gateway{frontDir: frontDirTest(t)}
	req := httptest.NewRequest("GET", "/presentation", nil)
	rec := httptest.NewRecorder()
	g.servirFront(rec, req)
	corps := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("statut %d attendu 200", rec.Code)
	}
	p := g.pagePourChemin("/presentation")
	for _, attendu := range []string{
		`<meta property="og:image" content="https://coord.anhydra.fr/assets/og-image.jpg">`,
		`<meta name="twitter:card" content="summary_large_image">`,
		`hreflang="en"`,
		`application/ld+json`,
		`<link rel="icon" type="image/svg+xml" href="/assets/favicons/favicon.svg">`,
	} {
		if !strings.Contains(corps, attendu) {
			t.Fatalf("/presentation doit contenir : %q", attendu)
		}
	}
	if !strings.Contains(corps, p.description) {
		t.Fatal("la meta description servie doit etre celle de la page, pas la coquille")
	}
	const generique = "Un binôme d'IA, une exécutante et une réviseuse"
	if p.description != "" && strings.Contains(p.description, generique) == false {
		// la description de la page ne doit pas etre la description generique
		if strings.Count(corps, generique) > 1 {
			t.Fatal("la description generique ne doit plus apparaitre en double")
		}
	}
}

// TestPageLangueHTMLEng : les pages /xx servent <html lang="xx">,
// l og:image reel et le JSON-LD (M-COORD-SEO-04).
func TestPageLangueHTMLEng(t *testing.T) {
	rechargerLanguesSEO()
	g := &gateway{frontDir: frontDirTest(t)}
	req := httptest.NewRequest("GET", "/en/presentation", nil)
	rec := httptest.NewRecorder()
	g.servirFront(rec, req)
	corps := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("statut %d attendu 200", rec.Code)
	}
	if !strings.Contains(corps, `<html lang="en">`) {
		t.Fatal("/en doit servir <html lang=en>, pas le fr de la coquille")
	}
	for _, attendu := range []string{
		`<meta property="og:image" content="` + baseSiteSEO + `/assets/og-image.jpg">`,
		`<meta property="og:image:width" content="1080">`,
		`application/ld+json`,
	} {
		if !strings.Contains(corps, attendu) {
			t.Fatalf("/en/presentation doit contenir : %q", attendu)
		}
	}
}

// TestRemplacerMetaDescription : la PREMIERE meta description est
// remplacee quelle que soit sa valeur (ancre perimee corrigee).
func TestRemplacerMetaDescription(t *testing.T) {
	index := `<head><meta name="description" content="ancienne valeur"></head>`
	sorte := remplacerMetaDescription(index, "nouvelle description")
	attendu := `<head><meta name="description" content="nouvelle description"></head>`
	if sorte != attendu {
		t.Fatalf("attendu %q obtenu %q", attendu, sorte)
	}
	sorte = remplacerMetaDescription(`<head>pas de meta</head>`, "x")
	if sorte != `<head>pas de meta</head>` {
		t.Fatal("sans meta description, l index doit etre inchange")
	}
}
