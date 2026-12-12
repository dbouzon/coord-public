// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package clrc6

import (
	"testing"
	"time"
)

// horloge fixe pour des dates hub deterministes.
func horlogeFixe() time.Time { return time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC) }

func hubTest(t *testing.T) (*Hub, *Journal) {
	t.Helper()
	j := NewJournal()
	return NewHub(j, horlogeFixe), j
}

// mission prete : OUVERTE avec executant ia-1.
func missionPrete(t *testing.T, h *Hub) int32 {
	t.Helper()
	if err := h.OuvrirMission("M-01", RolePilote, "ia-1"); err != nil {
		t.Fatalf("open : %v", err)
	}
	f, err := h.SoumettrePlan("M-01", RoleExecutant, "ia-1", "sha_git_1")
	if err != nil {
		t.Fatalf("plan : %v", err)
	}
	return f
}

// f : attributions monotones, non nulles, uniques par mission.
func TestHubAttributionF(t *testing.T) {
	h, _ := hubTest(t)
	h.OuvrirMission("M-01", RolePilote, "ia-1")
	h.OuvrirMission("M-02", RolePilote, "ia-2")
	f1, _ := h.SoumettrePlan("M-01", RoleExecutant, "ia-1", "sha1")
	f2, _ := h.SoumettrePlan("M-01", RoleExecutant, "ia-1", "sha2")
	g1, _ := h.SoumettrePlan("M-02", RoleExecutant, "ia-2", "sha3")
	if f1 != 1 || f2 != 2 {
		t.Fatalf("f attendus 1,2 ; obtenu %d,%d", f1, f2)
	}
	if g1 != 1 {
		t.Fatalf("f unique par mission : M-02 attendu 1, obtenu %d", g1)
	}
	// mission inconnue.
	if _, err := h.SoumettrePlan("M-XX", RoleExecutant, "ia-1", "s"); err != ErrReference {
		t.Fatalf("attendu E_REFERENCE, obtenu %v", err)
	}
	// auteur different de l'executant declare.
	if _, err := h.SoumettrePlan("M-01", RoleExecutant, "ia-2", "s"); err != ErrRole {
		t.Fatalf("attendu E_ROLE, obtenu %v", err)
	}
	// sha vide.
	if _, err := h.SoumettrePlan("M-01", RoleExecutant, "ia-1", ""); err != ErrPayload {
		t.Fatalf("attendu E_PAYLOAD, obtenu %v", err)
	}
}

// pass-avant-EXEC : declare sur f sans pass -> E_STATE ; pass par
// l'auteur -> E_SELF_JUDGE ; declare sur f inconnu -> E_REFERENCE.
func TestHubPassAvantExec(t *testing.T) {
	h, _ := hubTest(t)
	f := missionPrete(t, h)
	// EXEC declare sur f sans pass (spec v6 section 17).
	if err := h.DeclarerExec("M-01", RoleExecutant, f); err != ErrState {
		t.Fatalf("attendu E_STATE, obtenu %v", err)
	}
	// pass par l'auteur du plan.
	if err := h.PasserPlan("M-01", RoleReceptionnaire, "ia-1", f); err != ErrSelfJudge {
		t.Fatalf("attendu E_SELF_JUDGE, obtenu %v", err)
	}
	// pass legitime puis declare.
	if err := h.PasserPlan("M-01", RoleReceptionnaire, "recep-1", f); err != nil {
		t.Fatalf("pass : %v", err)
	}
	if err := h.DeclarerExec("M-01", RoleExecutant, f); err != nil {
		t.Fatalf("declare apres pass : %v", err)
	}
	ph, _ := h.PhaseDe("M-01")
	if ph != PhaseEnExecution {
		t.Fatalf("attendu EN_EXECUTION, obtenu %s", ph)
	}
	// declare sur f inconnu.
	if err := h.DeclarerExec("M-01", RoleExecutant, 99); err != ErrReference {
		t.Fatalf("attendu E_REFERENCE, obtenu %v", err)
	}
}

