// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package coordcore_test

import (
	core "github.com/dbouzon/coord/coord-core/v1.5"
	"testing"
)

func TestAPIExterne(t *testing.T) {
	m := core.NouvelleMission("#demo")
	adapters := []string{"local"}
	roles := map[string][]string{"EXECUTANT": {core.ActionExecuter}}
	id := core.Identity{ID: "agent", Role: "EXECUTANT", QualifiedBy: "local"}
	if ok, motif := m.Transition(core.EtatExecution, id, adapters, roles, nil); !ok {
		t.Fatalf("transition: %s", motif)
	}
	id.QualifiedBy = "inconnu"
	if ok, _ := m.Transition(core.EtatDecisionAttendue, id, adapters, roles, nil); ok {
		t.Fatal("identite non qualifiee acceptee")
	}
}
