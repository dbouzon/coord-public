// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package clrc6

import "testing"

// chemin nominal complet de la section 8.
func TestPhasesCheminNominal(t *testing.T) {
	var p Phases
	if err := p.OuvrirMission(RolePilote); err != nil {
		t.Fatalf("open : %v", err)
	}
	if p.PhaseActuelle() != PhaseOuverte {
		t.Fatalf("phase attendue OUVERTE, obtenu %s", p.PhaseActuelle())
	}
	etapes := []struct {
		nom string
		fn  func() error
	}{
		{"plan_submit", func() error { return p.SoumettrePlan(RoleExecutant) }},
		{"crit_open", func() error { return p.OuvrirCritique(RoleReceptionnaire) }},
		{"crit_pass", func() error { return p.PasserPlan(RoleReceptionnaire, "ia-1", "recep-1") }},
		{"exec_declare", func() error { return p.DeclarerExec(RoleExecutant) }},
		{"evid_submit", func() error { return p.SoumettreEvid(RoleExecutant) }},
		{"verdict_ok", func() error { return p.EmmettreVerdict(RoleReceptionnaire, "recep-1", "ia-1", true) }},
		{"recv_ack", func() error { return p.RecvAck(RoleExecutant, "ia-1", "ia-1") }},
		{"close", func() error { return p.CloreMission(RolePilote) }},
	}
	for _, e := range etapes {
		if err := e.fn(); err != nil {
			t.Fatalf("%s : %v", e.nom, err)
		}
	}
	if p.PhaseActuelle() != PhaseCloture {
		t.Fatalf("phase attendue CLOTURE, obtenu %s", p.PhaseActuelle())
	}
	if !p.PhaseActuelle().Terminale() {
		t.Fatal("CLOTURE doit etre terminale")
	}
}

// EXEC declare sans pass -> E_STATE (spec v6, section 17).
func TestPhasesExecSansPass(t *testing.T) {
	var p Phases
	p.OuvrirMission(RolePilote)
	p.SoumettrePlan(RoleExecutant)
	p.OuvrirCritique(RoleReceptionnaire)
	if err := p.DeclarerExec(RoleExecutant); err != ErrState {
		t.Fatalf("attendu E_STATE, obtenu %v", err)
	}
	if p.PhaseActuelle() != PhasePlanCritique {
		t.Fatalf("aucun rejet ne mute l'etat : %s", p.PhaseActuelle())
	}
}

// pass par l'auteur du plan -> E_SELF_JUDGE (spec v6, section 17).
func TestPhasesPassParLAuteur(t *testing.T) {
	var p Phases
	p.OuvrirMission(RolePilote)
	p.SoumettrePlan(RoleExecutant)
	if err := p.PasserPlan(RoleReceptionnaire, "ia-1", "ia-1"); err != ErrSelfJudge {
		t.Fatalf("attendu E_SELF_JUDGE, obtenu %v", err)
	}
}

// verdict par l'executateur du couple -> E_SELF_JUDGE.
func TestPhasesVerdictParExecuteur(t *testing.T) {
	var p Phases
	p.OuvrirMission(RolePilote)
	p.SoumettrePlan(RoleExecutant)
	p.PasserPlan(RoleReceptionnaire, "ia-1", "recep-1")
	p.DeclarerExec(RoleExecutant)
	p.SoumettreEvid(RoleExecutant)
	if err := p.EmmettreVerdict(RoleReceptionnaire, "ia-1", "ia-1", true); err != ErrSelfJudge {
		t.Fatalf("attendu E_SELF_JUDGE, obtenu %v", err)
	}
}

// reject : la mission revient OUVERTE, un nouveau plan reprend le cycle.
func TestPhasesRejectPuisNouveauPlan(t *testing.T) {
	var p Phases
	p.OuvrirMission(RolePilote)
	p.SoumettrePlan(RoleExecutant)
	p.OuvrirCritique(RoleReceptionnaire)
	if err := p.RejeterPlan(RoleReceptionnaire); err != nil {
		t.Fatalf("reject : %v", err)
	}
	if p.PhaseActuelle() != PhaseOuverte {
		t.Fatalf("apres reject, attendu OUVERTE, obtenu %s", p.PhaseActuelle())
	}
	// le pass herite du cycle precedent est oublie.
	if err := p.DeclarerExec(RoleExecutant); err != ErrState {
		t.Fatalf("declare apres reject sans nouveau pass : attendu E_STATE, obtenu %v", err)
	}
	if err := p.SoumettrePlan(RoleExecutant); err != nil {
		t.Fatalf("nouveau plan : %v", err)
	}
}

