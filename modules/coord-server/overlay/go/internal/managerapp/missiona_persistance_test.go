// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package managerapp

import (
    "os"
    "path/filepath"
    "strings"
    "testing"
    "time"
)

func TestMissionARestaurationEtatEtLivrable(t *testing.T) {
    t.Setenv("COORD_BRIDGE_JETON", "test")
    racine := t.TempDir()
    script := scriptActeurSimule(t)
    moteur := nouveauMissionAJobsAvec(script, racine, time.Hour, time.Hour)
    defer close(moteur.arret)
    id, err := moteur.lancerInterne(defautsMissionA())
    if err != nil { t.Fatal(err) }
    limite := time.Now().Add(5*time.Second)
    for {
        moteur.mu.Lock()
        fini := moteur.jobs[id].Etat != "EN_COURS"
        moteur.mu.Unlock()
        if fini { break }
        if time.Now().After(limite) { t.Fatal("job non terminé") }
        time.Sleep(10*time.Millisecond)
    }
    restaure := nouveauMissionAJobsAvec(script, racine, time.Hour, time.Hour)
    defer close(restaure.arret)
    if restaure.recuperationErr != nil { t.Fatal(restaure.recuperationErr) }
    job := restaure.jobs[id]
    if job == nil || job.Etat != "TERMINEE" { t.Fatalf("job non restauré: %+v", job) }
    b, err := os.ReadFile(filepath.Join(job.dossier, "livrable.txt"))
    if err != nil || !strings.Contains(string(b), "livrable simule") { t.Fatalf("livrable: %s %v", b, err) }
}

func TestMissionAEtatInterrompuSansRejeu(t *testing.T) {
    racine := t.TempDir()
    moteur := &missionAJobs{racine:racine}
    id := strings.Repeat("a", 32)
    if err := moteur.sauverEtat(&missionAJob{ID:id, Etat:"EN_COURS", Code:-1}); err != nil { t.Fatal(err) }
    restaure := nouveauMissionAJobsAvec("", racine, time.Hour, time.Hour)
    defer close(restaure.arret)
    if restaure.recuperationErr != nil || restaure.jobs[id] == nil || restaure.jobs[id].Etat != "INTERROMPUE" {
        t.Fatalf("restauration: %v %+v", restaure.recuperationErr, restaure.jobs[id])
    }
}
