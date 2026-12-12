// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package clrc6

// Phases d'une mission (spec v6, section 8).
type Phase uint8

const (
	PhaseAucune            Phase = iota
	PhaseOuverte                 // OUVERTE
	PhasePlanCritique            // PLAN_CRITIQUE
	PhaseEnExecution             // EN_EXECUTION
	PhaseReceptionDemandee       // RECEPTION_DEMANDEE
	PhaseDecisionApi             // DECISION_API
	PhaseCloture                 // CLOTURE (terminale)
	PhaseAborted                 // ABORTED (terminale)
)

// String : nom de phase spec v6.
func (p Phase) String() string {
	switch p {
	case PhaseAucune:
		return "AUCUNE"
	case PhaseOuverte:
		return "OUVERTE"
	case PhasePlanCritique:
		return "PLAN_CRITIQUE"
	case PhaseEnExecution:
		return "EN_EXECUTION"
	case PhaseReceptionDemandee:
		return "RECEPTION_DEMANDEE"
	case PhaseDecisionApi:
		return "DECISION_API"
	case PhaseCloture:
		return "CLOTURE"
	case PhaseAborted:
		return "ABORTED"
	}
	return "INCONNUE"
}

// Terminale : CLOTURE et ABORTED ne reviennent jamais en arriere.
func (p Phase) Terminale() bool {
	return p == PhaseCloture || p == PhaseAborted
}

// Roles (spec v6, section 8). Un participant n'est jamais simultanement
// executant et receptionnaire d'une meme mission.
const (
	RolePilote         = "pilote"
	RoleExecutant      = "executant"
	RoleReceptionnaire = "receptionnaire"
)

// Phases : machine a etats d'une mission. Fail-closed : toute
// transition invalide est refusee sans mutation ; les erreurs
// appartiennent au registre ferme (E_STATE, E_ROLE, E_SELF_JUDGE).
type Phases struct {
	phase        Phase
	revueOuverte bool
	passActif    bool
	verdictOK    bool
	recvAck      bool
}

// PhaseActuelle : phase courante, sans effet de bord.
func (p *Phases) PhaseActuelle() Phase { return p.phase }

// OuvrirMission : MISSION open (porteur : pilote) cree OUVERTE.
func (p *Phases) OuvrirMission(role string) error {
	if p.phase != PhaseAucune {
		return ErrState
	}
	if role != RolePilote {
		return ErrRole
	}
	p.phase = PhaseOuverte
	return nil
}

// SoumettrePlan : PLAN submit ouvre PLAN_CRITIQUE ; un nouveau plan
// remet le cycle au depart (nouvelle revue, aucun pass herite). Apres
// un verdict_nok, la reprise exige un nouveau plan (spec v6, section 6).
func (p *Phases) SoumettrePlan(role string) error {
	if p.phase.Terminale() {
		return ErrState
	}
	if role != RoleExecutant {
		return ErrRole
	}
	if p.phase != PhaseOuverte && p.phase != PhasePlanCritique {
		// Apres un verdict_nok (DECISION_API sans verdict_ok), un
		// nouveau plan reprend le cycle ; apres un verdict_ok, seul
		// recv_ack puis close sont attendus.
		if p.phase != PhaseDecisionApi || p.verdictOK {
			return ErrState
		}
	}
	p.phase = PhasePlanCritique
	p.revueOuverte = false
	p.passActif = false
	p.verdictOK = false
	p.recvAck = false
	return nil
}

// OuvrirCritique : CRIT:OBS open demarre la revue (constat sans effet
// sur les droits ni la phase).
func (p *Phases) OuvrirCritique(role string) error {
	if p.phase != PhasePlanCritique {
		return ErrState
	}
	if role != RoleReceptionnaire {
		return ErrRole
	}
	p.revueOuverte = true
	return nil
}

