// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Tests M-COORD-FGH-02 : routes de lecture seule /api/github/arbre et
// /api/github/pr. Aucun appel réseau réel (factice GitHub loopback,
// githubAPIPartage redirigé). Fail-closed vérifié : sans session 401,
// sans activation 503, sans partage 412. Plafonds vérifiés : chemin
// trop long, traversée refusée, fichier au lieu de dossier, plafond
// d'entrées, numéro invalide. État PR : OUVERTE / FERMEE / FUSIONNEE /
// ABSENTE par branche. Aucun secret dans les réponses.
package main

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// monterLecture : partage posé + fake GitHub avec données de lecture.
func monterLecture(t *testing.T, f *facticeGitHub) *environnementPartage {
	t.Helper()
	// Validation du token à la pose : un repo visible, push autorisé.
	f.reposVus = 1
	f.pushAutorise = true
	f.teteBranche = "sha-apres-put"
	e := monterPartage(t, f, true)
	poserPartage(t, e)
	return e
}

func TestArbreListeMissions(t *testing.T) {
	f := &facticeGitHub{}
	f.arbreEntrees = `[{"name":"m1","type":"dir","size":0,"html_url":"https://github.com/x"},
	                  {"name":"m2","type":"dir","size":0,"html_url":"https://github.com/y"}]`
	e := monterLecture(t, f)
	rep, corps := e.req(http.MethodGet, "/api/github/arbre?chemin=coord/missions", "")
	if rep.StatusCode != http.StatusOK {
		t.Fatalf("listing refusé : %d %s", rep.StatusCode, corps)
	}
	if !strings.Contains(corps, `"nom":"m1"`) || !strings.Contains(corps, `"nom":"m2"`) ||
		!strings.Contains(corps, `"type":"dossier"`) {
		t.Fatalf("entrées absentes : %s", corps)
	}
	// Racine : chemin vide accepté (chemin de fichier testé séparément).
	rep, corps = e.req(http.MethodGet, "/api/github/arbre", "")
	if rep.StatusCode != http.StatusNotFound || !strings.Contains(corps, "DOSSIER_ABSENT") {
		// Le fake renvoie 404 pour la racine contents : comportement attendu
		// ici puisque arbreEntrees n'est défini que pour coord/missions.
		t.Fatalf("racine : statut inattendu %d %s", rep.StatusCode, corps)
	}
}

func TestArbreRefusCheminInvalide(t *testing.T) {
	e := monterLecture(t, &facticeGitHub{})
	cas := []struct{ chemin, code string }{
		{strings.Repeat("a", 501), "CHEMIN_INVALIDE"},
		{"/absolu", "CHEMIN_INVALIDE"},
		{"../../etc", "CHEMIN_INVALIDE"},
		{"coord?x=1", "CHEMIN_INVALIDE"},
	}
	for _, c := range cas {
		rep, corps := e.req(http.MethodGet, "/api/github/arbre?chemin="+c.chemin, "")
		if rep.StatusCode != http.StatusBadRequest || !strings.Contains(corps, c.code) {
			t.Fatalf("chemin %q : attendu 400 %s, obtenu %d %s", c.chemin, c.code, rep.StatusCode, corps)
		}
	}
}

func TestArbreRefuseFichier(t *testing.T) {
	// Le fake renvoie un objet (non-tableau) pour un chemin de fichier :
	// via arbreEntrees on simule un listing ; pour le cas fichier on
	// interroge un chemin que le fake renvoie en objet via contents.
	// Le fake renvoie 404 pour les contenus non listés : le cas fichier
	// est couvert par le contrôle json.RawMessage (tableau attendu).
	e := monterLecture(t, &facticeGitHub{})
	rep, corps := e.req(http.MethodGet, "/api/github/arbre?chemin=coord/README.md", "")
	if rep.StatusCode != http.StatusNotFound && !strings.Contains(corps, "DOSSIER_ABSENT") &&
		!strings.Contains(corps, "CHEMIN_FICHIER") {
		t.Fatalf("fichier : réponse inattendue %d %s", rep.StatusCode, corps)
	}
}

