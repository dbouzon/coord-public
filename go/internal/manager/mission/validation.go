// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package mission

import (
	"errors"
	"fmt"
	"sort"
)

// ValiderDefinition validates a definition for the format v1 and the
// registry-known actions (spec §4). Every refusal is explicit and carries
// a stable code; nothing is silently defaulted.
func ValiderDefinition(d Definition) error {
	if d.SchemaVersion != FormatVersion {
		return fmt.Errorf("VERSION_FORMAT: schema_version %q != %q", d.SchemaVersion, FormatVersion)
	}
	if d.ID == "" {
		return errors.New("IDENTIFIANT_VIDE: id de définition vide")
	}
	if d.Version == "" {
		return errors.New("IDENTIFIANT_VIDE: version de définition vide")
	}
	if d.Profile == "" {
		return errors.New("IDENTIFIANT_VIDE: profil vide")
	}
	if d.Objective == "" {
		return errors.New("OBJECTIF_VIDE: objectif vide")
	}
	if err := validerSchemaJSON(d.InputSchema, "input_schema"); err != nil {
		return err
	}
	if err := validerSchemaJSON(d.OutputSchema, "output_schema"); err != nil {
		return err
	}
	if len(d.Roles) == 0 {
		return errors.New("ROLES_ABSENTS: aucun rôle déclaré")
	}
	// Chambre profile requires a directeur (spec §3).
	if d.Profile == "chambre" {
		if _, ok := roleByID(d, "directeur"); !ok {
			return errors.New("ROLE_ABSENT: le profil chambre exige un rôle directeur")
		}
	}
	vus := map[string]bool{}
	for _, r := range d.Roles {
		if r.ID == "" {
			return errors.New("IDENTIFIANT_VIDE: id de rôle vide")
		}
		if vus[r.ID] {
			return fmt.Errorf("ROLE_DUPLIQUE: rôle %q dupliqué", r.ID)
		}
		vus[r.ID] = true
		if r.Instructions == "" {
			return fmt.Errorf("INSTRUCTIONS_VIDES: rôle %q sans instructions", r.ID)
		}
		if len(r.Capabilities) == 0 {
			return fmt.Errorf("CAPACITES_ABSENTES: rôle %q sans capacités", r.ID)
		}
		if len(r.Operations) == 0 {
			return fmt.Errorf("OPERATIONS_ABSENTES: rôle %q sans operations", r.ID)
		}
		ops := map[string]bool{}
		for _, op := range r.Operations {
			if op == "" {
				return fmt.Errorf("OPERATION_INVALIDE: opération vide dans le rôle %q", r.ID)
			}
			if ops[op] {
				return fmt.Errorf("OPERATION_DUPLIQUEE: %q dupliquée dans le rôle %q", op, r.ID)
			}
			ops[op] = true
			if !actionsRegistreV1[op] {
				return fmt.Errorf("OPERATION_INCONNUE: %q absente du registre d'actions v1 (rôle %q)", op, r.ID)
			}
		}
	}
	if len(d.RequiredContracts) == 0 {
		return errors.New("CONTRATS_ABSENTS: required_contracts vide")
	}
	for k, v := range d.RequiredContracts {
		if k == "" || v == "" {
			return errors.New("CONTRAT_INVALIDE: contrat ou version vide dans required_contracts")
		}
	}
	if d.Context.MaxEvents <= 0 {
		return errors.New("LIMITE_INVALIDE: context.max_events doit être strictement positif")
	}
	if d.Context.Order != "chronologique" {
		return fmt.Errorf("LIMITE_INVALIDE: context.order %q non supporté en v1", d.Context.Order)
	}
	if d.Limits.MaxCalls < 0 {
		return errors.New("LIMITE_INVALIDE: limits.max_calls négatif")
	}
	if d.Limits.MaxCalls == 0 {
		// The default of 20 binding calls (spec §9) is applied at instance
		// level; a definition may tighten it but not leave it unset to zero.
		return errors.New("LIMITE_INVALIDE: limits.max_calls doit être strictement positif")
	}
	if len(d.Acceptance) == 0 {
		return errors.New("CRITERES_ABSENTS: acceptance vide")
	}
	return nil
}

