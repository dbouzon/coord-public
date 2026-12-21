// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package mission

import (
	"encoding/json"
	"errors"
	"fmt"

	"coordengine/internal/jcs"
)

// EmpreinteDefinition computes the SHA-256 fingerprint of the canonical
// (RFC 8785) JSON form of the definition content WITHOUT the empreinte
// field (spec §4). Documents that cannot be canonicalised are refused,
// never approximated (jcs.ErrNombreNonCanonique propagates).
func EmpreinteDefinition(d Definition) (string, error) {
	m, err := definitionEnMap(d)
	if err != nil {
		return "", err
	}
	delete(m, "empreinte")
	fp, err := jcs.Fingerprint(m)
	if err != nil {
		if errors.Is(err, jcs.ErrNombreNonCanonique) {
			return "", fmt.Errorf("NON_CANONIQUE: %w", err)
		}
		return "", fmt.Errorf("EMPREINTE_INDISPONIBLE: %w", err)
	}
	return fp, nil
}

func definitionEnMap(d Definition) (map[string]any, error) {
	raw, err := json.Marshal(d)
	if err != nil {
		return nil, fmt.Errorf("SERIALISATION: %w", err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("SERIALISATION: %w", err)
	}
	return m, nil
}

// Sceller returns a copy of the definition with its fingerprint set.
// The fingerprint is stored alongside the content and verified on read;
// a mismatch means the content is not what was approved (spec §14).
func Sceller(d Definition) (Definition, error) {
	if d.Empreinte != "" {
		return d, errors.New("CONFLICT: empreinte déjà scellée")
	}
	fp, err := EmpreinteDefinition(d)
	if err != nil {
		return d, err
	}
	d.Empreinte = fp
	return d, nil
}

// Verifier controls the fingerprint of a sealed definition against its
// content (spec §14: import and approval re-check status and fingerprint).
func Verifier(d Definition) error {
	if d.Empreinte == "" {
		return errors.New("EMPREINTE_ABSENTE: définition non scellée")
	}
	fp, err := EmpreinteDefinition(d)
	if err != nil {
		return err
	}
	if fp != d.Empreinte {
		return errors.New("EMPREINTE_DIVERGENTE: le contenu ne correspond pas à l'empreinte scellée")
	}
	return nil
}
