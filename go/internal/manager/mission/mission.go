// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Package mission implements the domain core of the Coord Manager Mission
// submodule (SPEC-COORD-MISSION-01 v1.2, Lot 1): the versioned mission
// definition format v1, its strict validation, the SHA-256 fingerprint of
// the canonical JSON content (RFC 8785 through internal/jcs), the local
// binding revisions (role to connector/model/secret-reference, never a
// raw secret), and the in-memory catalogue with availability status kept
// separately from the immutable content.
//
// Lot 1 scope is deliberately local and simulated: no network, no API key,
// no second governance engine (coordengine remains the governance engine);
// persistence (SQLite, spec §8) and workers (spec §13) come in later lots.
package mission

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
)

// Format v1 (definition schema v1, spec §4).
const FormatVersion = "1"

// Registry of logical actions, versioned with the format (spec §4):
// values are local Mission actions, never wire opcodes.
var actionsRegistreV1 = map[string]bool{
	"soumettre_proposition": true,
	"soumettre_livrable":    true,
	"deposer_avis":          true,
	"echanger":              true,
}

// Definition is the immutable content of a mission definition (spec §3).
// The fingerprint is computed over the JSON content WITHOUT the empreinte
// field (spec §4) and stored alongside, never inside the canonicalised
// content.
type Definition struct {
	SchemaVersion     string            `json:"schema_version"`
	ID                string            `json:"id"`
	Version           string            `json:"version"`
	Profile           string            `json:"profile"`
	Objective         string            `json:"objective"`
	InputSchema       map[string]any    `json:"input_schema"`
	OutputSchema      map[string]any    `json:"output_schema"`
	Roles             []Role            `json:"roles"`
	RequiredContracts map[string]string `json:"required_contracts"`
	Context           ContextPolicy     `json:"context"`
	Limits            Limits            `json:"limits"`
	Acceptance        []string          `json:"acceptance"`
	Empreinte         string            `json:"empreinte,omitempty"`
}

// Role is a role declared inside a definition (spec §3): capabilities are
// mission labels to be reconciled with adapter-exposed capabilities;
// operations are explicit, deduplicated, registry-known actions.
type Role struct {
	ID           string   `json:"id"`
	Instructions string   `json:"instructions"`
	Capabilities []string `json:"capabilities"`
	Operations   []string `json:"operations"`
}

// ContextPolicy is the declarative context policy (spec §4).
type ContextPolicy struct {
	MaxEvents      int    `json:"max_events"`
	Order          string `json:"order"`
	MarkTruncation bool   `json:"mark_truncation"`
}

// Limits carries the per-instance limits declared by the definition
// (spec §3, §17). Negative values MUST be refused.
type Limits struct {
	MaxCalls int `json:"max_calls"`
}

// decodeDefinitionStrict decodes a definition refusing unknown fields
// (format v1, spec §4) so that any future extension goes through a new
// schema version.
func decodeDefinitionStrict(data []byte) (Definition, error) {
	var d Definition
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		return d, fmt.Errorf("CHAMP_INCONNU: %w", err)
	}
	// A second JSON value after the document is a format error.
	if dec.More() {
		return d, errors.New("CHAMP_INCONNU: contenu supplémentaire après le document")
	}
	return d, nil
}

// ParseDefinition decodes and validates a definition document (format v1).
func ParseDefinition(data []byte) (Definition, error) {
	d, err := decodeDefinitionStrict(data)
	if err != nil {
		return d, err
	}
	if err := ValiderDefinition(d); err != nil {
		return d, err
	}
	return d, nil
}
