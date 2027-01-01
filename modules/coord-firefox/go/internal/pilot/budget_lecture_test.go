// Copyright © 2026 Denis Bouzon — ORCID https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Tests du budget en lecture (M-COORD-CLIENT-01, étape 1) : routes additives
// GET /api/budget et GET /api/budget/flux. Lecture seule stricte, jeton de
// lecture accepté, mutations impossibles, canal de flux sans payload, état
// indisponible plutôt que zéro (fail-closed).
package pilot_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"coordengine/internal/missions"
)

// TestBudgetEtatLecture couvre l'état courant : jeton de lecture accepté,
// token console accepté, jeton absent ou invalide refusé (401), réponse
// horodatée avec agrégats par mission et totaux.
func TestBudgetEtatLecture(t *testing.T) {
	e := nouvelEnvLecture(t)
	e.creer()
	for _, cas := range []struct {
		nom   string
		token string
		code  int
	}{
		{"jeton_lecture", jetonLectureTest, http.StatusOK},
		{"token_console", tokenTest, http.StatusOK},
		{"sans_token", "", http.StatusUnauthorized},
		{"token_invalide", "inconnu", http.StatusUnauthorized},
	} {
		code, corps := e.getAvecCorps("/api/budget", cas.token)
		if code != cas.code {
			t.Fatalf("%s : code attendu %d, obtenu %d (%s)", cas.nom, cas.code, code, corps)
		}
		if code != http.StatusOK {
			continue
		}
		var etat struct {
			Horodatage string `json:"horodatage"`
			Portee     string `json:"portee"`
			Missions   []struct {
				Issue string `json:"issue"`
			} `json:"missions"`
			Totaux                 map[string]int `json:"totaux"`
			DepenseEstimeeCentimes int            `json:"depense_estimee_centimes"`
			NoteDepense            string         `json:"note_depense"`
		}
		if err := json.Unmarshal([]byte(corps), &etat); err != nil {
			t.Fatalf("%s : reponse illisible : %v", cas.nom, err)
		}
		if etat.Horodatage == "" {
			t.Fatalf("%s : horodatage absent", cas.nom)
		}
		if etat.Portee != "serveur" {
			t.Fatalf("%s : portee attendue serveur, obtenu %q", cas.nom, etat.Portee)
		}
		if len(etat.Missions) != 1 || etat.Missions[0].Issue != "jl-1" {
			t.Fatalf("%s : mission jl-1 attendue, obtenu %+v", cas.nom, etat.Missions)
		}
		if _, ok := etat.Totaux["appels"]; !ok {
			t.Fatalf("%s : totaux appels absents", cas.nom)
		}
		if !strings.Contains(etat.NoteDepense, "estim") {
			t.Fatalf("%s : la depense doit etre etiquetee estimee, obtenu %q", cas.nom, etat.NoteDepense)
		}
	}
}

// TestBudgetMutationRefusee : la route /api/budget est GET uniquement ; toute
// méthode d'écriture est refusée (405), avec le jeton de lecture comme avec le
// token console (aucune mutation via le budget, par construction).
func TestBudgetMutationRefusee(t *testing.T) {
	e := nouvelEnvLecture(t)
	e.creer()
	for _, token := range []string{jetonLectureTest, tokenTest, "inconnu", ""} {
		req, _ := http.NewRequest(http.MethodPost, e.srv.URL+"/api/budget", strings.NewReader("{}"))
		if token != "" {
			req.Header.Set("X-Coord-Pilot-Token", token)
		}
		resp, err := e.srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusMethodNotAllowed {
			t.Fatalf("POST /api/budget doit etre refuse (405), obtenu %d (token present : %v)",
				resp.StatusCode, token != "")
		}
	}
	req, _ := http.NewRequest(http.MethodPost, e.srv.URL+"/api/budget/flux", strings.NewReader("{}"))
	req.Header.Set("X-Coord-Pilot-Token", jetonLectureTest)
	resp, err := e.srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST /api/budget/flux doit etre refuse (405), obtenu %d", resp.StatusCode)
	}
}

