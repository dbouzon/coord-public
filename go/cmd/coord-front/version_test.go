// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLireVersion(t *testing.T) {
	f := filepath.Join(t.TempDir(), "release-actuelle.txt")
	const exemple = "RELEASE ACTUELLE — coord.anhydra.fr — 2026-11-30\n" +
		"=================================================\n\n" +
		"Release      : 68612d31a45092527d21f912d41c9604188152cb\n" +
		"Front servi  : /srv/coord/private/fronts/68612d31/front-auto-20261130-1050\n"
	if err := os.WriteFile(f, []byte(exemple), 0600); err != nil {
		t.Fatal(err)
	}
	version, date := lireVersion(f)
	if version != "V68612d31" {
		t.Fatalf("version = %q, attendu V68612d31", version)
	}
	if date != "2026-11-30" {
		t.Fatalf("date = %q, attendu 2026-11-30", date)
	}
}

func TestLireVersionAbsent(t *testing.T) {
	version, date := lireVersion(filepath.Join(t.TempDir(), "inconnu.txt"))
	if version != "" || date != "" {
		t.Fatalf("attendu vide, obtenu (%q, %q)", version, date)
	}
}
