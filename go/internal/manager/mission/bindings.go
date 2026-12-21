// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package mission

import (
	"errors"
	"fmt"
	"strings"
)

// prefixesSecrets are raw-secret prefixes that MUST never appear in a
// binding (spec §3, §9: raw secrets are refused, only references to the
// protected secret store are accepted).
var prefixesSecrets = []string{"sk-", "AIza", "ghp_", "github_pat_", "xoxb-", "Bearer "}

// Affectation binds a definition role to a local connector, model and
// secret REFERENCE configured on the server (spec §3). The secret itself
// stays in the protected store.
type Affectation struct {
	Role         string   `json:"role"`
	Connecteur   string   `json:"connecteur"`
	Modele       string   `json:"modele"`
	RefSecret    string   `json:"ref_secret"`
	Destinations []string `json:"destinations"`
	Limits       Limits   `json:"limites"`
}

// RevisionAffectations is a local binding revision (spec §3, §6): it never
// modifies the definition, and the (scope, definition id, version) it
// binds to is frozen in the revision.
type RevisionAffectations struct {
	ID                string        `json:"id"`
	DefinitionID      string        `json:"definition_id"`
	DefinitionVersion string        `json:"definition_version"`
	Affectations      []Affectation `json:"affectations"`
}

// ValiderAffectations validates a binding revision against the definition
// it claims to bind: every affected role exists exactly once, no role of
// the definition is silently rebound elsewhere, the secret reference is a
// reference and not a raw secret, and destinations are explicit https
// URLs (spec §3, §9).
func ValiderAffectations(d Definition, r RevisionAffectations) error {
	if r.ID == "" {
		return errors.New("IDENTIFIANT_VIDE: id de révision d'affectations vide")
	}
	if r.DefinitionID != d.ID || r.DefinitionVersion != d.Version {
		return fmt.Errorf("REFERENCE_INVALIDE: la révision %q vise %s@%s, pas %s@%s",
			r.ID, r.DefinitionID, r.DefinitionVersion, d.ID, d.Version)
	}
	if len(r.Affectations) == 0 {
		return errors.New("AFFECTATIONS_ABSENTES: révision sans affectation")
	}
	if err := Verifier(d); err != nil {
		return err
	}
	vus := map[string]bool{}
	for _, a := range r.Affectations {
		if _, ok := roleByID(d, a.Role); !ok {
			return fmt.Errorf("REFERENCE_INVALIDE: rôle %q absent de la définition %s@%s", a.Role, d.ID, d.Version)
		}
		if vus[a.Role] {
			return fmt.Errorf("AFFECTATION_DUPLIQUEE: rôle %q affecté deux fois", a.Role)
		}
		vus[a.Role] = true
		if a.Connecteur == "" {
			return fmt.Errorf("AFFECTATION_INVALIDE: connecteur vide pour le rôle %q", a.Role)
		}
		if a.Modele == "" {
			return fmt.Errorf("AFFECTATION_INVALIDE: modèle vide pour le rôle %q", a.Role)
		}
		if a.RefSecret == "" {
			return fmt.Errorf("AFFECTATION_INVALIDE: référence de secret vide pour le rôle %q", a.Role)
		}
		for _, p := range prefixesSecrets {
			if strings.HasPrefix(a.RefSecret, p) {
				return fmt.Errorf("SECRET_BRUT: ref_secret du rôle %q semble être un secret brut (préfixe %q)", a.Role, p)
			}
		}
		if strings.ContainsAny(a.RefSecret, " \t\n") {
			return fmt.Errorf("SECRET_BRUT: ref_secret du rôle %q contient des espaces", a.Role)
		}
		if len(a.Destinations) == 0 {
			return fmt.Errorf("AFFECTATION_INVALIDE: destinations vides pour le rôle %q (liste vide = aucun droit, refus explicite)", a.Role)
		}
		for _, dst := range a.Destinations {
			if !strings.HasPrefix(dst, "https://") && !strings.HasPrefix(dst, "http://localhost") && !strings.HasPrefix(dst, "http://127.0.0.1") {
				return fmt.Errorf("DESTINATION_INVALIDE: destination %q du rôle %q hors https (loopback toléré en local)", dst, a.Role)
			}
		}
		if a.Limits.MaxCalls < 0 {
			return fmt.Errorf("LIMITE_INVALIDE: limites.max_calls négatif pour le rôle %q", a.Role)
		}
	}
	return nil
}
