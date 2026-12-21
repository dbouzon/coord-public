// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Recette M-COORD-TARIFS-01 (SPEC-TARIFS-01 v0.2, R2/R6) : serveurs
// factices loopback UNIQUEMENT, aucune clé, aucun appel réseau réel.
package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

const grilleFactice = `{"openai":{"models":{"gpt-x":{"cost":{"input":0.15,"output":0.6}}},"autre":{"cost":{"input":9,"output":9}}}}`

func f64(x float64) *float64 { return &x }

func configTarifs() config {
	return config{Tarifs: map[string]tarifCompteConf{
		"openai": {Modele: "gpt-x", Entree: f64(0.2), Sortie: f64(0.7)},
	}}
}

func servirTarifsTest(t *testing.T, g *gateway) reponseTarifsJSON {
	t.Helper()
	rec := httptest.NewRecorder()
	g.servirTarifs(rec, httptest.NewRequest(http.MethodGet, "/api/tarifs", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("statut %d attendu 200", rec.Code)
	}
	var rep reponseTarifsJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &rep); err != nil {
		t.Fatalf("réponse illisible : %v", err)
	}
	return rep
}

// T1 : état initial sans grille marché = indisponible ; maj null ;
// fiche compte seule servie, source "compte".
func TestTarifs01InitialIndisponible(t *testing.T) {
	urlAvant := urlGrilleMarche
	urlGrilleMarche = "http://127.0.0.1:1/inexistant"
	defer func() { urlGrilleMarche = urlAvant }()
	g := newGateway(configTarifs(), ".", t.TempDir())
	g.chargerMarche() // échec : cache vide
	rep := servirTarifsTest(t, g)
	if rep.EtatMarche != "indisponible" {
		t.Fatalf("etat_marche = %q attendu indisponible", rep.EtatMarche)
	}
	if rep.MajMarche != nil {
		t.Fatalf("maj_marche doit être null, reçu %v", *rep.MajMarche)
	}
	e := rep.Tarifs["openai"]
	if e.EntreeCompte == nil || *e.EntreeCompte != 0.2 {
		t.Fatalf("entree_compte attendu 0.2, reçu %+v", e.EntreeCompte)
	}
	if e.EntreeMarche != nil {
		t.Fatalf("entree_marche doit être null (source indisponible)")
	}
	if e.Source == nil || *e.Source != "compte" {
		t.Fatalf("source attendue compte, reçue %+v", e.Source)
	}
	if !e.Disponible {
		t.Fatalf("disponible attendu true (prix compte)")
	}
}

// T2 (R2, règle 2) : succès puis source coupée = cache CONSERVÉ,
// aucune erreur remontée, même contenu.
func TestTarifs02SourceCoupeeCacheConserved(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(grilleFactice))
	}))
	defer srv.Close()
	urlAvant := urlGrilleMarche
	urlGrilleMarche = srv.URL
	defer func() { urlGrilleMarche = urlAvant }()
	g := newGateway(configTarifs(), ".", t.TempDir())
	g.chargerMarche()
	rep := servirTarifsTest(t, g)
	if rep.EtatMarche != "ok" {
		t.Fatalf("etat_marche = %q attendu ok", rep.EtatMarche)
	}
	e := rep.Tarifs["openai"]
	if e.EntreeMarche == nil || *e.EntreeMarche != 0.15 {
		t.Fatalf("entree_marche attendu 0.15, reçu %+v", e.EntreeMarche)
	}
	if e.Source == nil || *e.Source != "mixte" {
		t.Fatalf("source attendue mixte, reçue %+v", e.Source)
	}
	// Source coupée : même réponse servie depuis le cache.
	urlGrilleMarche = "http://127.0.0.1:1/inexistant"
	g.chargerMarche()
	rep2 := servirTarifsTest(t, g)
	if rep2.EtatMarche != "ok" {
		t.Fatalf("etat_marche apres coupure = %q attendu ok", rep2.EtatMarche)
	}
	e2 := rep2.Tarifs["openai"]
	if e2.EntreeMarche == nil || *e2.EntreeMarche != 0.15 {
		t.Fatalf("cache non conservé : entree_marche %+v", e2.EntreeMarche)
	}
}

