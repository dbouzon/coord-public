// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package modelocal

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"coordengine/internal/budget"
)

func optsSaines() CadrageOptions {
	return CadrageOptions{
		TailleMaxParFichier: 1 << 20,
		TailleMaxMission:    4 << 20,
		ExtensionsAutorisees: []string{"md", "pdf", "bin"},
	}
}

func missionLocale(t *testing.T) (*MissionLocale, string) {
	t.Helper()
	racine := t.TempDir()
	c, err := OuvrirMission(racine)
	if err != nil {
		t.Fatal(err)
	}
	plafonds := budget.Plafonds{
		Appels:   map[string]int{"redacteur": 10},
		Jetons:   map[string]int{"redacteur": 100000},
		Centimes: 500,
	}
	m := NouvelleMissionLocale(c, plafonds)
	t.Cleanup(func() { m.Terminer() })
	return m, racine
}

// Critère §13-10 (v0.2) : quota dépassé, mission refusée AVANT lecture.
func TestQuotaRefuseAvantLecture(t *testing.T) {
	m, racine := missionLocale(t)
	p := filepath.Join(racine, DirEntree, "gros.bin")
	if err := os.WriteFile(p, make([]byte, 1<<21), 0o644); err != nil {
		t.Fatal(err)
	}
	err := m.Cadrer([]string{"gros.bin"}, optsSaines())
	if !errors.Is(err, ErrQuotaFichier) {
		t.Fatalf("quota fichier non refuse : %v", err)
	}
	if _, err := m.Lire("gros.bin"); !errors.Is(err, ErrMissionNonCadree) {
		t.Fatalf("lecture malgre cadrage refuse : %v", err)
	}
}

// Critère §7 : exécutables et archives refusés, types non listés
// refusés, cadrage non armé refusé (fail-closed).
func TestTypesEtCadrageNonArme(t *testing.T) {
	m, racine := missionLocale(t)
	for _, cas := range []struct{ nom string; attendu error }{
		{"malware.exe", ErrExecutableRefuse},
		{"bombe.zip", ErrArchiveNonEligible},
		{"inconnu.xyz", ErrTypeNonAutorise},
	} {
		if err := os.WriteFile(filepath.Join(racine, DirEntree, cas.nom), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := m.Cadrer([]string{cas.nom}, optsSaines()); !errors.Is(err, cas.attendu) {
			t.Fatalf("%s : attendu %v, obtenu %v", cas.nom, cas.attendu, err)
		}
	}
	// Cadrage non armé : refus, fail-closed.
	if err := m.Cadrer([]string{"a.md"}, CadrageOptions{}); !errors.Is(err, ErrCadrageNonArme) {
		t.Fatalf("cadrage non arme accepte : %v", err)
	}
	// Un fichier sain passe.
	if err := os.WriteFile(filepath.Join(racine, DirEntree, "brief.md"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := m.Cadrer([]string{"brief.md"}, optsSaines()); err != nil {
		t.Fatal(err)
	}
	if m.Etat() != EtatCadree {
		t.Fatalf("etat : %s", m.Etat())
	}
}

// Critère §13-11 (v0.3/v0.4) : plafond monétaire dépassé => aucun appel
// IA n'est émis, aucun livrable final n'est produit, état terminal
// ECHEC_PLAFOND, coût engagé journalisé.
func TestPlafondMonetaireFailClosed(t *testing.T) {
	m, racine := missionLocale(t)
	if err := os.WriteFile(filepath.Join(racine, DirEntree, "brief.md"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := m.Cadrer([]string{"brief.md"}, optsSaines()); err != nil {
		t.Fatal(err)
	}
	// Premier appel autorisé : réservation de 400 centimes.
	if err := m.AutoriserAppelIA("redacteur", 1000, 400); err != nil {
		t.Fatalf("premier appel refuse : %v", err)
	}
	// Deuxième appel : 400 + 400 > 500 : refus, ECHEC_PLAFOND.
	if err := m.AutoriserAppelIA("redacteur", 1000, 400); err == nil {
		t.Fatal("depassement accepte")
	}
	if m.Etat() != EtatEchecPlafond {
		t.Fatalf("etat attendu ECHEC_PLAFOND, obtenu %s", m.Etat())
	}
	// Aucun appel supplémentaire, aucun livrable : terminal.
	if err := m.AutoriserAppelIA("redacteur", 10, 1); !errors.Is(err, ErrMissionEchecPlafond) {
		t.Fatalf("appel apres echec : %v", err)
	}
	if err := m.EcrireLivrable("livrable.md", []byte("x")); !errors.Is(err, ErrMissionEchecPlafond) {
		t.Fatalf("livrable apres echec : %v", err)
	}
	if _, err := os.Stat(filepath.Join(racine, DirSortie, "livrable.md")); !os.IsNotExist(err) {
		t.Fatal("livrable ecrit malgre ECHEC_PLAFOND")
	}
}

// Parcours nominal complet : cadrage, lecture, appel IA réservé,
// livrable atomique, terminaison.
func TestParcoursNominal(t *testing.T) {
	m, racine := missionLocale(t)
	if err := os.WriteFile(filepath.Join(racine, DirEntree, "brief.md"), []byte("contenu"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := m.Cadrer([]string{"brief.md"}, optsSaines()); err != nil {
		t.Fatal(err)
	}
	b, err := m.Lire("brief.md")
	if err != nil || string(b) != "contenu" {
		t.Fatalf("lecture : %v", err)
	}
	if err := m.AutoriserAppelIA("redacteur", 500, 100); err != nil {
		t.Fatal(err)
	}
	m.Consommer("redacteur", 480)
	if err := m.EcrireLivrable("livrable-final.md", []byte("# Livrable")); err != nil {
		t.Fatal(err)
	}
	m.Terminer()
	if m.Etat() != EtatTerminee {
		t.Fatalf("etat attendu TERMINEE, obtenu %s", m.Etat())
	}
	b, err = os.ReadFile(filepath.Join(racine, DirSortie, "livrable-final.md"))
	if err != nil || string(b) != "# Livrable" {
		t.Fatalf("livrable final : %v", err)
	}
}

// Adaptateur sans plafond : jamais autorisé (fail-closed du package
// budget, respecté par la mission locale).
func TestAdaptateurSansPlafond(t *testing.T) {
	m, racine := missionLocale(t)
	_ = racine
	if err := m.AutoriserAppelIA("critique", 10, 1); err == nil {
		t.Fatal("adaptateur non defini autorise")
	}
	if m.Etat() != EtatEchecPlafond {
		t.Fatalf("etat : %s", m.Etat())
	}
}
