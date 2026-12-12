// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package clrc6

import "testing"

// TestRegistre12Opcodes : les 12 opcodes de la liste blanche sont
// acceptes, avec le bon verbe, la bonne intention, la bonne version.
func TestRegistre12Opcodes(t *testing.T) {
	cas := []struct {
		op     Opcode
		nom    string
		verbe  byte
		intent byte
	}{
		{OpPresenceObs, "PRESENCE:OBS", 0x0, IntentObs},
		{OpHB, "HB:OBS", 0x1, IntentObs},
		{OpMissionDec, "MISSION:DEC", 0x2, IntentDec},
		{OpPlanReq, "PLAN:REQ", 0x3, IntentReq},
		{OpCritObs, "CRIT:OBS", 0x4, IntentObs},
		{OpCritDec, "CRIT:DEC", 0x4, IntentDec},
		{OpCritRej, "CRIT:REJ", 0x4, IntentRej},
		{OpExecDec, "EXEC:DEC", 0x5, IntentDec},
		{OpEvidObs, "EVID:OBS", 0x6, IntentObs},
		{OpVerdDec, "VERD:DEC", 0x7, IntentDec},
		{OpVerdRej, "VERD:REJ", 0x7, IntentRej},
		{OpErrRej, "ERR:REJ", 0x8, IntentRej},
	}
	for _, c := range cas {
		op, err := DecodeOpcode(c.op)
		if err != nil {
			t.Fatalf("opcode %s rejete a tort : %v", c.nom, err)
		}
		if op != c.op {
			t.Fatalf("opcode modifie : %02X != %02X", byte(op), byte(c.op))
		}
		if op.Verb() != c.verbe {
			t.Errorf("%s : verbe %02X attendu %02X", c.nom, op.Verb(), c.verbe)
		}
		if op.Intent() != c.intent {
			t.Errorf("%s : intention %02X attendue %02X", c.nom, op.Intent(), c.intent)
		}
		if op.Version() != VersionV6 {
			t.Errorf("%s : version %02X attendue %02X", c.nom, op.Version(), VersionV6)
		}
		if op.String() != c.nom {
			t.Errorf("nom symbolique %s attendu %s", op.String(), c.nom)
		}
	}
}

// TestVecteursVersion : 0x00 (marqueur), versions v1/v2 (01) et v4 (10)
// sont rejetes par E_VERSION.
func TestVecteursVersion(t *testing.T) {
	rejete := []Opcode{0x00, 0x01, 0xB5, 0x03 &^ 0b11, 0x37 &^ 0b11, 0x4B &^ 0b11, 0x7F &^ 0b11, 0x02, 0x22}
	for _, o := range rejete {
		if _, err := DecodeOpcode(o); err != ErrVersion {
			t.Errorf("opcode %02X : attendu E_VERSION, obtenu %v", byte(o), err)
		}
	}
}

// TestCombinaisonsNonAttribuees : les combinaisons decodables mais hors
// liste blanche sont rejetees par E_OPCODE (exemples : PRESENCE:REQ,
// VERD:REQ, verbes libres).
func TestCombinaisonsNonAttribuees(t *testing.T) {
	rejete := []Opcode{
		0x07, // PRESENCE:REQ
		0x0F, // PRESENCE:REJ
		0xB7, // VERD:REQ v6, non attribue
		0x93, // EVID:DEC
		0xC3, // verbe libre
		0xFF, // verbe libre, REJ
	}
	for _, o := range rejete {
		if _, err := DecodeOpcode(o); err != ErrOpcode {
			t.Errorf("opcode %02X : attendu E_OPCODE, obtenu %v", byte(o), err)
		}
	}
}

// TestEncodeOpcode : la formule verbe<<4 | intent<<2 | version produit
// exactement les 12 opcodes du registre.
func TestEncodeOpcode(t *testing.T) {
	cas := []struct {
		verbe, intent byte
		attendu       Opcode
	}{
		{0x0, IntentObs, OpPresenceObs},
		{0x1, IntentObs, OpHB},
		{0x2, IntentDec, OpMissionDec},
		{0x3, IntentReq, OpPlanReq},
		{0x4, IntentObs, OpCritObs},
		{0x4, IntentDec, OpCritDec},
		{0x4, IntentRej, OpCritRej},
		{0x5, IntentDec, OpExecDec},
		{0x6, IntentObs, OpEvidObs},
		{0x7, IntentDec, OpVerdDec},
		{0x7, IntentRej, OpVerdRej},
		{0x8, IntentRej, OpErrRej},
	}
	for _, c := range cas {
		if got := EncodeOpcode(c.verbe, c.intent, VersionV6); got != c.attendu {
			t.Errorf("EncodeOpcode(%X,%X) = %02X, attendu %02X", c.verbe, c.intent, byte(got), byte(c.attendu))
		}
	}
}

// TestCritPassEstDec : regression du bug v4/v5 : le pass est une
// decision (0x4B), pas une observation (0x43).
func TestCritPassEstDec(t *testing.T) {
	if OpCritDec.Intent() != IntentDec {
		t.Fatal("CRIT pass doit porter l'intention DEC")
	}
	if OpCritObs.Intent() != IntentObs {
		t.Fatal("CRIT open doit porter l'intention OBS")
	}
	if Opcode(0x43).Intent() == IntentDec {
		t.Fatal("0x43 ne doit pas encoder une decision")
	}
}
