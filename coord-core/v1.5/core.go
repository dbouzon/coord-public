// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Package coordcore exposes the COORD Specification 1.0 mission engine
// and its local persistence primitives. Authentication belongs to the caller.
package coordcore

import (
	"github.com/dbouzon/coord/coord-core/v1.5/internal/arret"
	"github.com/dbouzon/coord/coord-core/v1.5/internal/budget"
	"github.com/dbouzon/coord/coord-core/v1.5/internal/engine"
	"github.com/dbouzon/coord/coord-core/v1.5/internal/jcs"
	"github.com/dbouzon/coord/coord-core/v1.5/internal/missions"
	"github.com/dbouzon/coord/coord-core/v1.5/internal/policy"
	"github.com/dbouzon/coord/coord-core/v1.5/internal/resume"
	"github.com/dbouzon/coord/coord-core/v1.5/internal/spec"
)

type Identity = policy.Identity
type Mission = engine.Mission
type Soumission = engine.Soumission
type Decision = engine.Decision
type Referentiel = missions.Referentiel
type Enregistrement = missions.Enregistrement
type ContexteMission = missions.ContexteMission
type Budget = budget.Budget
type Plafonds = budget.Plafonds
type EtatArret = arret.Etat
type Arbitrage = resume.Entree

const (
	EtatPlanifiee        = spec.EtatPlanifiee
	EtatExecution        = spec.EtatExecution
	EtatDecisionAttendue = spec.EtatDecisionAttendue
	EtatAcceptee         = spec.EtatAcceptee
	EtatEnCorrection     = spec.EtatEnCorrection
	EtatACKRecu          = spec.EtatACKRecu
	EtatRefusee          = spec.EtatRefusee
	EtatCloturee         = spec.EtatCloturee
	ActionExecuter       = spec.ActionExecuter
	ActionSoumettre      = spec.ActionSoumettre
	ActionRecevoir       = spec.ActionRecevoir
	ActionAcker          = spec.ActionAcker
	ActionCloturer       = spec.ActionCloturer
)

func NouvelleMission(issue string) *Mission { return engine.New(issue) }
func ValiderHabilitations(adaptateurs []string, roles map[string][]string) []string {
	return policy.ValidateConfig(adaptateurs, roles)
}
func Perime(d Decision, empreinte, revision string) bool {
	return engine.Perime(d, empreinte, revision)
}
func Ouvrir(racine string) (*Referentiel, error) { return missions.Ouvrir(racine) }
func OuvrirLectureSeule(racine string) (*Referentiel, error) {
	return missions.OuvrirLectureSeule(racine)
}
func NouveauBudget(p Plafonds) *Budget { return budget.Nouveau(p) }
func ArretActif(e *EtatArret) bool     { return arret.Actif(e) }
func Arbitrer(a, b map[string]any, tsUTC, arbitre string) Arbitrage {
	return resume.Arbitrer(a, b, tsUTC, arbitre)
}
func Reprise(e Arbitrage, revision string) (string, []string) { return resume.Reprise(e, revision) }
func Canonical(v any) ([]byte, error)                         { return jcs.Canonical(v) }
func Empreinte(v any) (string, error)                         { return jcs.Fingerprint(v) }
