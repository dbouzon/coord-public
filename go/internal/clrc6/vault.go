// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package clrc6

import (
	"sync"
	"time"
)

// RoleHub : role technique du hub dans les entrees d'audit voute
// (jamais un role de mission).
const RoleHub = "hub"

// Portees d'un grant (spec v6, section 11).
const (
	ScopeCall    = "call"
	ScopeMission = "mission"
	ScopeSession = "session"
)

// Etats d'un grant : ACTIVE, EXHAUSTED, EXPIRED, CANCELLED.
type EtatGrant uint8

const (
	GrantActif EtatGrant = iota
	GrantEpuise
	GrantExpire
	GrantAnnule
)

func (e EtatGrant) String() string {
	switch e {
	case GrantActif:
		return "ACTIVE"
	case GrantEpuise:
		return "EXHAUSTED"
	case GrantExpire:
		return "EXPIRED"
	case GrantAnnule:
		return "CANCELLED"
	}
	return "INCONNU"
}

// PlafondsPortee : bornes min/max d'un montant unitaire pour une portee.
type PlafondsPortee struct {
	Min int64
	Max int64
}

// Politique : politique active contenant les plafonds par portee
// (spec v6, section 11 : sans politique, plafond ou grant valide ->
// refus de tout appel facturable, fail-closed).
type Politique struct {
	ID      string
	Call    PlafondsPortee
	Mission PlafondsPortee
	Session PlafondsPortee
}

// CoordDefaultV1 : plafonds decides par le pilote le 12/12/2026
// (spec v6, section 18) : call 1..500, mission 1..10 000,
// session 1..20 000 centimes ; cumuls par mission (10 000) et par
// session (20 000).
var CoordDefaultV1 = Politique{
	ID:      "coord-default-v1",
	Call:    PlafondsPortee{Min: 1, Max: 500},
	Mission: PlafondsPortee{Min: 1, Max: 10000},
	Session: PlafondsPortee{Min: 1, Max: 20000},
}

// CumulMissionMax : cumul maximal des grants scope mission par mission.
const CumulMissionMax int64 = 10000

// CumulSessionMax : cumul maximal des grants scope session ; l'identite
// de session arrive avec les sessions (P6) ; a ce stade le cumul
// s'appuie sur le perimetre mission, l'attache session se fera a
// l'integration.
const CumulSessionMax int64 = 20000

// Grant : autorisation financiere du pilote ; ni verdict de qualite ni
// invocation de fournisseur.
type Grant struct {
	ID            string
	Mission       string
	F             int32
	Pf            int32
	AmountMinor   int64
	Currency      string
	Scope         string
	PolicyID      string
	TTLSeconds    int64
	EmisPar       string
	DerogationRef string // montant nul : derogation ecrite tracable
	DateHub       time.Time
	Expiration    time.Time
	Etat          EtatGrant
	Reserve       int64 // reservation courante (cout maximal connu)
	Consomme      int64 // couts reels regles
}

// cleGrant : idempotence par (mission, grant_id).
type cleGrant struct {
	mission string
	id      string
}

// Vault : voute monetaire fail-closed. Le hub refuse tout appel
// facturable sans reservation valide prealable. Montant nul uniquement
// par derogation ecrite et tracable du pilote. Expiration calculee par
// la voute depuis ttl_seconds (horloge UTC), jamais fournie par le
// client. Chaque reservation et reglement sont audites.
type Vault struct {
	mu         sync.Mutex
	grants     map[cleGrant]*Grant
	journal    *Journal
	horloge    func() time.Time
	politiques map[string]Politique
}

// NewVault : voute sur un journal donne, politique coord-default-v1
// active par defaut ; horloge injectee pour des tests deterministes.
func NewVault(j *Journal, horloge func() time.Time) *Vault {
	if horloge == nil {
		horloge = time.Now
	}
	v := &Vault{
		grants:     map[cleGrant]*Grant{},
		journal:    j,
		horloge:    horloge,
		politiques: map[string]Politique{},
	}
	v.politiques[CoordDefaultV1.ID] = CoordDefaultV1
	return v
}

// ActiverPolitique : enregistre une politique active.
func (v *Vault) ActiverPolitique(p Politique) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.politiques[p.ID] = p
}