// reject bloque f : declare refuse, seul un nouveau f reprend.
func TestHubRejectBloqueF(t *testing.T) {
	h, _ := hubTest(t)
	f := missionPrete(t, h)
	if err := h.RejeterPlan("M-01", RoleReceptionnaire, "raison-1", f); err != nil {
		t.Fatalf("reject : %v", err)
	}
	if err := h.PasserPlan("M-01", RoleReceptionnaire, "recep-1", f); err != ErrState {
		t.Fatalf("pass sur f bloque : attendu E_STATE, obtenu %v", err)
	}
	if err := h.DeclarerExec("M-01", RoleExecutant, f); err != ErrState {
		t.Fatalf("declare sur f bloque : attendu E_STATE, obtenu %v", err)
	}
	// nouveau plan, nouveau f, cycle reprend.
	f2, err := h.SoumettrePlan("M-01", RoleExecutant, "ia-1", "sha_git_2")
	if err != nil || f2 != 2 {
		t.Fatalf("nouveau plan : f=%d err=%v", f2, err)
	}
	if err := h.PasserPlan("M-01", RoleReceptionnaire, "recep-1", f2); err != nil {
		t.Fatalf("pass sur nouveau f : %v", err)
	}
}

// pf : attribution monotone, liee a f ; verdict lie le couple.
func TestHubVerdictEtRecvAck(t *testing.T) {
	h, _ := hubTest(t)
	f := missionPrete(t, h)
	h.PasserPlan("M-01", RoleReceptionnaire, "recep-1", f)
	h.DeclarerExec("M-01", RoleExecutant, f)
	pf, err := h.SoumettreEvid("M-01", RoleExecutant, "ia-1", "sha_preuves_1", f)
	if err != nil || pf != 1 {
		t.Fatalf("evid : pf=%d err=%v", pf, err)
	}
	// verdict par l'executateur -> E_SELF_JUDGE.
	if err := h.EmmettreVerdict("M-01", RoleReceptionnaire, "ia-1", "V-1", f, pf, true); err != ErrSelfJudge {
		t.Fatalf("attendu E_SELF_JUDGE, obtenu %v", err)
	}
	// verdict_ok legitime.
	if err := h.EmmettreVerdict("M-01", RoleReceptionnaire, "recep-1", "V-1", f, pf, true); err != nil {
		t.Fatalf("verdict_ok : %v", err)
	}
	// verdict_id deja connu.
	if err := h.EmmettreVerdict("M-01", RoleReceptionnaire, "recep-1", "V-1", f, pf, true); err != ErrConflict {
		t.Fatalf("doublon verdict_id : attendu E_CONFLICT, obtenu %v", err)
	}
	// recv_ack par un tiers -> E_ROLE.
	if err := h.RecvAck("M-01", RoleExecutant, "ia-2", "V-1", f, pf); err != ErrRole {
		t.Fatalf("attendu E_ROLE, obtenu %v", err)
	}
	// recv_ack legitime puis close par le pilote.
	if err := h.RecvAck("M-01", RoleExecutant, "ia-1", "V-1", f, pf); err != nil {
		t.Fatalf("recv_ack : %v", err)
	}
	if err := h.CloreMission("M-01", RolePilote, "decision-1"); err != nil {
		t.Fatalf("close : %v", err)
	}
	ph, _ := h.PhaseDe("M-01")
	if ph != PhaseCloture {
		t.Fatalf("attendu CLOTURE, obtenu %s", ph)
	}
}

// STALE : recv_ack sur couple divergent -> l'ancien couple est marque
// STALE, irreversible ; recv_ack correct ensuite refuse ; la mission
// n'est pas fermee ; la reprise exige nouveaux objets et nouvelle revue.
func TestHubStaleIrreversible(t *testing.T) {
	h, _ := hubTest(t)
	f := missionPrete(t, h)
	h.PasserPlan("M-01", RoleReceptionnaire, "recep-1", f)
	h.DeclarerExec("M-01", RoleExecutant, f)
	pf, _ := h.SoumettreEvid("M-01", RoleExecutant, "ia-1", "sha_preuves_1", f)
	if err := h.EmmettreVerdict("M-01", RoleReceptionnaire, "recep-1", "V-1", f, pf, true); err != nil {
		t.Fatalf("verdict_ok : %v", err)
	}
	// recv_ack sur couple divergent -> E_STALE, couple marque.
	if err := h.RecvAck("M-01", RoleExecutant, "ia-1", "V-1", f, pf+1); err != ErrStale {
		t.Fatalf("attendu E_STALE, obtenu %v", err)
	}
	// irreversible : le recv_ack correct est desormais refuse.
	if err := h.RecvAck("M-01", RoleExecutant, "ia-1", "V-1", f, pf); err != ErrStale {
		t.Fatalf("recv_ack sur couple stale : attendu E_STALE, obtenu %v", err)
	}
	// la mission n'est pas fermee.
	if err := h.CloreMission("M-01", RolePilote, "decision-1"); err != ErrState {
		t.Fatalf("close sur couple stale : attendu E_STATE, obtenu %v", err)
	}
	// reprise : nouveaux objets, nouvelle revue, jusqu'a close.
	f2, err := h.SoumettrePlan("M-01", RoleExecutant, "ia-1", "sha_git_2")
	if err != nil || f2 != 2 {
		t.Fatalf("reprise, nouveau plan : f=%d err=%v", f2, err)
	}
	if err := h.PasserPlan("M-01", RoleReceptionnaire, "recep-1", f2); err != nil {
		t.Fatalf("reprise, nouvelle revue : %v", err)
	}
	h.DeclarerExec("M-01", RoleExecutant, f2)
	pf2, _ := h.SoumettreEvid("M-01", RoleExecutant, "ia-1", "sha_preuves_2", f2)
	if err := h.EmmettreVerdict("M-01", RoleReceptionnaire, "recep-1", "V-2", f2, pf2, true); err != nil {
		t.Fatalf("reprise, nouveau verdict : %v", err)
	}
	if err := h.RecvAck("M-01", RoleExecutant, "ia-1", "V-2", f2, pf2); err != nil {
		t.Fatalf("reprise, recv_ack : %v", err)
	}
	if err := h.CloreMission("M-01", RolePilote, "decision-2"); err != nil {
		t.Fatalf("reprise, close : %v", err)
	}
}

