// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"encoding/json"
	"strings"
	"testing"

	"coordengine/internal/coordlang"
)

func appelVsc(operation, params string) coordlang.ChargeAppel {
	return coordlang.ChargeAppel{
		Type:      "coord.lang.call.v1",
		RequestID: "0183f2a1-7c21-7abc-8f3d-2e9a1b4c5d6e",
		Operation: operation,
		Params:    json.RawMessage(params),
	}
}

func TestSvcMissionVscodeAccepteContratValide(t *testing.T) {
	res, code := svcMission(appelVsc("mission-vscode.open",
		`{"type":"mission-vscode","tache":"Qualifier le client","depot":"dbouzon/coord"}`))
	if code != "" {
		t.Fatalf("appel valide refusé: %s", code)
	}
	var m map[string]any
	if err := json.Unmarshal(res, &m); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(m["mission_id"].(string), "M-VSCODE-") {
		t.Fatalf("mission_id inattendu: %v", m["mission_id"])
	}
	if m["type_mission"] != "mission-vscode" || m["tache"] != "Qualifier le client" {
		t.Fatalf("résultat inattendu: %s", res)
	}
}

func TestSvcMissionVscodeRefuseParametresInvalides(t *testing.T) {
	cas := []string{
		`{"type":"mission-a","tache":"x"}`,
		`{"type":"mission-vscode"}`,
		`{"type":"mission-vscode","tache":"   "}`,
		`{"type":"mission-vscode","tache":"x","inconnu":1}`,
		`pas-du-json`,
	}
	for _, p := range cas {
		if _, code := svcMission(appelVsc("mission-vscode.open", p)); code != "PARAMS_INVALIDES" {
			t.Fatalf("params %s : refus PARAMS_INVALIDES attendu, obtenu %q", p, code)
		}
	}
}

func TestSvcMissionOperations(t *testing.T) {
	if _, code := svcMission(appelVsc("operation.inconnue", `{}`)); code != "OPERATION_INCONNUE" {
		t.Fatalf("opération inconnue: %q", code)
	}
	res, code := svcMission(appelVsc("mission.open", `{"title":"t","objective":"o"}`))
	if code != "" || !strings.Contains(string(res), "M-VSCODE-") {
		t.Fatalf("mission.open doit rester fonctionnel: %q %s", code, res)
	}
	if _, code := svcMission(appelVsc("mission.open", `{"title":""}`)); code != "PARAMS_INVALIDES" {
		t.Fatalf("mission.open invalide: %q", code)
	}
}