// PasserPlan : CRIT:DEC pass, decision explicite du receptionnaire.
// Le silence ne vaut jamais pass ; l'auteur du plan ne peut jamais
// passer son propre plan (E_SELF_JUDGE).
func (p *Phases) PasserPlan(role, auteurDuPlan, passeur string) error {
	if p.phase != PhasePlanCritique {
		return ErrState
	}
	if role != RoleReceptionnaire {
		return ErrRole
	}
	if passeur == auteurDuPlan {
		return ErrSelfJudge
	}
	p.passActif = true
	return nil
}

// RejeterPlan : CRIT:REJ reject bloque f ; seul un nouveau PLAN submit
// (nouveau f) reprend le cycle ; la mission revient OUVERTE.
func (p *Phases) RejeterPlan(role string) error {
	if p.phase != PhasePlanCritique {
		return ErrState
	}
	if role != RoleReceptionnaire {
		return ErrRole
	}
	p.phase = PhaseOuverte
	p.revueOuverte = false
	p.passActif = false
	return nil
}

// DeclarerExec : EXEC declare demarre uniquement apres un pass sur le
// meme f (verif du pass par le hub, spec v6 section 17).
func (p *Phases) DeclarerExec(role string) error {
	if role != RoleExecutant {
		return ErrRole
	}
	if !p.passActif {
		return ErrState
	}
	if p.phase != PhasePlanCritique && p.phase != PhaseEnExecution {
		return ErrState
	}
	p.phase = PhaseEnExecution
	return nil
}

// SoumettreEvid : EVID submit fait passer en RECEPTION_DEMANDEE.
func (p *Phases) SoumettreEvid(role string) error {
	if role != RoleExecutant {
		return ErrRole
	}
	if p.phase != PhaseEnExecution && p.phase != PhaseReceptionDemandee {
		return ErrState
	}
	p.phase = PhaseReceptionDemandee
	return nil
}

// EmmettreVerdict : VERD verdict_ok / verdict_nok par le
// receptionnaire ; l'executateur du couple juge son propre travail ->
// E_SELF_JUDGE.
func (p *Phases) EmmettreVerdict(role, verdictPar, executeurDuCouple string, ok bool) error {
	if p.phase != PhaseReceptionDemandee {
		return ErrState
	}
	if role != RoleReceptionnaire {
		return ErrRole
	}
	if verdictPar == executeurDuCouple {
		return ErrSelfJudge
	}
	p.verdictOK = ok
	p.phase = PhaseDecisionApi
	return nil
}

// InvaliderVerdict : un couple (f, pf) est passe STALE ; le verdict
// perdu ne vaut plus ; la reprise exige de nouveaux objets et une
// nouvelle revue (nouveau plan accepte depuis DECISION_API).
func (p *Phases) InvaliderVerdict() {
	p.verdictOK = false
	p.recvAck = false
}

// RecvAck : apres verdict_ok seulement, par l'executant.
func (p *Phases) RecvAck(role, participant, executeur string) error {
	if p.phase != PhaseDecisionApi {
		return ErrState
	}
	if role != RoleExecutant {
		return ErrRole
	}
	if participant != executeur {
		return ErrRole
	}
	if !p.verdictOK {
		return ErrState
	}
	p.recvAck = true
	return nil
}

// CloreMission : MISSION close exige verdict_ok, recv_ack de
// l'executant et le pilote seul (spec v6 section 6).
func (p *Phases) CloreMission(role string) error {
	if p.phase != PhaseDecisionApi {
		return ErrState
	}
	if role != RolePilote {
		return ErrRole
	}
	if !p.verdictOK || !p.recvAck {
		return ErrState
	}
	p.phase = PhaseCloture
	return nil
}

// AborterMission : VERD:REJ abort, par le pilote ; issue ABORTED,
// terminale depuis toute phase non terminale.
func (p *Phases) AborterMission(role string) error {
	if p.phase.Terminale() {
		return ErrState
	}
	if role != RolePilote {
		return ErrRole
	}
	p.phase = PhaseAborted
	return nil
}
