// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package clrc6

import (
	"sync"
	"time"
)

// EntreeF : registre append-only (mission, f) -> SHA Git complet,
// auteur, date hub (spec v6, section 10). f : u32 non nul, unique dans
// la mission, monotone, jamais reutilise.
type EntreeF struct {
	F       int32
	ShaGit  string
	Auteur  string
	DateHub string
	Passe   bool
	Bloque  bool
	Stale   bool
}

// EntreePf : registre append-only (mission, pf) -> SHA-256 de
// l'ensemble exact des preuves, auteur, date hub.
type EntreePf struct {
	Pf      int32
	Sha256  string
	Auteur  string
	DateHub string
	F       int32
	Stale   bool
}

// Verdict : un verdict lie un couple (f, pf). Changement de l'un des
// deux -> STALE, irreversible.
type Verdict struct {
	ID      string
	F       int32
	Pf      int32
	OK      bool
	EmisPar string
	DateHub string
}

// Mission : etat hub d'une mission : phases, registres f/pf, verdicts
// et notifications emises.
type Mission struct {
	ID             string
	Ph             Phases
	fSuivant       int32
	pfSuivant      int32
	FS             map[int32]*EntreeF
	PFS            map[int32]*EntreePf
	verdicts       map[string]*Verdict
	dernierVerdict *Verdict
	executant      string
}

// Hub : seul horodate, compte, reference et ecrit (spec v6, section 8).
// Fail-closed : aucun rejet ne mute l'etat.
type Hub struct {
	mu            sync.Mutex
	missions      map[string]*Mission
	journal       *Journal
	horloge       func() time.Time
	eventSuivant  uint64
	notifications []string
}

// NewHub : hub vide sur un journal donne ; horloge injectee pour des
// tests deterministes.
func NewHub(j *Journal, horloge func() time.Time) *Hub {
	if horloge == nil {
		horloge = time.Now
	}
	return &Hub{
		missions: map[string]*Mission{},
		journal:  j,
		horloge:  horloge,
	}
}

// mission : acces fail-closed a une mission connue.
func (h *Hub) mission(id string) (*Mission, error) {
	m, ok := h.missions[id]
	if !ok {
		return nil, ErrReference
	}
	return m, nil
}

// auditer : inscrit une entree d'audit ; l'echec d'audit n'efface pas
// l'action deja validee mais est signale.
func (h *Hub) auditer(t, mission, role, code, ref string, f, pf int32) {
	h.journal.Ajouter(Entree{
		DateUTC: h.horloge().UTC().Format(time.RFC3339),
		Type:    t,
		Mission: mission,
		F:       f,
		Pf:      pf,
		Role:    role,
		Code:    code,
		Ref:     ref,
	})
}

// notifier : event_id stable, monotone, dedupliquable par le
// participant (spec v6, section 13).
func (h *Hub) notifier(m, typeEvenement string) uint64 {
	h.eventSuivant++
	h.notifications = append(h.notifications, typeEvenement+" "+m)
	return h.eventSuivant
}

// OuvrirMission : MISSION open par le pilote cree OUVERTE et fixe
// l'executant declare.
func (h *Hub) OuvrirMission(id, role, executant string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if id == "" || executant == "" {
		return ErrPayload
	}
	if _, ok := h.missions[id]; ok {
		return ErrConflict
	}
	m := &Mission{
		ID:        id,
		fSuivant:  1,
		pfSuivant: 1,
		FS:        map[int32]*EntreeF{},
		PFS:       map[int32]*EntreePf{},
		verdicts:  map[string]*Verdict{},
		executant: executant,
	}
	if err := m.Ph.OuvrirMission(role); err != nil {
		return err
	}
	h.missions[id] = m
	h.auditer("mission_open", id, role, "", "", 0, 0)
	h.notifier(id, "mission_open")
	return nil
}

// SoumettrePlan : PLAN submit par l'executant ; le hub attribue f
// (monotone, unique, non nul) et l'inscrit au registre.
func (h *Hub) SoumettrePlan(mission, role, auteur, shaGit string) (int32, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	m, err := h.mission(mission)
	if err != nil {
		return 0, err
	}
	if role == RoleExecutant && auteur != m.executant {
		return 0, ErrRole
	}
	if shaGit == "" {
		return 0, ErrPayload
	}
	f := m.fSuivant
	if err := m.Ph.SoumettrePlan(role); err != nil {
		return 0, err
	}
	m.FS[f] = &EntreeF{
		F:       f,
		ShaGit:  shaGit,
		Auteur:  auteur,
		DateHub: h.horloge().UTC().Format(time.RFC3339),
	}
	m.fSuivant++
	// Nouveau cycle : les objets du cycle precedent ne lient plus la
	// reprise (un verdict_nok exige un nouveau plan, spec v6 section 6).
	m.dernierVerdict = nil
	h.auditer("plan_submit", mission, role, "", "", f, 0)
	h.notifier(mission, "plan_submit")
	return f, nil
}

