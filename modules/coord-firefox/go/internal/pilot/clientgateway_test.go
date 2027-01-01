// Copyright © 2026 Denis Bouzon — ORCID https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package pilot_test

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"coordengine/internal/missions"
	"coordengine/internal/pilot"
)

// get : requête GET simple sur la passerelle client.
func get(t *testing.T, url string) (*http.Response, map[string]any) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatalf("GET %s : %v", url, err)
	}
	defer resp.Body.Close()
	var corps map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&corps); err != nil {
		t.Fatalf("GET %s : corps illisible : %v", url, err)
	}
	return resp, corps
}

// codeErreurClient extrait error.code d'une réponse de la passerelle.
func codeErreurClient(t *testing.T, corps map[string]any) string {
	t.Helper()
	e, ok := corps["error"].(map[string]any)
	if !ok {
		t.Fatalf("enveloppe d'erreur absente : %v", corps)
	}
	code, _ := e["code"].(string)
	return code
}

// TestPasserelleClientDecouverteEtStatut : coord.json conforme au contrat
// figé A0.1, status avec rôle imposé, Cache-Control: no-store partout.
func TestPasserelleClientDecouverteEtStatut(t *testing.T) {
	env := nouvelEnvLecture(t)
	env.creer()

	resp, corps := get(t, env.srv.URL+"/.well-known/coord.json")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("coord.json : code %d", resp.StatusCode)
	}
	if corps["contract_version"] != "1" || corps["api_base"] != "/api/client/v1" {
		t.Fatalf("coord.json non conforme : %v", corps)
	}
	if resp.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("Cache-Control absent sur coord.json")
	}

	resp, corps = get(t, env.srv.URL+"/api/client/v1/status")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status : code %d", resp.StatusCode)
	}
	if corps["role"] != "lecteur-client" || corps["contract_version"] != "1" {
		t.Fatalf("status non conforme : %v", corps)
	}
	if resp.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("Cache-Control absent sur status")
	}
}

// TestPasserelleClientMissionsEtBudget : missions, détail (preuves type
// uniquement, jamais detail), budget global (option 1) et par mission.
func TestPasserelleClientMissionsEtBudget(t *testing.T) {
	env := nouvelEnvLecture(t)
	env.creer()

	_, corps := get(t, env.srv.URL+"/api/client/v1/missions")
	items, _ := corps["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("missions : %d éléments, attendu 1", len(items))
	}
	premier := items[0].(map[string]any)
	if premier["mission_id"] != "jl-1" {
		t.Fatalf("mission_id inattendu : %v", premier)
	}

	_, corps = get(t, env.srv.URL+"/api/client/v1/missions/jl-1")
	if corps["role"] != "lecteur-client" {
		t.Fatalf("rôle non imposé : %v", corps)
	}
	preuves, _ := corps["preuves"].([]any)
	if len(preuves) == 0 {
		t.Fatalf("aucune preuve exposée : %v", corps)
	}
	for _, p := range preuves {
		m := p.(map[string]any)
		if _, presente := m["detail"]; presente {
			t.Fatalf("champ detail exposé dans les preuves (invariant 9) : %v", m)
		}
		if _, presente := m["type"]; !presente {
			t.Fatalf("preuve sans type : %v", m)
		}
	}

	_, corps = get(t, env.srv.URL+"/api/client/v1/budget")
	if corps["scope"] != "global" || corps["mission_id"] != nil {
		t.Fatalf("budget global non conforme (annexe E, option 1) : %v", corps)
	}
	if corps["vault_source"] == nil {
		t.Fatalf("vault_source absent : %v", corps)
	}

	_, corps = get(t, env.srv.URL+"/api/client/v1/missions/jl-1/budget")
	if corps["scope"] != "mission" || corps["mission_id"] != "jl-1" {
		t.Fatalf("budget mission non conforme : %v", corps)
	}
}

