// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Recette de l'adoption du provisionnement (M-COORD-COMMUN-01) :
// cmdProvision délègue au socle coordcommun (NomInstanceValide,
// GenererJeton, ProvisionnerPlan). R-PROV-1..R-PROV-3 : nominal
// (permissions et contenus), double provision refusé sans écrasement,
// nom d'application injectif.
package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func provisionner(t *testing.T, racine, app string) error {
	t.Helper()
	return cmdProvision([]string{
		"-app", app,
		"-machine", "machine-test",
		"-jeton", filepath.Join(racine, "jeton-machine"),
		"-connecteur", "cnx-test",
		"-depart", "app@coord",
		"-config-dir", filepath.Join(racine, "cfg"),
		"-data-dir", filepath.Join(racine, "data"),
	})
}

// R-PROV-1 : nominal — config 0600, jeton client 0600 (hexadécimal,
// 32 octets), dossier de journal 0700, configuration déclarative complète.
func TestProvisionNominal(t *testing.T) {
	racine := t.TempDir()
	if err := provisionner(t, racine, "app1"); err != nil {
		t.Fatalf("provisionnement nominal : %v", err)
	}
	cheminCfg := filepath.Join(racine, "cfg", "app1.json")
	cheminJeton := filepath.Join(racine, "cfg", "app1.jeton")
	for _, c := range []struct {
		chemin string
		mode   os.FileMode
	}{
		{cheminCfg, 0o600},
		{cheminJeton, 0o600},
		{filepath.Join(racine, "data", "app1"), 0o700},
	} {
		info, err := os.Lstat(c.chemin)
		if err != nil {
			t.Fatalf("Lstat %s : %v", c.chemin, err)
		}
		if info.Mode().Perm() != c.mode {
			t.Errorf("%s : permissions %o, attendues %o", c.chemin, info.Mode().Perm(), c.mode)
		}
	}
	jeton, err := os.ReadFile(cheminJeton)
	if err != nil {
		t.Fatalf("jeton client illisible : %v", err)
	}
	if len(jeton) != 64 || strings.ContainsAny(string(jeton), "ghijklmnopqrstuvwxyz/+") {
		t.Errorf("jeton client inattendu : %q", string(jeton))
	}
	b, err := os.ReadFile(cheminCfg)
	if err != nil {
		t.Fatalf("configuration illisible : %v", err)
	}
	var cfg configDeclarative
	if err := json.Unmarshal(b, &cfg); err != nil {
		t.Fatalf("configuration invalide : %v", err)
	}
	if cfg.Journal != filepath.Join(racine, "data", "app1", "journal.jsonl") ||
		cfg.JetonClient != cheminJeton || cfg.Depart != "app@coord" {
		t.Errorf("configuration déclarative incohérente : %+v", cfg)
	}
}

// R-PROV-2 : double provision refusé (aucun écrasement), fichiers intacts.
func TestProvisionDoubleRefuse(t *testing.T) {
	racine := t.TempDir()
	if err := provisionner(t, racine, "app2"); err != nil {
		t.Fatalf("premier provisionnement : %v", err)
	}
	cheminCfg := filepath.Join(racine, "cfg", "app2.json")
	avant, err := os.ReadFile(cheminCfg)
	if err != nil {
		t.Fatalf("configuration illisible : %v", err)
	}
	if err := provisionner(t, racine, "app2"); err == nil {
		t.Fatal("double provisionnement accepté à tort")
	}
	apres, err := os.ReadFile(cheminCfg)
	if err != nil {
		t.Fatalf("configuration illisible : %v", err)
	}
	if string(avant) != string(apres) {
		t.Error("configuration écrasée par le second provisionnement")
	}
}

// R-PROV-3 : nom d'application injectif exigé (NomInstanceValide).
func TestProvisionNomInvalide(t *testing.T) {
	racine := t.TempDir()
	for _, nom := range []string{"../app3", "a/b", ".", ".."} {
		if err := provisionner(t, racine, nom); err == nil {
			t.Errorf("nom %q : provisionnement accepté à tort", nom)
		}
	}
}
