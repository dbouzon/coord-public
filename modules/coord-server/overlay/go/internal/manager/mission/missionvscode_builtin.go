// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package mission

import _ "embed"

//go:embed missionvscode.json
var definitionMissionVscode []byte

// DefinitionMissionVscode charge et scelle la définition intégrée au binaire.
func DefinitionMissionVscode() (Definition, error) {
    d, err := ParseDefinition(definitionMissionVscode)
    if err != nil { return Definition{}, err }
    return Sceller(d)
}