// TestBudgetFluxTypesFermes : le canal de flux n'expose QUE les types de la
// liste fermée (agrégats numériques), jamais les autres entrées de journal,
// et AUCUN détail/payload/secret ne figure dans la réponse (invariant 9).
func TestBudgetFluxTypesFermes(t *testing.T) {
	e := nouvelEnvLecture(t)
	e.creer()
	journal := missions.JournalPath(e.racine, "jl-1")
	lignes := "{" + `"type":"APPEL_SIMULE","detail":"2 jetons simulés"}` + "\n" +
		`{"type":"CREATION","detail":"détail interne de création"}` + "\n" +
		`{"type":"APPEL_RESERVE","trace":"ab12","detail":"12 centimes réservés"}` + "\n" +
		`{"type":"REFUS_BUDGET","detail":"plafond atteint"}` + "\n"
	if err := os.WriteFile(journal, []byte(lignes), 0o600); err != nil {
		t.Fatal(err)
	}
	code, corps := e.getAvecCorps("/api/budget/flux", jetonLectureTest)
	if code != http.StatusOK {
		t.Fatalf("flux budget attendu 200, obtenu %d (%s)", code, corps)
	}
	var flux struct {
		Horodatage string `json:"horodatage"`
		Evenements []struct {
			Type  string `json:"type"`
			Issue string `json:"issue"`
		} `json:"evenements"`
	}
	if err := json.Unmarshal([]byte(corps), &flux); err != nil {
		t.Fatal(err)
	}
	if len(flux.Evenements) != 3 {
		t.Fatalf("3 evenements budget attendus (types fermes), obtenu %d : %s", len(flux.Evenements), corps)
	}
	for _, ev := range flux.Evenements {
		if ev.Issue != "jl-1" {
			t.Fatalf("issue attendue jl-1, obtenu %q", ev.Issue)
		}
		switch ev.Type {
		case "APPEL_SIMULE", "APPEL_RESERVE", "REFUS_BUDGET":
		default:
			t.Fatalf("type hors liste fermée exposé : %q", ev.Type)
		}
	}
	for _, interdit := range []string{"detail", "trace", "jetons simulés", "centimes réservés", "plafond atteint", "création"} {
		if strings.Contains(corps, interdit) {
			t.Fatalf("payload interdit dans la réponse du flux : %q", interdit)
		}
	}
}

// TestBudgetFluxSansJeton : le canal de flux exige le jeton (401 sinon).
func TestBudgetFluxSansJeton(t *testing.T) {
	e := nouvelEnvLecture(t)
	e.creer()
	if code := e.get("/api/budget/flux", ""); code != http.StatusUnauthorized {
		t.Fatalf("flux sans jeton attendu 401, obtenu %d", code)
	}
	if code := e.get("/api/budget/flux", "inconnu"); code != http.StatusUnauthorized {
		t.Fatalf("flux jeton invalide attendu 401, obtenu %d", code)
	}
}

// TestBudgetFailClosed : une mission illisible rend l'état budget
// INDISPONIBLE (503 ETAT_BUDGET_INDISPONIBLE), jamais un zéro silencieux ;
// le motif ne contient aucun jeton.
func TestBudgetFailClosed(t *testing.T) {
	e := nouvelEnvLecture(t)
	e.creer()
	journal := missions.JournalPath(e.racine, "jl-1")
	if err := os.WriteFile(filepath.Join(filepath.Dir(journal), "mission.json"), []byte("{invalide"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, corps := e.getAvecCorps("/api/budget", jetonLectureTest)
	if code != http.StatusServiceUnavailable {
		t.Fatalf("etat budget avec mission illisible attendu 503, obtenu %d (%s)", code, corps)
	}
	if !strings.Contains(corps, "ETAT_BUDGET_INDISPONIBLE") {
		t.Fatalf("type ETAT_BUDGET_INDISPONIBLE attendu, obtenu : %s", corps)
	}
	if strings.Contains(corps, jetonLectureTest) || strings.Contains(corps, tokenTest) {
		t.Fatalf("secret dans le motif de refus : %s", corps)
	}
	code, corps = e.getAvecCorps("/api/budget/flux", jetonLectureTest)
	if code != http.StatusServiceUnavailable {
		t.Fatalf("flux budget avec mission illisible attendu 503, obtenu %d (%s)", code, corps)
	}
}

// getAvecCorps : GET avec token éventuel, renvoie code + corps (0 payload en
// erreur tolerated côté test : le corps n'est journalisé nulle part).
func (e *envLecture) getAvecCorps(chemin, token string) (int, string) {
	e.t.Helper()
	req, err := http.NewRequest(http.MethodGet, e.srv.URL+chemin, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("X-Coord-Pilot-Token", token)
	}
	resp, err := e.srv.Client().Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	buf := make([]byte, 0, 1<<16)
	tmp := make([]byte, 4096)
	for {
		n, err := resp.Body.Read(tmp)
		buf = append(buf, tmp[:n]...)
		if err != nil {
			break
		}
	}
	return resp.StatusCode, string(buf)
}
