// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package clrc6

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// nouveauSidecarTest : sidecar sur revision fixe et generateur fixe.
func nouveauSidecarTest(rev string, err error) (*Sidecar, *Journal) {
	j := NewJournal()
	s, errS := NewSidecar(func(m string) (string, error) {
		return rev, err
	}, func() string { return "M-GENEREE-01" }, j, func() time.Time {
		return time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	})
	if errS != nil {
		panic(errS)
	}
	return s, j
}

// enveloppeTest : enveloppe locale avec mission et payload donnes.
func enveloppeTest(mission *string, p string) *Enveloppe {
	return &Enveloppe{M: mission, P: []byte(p)}
}

func TestSidecarCurrent(t *testing.T) {
	s, j := nouveauSidecarTest("rev-42", nil)
	m := "M-EXISTANTE"
	e := enveloppeTest(&m, `{"t":"submit","expected_state_rev":"__CURRENT__"}`)
	res, err := s.Resoudre(OpPlanReq, e)
	if err != nil {
		t.Fatalf("resolution: %v", err)
	}
	if !strings.Contains(string(res.P), `"expected_state_rev":"rev-42"`) {
		t.Fatalf("placeholder non remplace: %s", res.P)
	}
	if strings.Contains(string(res.P), PlaceholderCurrent) {
		t.Fatalf("residu placeholder: %s", res.P)
	}
	// atomicite : l'entree n'est jamais mutee
	if string(e.P) != `{"t":"submit","expected_state_rev":"__CURRENT__"}` {
		t.Fatalf("entree mutee: %s", e.P)
	}
	trouve := false
	for _, l := range j.Lignes() {
		if strings.Contains(l, "sidecar_resolution") {
			trouve = true
		}
	}
	if !trouve {
		t.Fatalf("resolution non auditee")
	}
}

func TestSidecarNew(t *testing.T) {
	s, _ := nouveauSidecarTest("", nil)
	m := PlaceholderNew
	// MISSION:DEC open : autorise
	e := enveloppeTest(&m, `{"t":"open","issue":"1","objective":"obj"}`)
	res, err := s.Resoudre(OpMissionDec, e)
	if err != nil {
		t.Fatalf("resolution open: %v", err)
	}
	if *res.M != "M-GENEREE-01" {
		t.Fatalf("id non genere: %s", *res.M)
	}
	// autre opcode : refuse
	if _, err := s.Resoudre(OpPlanReq, enveloppeTest(&m, `{"t":"open"}`)); !errors.Is(err, ErrPayload) {
		t.Fatalf("opcode non open: %v attendu E_PAYLOAD", err)
	}
	// sous-type different de open : refuse
	if _, err := s.Resoudre(OpMissionDec, enveloppeTest(&m, `{"t":"close","decision_ref":"r"}`)); !errors.Is(err, ErrPayload) {
		t.Fatalf("sous-type non open: %v attendu E_PAYLOAD", err)
	}
}

func TestSidecarMissionInconnue(t *testing.T) {
	s, _ := nouveauSidecarTest("", ErrReference)
	m := "M-INCONNUE"
	_, err := s.Resoudre(OpPlanReq, enveloppeTest(&m, `{"t":"submit","expected_state_rev":"__CURRENT__"}`))
	if !errors.Is(err, ErrReference) {
		t.Fatalf("mission inconnue: %v attendu E_REFERENCE", err)
	}
}

func TestSidecarMNullAvecCurrent(t *testing.T) {
	s, _ := nouveauSidecarTest("rev-1", nil)
	_, err := s.Resoudre(OpPlanReq, enveloppeTest(nil, `{"t":"submit","expected_state_rev":"__CURRENT__"}`))
	if !errors.Is(err, ErrPayload) {
		t.Fatalf("m nul avec __CURRENT__: %v attendu E_PAYLOAD", err)
	}
}

func TestSidecarPlaceholderHorsEmplacement(t *testing.T) {
	s, _ := nouveauSidecarTest("rev-1", nil)
	m := "M-X"
	// __CURRENT__ hors expected_state_rev : refuse (defensif)
	if _, err := s.Resoudre(OpPlanReq, enveloppeTest(&m, `{"t":"submit","note":"__CURRENT__"}`)); !errors.Is(err, ErrPayload) {
		t.Fatalf("current hors emplacement: %v attendu E_PAYLOAD", err)
	}
	// __NEXT__ dans p : refuse (defensif, le decodage l'interdit deja)
	if _, err := s.Resoudre(OpPlanReq, enveloppeTest(&m, `{"t":"submit","note":"__NEXT__"}`)); !errors.Is(err, ErrPayload) {
		t.Fatalf("next dans p: %v attendu E_PAYLOAD", err)
	}
	// __SIGN__ dans p : refuse
	if _, err := s.Resoudre(OpPlanReq, enveloppeTest(&m, `{"t":"submit","note":"__SIGN__"}`)); !errors.Is(err, ErrPayload) {
		t.Fatalf("sign dans p: %v attendu E_PAYLOAD", err)
	}
}

func TestSidecarRevisionInvalide(t *testing.T) {
	s, _ := nouveauSidecarTest("rev\"-piege", nil)
	m := "M-X"
	if _, err := s.Resoudre(OpPlanReq, enveloppeTest(&m, `{"t":"submit","expected_state_rev":"__CURRENT__"}`)); !errors.Is(err, ErrReference) {
		t.Fatalf("revision piege: %v attendu E_REFERENCE", err)
	}
}

func TestSidecarConfigInvalide(t *testing.T) {
	if _, err := NewSidecar(nil, nil, nil, nil); err != ErrProfile {
		t.Fatalf("revision nil: %v attendu E_PROFILE", err)
	}
}

func TestSidecarSansPlaceholder(t *testing.T) {
	s, _ := nouveauSidecarTest("rev-1", nil)
	m := "M-X"
	e := enveloppeTest(&m, `{"t":"submit","expected_state_rev":7}`)
	res, err := s.Resoudre(OpPlanReq, e)
	if err != nil {
		t.Fatalf("sans placeholder: %v", err)
	}
	if string(res.P) != string(e.P) {
		t.Fatalf("p altere sans placeholder")
	}
}
