package main

// M-COORD-BAR-SRC-01 : recettes 0 € des sources URL du bar.
// Aucun réseau : le téléchargement réel est injecté/moqué, les
// garde-fous (SSRF, validation, extraction) sont testés en pur.

import (
	"net"
	"strings"
	"testing"
)

func TestBarValiderSources(t *testing.T) {
	// OK : deux lignes dont une vide ignorée.
	s, err := barValiderSources([]string{"https://exemple.org/a", "  ", "http://exemple.org/b"})
	if err != "" || len(s) != 2 || s[0] != "https://exemple.org/a" {
		t.Fatalf("validation attendue 2 sources propres, reçu %v (%q)", s, err)
	}
	// Schéma interdit.
	if _, e := barValiderSources([]string{"ftp://exemple.org"}); e == "" {
		t.Fatal("ftp doit être refusé")
	}
	// Espace dans l'URL.
	if _, e := barValiderSources([]string{"https://exemple.org/a b"}); e == "" {
		t.Fatal("URL avec espace doit être refusée")
	}
	// Plus de 3 sources.
	if _, e := barValiderSources([]string{"https://a.org", "https://b.org", "https://c.org", "https://d.org"}); e == "" {
		t.Fatal("plus de 3 sources doit être refusé")
	}
}

func TestBarAdresseInterdite(t *testing.T) {
	for _, c := range []string{"127.0.0.1", "::1", "10.0.0.1", "192.168.1.1",
		"172.16.0.1", "169.254.1.1", "224.0.0.1", "0.0.0.0"} {
		if ip := net.ParseIP(c); !barAdresseInterdite(ip) {
			t.Fatalf("%s doit être interdit (SSRF fail-closed)", c)
		}
	}
	if ip := net.ParseIP("93.184.216.34"); barAdresseInterdite(ip) {
		t.Fatal("une adresse publique doit être autorisée")
	}
}

func TestBarHTMLVersTexte(t *testing.T) {
	corps := "<html><head><title>Mon &amp; titre</title>" +
		"<script>alert('ignore-moi')</script><style>.a{}</style></head>" +
		"<body><h1>Bonjour</h1><p>le monde &eacute;largi.</p></body></html>"
	var titre string
	texte := barHTMLVersTexte(corps, &titre)
	if titre != "Mon & titre" {
		t.Fatalf("titre attendu, reçu %q", titre)
	}
	if strings.Contains(texte, "alert") || strings.Contains(texte, "<") {
		t.Fatalf("le script et les balises doivent disparaître, reçu %q", texte)
	}
	if !strings.Contains(texte, "Bonjour") || !strings.Contains(texte, "le monde élargi.") {
		t.Fatalf("texte utile perdu : %q", texte)
	}
}

func TestBarContexteSources(t *testing.T) {
	p := &projetDemo{Bar: &barEtatDemo{
		Theme:        "Le web mérite-t-il un débat ?",
		Participants: []string{"mistral", "openai", "gemini"},
		Plafond:      10,
		Sources: []barSource{
			{URL: "https://exemple.org/article", Statut: "OK", Extrait: "Contenu de la source à débattre."},
			{URL: "https://exemple.org/ko", Statut: "ERREUR", Erreur: "HTTP_404"},
		},
	}}
	ctx := barContexte(p, "CONSIGNE")
	if !strings.Contains(ctx, "Sources soumises au débat par le pilote") ||
		!strings.Contains(ctx, "Contenu de la source à débattre.") ||
		!strings.Contains(ctx, "HTTP_404") {
		t.Fatalf("contexte incomplet : %q", ctx)
	}
}

func TestBarSourcesPlafonnees(t *testing.T) {
	// Le budget de contexte des sources est borné, même avec un
	// extrait énorme.
	long := strings.Repeat("a", 20000)
	p := &projetDemo{Bar: &barEtatDemo{
		Theme:        "t",
		Participants: []string{"a", "b", "c"},
		Sources:      []barSource{{URL: "https://x.org", Statut: "OK", Extrait: long}},
	}}
	ctx := barContexte(p, "CONSIGNE")
	if n := strings.Count(ctx, "a"); n > barSourcesContexteMax+100 {
		t.Fatalf("extrait non plafonné : %d caractères", n)
	}
}
