// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package clrc6

import (
	"strings"
	"testing"
)

// chainage : chaque entree porte l'empreinte de la precedente ;
// verification intacte ; empreintes distinctes.
func TestAuditChainage(t *testing.T) {
	j := NewJournal()
	if j.DerniereEmpreinte() != "" {
		t.Fatal("journal vide : pas d'empreinte")
	}
	eps := []string{}
	for i := 0; i < 5; i++ {
		emp, err := j.Ajouter(Entree{
			DateUTC: "2026-12-12T12:00:00Z",
			Type:    "test",
			Mission: "M-01",
			Role:    "pilote",
		})
		if err != nil {
			t.Fatalf("ajout %d : %v", i, err)
		}
		if len(emp) != 64 {
			t.Fatalf("empreinte SHA-256 hex attendue (64), obtenu %d", len(emp))
		}
		for _, ancien := range eps {
			if ancien == emp {
				t.Fatal("empreintes identiques pour des entrees differentes")
			}
		}
		eps = append(eps, emp)
	}
	if j.DerniereEmpreinte() != eps[len(eps)-1] {
		t.Fatal("derniere empreinte incoherente")
	}
	if err := j.Verifier(); err != nil {
		t.Fatalf("chaine valide rejetee : %v", err)
	}
	if len(j.Lignes()) != 5 {
		t.Fatalf("5 lignes attendues, obtenu %d", len(j.Lignes()))
	}
}

// entree sans type -> rejet, rien n'est inscrit.
func TestAuditEntreeInvalide(t *testing.T) {
	j := NewJournal()
	if _, err := j.Ajouter(Entree{Mission: "M-01"}); err != ErrPayload {
		t.Fatalf("attendu E_PAYLOAD, obtenu %v", err)
	}
	if len(j.Lignes()) != 0 {
		t.Fatal("aucun rejet n'inscrit dans l'audit")
	}
}

// divergence : une ligne alteree ou supprimee rompt la verification.
func TestAuditDivergence(t *testing.T) {
	j := NewJournal()
	for i := 0; i < 4; i++ {
		j.Ajouter(Entree{DateUTC: "2026-12-12T12:00:00Z", Type: "test", Mission: "M-01"})
	}
	lignes := j.Lignes()
	if err := VerifierLignes(lignes); err != nil {
		t.Fatalf("chaine intacte rejetee : %v", err)
	}
	// alterer une ligne.
	tampon := append([]string{}, lignes...)
	tampon[2] = strings.Replace(tampon[2], `"M-01"`, `"M-99"`, 1)
	if err := VerifierLignes(tampon); err == nil {
		t.Fatal("ligne alteree : divergence attendue")
	}
	// supprimer une ligne.
	manquante := append([]string{}, lignes[:2]...)
	manquante = append(manquante, lignes[3:]...)
	if err := VerifierLignes(manquante); err == nil {
		t.Fatal("ligne supprimee : divergence attendue")
	}
	// reordonner.
	inversee := append([]string{}, lignes...)
	inversee[0], inversee[1] = inversee[1], inversee[0]
	if err := VerifierLignes(inversee); err == nil {
		t.Fatal("lignes reordonnees : divergence attendue")
	}
}

// export JSON Lines : une ligne par entree, chainage verifiable.
func TestAuditExportJSONL(t *testing.T) {
	j := NewJournal()
	j.Ajouter(Entree{DateUTC: "2026-12-12T12:00:00Z", Type: "mission_open", Mission: "M-01", Role: "pilote"})
	j.Ajouter(Entree{DateUTC: "2026-12-12T12:00:01Z", Type: "rejet", Mission: "M-01", Role: "executant", Code: "E_STATE", Ref: "exec_declare_f"})
	export := j.ExportJSONL()
	if n := strings.Count(export, "\n") + 1; n != 2 {
		t.Fatalf("2 lignes attendues, obtenu %d", n)
	}
	if !strings.Contains(export, `"code":"E_STATE"`) {
		t.Fatal("le code complet de rejet doit figurer dans l'audit")
	}
	// l'export re-verifie.
	lignes := strings.Split(export, "\n")
	if err := VerifierLignes(lignes); err != nil {
		t.Fatalf("export non verifiable : %v", err)
	}
}

// append-only : les lignes deja ecrites ne changent jamais.
func TestAuditAppendOnly(t *testing.T) {
	j := NewJournal()
	j.Ajouter(Entree{DateUTC: "2026-12-12T12:00:00Z", Type: "a", Mission: "M-01"})
	snapshot := j.Lignes()
	j.Ajouter(Entree{DateUTC: "2026-12-12T12:00:01Z", Type: "b", Mission: "M-01"})
	apres := j.Lignes()
	for i, l := range snapshot {
		if apres[i] != l {
			t.Fatalf("ligne %d modifiee par un ajout", i+1)
		}
	}
	if err := j.Verifier(); err != nil {
		t.Fatalf("chaine : %v", err)
	}
}
