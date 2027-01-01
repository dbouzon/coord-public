// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: Apache-2.0

package mission

import _ "embed"

//go:embed missiona.json
var definitionMissionA []byte

// DefinitionMissionA charge et scelle la définition intégrée au binaire.
func DefinitionMissionA() (Definition, error) {
    d, err := ParseDefinition(definitionMissionA)
    if err != nil { return Definition{}, err }
    return Sceller(d)
}
