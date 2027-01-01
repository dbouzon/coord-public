// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: Apache-2.0

package mission

import (
    "os"
    "path/filepath"
    "testing"
)

func TestRegistreExistantPerteRefusee(t *testing.T) {
    chemin := filepath.Join(t.TempDir(), "absent.sqlite")
    if _, err := OuvrirRegistreMetierExistant(chemin); err == nil { t.Fatal("registre absent accepté") }
    if _, err := os.Stat(chemin); !os.IsNotExist(err) { t.Fatal("registre recréé") }
    if err := os.WriteFile(chemin, nil, 0600); err != nil { t.Fatal(err) }
    if _, err := OuvrirRegistreMetierExistant(chemin); err == nil { t.Fatal("registre vide accepté") }
}
