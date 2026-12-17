// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordconnect

import (
    "errors"
    "path/filepath"
    "sync"
    "testing"
    "time"
)

func TestRepriseLocaleTransitions(t *testing.T) {
    j, err := ouvrirJournalAppels(filepath.Join(t.TempDir(), "journal.jsonl"), 4096, 24*time.Hour)
    if err != nil { t.Fatal(err) }
    defer j.fermer()
    r := &RepriseLocale{journal: j}
    charge := []byte(`{"operation":"info"}`)
    hash := EmpreinteReprise(charge)
    e, err := r.Reserver("req-1", hash, charge, "")
    if err != nil || e.Etat != etatReserve { t.Fatalf("réservation: %+v %v", e, err) }
    e2, err := r.Reserver("req-1", hash, charge, "")
    if err != nil || e2.CreeLe != e.CreeLe { t.Fatalf("rejeu: %+v %v", e2, err) }
    autre := []byte(`{"operation":"autre"}`)
    if _, err := r.Reserver("req-1", EmpreinteReprise(autre), autre, ""); !errors.Is(err, ErrRepriseConflit) { t.Fatalf("conflit: %v", err) }
    if _, err := r.Reserver(" ", hash, charge, ""); !errors.Is(err, ErrRepriseCleVide) { t.Fatalf("clé vide: %v", err) }
    if _, err := r.Reserver("req-2", "invalide", charge, ""); !errors.Is(err, ErrRepriseEmpreinte) { t.Fatalf("empreinte: %v", err) }
    if err := r.MarquerEmis("req-1"); err != nil { t.Fatal(err) }
    if err := r.MarquerEmis("req-1"); !errors.Is(err, ErrRepriseTransition) { t.Fatalf("double émission: %v", err) }
    if err := r.Terminer("req-1", etatIncertain, "transport"); err != nil { t.Fatal(err) }
    if err := r.Terminer("req-1", etatRésolu, ""); !errors.Is(err, ErrRepriseTerminale) { t.Fatalf("terminal: %v", err) }
    if len(r.EnAttente()) != 0 { t.Fatal("entrée terminale en attente") }
}

func TestRepriseLocaleConcurrente(t *testing.T) {
    j, err := ouvrirJournalAppels(filepath.Join(t.TempDir(), "journal.jsonl"), 4096, time.Hour)
    if err != nil { t.Fatal(err) }
    defer j.fermer()
    r := &RepriseLocale{journal: j}
    charge := []byte(`{"operation":"info"}`)
    if _, err := r.Reserver("req", EmpreinteReprise(charge), charge, ""); err != nil { t.Fatal(err) }
    var wg sync.WaitGroup
    results := make(chan error, 16)
    for i := 0; i < cap(results); i++ {
        wg.Add(1)
        go func() { defer wg.Done(); results <- r.MarquerEmis("req") }()
    }
    wg.Wait()
    close(results)
    success := 0
    for err := range results {
        if err == nil { success++ } else if !errors.Is(err, ErrRepriseTransition) { t.Fatal(err) }
    }
    if success != 1 { t.Fatalf("%d émissions", success) }
}

func TestAuthentificationJetonVideRefusee(t *testing.T) {
    s := &ServeurDeporte{}
    auth := false
    rep, closed := s.traiter(&requeteLocale{Op: "auth"}, &auth)
    if !closed || auth || rep.OK { t.Fatal("jeton vide accepté") }
}