// verdict_nok : un nouveau plan reprend le cycle ; verdict_ok puis
// recv_ack puis close reste exigé.
func TestPhasesVerdictNokNouveauCycle(t *testing.T) {
	var p Phases
	p.OuvrirMission(RolePilote)
	p.SoumettrePlan(RoleExecutant)
	p.PasserPlan(RoleReceptionnaire, "ia-1", "recep-1")
	p.DeclarerExec(RoleExecutant)
	p.SoumettreEvid(RoleExecutant)
	if err := p.EmmettreVerdict(RoleReceptionnaire, "recep-1", "ia-1", false); err != nil {
		t.Fatalf("verdict_nok : %v", err)
	}
	if p.PhaseActuelle() != PhaseDecisionApi {
		t.Fatalf("attendu DECISION_API, obtenu %s", p.PhaseActuelle())
	}
	if err := p.SoumettrePlan(RoleExecutant); err != nil {
		t.Fatalf("nouveau plan apres verdict_nok : %v", err)
	}
	if p.PhaseActuelle() != PhasePlanCritique {
		t.Fatalf("attendu PLAN_CRITIQUE, obtenu %s", p.PhaseActuelle())
	}
}

// close exige verdict_ok + recv_ack + pilote.
func TestPhasesCloseExiges(t *testing.T) {
	var p Phases
	p.OuvrirMission(RolePilote)
	p.SoumettrePlan(RoleExecutant)
	p.PasserPlan(RoleReceptionnaire, "ia-1", "recep-1")
	p.DeclarerExec(RoleExecutant)
	p.SoumettreEvid(RoleExecutant)
	p.EmmettreVerdict(RoleReceptionnaire, "recep-1", "ia-1", true)
	// sans recv_ack.
	if err := p.CloreMission(RolePilote); err != ErrState {
		t.Fatalf("close sans recv_ack : attendu E_STATE, obtenu %v", err)
	}
	p.RecvAck(RoleExecutant, "ia-1", "ia-1")
	// par le non-pilote.
	if err := p.CloreMission(RoleExecutant); err != ErrRole {
		t.Fatalf("close par executant : attendu E_ROLE, obtenu %v", err)
	}
	if err := p.CloreMission(RolePilote); err != nil {
		t.Fatalf("close : %v", err)
	}
	// CLOTURE terminale : plus rien ne bouge.
	if err := p.SoumettrePlan(RoleExecutant); err != ErrState {
		t.Fatalf("plan apres cloture : attendu E_STATE, obtenu %v", err)
	}
	if err := p.AborterMission(RolePilote); err != ErrState {
		t.Fatalf("abort apres cloture : attendu E_STATE, obtenu %v", err)
	}
}

// recv_ack exige verdict_ok : apres un verdict_nok, recv_ack est refuse.
func TestPhasesRecvAckExigeVerdictOK(t *testing.T) {
	var p Phases
	p.OuvrirMission(RolePilote)
	p.SoumettrePlan(RoleExecutant)
	p.PasserPlan(RoleReceptionnaire, "ia-1", "recep-1")
	p.DeclarerExec(RoleExecutant)
	p.SoumettreEvid(RoleExecutant)
	p.EmmettreVerdict(RoleReceptionnaire, "recep-1", "ia-1", false)
	if err := p.RecvAck(RoleExecutant, "ia-1", "ia-1"); err != ErrState {
		t.Fatalf("recv_ack apres verdict_nok : attendu E_STATE, obtenu %v", err)
	}
}

// abort par le pilote depuis une phase active ; par un autre role -> E_ROLE.
func TestPhasesAbort(t *testing.T) {
	var p Phases
	p.OuvrirMission(RolePilote)
	if err := p.AborterMission(RoleExecutant); err != ErrRole {
		t.Fatalf("abort par executant : attendu E_ROLE, obtenu %v", err)
	}
	if err := p.AborterMission(RolePilote); err != nil {
		t.Fatalf("abort : %v", err)
	}
	if p.PhaseActuelle() != PhaseAborted {
		t.Fatalf("attendu ABORTED, obtenu %s", p.PhaseActuelle())
	}
	// ABORTED terminale.
	if err := p.SoumettrePlan(RoleExecutant); err != ErrState {
		t.Fatalf("plan apres abort : attendu E_STATE, obtenu %v", err)
	}
}

// open : conditions initiales strictes.
func TestPhasesOpenStrict(t *testing.T) {
	var p Phases
	if err := p.OuvrirMission(RoleExecutant); err != ErrRole {
		t.Fatalf("open par executant : attendu E_ROLE, obtenu %v", err)
	}
	if err := p.SoumettrePlan(RoleReceptionnaire); err != ErrRole {
		t.Fatalf("plan par receptionnaire : attendu E_ROLE, obtenu %v", err)
	}
	if err := p.SoumettrePlan(RoleExecutant); err != ErrState {
		t.Fatalf("plan sans mission ouverte : attendu E_STATE, obtenu %v", err)
	}
}

// noms de phases exacts.
func TestPhaseString(t *testing.T) {
	attendu := map[Phase]string{
		PhaseAucune: "AUCUNE", PhaseOuverte: "OUVERTE",
		PhasePlanCritique: "PLAN_CRITIQUE", PhaseEnExecution: "EN_EXECUTION",
		PhaseReceptionDemandee: "RECEPTION_DEMANDEE", PhaseDecisionApi: "DECISION_API",
		PhaseCloture: "CLOTURE", PhaseAborted: "ABORTED",
	}
	for ph, nom := range attendu {
		if ph.String() != nom {
			t.Fatalf("phase %d : attendu %s, obtenu %s", uint8(ph), nom, ph.String())
		}
	}
}
