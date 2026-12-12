// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0000-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// M-COORD-CACHE-AUTO-01 : le jeton __COORD_VERSION__ de index.html
// est remplace a chaque service par la version reelle (date + sha
// court de la release). Un deploiement suffit donc a rafraichir le
// cache navigateur, sans edition manuelle des liens CSS/JS.

func TestVersionFrontJetonsRemplaces(t *testing.T) {
	dir := t.TempDir()
	release := filepath.Join(dir, "release-actuelle.txt")
	const exemple = "RELEASE ACTUELLE — coord.anhydra.fr — 2026-12-07\n" +
		"=======================================================\n" +
		"Release      : abcdef0123456789abcdef0123456789abcdef01\n"
	if err := os.WriteFile(release, []byte(exemple), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("COORD_RELEASE_FICHIER", release)
	index := "<!doctype html><script src=\"js/app.js?v=__COORD_VERSION__\"></script>" +
		"<link href=\"style.css?v=__COORD_VERSION__\">"
	front := filepath.Join(dir, "front")
	if err := os.Mkdir(front, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(front, "index.html"), []byte(index), 0644); err != nil {
		t.Fatal(err)
	}
	g := &gateway{frontDir: front}
	corps, err := g.chargementIndex()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(corps, "__COORD_VERSION__") {
		t.Fatalf("jeton non remplace : %s", corps)
	}
	if strings.Count(corps, "2026-12-07-abcdef01") != 2 {
		t.Fatalf("version attendue absente : %s", corps)
	}
}

// Repli fail-closed : fichier de release absent -> suffixe "0".
func TestVersionFrontRepli(t *testing.T) {
	t.Setenv("COORD_RELEASE_FICHIER", filepath.Join(t.TempDir(), "inconnu.txt"))
	g := &gateway{}
	if v := g.versionFront(); v != "0" {
		t.Fatalf("versionFront = %q, attendu 0", v)
	}
}