// auditer : trace une entree d'audit voute.
func (v *Vault) auditer(t, mission, role, code, ref string, f, pf int32, minor int64) {
	v.journal.Ajouter(Entree{
		DateUTC: v.horloge().UTC().Format(time.RFC3339),
		Type:    t,
		Mission: mission,
		F:       f,
		Pf:      pf,
		Role:    role,
		Code:    code,
		Ref:     ref,
	})
}

// AccorderGrant : VERD:DEC grant, par le pilote seul.
// Fail-closed : politique inconnue ou inactive, devise autre que EUR,
// portee inconnue, ttl nul, montant hors plafond ou cumul depasse ->
// E_POLICY/E_PAYLOAD sans mutation. Montant nul : uniquement par
// derogation ecrite (reference tracable dans l'audit).
// Idempotence par (mission, grant_id) : payload identique -> meme
// objet ; payload different -> E_CONFLICT.
func (v *Vault) AccorderGrant(mission, role, emisPar, grantID string, f, pf int32, amountMinor int64, currency, scope string, ttlSeconds int64, policyID, derogationRef string) (*Grant, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if role != RolePilote {
		return nil, ErrRole
	}
	if mission == "" || grantID == "" {
		return nil, ErrPayload
	}
	cle := cleGrant{mission, grantID}
	if g, ok := v.grants[cle]; ok {
		if memesParametres(g, f, pf, amountMinor, currency, scope, ttlSeconds, policyID, derogationRef) {
			return g, nil // idempotence : meme objet, effet non rejoue
		}
		return nil, ErrConflict // meme id, payload different
	}
	pol, ok := v.politiques[policyID]
	if !ok {
		return nil, ErrPolicy // sans politique active -> refus
	}
	if currency != "EUR" {
		return nil, ErrPayload
	}
	if scope != ScopeCall && scope != ScopeMission && scope != ScopeSession {
		return nil, ErrPayload
	}
	if ttlSeconds < 1 {
		return nil, ErrPayload
	}
	if amountMinor < 0 {
		return nil, ErrPolicy
	}
	if amountMinor == 0 && derogationRef == "" {
		return nil, ErrPolicy // montant nul sans derogation ecrite
	}
	if amountMinor > 0 {
		bornes := bornesPortee(pol, scope)
		if amountMinor < bornes.Min || amountMinor > bornes.Max {
			return nil, ErrPolicy // hors plafond
		}
		if depasseCumul(v, mission, scope, amountMinor) {
			return nil, ErrPolicy // cumul mission/session depasse
		}
	}
	now := v.horloge().UTC()
	g := &Grant{
		ID:            grantID,
		Mission:       mission,
		F:             f,
		Pf:            pf,
		AmountMinor:   amountMinor,
		Currency:      currency,
		Scope:         scope,
		PolicyID:      policyID,
		TTLSeconds:    ttlSeconds,
		EmisPar:       emisPar,
		DerogationRef: derogationRef,
		DateHub:       now,
		Expiration:    now.Add(time.Duration(ttlSeconds) * time.Second),
		Etat:          GrantActif,
	}
	v.grants[cle] = g
	t := "grant"
	if amountMinor == 0 {
		t = "grant_derogation" // montant nul trace comme derogation
	}
	v.auditer(t, mission, role, "", derogationRef, f, pf, amountMinor)
	return g, nil
}

// Reserver : avant chaque appel facturable, reservation du cout
// maximal connu ; indisponible -> refus (E_POLICY), jamais de
// reservation partielle. Grant non actif ou expire -> E_STATE.
// Fail-closed : aucun rejet ne mute l'etat.
func (v *Vault) Reserver(mission, grantID string, coutMaximal int64) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	g, err := v.grant(mission, grantID)
	if err != nil {
		return err
	}
	if err := v.majExpiration(g); err != nil {
		return err
	}
	if g.Etat != GrantActif {
		return ErrState
	}
	if coutMaximal < 1 {
		return ErrPayload
	}
	if g.Reserve != 0 {
		return ErrState // une reservation courante existe deja
	}
	disponible := g.AmountMinor - g.Consomme
	if coutMaximal > disponible {
		return ErrPolicy // indisponible -> refus
	}
	g.Reserve = coutMaximal
	v.auditer("reservation", mission, RoleHub, "", g.ID, g.F, g.Pf, coutMaximal)
	return nil
}

