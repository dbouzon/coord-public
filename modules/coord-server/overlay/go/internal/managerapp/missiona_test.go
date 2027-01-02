// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package managerapp

import (
    "net/http"
    "net/http/httptest"
    "os"
    "path/filepath"
    "strings"
    "testing"
    "time"
)

func TestMissionAConfiguration(t *testing.T) {
    c := defautsMissionA()
    if validerMissionA(c) { t.Fatal("les modèles et le thème sont obligatoires") }
    c.Theme = "Thème"
    c.Modeles = map[string]string{"proposant":"a", "ameliorateur":"b", "evaluateur":"c"}
    if !validerMissionA(c) { t.Fatal("configuration valide refusée") }
    c.Timeout = 6
    if validerMissionA(c) { t.Fatal("timeout supérieur à 5 s accepté") }
}

func TestMissionANonConfiguree(t *testing.T) {
    j := nouveauMissionAJobs("", "")
    req := httptest.NewRequest(http.MethodGet, "/api/missions/missiona", nil)
    w := httptest.NewRecorder()
    j.servir(w, req)
    if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "mission-a") {
        t.Fatalf("catalogue indisponible : %d %s", w.Code, w.Body.String())
    }
    req = httptest.NewRequest(http.MethodPost, "/api/missions/missiona",
        strings.NewReader(`{"theme":"t","modeles":{"proposant":"a","ameliorateur":"b","evaluateur":"c"}}`))
    w = httptest.NewRecorder()
    j.servir(w, req)
    if w.Code != http.StatusServiceUnavailable { t.Fatalf("lancement non configuré : %d", w.Code) }
}

// TestMissionARetentionPurge : un job terminal voit son dossier purge au-dela
// de la retention ; le job reste interrogeable (id, etat, code) sans fichiers.
func TestMissionARetentionPurge(t *testing.T) {
    racine := t.TempDir()
    j := nouveauMissionAJobsAvec("", racine, 30*time.Millisecond, 5*time.Millisecond)
    defer close(j.arret)
    job := &missionAJob{ID: "abc", Etat: "TERMINEE", Code: 0, dossier: filepath.Join(racine, "abc"), fin: time.Now().UTC()}
    if err := os.MkdirAll(job.dossier, 0o700); err != nil { t.Fatal(err) }
    if err := os.WriteFile(filepath.Join(job.dossier, "livrable.txt"), []byte("x"), 0o600); err != nil { t.Fatal(err) }
    j.mu.Lock()
    j.jobs["abc"] = job
    j.mu.Unlock()
    time.Sleep(120 * time.Millisecond)
    j.mu.Lock()
    purge := j.jobs["abc"].dossier == ""
    j.mu.Unlock()
    if !purge {
        t.Fatalf("dossier non purge au-dela de la retention")
    }
    if _, err := os.Stat(filepath.Join(racine, "abc")); !os.IsNotExist(err) {
        t.Fatalf("fichiers encore presents sur disque apres purge")
    }
}
