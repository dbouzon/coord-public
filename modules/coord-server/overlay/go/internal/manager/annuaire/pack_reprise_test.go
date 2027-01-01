// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package annuaire

import (
    "encoding/json"
    "os"
    "path/filepath"
    "testing"

    commun "coordengine/internal/annuaire"
)

// Verify directory HELLO authorization and configuration recovery using
// the Manager assembly and a persistent registry. The allocator is simulated.
func TestPackAnnuaireReprise(t *testing.T) {
    dir := t.TempDir()
    cfg := configTest()
    cfg.Chemin = filepath.Join(dir, "annuaire.db")
    droit := cfg.Droits["agent@process"]
    droit.Lecture = true
    cfg.Droits["agent@process"] = droit
    svc, err := Démarrer(cfg, &allocateurTest{})
    if err != nil { t.Fatal(err) }
    backup := filepath.Join(dir, "config.json")
    if err := svc.SauverConfiguration(backup); err != nil { t.Fatal(err) }
    if err := svc.Arrêter(); err != nil { t.Fatal(err) }

    raw, err := os.ReadFile(backup)
    if err != nil { t.Fatal(err) }
    restored, err := DecoderConfig(raw)
    if err != nil { t.Fatal(err) }
    svc, err = Démarrer(restored, &allocateurTest{})
    if err != nil { t.Fatal(err) }
    defer svc.Arrêter()
    payload := `{"extension":"coord.directory.v1","operation":"hello","request_id":"pack-hello"}`
    response, handled := svc.Registre().TraiterDemande(payload, "pack-hello", "agent@process")
    var hello commun.Reponse
    if !handled || json.Unmarshal([]byte(response), &hello) != nil || hello.Code != commun.CodeOK || hello.Operation != "hello.result" || len(hello.Participants) == 0 {
        t.Fatalf("HELLO autorisé invalide : %s", response)
    }
    response, handled = svc.Registre().TraiterDemande(payload, "pack-hello", "inconnu@process")
    var denied commun.ReponseErreur
    if !handled || json.Unmarshal([]byte(response), &denied) != nil || denied.Code == commun.CodeOK || denied.Code == "" {
        t.Fatalf("HELLO sans droit accepté : %s", response)
    }
}