// OuvrirCritique : CRIT:OBS open par le receptionnaire.
func (h *Hub) OuvrirCritique(mission, role string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	m, err := h.mission(mission)
	if err != nil {
		return err
	}
	if err := m.Ph.OuvrirCritique(role); err != nil {
		return err
	}
	h.auditer("crit_open", mission, role, "", "", 0, 0)
	h.notifier(mission, "crit_open")
	return nil
}

// PasserPlan : CRIT:DEC pass sur f par le receptionnaire ; l'auteur du
// plan ne peut jamais passer son propre plan.
func (h *Hub) PasserPlan(mission, role, passeur string, f int32) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	m, err := h.mission(mission)
	if err != nil {
		return err
	}
	e, ok := m.FS[f]
	if !ok {
		return ErrReference
	}
	if e.Bloque {
		return ErrState
	}
	if err := m.Ph.PasserPlan(role, e.Auteur, passeur); err != nil {
		return err
	}
	e.Passe = true
	h.auditer("crit_pass", mission, role, "", "", f, 0)
	h.notifier(mission, "crit_pass")
	return nil
}

// RejeterPlan : CRIT:REJ reject bloque f ; seul un nouveau PLAN submit
// (nouveau f) reprend le cycle.
func (h *Hub) RejeterPlan(mission, role, raisonRef string, f int32) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	m, err := h.mission(mission)
	if err != nil {
		return err
	}
	e, ok := m.FS[f]
	if !ok {
		return ErrReference
	}
	if err := m.Ph.RejeterPlan(role); err != nil {
		return err
	}
	e.Bloque = true
	h.auditer("crit_reject", mission, role, "", raisonRef, f, 0)
	h.notifier(mission, "crit_reject")
	return nil
}

// DeclarerExec : EXEC declare ; exige un pass explicite sur le meme f,
// jamais bloque ni stale (spec v6 section 17 : EXEC declare sur f sans
// CRIT:DEC pass -> E_STATE).
func (h *Hub) DeclarerExec(mission, role string, f int32) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	m, err := h.mission(mission)
	if err != nil {
		return err
	}
	e, ok := m.FS[f]
	if !ok {
		return ErrReference
	}
	if !e.Passe || e.Bloque || e.Stale {
		return ErrState
	}
	if err := m.Ph.DeclarerExec(role); err != nil {
		return err
	}
	h.auditer("exec_declare", mission, role, "", "", f, 0)
	h.notifier(mission, "exec_declare")
	return nil
}

// SoumettreEvid : EVID submit ; le hub attribue pf sur l'ensemble
// exact des preuves reference par f.
func (h *Hub) SoumettreEvid(mission, role, auteur, shaPreuves string, f int32) (int32, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	m, err := h.mission(mission)
	if err != nil {
		return 0, err
	}
	if role == RoleExecutant && auteur != m.executant {
		return 0, ErrRole
	}
	if _, ok := m.FS[f]; !ok {
		return 0, ErrReference
	}
	if shaPreuves == "" {
		return 0, ErrPayload
	}
	pf := m.pfSuivant
	if err := m.Ph.SoumettreEvid(role); err != nil {
		return 0, err
	}
	m.PFS[pf] = &EntreePf{
		Pf:      pf,
		Sha256:  shaPreuves,
		Auteur:  auteur,
		DateHub: h.horloge().UTC().Format(time.RFC3339),
		F:       f,
	}
	m.pfSuivant++
	h.auditer("evid_submit", mission, role, "", "", f, pf)
	h.notifier(mission, "evid_submit")
	return pf, nil
}

