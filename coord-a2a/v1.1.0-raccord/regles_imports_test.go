// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// M-COORD-A2A-CONSOL-01, preuve V-D : règles structurelles R1..R4 de la
// spec §3 testées mécaniquement. L'architecture en couches est un invariant
// testé, pas une intention : tout échec ici est un échec de mission.
package a2a

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const moduleA2A = "github.com/dbouzon/coord-public/coord-a2a"

// paquetsNoyau : racine du module + socle + runner (couche autonome).
var paquetsNoyau = []string{".", "socle", "runner"}

// paquetsAgents : couche agents (au-dessus du noyau).
var paquetsAgents = []string{"mistral", "claudecode", "agents", "cmd"}

// importsDePaquet : tous les imports (fichiers .go, tests compris) d'un
// répertoire du module, par analyse syntaxique (go/parser, sans build).
func importsDePaquet(t *testing.T, dir string) []string {
	t.Helper()
	var imports []string
	fset := token.NewFileSet()
	entrees, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("lecture %s : %v", dir, err)
	}
	for _, e := range entrees {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, e.Name()), nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse %s : %v", e.Name(), err)
		}
		for _, imp := range f.Imports {
			imports = append(imports, strings.Trim(imp.Path.Value, `"`))
		}
	}
	return imports
}

// importsDeSousArbre : imports de tous les paquets d'un sous-arborescence
// (cmd/ contient plusieurs CLI).
func importsDeSousArbre(t *testing.T, racine string) []string {
	t.Helper()
	var imports []string
	err := filepath.WalkDir(racine, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".go") {
			return nil
		}
		fset := token.NewFileSet()
		f, perr := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if perr != nil {
			return perr
		}
		for _, imp := range f.Imports {
			imports = append(imports, strings.Trim(imp.Path.Value, `"`))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("parcours %s : %v", racine, err)
	}
	return imports
}

// TestR1_NoyauNImporteJamaisCoordengine : aucun paquet du noyau (racine,
// socle, runner) n.importe jamais le moteur COORD (coordengine/*).
func TestR1_NoyauNImporteJamaisCoordengine(t *testing.T) {
	for _, dir := range paquetsNoyau {
		for _, imp := range importsDePaquet(t, dir) {
			if strings.HasPrefix(imp, "coordengine") {
				t.Errorf("R1 violée : paquet noyau %q importe %q", dir, imp)
			}
		}
	}
}

// TestR2_AgentsNImportentJamaisCoordengineInternal : la couche agents
// n'importe que l'API publique github.com/dbouzon/coord-public/coord-a2a/connecteursapi, jamais un
// package internal (github.com/dbouzon/coord-public/coord-a2a/internal).
func TestR2_AgentsNImportentJamaisCoordengineInternal(t *testing.T) {
	for _, dir := range paquetsAgents {
		for _, imp := range importsDeSousArbre(t, dir) {
			if strings.HasPrefix(imp, "coordengine/internal") {
				t.Errorf("R2 violée : paquet agents %q importe %q", dir, imp)
			}
		}
	}
}

// TestR3_MoteurNImporteQueLeNoyau : dans le monorepo COORD, le pont moteur
// go/internal/a2a n.importe
// du module consolidé que le paquet racine (le rail) — la couche agents
// reste inaccessible au moteur.
func TestR3_MoteurNImporteQueLeNoyau(t *testing.T) {
	pont := filepath.Join("..", "go", "internal", "a2a")
	if _, err := os.Stat(pont); err != nil {
		t.Skip("pont moteur absent du checkout (repo public isolé) :", pont)
	}
	for _, imp := range importsDePaquet(t, pont) {
		if strings.HasPrefix(imp, moduleA2A) && imp != moduleA2A {
			t.Errorf("R3 violée : le pont moteur importe %q (seul le paquet racine %q est autorisé)", imp, moduleA2A)
		}
	}
}

// TestR4_PasDImportsCroisesNoyauAgents : aucun paquet du noyau n'importe un
// paquet de la couche agents (le sens agents -> noyau est le seul autorisé).
func TestR4_PasDImportsCroisesNoyauAgents(t *testing.T) {
	for _, dir := range paquetsNoyau {
		for _, imp := range importsDePaquet(t, dir) {
			if !strings.HasPrefix(imp, moduleA2A+"/") {
				continue
			}
			suffix := strings.TrimPrefix(imp, moduleA2A+"/")
			premier := strings.SplitN(suffix, "/", 2)[0]
			for _, a := range paquetsAgents {
				if premier == a {
					t.Errorf("R4 violée : paquet noyau %q importe le paquet agents %q", dir, imp)
				}
			}
		}
	}
}