// Regler : apres reponse, inscription du cout reel et liberation du
// solde reserve. Cout reel negatif ou superieur a la reservation ->
// E_PAYLOAD ; sans reservation courante -> E_STATE.
func (v *Vault) Regler(mission, grantID string, coutReel int64) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	g, err := v.grant(mission, grantID)
	if err != nil {
		return err
	}
	if g.Reserve == 0 {
		return ErrState
	}
	if coutReel < 0 || coutReel > g.Reserve {
		return ErrPayload
	}
	g.Reserve = 0
	g.Consomme += coutReel
	if g.AmountMinor > 0 && g.Consomme >= g.AmountMinor {
		g.Etat = GrantEpuise
	}
	v.auditer("reglement", mission, RoleHub, "", g.ID, g.F, g.Pf, coutReel)
	return nil
}

// AnnulerGrant : VERD:REJ deny, par le pilote ; etat CANCELLED, toute
// reservation courante liberee.
func (v *Vault) AnnulerGrant(mission, role, grantID, raisonRef string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	g, err := v.grant(mission, grantID)
	if err != nil {
		return err
	}
	if role != RolePilote {
		return ErrRole
	}
	if g.Etat != GrantActif {
		return ErrState
	}
	g.Reserve = 0
	g.Etat = GrantAnnule
	v.auditer("grant_annule", mission, role, "", raisonRef, g.F, g.Pf, 0)
	return nil
}

// GrantDe : lecture d'un grant (explication operateur, tests).
func (v *Vault) GrantDe(mission, grantID string) (*Grant, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	g, err := v.grant(mission, grantID)
	if err != nil {
		return nil, err
	}
	if err := v.majExpiration(g); err != nil {
		return nil, err
	}
	return g, nil
}

// grant : acces fail-closed a un grant connu.
func (v *Vault) grant(mission, grantID string) (*Grant, error) {
	g, ok := v.grants[cleGrant{mission, grantID}]
	if !ok {
		return nil, ErrReference
	}
	return g, nil
}

// majExpiration : expiration calculee par la voute depuis ttl_seconds,
// horloge UTC ; jamais fournie par le client.
func (v *Vault) majExpiration(g *Grant) error {
	if g.Etat == GrantActif && !v.horloge().UTC().Before(g.Expiration) {
		g.Reserve = 0
		g.Etat = GrantExpire
		v.auditer("grant_expire", g.Mission, RoleHub, "", g.ID, g.F, g.Pf, 0)
		return ErrState
	}
	return nil
}

// bornesPortee : plafonds min/max de la portee.
func bornesPortee(p Politique, scope string) PlafondsPortee {
	switch scope {
	case ScopeCall:
		return p.Call
	case ScopeMission:
		return p.Mission
	case ScopeSession:
		return p.Session
	}
	return PlafondsPortee{}
}

// depasseCumul : cumul des grants actifs ou epuises de la portee, plus
// le montant propose, contre le plafond cumule (mission 10 000,
// session 20 000 centimes).
func depasseCumul(v *Vault, mission, scope string, montant int64) bool {
	var plafond int64
	switch scope {
	case ScopeMission:
		plafond = CumulMissionMax
	case ScopeSession:
		plafond = CumulSessionMax
	default:
		return false // pas de cumul pour scope call
	}
	cumul := montant
	for _, g := range v.grants {
		if g.Mission != mission || g.Scope != scope {
			continue
		}
		if g.Etat == GrantAnnule || g.Etat == GrantExpire {
			continue
		}
		cumul += g.AmountMinor
	}
	return cumul > plafond
}

// memesParametres : comparaison d'idempotence du payload de grant.
func memesParametres(g *Grant, f, pf int32, amountMinor int64, currency, scope string, ttlSeconds int64, policyID, derogationRef string) bool {
	return g.F == f && g.Pf == pf && g.AmountMinor == amountMinor &&
		g.Currency == currency && g.Scope == scope &&
		g.TTLSeconds == ttlSeconds && g.PolicyID == policyID &&
		g.DerogationRef == derogationRef
}
