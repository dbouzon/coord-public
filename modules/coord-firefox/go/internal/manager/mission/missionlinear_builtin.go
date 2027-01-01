// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package mission

import _ "embed"

//go:embed missionlinear.json
var definitionMissionLinear []byte

// DefinitionMissionLinear charge et scelle la définition intégrée au binaire.
func DefinitionMissionLinear() (Definition, error) {
    d, err := ParseDefinition(definitionMissionLinear)
    if err != nil { return Definition{}, err }
    return Sceller(d)
}