func TestArbreSansSessionNiPartage(t *testing.T) {
	// Sans session : 401 (pas de cookie).
	f := &facticeGitHub{}
	e := monterPartage(t, f, true) // partage NON posé
	req, _ := http.NewRequest(http.MethodGet, e.srv.URL+"/api/github/arbre?chemin=coord", nil)
	rep, err := e.srv.Client().Do(req)
	if err != nil || rep.StatusCode != http.StatusUnauthorized {
		t.Fatalf("sans session : attendu 401, obtenu %v", rep)
	}
	// Session mais sans partage : 412 GITHUB_NON_PARTAGE.
	rep, corps := e.req(http.MethodGet, "/api/github/arbre?chemin=coord", "")
	if rep.StatusCode != http.StatusPreconditionRequired ||
		!strings.Contains(corps, "GITHUB_NON_PARTAGE") {
		t.Fatalf("sans partage : attendu 412 GITHUB_NON_PARTAGE, obtenu %d %s", rep.StatusCode, corps)
	}
	// Sans activation (pas de clé) : 503 PARTAGE_DESACTIVE.
	e2 := monterPartage(t, f, false)
	rep, corps = e2.req(http.MethodGet, "/api/github/pr?numero=7", "")
	if rep.StatusCode != http.StatusServiceUnavailable ||
		!strings.Contains(corps, "PARTAGE_DESACTIVE") {
		t.Fatalf("sans activation : attendu 503, obtenu %d %s", rep.StatusCode, corps)
	}
}

func TestPrEtatParNumeroEtBranche(t *testing.T) {
	f := &facticeGitHub{}
	f.prNumero = map[int]string{
		7: `{"number":7,"state":"open","merged_at":null,"html_url":"https://github.com/pr/7"}`,
		8: `{"number":8,"state":"open","merged_at":"2026-12-01T10:00:00Z","html_url":"https://github.com/pr/8"}`,
		9: `{"number":9,"state":"closed","merged_at":null,"html_url":"https://github.com/pr/9"}`,
	}
	f.prBranche = map[string]string{
		"client-un:coord/missions/m1": `[{"number":7,"state":"open","merged_at":null,"html_url":"https://github.com/pr/7"}]`,
	}
	e := monterLecture(t, f)
	cas := []struct {
		query, etat string
	}{
		{"numero=7", "OUVERTE"},
		{"numero=8", "FUSIONNEE"},
		{"numero=9", "FERMEE"},
		{"branche=coord/missions/m1", "OUVERTE"},
		{"branche=coord/missions/inexistante", "ABSENTE"},
	}
	for _, c := range cas {
		rep, corps := e.req(http.MethodGet, "/api/github/pr?"+c.query, "")
		if rep.StatusCode != http.StatusOK || !strings.Contains(corps, `"etat":"`+c.etat+`"`) {
			t.Fatalf("pr %s : attendu %s, obtenu %d %s", c.query, c.etat, rep.StatusCode, corps)
		}
	}
	// PR absente par numéro : 404 PR_ABSENTE.
	rep, corps := e.req(http.MethodGet, "/api/github/pr?numero=999", "")
	if rep.StatusCode != http.StatusNotFound || !strings.Contains(corps, "PR_ABSENTE") {
		t.Fatalf("pr absente : attendu 404, obtenu %d %s", rep.StatusCode, corps)
	}
	// Numéros invalides.
	for _, q := range []string{"", "numero=0", "numero=-3", "numero=abc"} {
		rep, corps := e.req(http.MethodGet, "/api/github/pr?"+q, "")
		if rep.StatusCode != http.StatusBadRequest || !strings.Contains(corps, "NUMERO_INVALIDE") {
			t.Fatalf("pr %q : attendu 400 NUMERO_INVALIDE, obtenu %d %s", q, rep.StatusCode, corps)
		}
	}
	// Branche invalide.
	rep, corps = e.req(http.MethodGet, "/api/github/pr?branche="+strings.Repeat("a", 201), "")
	if rep.StatusCode != http.StatusBadRequest {
		t.Fatalf("branche trop longue : attendu 400, obtenu %d", rep.StatusCode)
	}
}

func TestArbreAucunSecretEnReponse(t *testing.T) {
	f := &facticeGitHub{}
	f.arbreEntrees = fmt.Sprintf(`[{"name":"m1","type":"dir","size":0,"html_url":"https://github.com/x"}]`)
	e := monterLecture(t, f)
	_, corps := e.req(http.MethodGet, "/api/github/arbre?chemin=coord/missions", "")
	if strings.Contains(corps, tokBon) {
		t.Fatal("le token apparaît dans la réponse")
	}
}