// TestPasserelleClientIsolation (revue #228) : sans le marqueur opt-in
// acces-client.opt-in à la racine du référentiel, la passerelle refuse
// TOUTES ses routes (503 PASSERELLE_NON_AUTORISEE, fail closed) : une
// instance pointée sur des missions réelles n'expose jamais celles-ci.
// Marqueur posé : la passerelle répond, mode local.
func TestPasserelleClientIsolation(t *testing.T) {
	env := nouvelEnvLecture(t)

	for _, route := range []string{
		"/.well-known/coord.json", "/api/client/v1/status", "/api/client/v1/missions",
		"/api/client/v1/budget", "/api/client/v1/budget/flux",
	} {
		resp, corps := get(t, env.srv.URL+route)
		if resp.StatusCode != http.StatusServiceUnavailable {
			t.Fatalf("sans marqueur %s : code %d, attendu 503 (isolation)", route, resp.StatusCode)
		}
		if codeErreurClient(t, corps) != "PASSERELLE_NON_AUTORISEE" {
			t.Fatalf("sans marqueur %s : %v", route, corps)
		}
	}

	if err := os.WriteFile(filepath.Join(env.racine, "acces-client.opt-in"), []byte("{\"missions\":[\"jl-1\"]}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	resp, corps := get(t, env.srv.URL+"/api/client/v1/status")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("avec marqueur : code %d, attendu 200", resp.StatusCode)
	}
	if corps["mode"] != "local" {
		t.Fatalf("mode attendu \"local\" : %v", corps)
	}
}

// creerMissionClient crée une mission supplémentaire via l'API console.
func creerMissionClient(env *envLecture, t *testing.T, issue string) {
	t.Helper()
	corps, _ := json.Marshal(map[string]any{
		"issue":       issue,
		"adaptateurs": []string{"mistral-simule"},
		"roles": map[string][]string{
			"EXECUTANT":      {"executer"},
			"RECEPTIONNAIRE": {"recevoir"},
			"PILOTE":         {"cloturer"},
		},
		"executant_id": "exec-sim", "recepteur_id": "recep-sim",
		"plafonds": map[string]any{"appels": map[string]int{"mistral-simule": 2}},
	})
	req, err := http.NewRequest(http.MethodPost, env.srv.URL+"/api/mission", strings.NewReader(string(corps)))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Coord-Pilot-Token", tokenTest)
	resp, err := env.srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("création %s : code %d", issue, resp.StatusCode)
	}
}

