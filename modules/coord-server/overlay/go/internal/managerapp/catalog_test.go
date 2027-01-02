// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package managerapp

import (
    "os"
    "path/filepath"
    "testing"
)

// The catalog refers to sources in this checkout, not a remote release.
func TestCatalogSourcesExist(t *testing.T) {
    seen := make(map[string]bool)
    for _, entry := range catalog {
        if entry.ID == "" || seen[entry.ID] {
            t.Errorf("empty or duplicate catalog ID: %q", entry.ID)
        }
        seen[entry.ID] = true
        if entry.Path == "" || !filepath.IsLocal(entry.Path) {
            t.Errorf("%s: invalid source path %q", entry.ID, entry.Path)
            continue
        }
        path := filepath.Join("..", "..", "..", filepath.FromSlash(entry.Path))
        if _, err := os.Stat(path); err != nil {
            t.Errorf("%s: source %q unavailable: %v", entry.ID, entry.Path, err)
        }
    }
}
