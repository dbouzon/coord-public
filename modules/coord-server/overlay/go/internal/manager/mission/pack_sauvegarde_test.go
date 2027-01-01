// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package mission

import (
    "os"
    "path/filepath"
    "testing"
)

// Backup is taken only after closing SQLite. A live file copy could
// omit WAL transactions.
func TestPackSauvegardeRegistreFerme(t *testing.T) {
    dir := t.TempDir()
    chemin := filepath.Join(dir, "registre.sqlite")
    r, err := OuvrirRegistreMetier(chemin)
    if err != nil { t.Fatal(err) }
    if _, err := r.Enregistrer("owner", "key", "fingerprint", "job", "RUNNING", nil); err != nil {
        r.Fermer()
        t.Fatal(err)
    }
    if err := r.Fermer(); err != nil { t.Fatal(err) }
    data, err := os.ReadFile(chemin)
    if err != nil { t.Fatal(err) }
    restored := filepath.Join(dir, "restored.sqlite")
    if err := os.WriteFile(restored, data, 0600); err != nil { t.Fatal(err) }
    rr, err := OuvrirRegistreMetierExistant(restored)
    if err != nil { t.Fatal(err) }
    defer rr.Fermer()
    result, err := rr.Lookup("owner", "key", "fingerprint")
    if err != nil || result.Code != LookupTrouve || result.JobID != "job" {
        t.Fatalf("restauration : %+v, %v", result, err)
    }
}
