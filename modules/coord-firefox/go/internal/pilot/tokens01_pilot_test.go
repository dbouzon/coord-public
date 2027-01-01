// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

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

// M-COORD-TOKENS-01, issue #230 : type_mission saisi à la création via la
// console (fail closed : seuls "A" et "B"), projeté par la passerelle
// client ; bloc tokens DISPONIBLE/INDISPONIBLE par mission et en agrégat.

// creerMissionType : POST /api/mission avec type_mission ; retourne le code
// HTTP et le corps décodé.
func creerMissionType(t *testing.T, env *envLecture, issue, typ string,
	plafonds map[string]any) (int, map[string]any) {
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
		"plafonds":     plafonds,
		"type_mission": typ,
	})
	req, err := http.NewRequest(http.MethodPost, env.srv.URL+"/api/mission",
		strings.NewReader(string(corps)))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Coord-Pilot-Token", tokenTest)
	resp, err := env.srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var decode map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&decode); err != nil {
		t.Fatalf("corps illisible : %v", err)
	}
	return resp.StatusCode, decode
}

// TestCreationTypeMission : "A" et "B" acceptés (201, type projeté dans la
// réponse), toute autre valeur refusée fail closed (400 REQUETE_INVALIDE),
// champ absent = non renseigné.
func TestCreationTypeMission(t *testing.T) {
	env := nouvelEnvLecture(t)

	plaf := map[string]any{"appels": map[string]int{"mistral-simule": 2}}
	code, corps := creerMissionType(t, env, "tk-a", "A", plaf)
	if code != http.StatusCreated || corps["type_mission"] != "A" {
		t.Fatalf("création A attendue 201/type A : %d %v", code, corps)
	}
	code, corps = creerMissionType(t, env, "tk-b", "B", plaf)
	if code != http.StatusCreated || corps["type_mission"] != "B" {
		t.Fatalf("création B attendue 201/type B : %d %v", code, corps)
	}
	code, corps = creerMissionType(t, env, "tk-c", "C", plaf)
	if code != http.StatusBadRequest || corps["type"] != "REQUETE_INVALIDE" {
		t.Fatalf("type invalide attendu 400 REQUETE_INVALIDE : %d %v", code, corps)
	}
}

// TestPasserelleClientTokensEtTypeMission : bloc tokens par mission
// (DISPONIBLE ventilé / INDISPONIBLE non ventilé, jamais de zéro inventé),
// agrégat global INDISPONIBLE dès qu'une mission autorisée ne l'est pas,
// type_mission projeté partout (liste, détail, budget).
func TestPasserelleClientTokensEtTypeMission(t *testing.T) {
	env := nouvelEnvLecture(t)
	env.creer() // jl-1, sans type_mission

	// jl-2 : mission autorisée de type B, ventilée 600/400.
	code, _ := creerMissionType(t, env, "jl-2", "B",
		map[string]any{"appels": map[string]int{"mistral-simule": 2}})
	if code != http.StatusCreated {
		t.Fatalf("création jl-2 : %d", code)
	}
	// ouverture explicite des deux missions pour la passerelle.
	if err := os.WriteFile(filepath.Join(env.racine, "acces-client.opt-in"),
		[]byte("{\"missions\":[\"jl-1\",\"jl-2\"]}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// voûtes : jl-2 ventilée (600/400 pour 1000 consommés), jl-1 NON
	// ventilée (500 consommés sans direction rapportée).
	ref, err := missions.Ouvrir(env.racine)
	if err != nil {
		t.Fatal(err)
	}
	enr2, err := ref.Obtenir("jl-2")
	if err != nil {
		t.Fatal(err)
	}
	enr2.Budget.Etat.JetonsConsommes["mistral-simule"] = 1000
	enr2.Budget.ConsommerVentile("mistral-simule", 600, 400, true)
	if err := ref.Sauver(enr2); err != nil {
		t.Fatal(err)
	}
	enr1, err := ref.Obtenir("jl-1")
	if err != nil {
		t.Fatal(err)
	}
	enr1.Budget.Etat.JetonsConsommes["mistral-simule"] = 500
	// Verdict #230 : usage ventilé PUIS usage non ventilé => historique
	// INCOMPLET, totaux de jl-1 INDISPONIBLES pour toujours.
	enr1.Budget.ConsommerVentile("mistral-simule", 300, 200, true)
	enr1.Budget.ConsommerVentile("mistral-simule", 0, 0, false)
	if err := ref.Sauver(enr1); err != nil {
		t.Fatal(err)
	}

	// budget mission jl-2 : tokens DISPONIBLE 600/400 + type B.
	_, corps := get(t, env.srv.URL+"/api/client/v1/missions/jl-2/budget")
	tk := corps["tokens"].(map[string]any)
	if tk["etat"] != "DISPONIBLE" || int(tk["entrants"].(float64)) != 600 ||
		int(tk["sortants"].(float64)) != 400 {
		t.Fatalf("tokens jl-2 attendus 600/400 DISPONIBLE : %v", tk)
	}
	itemsM, _ := corps["missions"].([]any)
	if len(itemsM) != 1 || itemsM[0].(map[string]any)["type_mission"] != "B" {
		t.Fatalf("type_mission jl-2 attendu B : %v", itemsM)
	}

	// budget mission jl-1 : tokens INDISPONIBLES, aucune direction inventée.
	_, corps = get(t, env.srv.URL+"/api/client/v1/missions/jl-1/budget")
	tk = corps["tokens"].(map[string]any)
	if tk["etat"] != "INDISPONIBLE" || tk["entrants"] != nil || tk["sortants"] != nil {
		t.Fatalf("tokens jl-1 attendus null/INDISPONIBLE : %v", tk)
	}

	// budget global : agrégat INDISPONIBLE (jl-1 muette sur les directions).
	_, corps = get(t, env.srv.URL+"/api/client/v1/budget")
	tk = corps["tokens"].(map[string]any)
	if tk["etat"] != "INDISPONIBLE" || tk["entrants"] != nil {
		t.Fatalf("agrégat global attendu INDISPONIBLE : %v", tk)
	}
	// chaque mission de la liste porte son bloc tokens et son type.
	items, _ := corps["missions"].([]any)
	if len(items) != 2 {
		t.Fatalf("deux missions autorisées attendues : %v", items)
	}
	for _, it := range items {
		m := it.(map[string]any)
		if _, presente := m["tokens"]; !presente {
			t.Fatalf("bloc tokens absent de la liste : %v", m)
		}
		if m["issue"] == "jl-2" && m["type_mission"] != "B" {
			t.Fatalf("type_mission jl-2 attendu B dans la liste : %v", m)
		}
	}

	// type_mission projeté en liste et en détail.
	_, corps = get(t, env.srv.URL+"/api/client/v1/missions")
	items, _ = corps["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("liste missions : %d éléments, attendu 2", len(items))
	}
	_, corps = get(t, env.srv.URL+"/api/client/v1/missions/jl-2")
	if corps["type_mission"] != "B" {
		t.Fatalf("type_mission attendu B en détail : %v", corps)
	}
}