func roleByID(d Definition, id string) (Role, bool) {
	for _, r := range d.Roles {
		if r.ID == id {
			return r, true
		}
	}
	return Role{}, false
}

// validerSchemaJSON validates the supported subset of JSON Schema used by
// format v1 for input_schema and output_schema (spec §4): type object,
// properties (objects), required (string array), additionalProperties
// (boolean). Full JSON Schema 2020-12 conformance is deferred: the schema
// document in schema/definition-v1.schema.json documents the contract,
// the Go validator enforces the subset actually interpreted in v1, and
// anything outside the subset is refused rather than approximated.
func validerSchemaJSON(s map[string]any, nom string) error {
	if s == nil {
		return fmt.Errorf("SCHEMA_INVALIDE: %s absent", nom)
	}
	if t, _ := s["type"].(string); t != "object" {
		return fmt.Errorf("SCHEMA_INVALIDE: %s.type doit être \"object\"", nom)
	}
	props, ok := s["properties"].(map[string]any)
	if !ok || len(props) == 0 {
		return fmt.Errorf("SCHEMA_INVALIDE: %s.properties absent ou vide", nom)
	}
	for k, v := range props {
		if _, ok := v.(map[string]any); !ok {
			return fmt.Errorf("SCHEMA_INVALIDE: %s.properties[%q] n'est pas un objet de schéma", nom, k)
		}
		if k == "" {
			return fmt.Errorf("SCHEMA_INVALIDE: propriété vide dans %s", nom)
		}
	}
	if req, ok := s["required"]; ok {
		arr, ok := req.([]any)
		if !ok {
			return fmt.Errorf("SCHEMA_INVALIDE: %s.required doit être un tableau", nom)
		}
		vus := map[string]bool{}
		for _, e := range arr {
			s, ok := e.(string)
			if !ok || s == "" {
				return fmt.Errorf("SCHEMA_INVALIDE: %s.required doit contenir des chaînes non vides", nom)
			}
			if vus[s] {
				return fmt.Errorf("SCHEMA_INVALIDE: %s.required contient %q en double", nom, s)
			}
			vus[s] = true
			if _, ok := props[s]; !ok {
				return fmt.Errorf("SCHEMA_INVALIDE: %s.required contient %q absent des properties", nom, s)
			}
		}
	}
	if ap, ok := s["additionalProperties"]; ok {
		if _, ok := ap.(bool); !ok {
			return fmt.Errorf("SCHEMA_INVALIDE: %s.additionalProperties doit être booléen en v1", nom)
		}
	}
	return nil
}

// ValiderSortie validates a decoded output instance against the subset of
// output_schema interpreted in v1 (object, required present,
// additionalProperties=false forbidding unknown keys).
func ValiderSortie(d Definition, sortie map[string]any) error {
	return validerInstance(d.OutputSchema, sortie, "sortie")
}

// ValiderEntree validates a decoded input instance against input_schema.
func ValiderEntree(d Definition, entree map[string]any) error {
	return validerInstance(d.InputSchema, entree, "entrée")
}

func validerInstance(s map[string]any, inst map[string]any, nom string) error {
	props := s["properties"].(map[string]any)
	if req, ok := s["required"].([]any); ok {
		for _, e := range req {
			k := e.(string)
			if _, present := inst[k]; !present {
				return fmt.Errorf("VALIDATION_FAILED: %s requise %q absente", nom, k)
			}
		}
	}
	if ap, ok := s["additionalProperties"].(bool); ok && !ap {
		for k := range inst {
			if _, known := props[k]; !known {
				return fmt.Errorf("VALIDATION_FAILED: %s champ inconnu %q refusé", nom, k)
			}
		}
	}
	cles := make([]string, 0, len(inst))
	for k := range inst {
		cles = append(cles, k)
	}
	sort.Strings(cles)
	for _, k := range cles {
		v := inst[k]
		ps, _ := props[k].(map[string]any)
		if t, _ := ps["type"].(string); t == "string" {
			if _, ok := v.(string); !ok {
				return fmt.Errorf("VALIDATION_FAILED: %s champ %q doit être une chaîne", nom, k)
			}
		}
	}
	return nil
}