// ecrireJournalClient ajoute une entrée de journal budgétaire à une mission.
func ecrireJournalClient(t *testing.T, racine, issue, typ string) {
	t.Helper()
	f, err := os.OpenFile(missions.JournalPath(racine, issue), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString("{\"type\":\"" + typ + "\"}\n"); err != nil {
		t.Fatal(err)
	}
}

// TestPasserelleClientIsolationListeExplicite (revue #228, 2e tour) : le
// marqueur ouvre EXPLICITEMENT les missions listées, jamais le
// référentiel entier. Une mission non listée est invisible : absente de
// la liste, 404 en détail/budget/flux, exclue des totaux du budget
// global. Un marqueur illisible ferme tout (fail-closed).
func TestPasserelleClientIsolationListeExplicite(t *testing.T) {
	env := nouvelEnvLecture(t)
	env.creer()                        // jl-1 seule autorisée par le marqueur du harnais
	creerMissionClient(env, t, "jl-2") // non listée : doit rester invisible
	ecrireJournalClient(t, env.racine, "jl-2", "APPEL_RESERVE")

	_, corps := get(t, env.srv.URL+"/api/client/v1/missions")
	for _, it := range corps["items"].([]any) {
		if it.(map[string]any)["mission_id"] == "jl-2" {
			t.Fatal("mission non autorisée présente dans la liste")
		}
	}
	for _, route := range []string{
		"/api/client/v1/missions/jl-2", "/api/client/v1/missions/jl-2/budget",
		"/api/client/v1/missions/jl-2/budget/flux",
	} {
		_, corps := get(t, env.srv.URL+route)
		if codeErreurClient(t, corps) != "NON_TROUVE" {
			t.Fatalf("mission non autorisée %s : %v", route, corps)
		}
	}

	_, corps = get(t, env.srv.URL+"/api/client/v1/budget")
	for _, m := range corps["missions"].([]any) {
		if m.(map[string]any)["issue"] == "jl-2" {
			t.Fatal("mission non autorisée présente dans le budget global")
		}
	}
	_, corps = get(t, env.srv.URL+"/api/client/v1/budget/flux")
	for _, e := range corps["events"].([]any) {
		if e.(map[string]any)["mission_id"] == "jl-2" {
			t.Fatal("mission non autorisée présente dans le flux global")
		}
	}

	// Marqueur illisible : tout est fermé (fail-closed).
	if err := os.WriteFile(filepath.Join(env.racine, "acces-client.opt-in"), []byte("{invalide"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, corps = get(t, env.srv.URL+"/api/client/v1/status")
	if codeErreurClient(t, corps) != "PASSERELLE_NON_AUTORISEE" {
		t.Fatalf("marqueur illisible : %v", corps)
	}
}

// TestPasserelleClientFluxGlobalStable (revue #228, 2e tour) : un
// événement ajouté à une mission ordonnée AVANT une autre ne décale
// aucune position : la suite du flux livre le nouvel événement, sans
// rejeu ni de la mission antérieure ni de la suivante.
func TestPasserelleClientFluxGlobalStable(t *testing.T) {
	env := nouvelEnvLecture(t)
	env.creer()
	if err := os.WriteFile(filepath.Join(env.racine, "acces-client.opt-in"),
		[]byte("{\"missions\":[\"jl-1\",\"jl-2\"]}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	creerMissionClient(env, t, "jl-2")
	ecrireJournalClient(t, env.racine, "jl-1", "APPEL_RESERVE")
	ecrireJournalClient(t, env.racine, "jl-1", "APPEL_REUSSI")
	ecrireJournalClient(t, env.racine, "jl-2", "APPEL_RESERVE")

	_, corps := get(t, env.srv.URL+"/api/client/v1/budget/flux")
	events, _ := corps["events"].([]any)
	if len(events) != 3 {
		t.Fatalf("flux global : %d événements, attendu 3", len(events))
	}

	ecrireJournalClient(t, env.racine, "jl-1", "APPEL_ECHEC")
	suivant, _ := corps["next_cursor"].(string)
	if suivant == "" {
		t.Fatal("next_cursor absent")
	}
	_, corps = get(t, env.srv.URL+"/api/client/v1/budget/flux?curseur="+suivant)
	events, _ = corps["events"].([]any)
	if len(events) != 1 {
		t.Fatalf("suite du flux global : %d événements, attendu 1", len(events))
	}
	e := events[0].(map[string]any)
	if e["mission_id"] != "jl-1" || e["seq"].(float64) != 3 {
		t.Fatalf("suite du flux global : événement inattendu %v", e)
	}
}

// TestPasserelleClientFluxRedemarrage (revue #228, 2e tour) : les
// positions du flux dérivent des journaux, pas de l'instance. Un second
// service reconstruit sur le MÊME référentiel honore le curseur émis
// avant redémarrage : il livre le nouvel événement, sans rejeu.
func TestPasserelleClientFluxRedemarrage(t *testing.T) {
	env := nouvelEnvLecture(t)
	env.creer()
	ecrireJournalClient(t, env.racine, "jl-1", "APPEL_RESERVE")

	_, corps := get(t, env.srv.URL+"/api/client/v1/budget/flux")
	if events, _ := corps["events"].([]any); len(events) != 1 {
		t.Fatalf("flux : %d événements, attendu 1", len(events))
	}
	suivant, _ := corps["next_cursor"].(string)
	if suivant == "" {
		t.Fatal("next_cursor absent")
	}

	// Nouvel événement, puis « redémarrage » : second service, même
	// référentiel, même génération.
	ecrireJournalClient(t, env.racine, "jl-1", "APPEL_REUSSI")
	ui := t.TempDir()
	if err := os.WriteFile(filepath.Join(ui, "index.html"), []byte("<!doctype html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	ref, err := missions.Ouvrir(env.racine)
	if err != nil {
		t.Fatal(err)
	}
	svc, err := pilot.NouveauService(ref, ui, tokenTest, "127.0.0.1:0", pilot.AvecJetonLecture(jetonLectureTest))
	if err != nil {
		t.Fatal(err)
	}
	srv2 := httptest.NewServer(svc.Handler())
	defer srv2.Close()

	_, corps = get(t, srv2.URL+"/api/client/v1/budget/flux?curseur="+suivant)
	events, _ := corps["events"].([]any)
	if len(events) != 1 {
		t.Fatalf("après redémarrage : %d événements, attendu 1", len(events))
	}
	e := events[0].(map[string]any)
	if e["seq"].(float64) != 2 {
		t.Fatalf("après redémarrage : séquence inattendue %v", e)
	}
}

// TestPasserelleClientFluxGlobalPagination (revue #228, 3e tour) : plus
// de 100 événements répartis sur plusieurs missions. La réponse livre
// les 100 plus anciens (truncated:true) et les marques n'avancent QUE
// pour les événements livrés : la pagination restitue TOUT, sans doublon
// ni perte, même après ajout d'un événement entre deux pages.
func TestPasserelleClientFluxGlobalPagination(t *testing.T) {
	env := nouvelEnvLecture(t)
	env.creer()
	if err := os.WriteFile(filepath.Join(env.racine, "acces-client.opt-in"),
		[]byte("{\"missions\":[\"jl-1\",\"jl-2\"]}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	creerMissionClient(env, t, "jl-2")
	// 60 événements sur jl-1, 80 sur jl-2 : 140 éligibles.
	for i := 0; i < 80; i++ {
		if i < 60 {
			ecrireJournalClient(t, env.racine, "jl-1", "APPEL_RESERVE")
		}
		ecrireJournalClient(t, env.racine, "jl-2", "APPEL_RESERVE")
	}

	vus := map[string]bool{}
	page := 0
	suivant := ""
	for {
		url := env.srv.URL + "/api/client/v1/budget/flux"
		if suivant != "" {
			url += "?curseur=" + suivant
		}
		_, corps := get(t, url)
		events, _ := corps["events"].([]any)
		for _, ev := range events {
			e := ev.(map[string]any)
			cle := fmt.Sprintf("%s:%d", e["mission_id"], int(e["seq"].(float64)))
			if vus[cle] {
				t.Fatalf("doublon d'événement %s", cle)
			}
			vus[cle] = true
		}
		page++
		if page == 1 {
			if len(events) != 100 {
				t.Fatalf("1re page : %d événements, attendu 100", len(events))
			}
			if corps["truncated"] != true {
				t.Fatalf("1re page sans truncated:true : %v", corps["truncated"])
			}
			premier := events[0].(map[string]any)
			if premier["mission_id"] != "jl-1" || premier["seq"].(float64) != 1 {
				t.Fatalf("1re page : le plus ancien doit venir en premier : %v", premier)
			}
			// Événement ajouté entre deux pages : il devra être livré
			// (aucune marque n'a consommé les événements non livrés).
			ecrireJournalClient(t, env.racine, "jl-2", "APPEL_REUSSI")
		}
		suivant, _ = corps["next_cursor"].(string)
		if suivant == "" {
			if len(events) != 0 {
				t.Fatalf("page sans next_cursor mais %d événements", len(events))
			}
			break
		}
	}
	if len(vus) != 141 {
		t.Fatalf("pagination : %d événements restitués, attendu 141", len(vus))
	}
	for _, c := range []struct {
		mission string
		n       int
	}{{"jl-1", 60}, {"jl-2", 81}} {
		for s := 1; s <= c.n; s++ {
			if !vus[fmt.Sprintf("%s:%d", c.mission, s)] {
				t.Fatalf("événement manquant %s:%d", c.mission, s)
			}
		}
	}
}

// TestPasserelleClientFluxGlobalFenetre (revue #228, 4e tour) : première
// lecture = chaque mission démarre à sa première position encore
// retenue (A = 100, B = 140 : B démarre à 41, ses 40 premiers sont
// indisponibles et signalés par truncated:true, jamais livrés) ;
// pagination sans perte ni doublon ; marque sortie de la fenêtre entre
// deux lectures : 410 CURSEUR_EXPIRE.
func TestPasserelleClientFluxGlobalFenetre(t *testing.T) {
	env := nouvelEnvLecture(t)
	env.creer()
	if err := os.WriteFile(filepath.Join(env.racine, "acces-client.opt-in"),
		[]byte("{\"missions\":[\"jl-1\",\"jl-2\"]}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	creerMissionClient(env, t, "jl-2")
	// A = 100 événements, B = 140.
	for i := 0; i < 140; i++ {
		if i < 100 {
			ecrireJournalClient(t, env.racine, "jl-1", "APPEL_RESERVE")
		}
		ecrireJournalClient(t, env.racine, "jl-2", "APPEL_RESERVE")
	}

	vus := map[string]bool{}
	page := 0
	suivant := ""
	curseurPage1 := ""
	for {
		url := env.srv.URL + "/api/client/v1/budget/flux"
		if suivant != "" {
			url += "?curseur=" + suivant
		}
		_, corps := get(t, url)
		events, _ := corps["events"].([]any)
		for _, ev := range events {
			e := ev.(map[string]any)
			cle := fmt.Sprintf("%s:%d", e["mission_id"], int(e["seq"].(float64)))
			if vus[cle] {
				t.Fatalf("doublon d'événement %s", cle)
			}
			vus[cle] = true
		}
		page++
		if page == 1 {
			if len(events) != 100 {
				t.Fatalf("1re page : %d événements, attendu 100", len(events))
			}
			if corps["truncated"] != true {
				t.Fatalf("1re page : indisponibilité antérieure non signalée : %v", corps["truncated"])
			}
			// La fenêtre est remplie par A (mission_id croissant) : B
			// n'est pas encore servi et conserve sa position retenue.
			for _, ev := range events {
				if ev.(map[string]any)["mission_id"] != "jl-1" {
					t.Fatalf("1re page : mission inattendue %v", ev)
				}
			}
			curseurPage1, _ = corps["next_cursor"].(string)
			if curseurPage1 == "" {
				t.Fatal("next_cursor absent en 1re page")
			}
		}
		if page == 2 {
			if len(events) != 100 {
				t.Fatalf("2e page : %d événements, attendu 100", len(events))
			}
			for _, ev := range events {
				e := ev.(map[string]any)
				if e["mission_id"] != "jl-2" {
					t.Fatalf("2e page : mission inattendue %v", e)
				}
				if e["seq"].(float64) < 41 {
					t.Fatalf("2e page : événement expurgé de la rétention livré : %v", e)
				}
			}
		}
		suivant, _ = corps["next_cursor"].(string)
		if suivant == "" {
			if len(events) != 0 {
				t.Fatalf("page sans next_cursor mais %d événements", len(events))
			}
			break
		}
	}
	// A intégralement livré ; B livré de 41 à 140, ses 40 premiers
	// (indisponibles) jamais livrés.
	for s := 1; s <= 100; s++ {
		if !vus[fmt.Sprintf("jl-1:%d", s)] {
			t.Fatalf("événement manquant jl-1:%d", s)
		}
	}
	for s := 41; s <= 140; s++ {
		if !vus[fmt.Sprintf("jl-2:%d", s)] {
			t.Fatalf("événement manquant jl-2:%d", s)
		}
	}
	for s := 1; s <= 40; s++ {
		if vus[fmt.Sprintf("jl-2:%d", s)] {
			t.Fatalf("événement expurgé jl-2:%d livré", s)
		}
	}
	if len(vus) != 200 {
		t.Fatalf("restitution : %d événements, attendu 200", len(vus))
	}

	// Marque sortie de la fenêtre entre deux lectures : 410.
	for i := 0; i < 200; i++ {
		ecrireJournalClient(t, env.racine, "jl-2", "APPEL_RESERVE")
	}
	_, corps := get(t, env.srv.URL+"/api/client/v1/budget/flux?curseur="+curseurPage1)
	if codeErreurClient(t, corps) != "CURSEUR_EXPIRE" {
		t.Fatalf("marque sortie de la fenêtre : %v", corps)
	}
}

// TestPasserelleClientRefus : aucune mutation possible (405 par le routeur),
// mission inconnue 404 NON_TROUVE, fail-closed sur voûte illisible 503.
func TestPasserelleClientRefus(t *testing.T) {
	env := nouvelEnvLecture(t)
	env.creer()

	// Toute mutation : refus 405 (aucune route non-GET n'existe).
	for _, route := range []string{"/api/client/v1/budget", "/api/client/v1/missions", "/api/client/v1/status"} {
		resp, err := http.Post(env.srv.URL+route, "application/json", nil)
		if err != nil {
			t.Fatalf("POST %s : %v", route, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusMethodNotAllowed {
			t.Fatalf("POST %s : code %d, attendu 405 (aucune mutation)", route, resp.StatusCode)
		}
	}

	// Mission inconnue : 404 NON_TROUVE (enveloppe d'erreur annexe B).
	_, corps := get(t, env.srv.URL+"/api/client/v1/missions/inconnue-x")
	if codeErreurClient(t, corps) != "NON_TROUVE" {
		t.Fatalf("mission inconnue : code %v", corps)
	}
	_, corps = get(t, env.srv.URL+"/api/client/v1/missions/inconnue-x/budget")
	if codeErreurClient(t, corps) != "NON_TROUVE" {
		t.Fatalf("budget mission inconnue : %v", corps)
	}

	// Voûte illisible : fail-closed 503 ETAT_BUDGET_INDISPONIBLE, jamais zéro.
	journal := missions.JournalPath(env.racine, "jl-1")
	if err := os.WriteFile(filepath.Join(filepath.Dir(journal), "mission.json"), []byte("{invalide"), 0o600); err != nil {
		t.Fatal(err)
	}
	resp, corps := get(t, env.srv.URL+"/api/client/v1/budget")
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("voûte illisible : code %d, attendu 503 (fail closed)", resp.StatusCode)
	}
	if codeErreurClient(t, corps) != "ETAT_BUDGET_INDISPONIBLE" {
		t.Fatalf("voûte illisible : %v", corps)
	}
}

// TestPasserelleClientFluxEtCurseur : canal de flux en types fermés, sans
// payload ; curseur opaque : suite, mal formé (400), expiré (410),
// génération (409).
func TestPasserelleClientFluxEtCurseur(t *testing.T) {
	env := nouvelEnvLecture(t)
	env.creer()

	resp, corps := get(t, env.srv.URL+"/api/client/v1/budget/flux")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("flux : code %d", resp.StatusCode)
	}
	events, _ := corps["events"].([]any)
	for _, e := range events {
		m := e.(map[string]any)
		typ, _ := m["type"].(string)
		switch typ {
		case "APPEL_SIMULE", "APPEL_RESERVE", "APPEL_REUSSI", "APPEL_ECHEC", "REFUS_BUDGET":
		default:
			t.Fatalf("type hors liste fermée dans le flux : %v", m)
		}
		if _, presente := m["detail"]; presente {
			t.Fatalf("payload exposé dans le flux : %v", m)
		}
	}

	// Suite avec le next_cursor renvoyé : mêmes événements idempotents ou
	// suite vide, jamais d'erreur.
	next, _ := corps["next_cursor"].(string)
	if next != "" {
		_, corps = get(t, env.srv.URL+"/api/client/v1/budget/flux?curseur="+next)
		if _, err := codeFluxOK(t, corps); err != nil {
			t.Fatalf("suite de flux : %v", err)
		}
	}

	// Curseur mal formé : 400 REQUETE_INVALIDE.
	_, corps = get(t, env.srv.URL+"/api/client/v1/budget/flux?curseur=pas-base64!!")
	if codeErreurClient(t, corps) != "REQUETE_INVALIDE" {
		t.Fatalf("curseur illisible : %v", corps)
	}
	_, corps = get(t, env.srv.URL+"/api/client/v1/budget/flux?curseur="+
		base64.StdEncoding.EncodeToString([]byte("pas:un:curseur:numérique")))
	if codeErreurClient(t, corps) != "REQUETE_INVALIDE" {
		t.Fatalf("curseur mal formé : %v", corps)
	}

	// Génération différente : 409 GENERATION_CHANGE.
	_, corps = get(t, env.srv.URL+"/api/client/v1/budget/flux?curseur="+
		base64.StdEncoding.EncodeToString([]byte("99:0")))
	if codeErreurClient(t, corps) != "GENERATION_CHANGE" {
		t.Fatalf("génération : %v", corps)
	}

	// Curseur global au-delà du flux d'une mission : 410 CURSEUR_EXPIRE.
	_, corps = get(t, env.srv.URL+"/api/client/v1/budget/flux?curseur="+
		base64.StdEncoding.EncodeToString([]byte(`1:{"jl-1":99999}`)))
	if codeErreurClient(t, corps) != "CURSEUR_EXPIRE" {
		t.Fatalf("curseur global expiré : %v", corps)
	}
	// Curseur mission au-delà du flux : 410 CURSEUR_EXPIRE.
	_, corps = get(t, env.srv.URL+"/api/client/v1/missions/jl-1/budget/flux?curseur="+
		base64.StdEncoding.EncodeToString([]byte(fmt.Sprintf("1:%d", 100000))))
	if codeErreurClient(t, corps) != "CURSEUR_EXPIRE" {
		t.Fatalf("curseur mission expiré : %v", corps)
	}
	// Curseur global mal formé (marques non JSON) : 400 REQUETE_INVALIDE.
	_, corps = get(t, env.srv.URL+"/api/client/v1/budget/flux?curseur="+
		base64.StdEncoding.EncodeToString([]byte(fmt.Sprintf("1:%d", 100000))))
	if codeErreurClient(t, corps) != "REQUETE_INVALIDE" {
		t.Fatalf("curseur global mal formé : %v", corps)
	}
}

func codeFluxOK(t *testing.T, corps map[string]any) (string, error) {
	t.Helper()
	if _, presente := corps["error"]; presente {
		return "", fmt.Errorf("erreur inattendue : %v", corps)
	}
	return "ok", nil
}

// TestPasserelleClientNonRegression : les routes existantes (jeton de
// lecture) restent intactes : /api/budget exige le jeton (401 sans) et
// répond avec jeton ; la passerelle n'a rien changé aux 3 lecteurs.
func TestPasserelleClientNonRegression(t *testing.T) {
	env := nouvelEnvLecture(t)
	env.creer()

	// Sans jeton : 401 inchangé sur la route historique.
	resp, err := http.Get(env.srv.URL + "/api/budget")
	if err != nil {
		t.Fatalf("GET /api/budget : %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("/api/budget sans jeton : code %d, attendu 401 (inchangé)", resp.StatusCode)
	}

	// Avec jeton : 200 inchangé.
	req, _ := http.NewRequest("GET", env.srv.URL+"/api/budget", nil)
	req.Header.Set("X-Coord-Pilot-Token", jetonLectureTest)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET /api/budget avec jeton : %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("/api/budget avec jeton : code %d, attendu 200", resp.StatusCode)
	}
}
