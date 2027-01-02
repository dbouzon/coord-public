
// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package managerapp

// CatalogEntry describes source components, including libraries that are not
// yet independently installable. A repository commit is not a module release.
type CatalogEntry struct {
	ID string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
	Kind string `json:"kind"`
	Installable bool `json:"installable"`
}

var catalog = []CatalogEntry{
	{"missiona", "COORD Mission A", "coord-mission/missiona.py", "mission", false},
	{"engine", "COORD Engine", "go", "moteur", false},
	{"pilot", "COORD Pilot", "pilot", "service", false},
	{"front", "COORD Front", "front", "interface", false},
	{"mcp", "COORD MCP", "mcp", "connecteur", false},
	{"a2a", "COORD A2A", "coord-a2a", "connecteur", false},
	{"llmbridge", "COORD Bridge", "coord-bridge", "passerelle", false},
	{"rail", "COORD Rail", "coord-rail", "bibliotheque", false},
	{"lang", "COORD Lang", "coord-lang", "bibliotheque", false},
	{"openapi", "COORD OpenAPI", "docs/catalogue/api.json", "catalogue", false},
}

type Installed struct {
	ID string `json:"id"`
	Version string `json:"version"`
	Commit string `json:"commit"`
}

