// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordnet

// États du cycle de vie d'un paquet côté hub (spec v0.41 T4).
// Aucun changement du wire format v0.44 : les états sont internes au
// registre du hub.
const (
	EtatEnAttente = "EN_ATTENTE"
	EtatPris      = "PRIS"
	EtatAcquitte  = "ACQUITTE"
	EtatTermine   = "TERMINE"
	EtatEchec     = "ECHEC"
)

// transitionsValides : EN_ATTENTE -> PRIS -> ACQUITTE -> TERMINE/ECHEC ;
// un PRIS sans accusé sous 30 s redevient EN_ATTENTE (T4).
var transitionsValides = map[string]map[string]bool{
	EtatEnAttente: {EtatPris: true},
	EtatPris:      {EtatEnAttente: true, EtatAcquitte: true},
	EtatAcquitte:  {EtatTermine: true, EtatEchec: true},
	EtatTermine:   {},
	EtatEchec:     {},
}

// ErrEtat : transition refusée, motif explicite (fail-closed).
type ErrEtat struct{ Motif string }

func (e *ErrEtat) Error() string { return "transition d'etat invalide : " + e.Motif }

// TransitionValide : true si la transition depuis -> vers est permise.
func TransitionValide(depuis, vers string) bool {
	return transitionsValides[depuis][vers]
}
