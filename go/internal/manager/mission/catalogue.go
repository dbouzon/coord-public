// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package mission

import (
	"errors"
	"fmt"
	"sync"
)

// StatutDisponibilite is the availability status of a definition version,
// kept SEPARATELY from the immutable content (spec §14): the content stays
// auditable forever, only the availability is a local, revisioned state.
type StatutDisponibilite string

const (
	StatutBrouillon StatutDisponibilite = "brouillon"
	StatutApprouvee StatutDisponibilite = "approuvee"
	StatutRevoquee  StatutDisponibilite = "revoquee"
)

// StatutDisponibiliteInfo records the availability revision trail (spec
// §14: revision, author, motif and date; authorship is opaque here, the
// callers carry the authenticated identity).
type StatutDisponibiliteInfo struct {
	Statut   StatutDisponibilite
	Revision int
	Auteur   string
	Motif    string
}

// Erreurs du catalogue.
var (
	ErrDefinitionInconnue = errors.New("NOT_FOUND: définition inconnue dans le catalogue")
	ErrDejaPresente       = errors.New("CONFLICT_REQUEST_ID: définition déjà présente à cette version")
	ErrStatutInvalide     = errors.New("INVALID_STATE: transition de disponibilité refusée")
)

// Catalogue is the in-memory definition catalogue of Lot 1 (spec §4, §14).
// Persistence (SQLite, spec §8), provenance and signature policy come in
// later lots; Lot 1 demonstrates creation, approval, revocation and the
// rule that a revoked version cannot be re-activated (spec §14).
type Catalogue struct {
	mu          sync.Mutex
	definitions map[string]map[string]Definition // id -> version -> contenu
	statuts     map[string]map[string]StatutDisponibiliteInfo
}

func NouveauCatalogue() *Catalogue {
	return &Catalogue{
		definitions: map[string]map[string]Definition{},
		statuts:     map[string]map[string]StatutDisponibiliteInfo{},
	}
}

// CreerDefinition seals, validates and registers a definition as a draft
// (brouillon). Creating never approves (spec §14) and never launches
// anything (spec §10).
func (c *Catalogue) CreerDefinition(d Definition) error {
	if err := ValiderDefinition(d); err != nil {
		return err
	}
	if d.Empreinte != "" {
		if err := Verifier(d); err != nil {
			return err
		}
	} else {
		sc, err := Sceller(d)
		if err != nil {
			return err
		}
		d = sc
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.definitions[d.ID]; !ok {
		c.definitions[d.ID] = map[string]Definition{}
		c.statuts[d.ID] = map[string]StatutDisponibiliteInfo{}
	}
	if _, ok := c.definitions[d.ID][d.Version]; ok {
		return fmt.Errorf("%w: %s@%s", ErrDejaPresente, d.ID, d.Version)
	}
	c.definitions[d.ID][d.Version] = d
	c.statuts[d.ID][d.Version] = StatutDisponibiliteInfo{Statut: StatutBrouillon, Revision: 1, Auteur: "local"}
	return nil
}

// Obtenir returns the sealed definition (immutable content, audit
// regardless of availability, spec §14) and its current availability.
func (c *Catalogue) Obtenir(id, version string) (Definition, StatutDisponibiliteInfo, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	parVersion, ok := c.definitions[id]
	if !ok {
		return Definition{}, StatutDisponibiliteInfo{}, fmt.Errorf("%w: %s@%s", ErrDefinitionInconnue, id, version)
	}
	d, ok := parVersion[version]
	if !ok {
		return Definition{}, StatutDisponibiliteInfo{}, fmt.Errorf("%w: %s@%s", ErrDefinitionInconnue, id, version)
	}
	return d, c.statuts[id][version], nil
}

// Approuver approves a verified draft. Only a brouillon can be approved;
// approval never follows automatically from creation or import (spec §14).
func (c *Catalogue) Approuver(id, version, auteur string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	d, ok := c.definitions[id][version]
	if !ok {
		return fmt.Errorf("%w: %s@%s", ErrDefinitionInconnue, id, version)
	}
	if err := Verifier(d); err != nil {
		return err
	}
	st := c.statuts[id][version]
	if st.Statut != StatutBrouillon {
		return fmt.Errorf("%w: %s@%s est %s, seule un brouillon peut être approuvée", ErrStatutInvalide, id, version, st.Statut)
	}
	st.Revision++
	st.Statut = StatutApprouvee
	st.Auteur = auteur
	c.statuts[id][version] = st
	return nil
}

// Revoquer revokes a definition version. A revoked version cannot be
// re-activated (spec §14, v1.2): publishing goes through a new version.
func (c *Catalogue) Revoquer(id, version, auteur, motif string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.definitions[id][version]; !ok {
		return fmt.Errorf("%w: %s@%s", ErrDefinitionInconnue, id, version)
	}
	st := c.statuts[id][version]
	if st.Statut == StatutRevoquee {
		return fmt.Errorf("%w: %s@%s déjà révoquée (non réactivable en v1)", ErrStatutInvalide, id, version)
	}
	if st.Statut != StatutApprouvee {
		return fmt.Errorf("%w: %s@%s est %s, seule une version approuvée peut être révoquée", ErrStatutInvalide, id, version, st.Statut)
	}
	st.Revision++
	st.Statut = StatutRevoquee
	st.Auteur = auteur
	st.Motif = motif
	c.statuts[id][version] = st
	return nil
}