// reprise : event_id stables, hello avec dernier event_id connu ->
// notifications manquantes ; point indisponible -> snapshot complete.
func TestHubRepriseNotifications(t *testing.T) {
	h, _ := hubTest(t)
	f := missionPrete(t, h) // mission_open + plan_submit : events 1, 2
	avant := h.DernierEventID()
	if avant != 2 {
		t.Fatalf("event_id attendu 2, obtenu %d", avant)
	}
	h.PasserPlan("M-01", RoleReceptionnaire, "recep-1", f) // event 3
	// participant qui connait l'event 2 : une seule notification manquante.
	manquantes := h.Reprise(avant)
	if len(manquantes) != 1 || manquantes[0] != "crit_pass M-01" {
		t.Fatalf("reprise : attendu [crit_pass M-01], obtenu %v", manquantes)
	}
	// point de reprise indisponible : snapshot complete.
	complet := h.Reprise(h.DernierEventID() + 100)
	if len(complet) != 3 {
		t.Fatalf("snapshot complete attendue (3), obtenu %d", len(complet))
	}
	// a jour : rien de manquant.
	if len(h.Reprise(h.DernierEventID())) != 0 {
		t.Fatal("participant a jour : aucune notification attendue")
	}
}

// le hub trace les rejets en audit sans muter l'etat.
func TestHubRejetSansMutation(t *testing.T) {
	h, j := hubTest(t)
	f := missionPrete(t, h)
	avant := len(j.Lignes())
	if err := h.DeclarerExec("M-01", RoleExecutant, f); err != ErrState {
		t.Fatalf("attendu E_STATE, obtenu %v", err)
	}
	ph, _ := h.PhaseDe("M-01")
	if ph != PhasePlanCritique {
		t.Fatalf("aucun rejet ne mute l'etat : %s", ph)
	}
	h.Rejeter("M-01", RoleExecutant, "E_STATE", "exec_declare_f")
	apres := len(j.Lignes())
	if apres != avant+1 {
		t.Fatalf("le rejet doit etre audite : %d -> %d", avant, apres)
	}
	ph2, _ := h.PhaseDe("M-01")
	if ph2 != PhasePlanCritique {
		t.Fatalf("l'audit ne mute pas l'etat : %s", ph2)
	}
}

// mission en double -> E_CONFLICT ; open par un non-pilote -> E_ROLE.
func TestHubOpenStrict(t *testing.T) {
	h, _ := hubTest(t)
	if err := h.OuvrirMission("M-01", RoleExecutant, "ia-1"); err != ErrRole {
		t.Fatalf("attendu E_ROLE, obtenu %v", err)
	}
	if err := h.OuvrirMission("M-01", RolePilote, "ia-1"); err != nil {
		t.Fatalf("open : %v", err)
	}
	if err := h.OuvrirMission("M-01", RolePilote, "ia-1"); err != ErrConflict {
		t.Fatalf("attendu E_CONFLICT, obtenu %v", err)
	}
	if err := h.OuvrirMission("", RolePilote, "ia-1"); err != ErrPayload {
		t.Fatalf("attendu E_PAYLOAD, obtenu %v", err)
	}
}