// T3 (R6, règle 4) : cache marché périmé (> 7 j) = prix marché
// retirés, prix compte conservés, etat "perime".
func TestTarifs03PeremptionMarche(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(grilleFactice))
	}))
	defer srv.Close()
	urlAvant := urlGrilleMarche
	urlGrilleMarche = srv.URL
	defer func() { urlGrilleMarche = urlAvant }()
	g := newGateway(configTarifs(), ".", t.TempDir())
	g.chargerMarche()
	g.muTarifs.Lock()
	g.majMarche = time.Now().Add(-8 * 24 * time.Hour)
	g.muTarifs.Unlock()
	rep := servirTarifsTest(t, g)
	if rep.EtatMarche != "perime" {
		t.Fatalf("etat_marche = %q attendu perime", rep.EtatMarche)
	}
	e := rep.Tarifs["openai"]
	if e.EntreeMarche != nil {
		t.Fatalf("entree_marche doit être null (périmé)")
	}
	if e.EntreeCompte == nil || *e.EntreeCompte != 0.2 {
		t.Fatalf("entree_compte doit être conservé, reçu %+v", e.EntreeCompte)
	}
	if e.Source == nil || *e.Source != "compte" {
		t.Fatalf("source attendue compte, reçue %+v", e.Source)
	}
}

// T4 (spec v0.2 majeur) : aucun tarif ni compte ni marché = entrée
// présente avec disponible false, prix null, source null.
func TestTarifs04AucunTarif(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(grilleFactice))
	}))
	defer srv.Close()
	urlAvant := urlGrilleMarche
	urlGrilleMarche = srv.URL
	defer func() { urlGrilleMarche = urlAvant }()
	cfg := config{Tarifs: map[string]tarifCompteConf{
		"openai": {Modele: "modeled-inconnu"},
	}}
	g := newGateway(cfg, ".", t.TempDir())
	g.chargerMarche()
	rep := servirTarifsTest(t, g)
	e, ok := rep.Tarifs["openai"]
	if !ok {
		t.Fatalf("entrée attendue même sans tarif (disponible:false explicite)")
	}
	if e.Disponible {
		t.Fatalf("disponible attendu false")
	}
	if e.Source != nil {
		t.Fatalf("source attendue null, reçue %+v", e.Source)
	}
	if e.EntreeMarche != nil || e.EntreeCompte != nil {
		t.Fatalf("prix attendus null")
	}
}

// T5 (R3) : relecture à chaud de la section tarifs de gateway.json
// (mtime), sans redémarrage.
func TestTarifs05RelectureChaud(t *testing.T) {
	dir := t.TempDir()
	fichier := dir + string(rune('/')) + "gateway.json"
	cfg := config{Tarifs: map[string]tarifCompteConf{
		"openai": {Modele: "gpt-x", Entree: f64(0.2), Sortie: f64(0.7)},
	}}
	g := newGateway(cfg, ".", dir)
	g.cheminConfig = fichier
	if err := ecrireFichierTest(fichier, `{"tarifs":{"openai":{"modele":"gpt-x","entree":0.4,"sortie":1.4}}}`); err != nil {
		t.Fatal(err)
	}
	rep := servirTarifsTest(t, g)
	e := rep.Tarifs["openai"]
	if e.EntreeCompte == nil || *e.EntreeCompte != 0.4 {
		t.Fatalf("relecture à chaud attendue : entree_compte 0.4, reçu %+v", e.EntreeCompte)
	}
}

func ecrireFichierTest(chemin, contenu string) error {
	return os.WriteFile(chemin, []byte(contenu), 0600)
}
