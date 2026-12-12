// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Annuaire : resolution tour de controle (spec Coord Lang v0.5.4 13.2) :
// adresse abregee locale role@process <-> adresse canonique inter-noeuds
// (NetworkID/OrganizationID/NodeID/ServiceID). Fail-closed : adresse
// inconnue = ErrAdresseInconnue, jamais devinee.
package coordnet

import (
	"errors"
	"regexp"
	"sync"
)

// ErrAdresseInconnue : resolution fail-closed (ADRESSE_INCONNUE).
var ErrAdresseInconnue = errors.New("adresse inconnue")

var formeRoleProcess = regexp.MustCompile("^[a-z0-9_-]+@[a-z0-9_-]+$")

// EstRoleProcess : true si l'adresse est abregee (role@process).
func EstRoleProcess(s string) bool { return formeRoleProcess.MatchString(s) }

// Annuaire : table de resolution role@process -> Adresse canonique.
type Annuaire struct {
	mu        sync.RWMutex
	canonique map[string]Adresse
}

// NouvelAnnuaire : annuaire vide.
func NouvelAnnuaire() *Annuaire {
	return &Annuaire{canonique: make(map[string]Adresse)}
}

// Enregistrer : lie une adresse abregee a son adresse canonique.
// Le ServiceID canonique DOIT etre l'adresse abregee (v0.5.4 13.2.1) ;
// fail-closed sinon.
func (a *Annuaire) Enregistrer(abrege string, canon Adresse) error {
	if !EstRoleProcess(abrege) {
		return &ErrPaquetInvalide{Motif: "adresse abregee invalide : " + abrege}
	}
	if canon.ServiceID != abrege {
		return &ErrPaquetInvalide{Motif: "ServiceID doit etre role@process"}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.canonique[abrege] = canon
	return nil
}

// Resoudre : adresse abregee -> adresse canonique ; ADRESSE_INCONNUE sinon.
func (a *Annuaire) Resoudre(abrege string) (Adresse, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	adr, ok := a.canonique[abrege]
	if !ok {
		return Adresse{}, ErrAdresseInconnue
	}
	return adr, nil
}

// Consulter : DEMANDE d'annuaire hors tour, reponse INFO (v0.5.3 6.1).
func (a *Annuaire) Consulter(abrege string) (Adresse, bool) {
	adr, err := a.Resoudre(abrege)
	return adr, err == nil
}