// EmmettreVerdict : VERD verdict_ok/nok par le receptionnaire sur un
// couple (f, pf). Le verdict lie le couple : un verdict ulterieur sur
// un couple different marque STALE l'ancien couple (irreversible) et
// est rejete ; reprise exige de nouveaux objets et une nouvelle revue.
func (h *Hub) EmmettreVerdict(mission, role, verdictPar, verdictID string, f, pf int32, ok bool) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	m, err := h.mission(mission)
	if err != nil {
		return err
	}
	if _, connu := m.verdicts[verdictID]; connu {
		return ErrConflict
	}
	ef, okF := m.FS[f]
	if !okF {
		return ErrReference
	}
	ep, okP := m.PFS[pf]
	if !okP {
		return ErrReference
	}
	if ef.Stale || ep.Stale {
		return ErrStale
	}
	// Fail-closed : tous les controles precedent la mutation de la
	// machine ; le verdict lie le couple (f, pf) ; un verdict ulterieur
	// sur un couple different marque STALE l'ancien couple, rejete.
	if m.dernierVerdict != nil && m.dernierVerdict.OK && (m.dernierVerdict.F != f || m.dernierVerdict.Pf != pf) {
		ancien := m.dernierVerdict
		h.invaliderVerdict(m, ancien.ID, ancien.F, ancien.Pf)
		return ErrStale
	}
	if err := m.Ph.EmmettreVerdict(role, verdictPar, ef.Auteur, ok); err != nil {
		return err
	}
	v := &Verdict{ID: verdictID, F: f, Pf: pf, OK: ok, EmisPar: verdictPar, DateHub: h.horloge().UTC().Format(time.RFC3339)}
	m.verdicts[verdictID] = v
	m.dernierVerdict = v
	h.auditer("verdict", mission, role, "", verdictID, f, pf)
	h.notifier(mission, "verdict")
	return nil
}

// invaliderVerdict : marque STALE un couple (f, pf), irreversible ;
// le verdict perd tout effet, la mission n'est pas fermee ; la reprise
// exige de nouveaux objets et une nouvelle revue (spec v6, section 8).
func (h *Hub) invaliderVerdict(m *Mission, verdictID string, f, pf int32) {
	if e, ok := m.FS[f]; ok {
		e.Stale = true
	}
	if e, ok := m.PFS[pf]; ok {
		e.Stale = true
	}
	m.Ph.InvaliderVerdict()
	m.dernierVerdict = nil
	h.auditer("stale", m.ID, "", "E_STALE", verdictID, f, pf)
}

// RecvAck : MISSION recv_ack par l'executant, sur le couple exact du
// dernier verdict ; un couple divergent -> STALE.
func (h *Hub) RecvAck(mission, role, participant, verdictID string, f, pf int32) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	m, err := h.mission(mission)
	if err != nil {
		return err
	}
	v, ok := m.verdicts[verdictID]
	if !ok {
		return ErrReference
	}
	// couple passe STALE : irreversible, recv_ack refuse.
	if m.FS[v.F].Stale || m.PFS[v.Pf].Stale {
		return ErrStale
	}
	if v.F != f || v.Pf != pf {
		h.invaliderVerdict(m, verdictID, v.F, v.Pf)
		return ErrStale
	}
	if err := m.Ph.RecvAck(role, participant, m.executant); err != nil {
		return err
	}
	h.auditer("recv_ack", mission, role, "", verdictID, f, pf)
	h.notifier(mission, "recv_ack")
	return nil
}

// CloreMission : MISSION close par le pilote, exige verdict_ok et
// recv_ack.
func (h *Hub) CloreMission(mission, role, decisionRef string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	m, err := h.mission(mission)
	if err != nil {
		return err
	}
	if err := m.Ph.CloreMission(role); err != nil {
		return err
	}
	h.auditer("mission_close", mission, role, "", decisionRef, 0, 0)
	h.notifier(mission, "mission_close")
	return nil
}

// AborterMission : VERD:REJ abort par le pilote.
func (h *Hub) AborterMission(mission, role, raisonRef string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	m, err := h.mission(mission)
	if err != nil {
		return err
	}
	if err := m.Ph.AborterMission(role); err != nil {
		return err
	}
	h.auditer("mission_abort", mission, role, "", raisonRef, 0, 0)
	h.notifier(mission, "mission_abort")
	return nil
}

// Rejeter : trace un rejet dans l'audit sans muter l'etat (spec v6,
// section 12) ; le code complet reste en audit uniquement.
func (h *Hub) Rejeter(mission, role, code, ref string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.auditer("rejet", mission, role, code, ref, 0, 0)
}

// PhaseDe : phase courante d'une mission (lecture).
func (h *Hub) PhaseDe(mission string) (Phase, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	m, err := h.mission(mission)
	if err != nil {
		return PhaseAucune, err
	}
	return m.Ph.PhaseActuelle(), nil
}

// Reprise : hello avec dernier event_id connu -> notifications
// manquantes ; point indisponible (superieur au dernier emis) ->
// snapshot complete.
func (h *Hub) Reprise(dernierEventConnu uint64) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	// Point de reprise indisponible (au-dela du dernier emis) :
	// snapshot complete ; a jour : rien.
	if dernierEventConnu > h.eventSuivant {
		return append([]string{}, h.notifications...)
	}
	return append([]string{}, h.notifications[dernierEventConnu:]...)
}

// DernierEventID : event_id courant pour hello.
func (h *Hub) DernierEventID() uint64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.eventSuivant
}
