// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package modelocal

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func missionTest(t *testing.T) (*LocalConnector, string) {
	t.Helper()
	racine := t.TempDir()
	c, err := OuvrirMission(racine)
	if err != nil {
		t.Fatalf("OuvrirMission: %v", err)
	}
	t.Cleanup(func() { c.Close() })
	return c, racine
}

// Critere 1 : creer une mission cree exactement 01-ENTREE, 02-SORTIE et
// _COORD.
func TestCreationMission(t *testing.T) {
	_, racine := missionTest(t)
	for _, d := range []string{DirEntree, DirSortie, DirCoord} {
		if fi, err := os.Stat(filepath.Join(racine, d)); err != nil || !fi.IsDir() {
			t.Fatalf("dossier %s absent", d)
		}
	}
}

// Critere 2 + 6 : aucune ecriture dans 01-ENTREE, ni contenu client dans
// _COORD.
func TestEntreeInviolable(t *testing.T) {
	c, racine := missionTest(t)
	if err := os.WriteFile(filepath.Join(racine, DirEntree, "brief.md"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := c.Cadre([]string{"brief.md"}); err != nil {
		t.Fatal(err)
	}
	ref, err := c.NewOutputRef("../01-ENTREE/attaque.md")
	if err == nil {
		t.Fatal("nom avec separateur accepte")
	}
	_ = ref
	b, err := c.Read("brief.md")
	if err != nil || string(b) != "secret" {
		t.Fatalf("lecture: %v", err)
	}
	entries, _ := os.ReadDir(filepath.Join(racine, DirCoord))
	for _, e := range entries {
		if e.Name() != FichierJournal && e.Name() != FichierManifeste {
			t.Fatalf("contenu inattendu dans _COORD : %s", e.Name())
		}
	}
	jb, _ := os.ReadFile(filepath.Join(racine, DirCoord, FichierJournal))
	if strings.Contains(string(jb), "secret") {
		t.Fatal("contenu client dans le journal")
	}
	if strings.Contains(string(jb), "brief.md") {
		t.Fatal("nom de fichier en clair dans le journal (mode minimal)")
	}
}

// Critere 3 : verrouillage ascendant, descente autorisee, symlinks
// refuses.
func TestVerrouAscendant(t *testing.T) {
	c, racine := missionTest(t)
	hors := t.TempDir()
	if err := os.WriteFile(filepath.Join(hors, "cible.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(hors, filepath.Join(racine, DirEntree, "lien")); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Read("lien/cible.txt"); !errors.Is(err, ErrLienSymbolique) {
		t.Fatalf("lien symbolique non refuse : %v", err)
	}
	if _, err := c.Read("../../etc/passwd"); !errors.Is(err, ErrNomInvalide) && !errors.Is(err, ErrHorsPerimetre) {
		t.Fatalf("remontee non bloquee : %v", err)
	}
	if err := os.MkdirAll(filepath.Join(racine, DirEntree, "sous", "dossier"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(racine, DirEntree, "sous", "dossier", "a.txt"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	// La descente dans les sous-repertoires est autorisee (spec §7).
	if _, err := c.Read("sous/dossier/a.txt"); err != nil {
		t.Fatalf("descente refusee : %v", err)
	}
}

// Critere 4 : anti-TOCTOU, hash du contenu lu en memoire, un seul
// passage.
func TestAntiTOCTOU(t *testing.T) {
	c, racine := missionTest(t)
	p := filepath.Join(racine, DirEntree, "doc.pdf")
	if err := os.WriteFile(p, []byte("v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := c.Cadre([]string{"doc.pdf"}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("v2-modifie"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Read("doc.pdf"); !errors.Is(err, ErrIntegrite) {
		t.Fatalf("modification entre cadrage et lecture non bloquee : %v", err)
	}
}

// Critere 8 : ecriture atomique, jamais de livrable partiel visible.
func TestEcritureAtomique(t *testing.T) {
	c, racine := missionTest(t)
	ref, err := c.NewOutputRef("livrable-final.md")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Write(ref, []byte("# Livrable")); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(racine, DirSortie, "livrable-final.md"))
	if err != nil || string(b) != "# Livrable" {
		t.Fatalf("livrable : %v", err)
	}
	entries, _ := os.ReadDir(filepath.Join(racine, DirSortie))
	if len(entries) != 1 {
		t.Fatalf("residus .part dans 02-SORTIE : %d entrees", len(entries))
	}
}

// DeleteTemp ne peut viser ni 01-ENTREE ni les traces.
func TestDeleteTempRestreint(t *testing.T) {
	c, racine := missionTest(t)
	tr, err := c.NewTempRef(FichierJournal)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteTemp(tr); !errors.Is(err, ErrHorsPerimetre) {
		t.Fatalf("suppression du journal acceptee : %v", err)
	}
	tr2, _ := c.NewTempRef("brouillon.tmp")
	p := filepath.Join(racine, DirCoord, "brouillon.tmp")
	if err := os.WriteFile(p, []byte("b"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteTemp(tr2); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("temporaire non supprime")
	}
}
