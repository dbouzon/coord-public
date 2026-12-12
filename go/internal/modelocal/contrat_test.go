// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package modelocal

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// TestContratStorageConnector exécute le même parcours de mission sur le
// LocalConnector (implémentation de référence) et le ConnecteurFactice
// (connecteur de recette) : critère §13-12 de la SPEC-MODE-LOCAL-01
// v0.4. Le critère sera rejoué tel quel sur le premier connecteur cloud
// réel.
func TestContratStorageConnector(t *testing.T) {
	t.Run("LocalConnector", func(t *testing.T) {
		racine := t.TempDir()
		c, err := OuvrirMission(racine)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		parcoursContrat(t, racine, c, c.NewOutputRef)
	})
	t.Run("ConnecteurFactice", func(t *testing.T) {
		racine := t.TempDir()
		c, err := OuvrirMissionFactice(racine)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		parcoursContrat(t, racine, c, c.NewOutputRef)
	})
}

// newRef construit une référence typée de livrable.
type newRef = func(string) (OutputRef, error)

// parcoursContrat : dépôt, cadrage, lecture intègre, lecture altérée
// bloquée (fail-closed), écriture atomique, listage, périmètre.
func parcoursContrat(t *testing.T, racine string, s StorageConnector, ref newRef) {
	t.Helper()
	// Étape 1 : dépôt client dans 01-ENTREE.
	p := filepath.Join(racine, DirEntree, "brief.md")
	if err := os.WriteFile(p, []byte("contenu initial"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Étape 2 : cadrage (empreintes épinglées).
	if err := s.Cadre([]string{"brief.md"}); err != nil {
		t.Fatal(err)
	}
	// Étape 3 : lecture intègre.
	b, err := s.Read("brief.md")
	if err != nil || string(b) != "contenu initial" {
		t.Fatalf("lecture : %v", err)
	}
	// Anti-TOCTOU : altération après cadrage => fail-closed.
	if err := os.WriteFile(p, []byte("altere"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Read("brief.md"); !errors.Is(err, ErrIntegrite) {
		t.Fatalf("alteration non bloquee : %v", err)
	}
	// Étape 5 : écriture atomique d'un livrable.
	r, err := ref("livrable.md")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Write(r, []byte("# Livrable")); err != nil {
		t.Fatal(err)
	}
	b, err = os.ReadFile(filepath.Join(racine, DirSortie, "livrable.md"))
	if err != nil || string(b) != "# Livrable" {
		t.Fatalf("livrable : %v", err)
	}
	// Listage des deux dossiers.
	noms, err := s.List(DirEntree)
	if err != nil || len(noms) != 1 {
		t.Fatalf("listage entree : %v %v", noms, err)
	}
	noms, err = s.List(DirSortie)
	if err != nil || len(noms) != 1 {
		t.Fatalf("listage sortie : %v %v", noms, err)
	}
	// Dossier hors périmètre : refusé.
	if _, err := s.List("99-INCONNU"); err == nil {
		t.Fatal("dossier hors perimetre accepte")
	}
}
