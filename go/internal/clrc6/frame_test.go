// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package clrc6

import (
	"bytes"
	"testing"
)

// TestHBOctetSeul : le heartbeat est une trame d'un seul octet, sans
// longueur ni corps.
func TestHBOctetSeul(t *testing.T) {
	tr, err := LireTrame(bytes.NewReader([]byte{0x13}))
	if err != nil {
		t.Fatalf("heartbeat rejete a tort : %v", err)
	}
	if !tr.HB || tr.Opcode != OpHB || tr.Corps != nil {
		t.Fatalf("heartbeat mal lu : %+v", tr)
	}
	var buf bytes.Buffer
	if err := EcrireHB(&buf); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(buf.Bytes(), []byte{0x13}) {
		t.Fatalf("emission HB %v, attendu [13]", buf.Bytes())
	}
}

// TestTrameOrdinaire : aller-retour complet d'une trame avec opcode,
// ULEB128 et corps JSON.
func TestTrameOrdinaire(t *testing.T) {
	corps := []byte(`{"m":"M-042","p":{"t":"submit","f":3}}`)
	var buf bytes.Buffer
	if err := EcrireTrame(&buf, OpPlanReq, corps); err != nil {
		t.Fatal(err)
	}
	attendu := append([]byte{0x00, byte(OpPlanReq), byte(len(corps))}, corps...)
	if !bytes.Equal(buf.Bytes(), attendu) {
		t.Fatalf("trame emise % X, attendue % X", buf.Bytes(), attendu)
	}
	tr, err := LireTrame(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("lecture rejete a tort : %v", err)
	}
	if tr.Opcode != OpPlanReq || !bytes.Equal(tr.Corps, corps) {
		t.Fatalf("trame relue incorrecte : %+v", tr)
	}
}

// TestHBDansCorpsSansAmbiguite : un 0x13 dans le corps d'une trame
// n'empeche pas la lecture de la trame suivante (le lecteur consomme
// exactement le nombre d'octets annonces).
func TestHBDansCorpsSansAmbiguite(t *testing.T) {
	corps := []byte{0x13, 0x13, 0x13}
	var buf bytes.Buffer
	if err := EcrireTrame(&buf, OpEvidObs, corps); err != nil {
		t.Fatal(err)
	}
	buf.WriteByte(0x13) // heartbeat colle a la trame
	tr1, err := LireTrame(&buf)
	if err != nil {
		t.Fatalf("trame 1 rejete : %v", err)
	}
	if !bytes.Equal(tr1.Corps, corps) {
		t.Fatalf("corps altere : % X", tr1.Corps)
	}
	tr2, err := LireTrame(&buf)
	if err != nil {
		t.Fatalf("heartbeat colle rejete : %v", err)
	}
	if !tr2.HB {
		t.Fatal("la deuxieme trame devait etre un heartbeat")
	}
}

// TestPremierOctetInvalide : tout premier octet autre que 0x00 et 0x13
// est une erreur de trame (y compris un opcode v6 nu, meme valide).
func TestPremierOctetInvalide(t *testing.T) {
	for _, premier := range []byte{0x22, 0x37, 0x7F, 0xFF, 0x01} {
		if _, err := LireTrame(bytes.NewReader([]byte{premier})); err != ErrFrame {
			t.Errorf("premier octet %02X : attendu E_FRAME, obtenu %v", premier, err)
		}
	}
}

// TestOpcodeInvalideDansTrame : la trame porte d'abord la version, puis
// la liste blanche : 0x00|0x42 (CRIT:OBS v4) -> E_VERSION ; 0x00|0x07 ->
// E_OPCODE ; 0x00|0x47 est decodable en v6 (CRIT:REQ) mais hors liste
// blanche -> E_OPCODE.
func TestOpcodeInvalideDansTrame(t *testing.T) {
	for _, cas := range []struct {
		octet byte
		err   error
	}{
		{0x42, ErrVersion}, // CRIT:OBS du profil v4 (version 10)
		{0x07, ErrOpcode},  // PRESENCE:REQ, non attribue
		{0x47, ErrOpcode},  // CRIT:REQ, decodable mais non attribue
		{0xB5, ErrVersion}, // VERD:REQ version v2 historique
		{0xB7, ErrOpcode},  // VERD:REQ v6, non attribue
		{0x00, ErrVersion}, // marqueur comme opcode : version 00
	} {
		if _, err := LireTrame(bytes.NewReader([]byte{0x00, cas.octet})); err != cas.err {
			t.Errorf("opcode %02X dans trame : attendu %v, obtenu %v", cas.octet, cas.err, err)
		}
	}
}

// TestULEB128 : bornes et encodage minimal.
func TestULEB128(t *testing.T) {
	if n := lenULEB(t, 1); n != 1 {
		t.Fatalf("ULEB128(1) = %d octets, attendu 1", n)
	}
	if n := lenULEB(t, 127); n != 1 {
		t.Fatalf("ULEB128(127) = %d, attendu 1", n)
	}
	if n := lenULEB(t, 128); n != 2 {
		t.Fatalf("ULEB128(128) = %d, attendu 2", n)
	}
	if n := lenULEB(t, TailleMaxCorps); n != 3 {
		t.Fatalf("ULEB128(%d) = %d, attendu 3", TailleMaxCorps, n)
	}
}

func lenULEB(t *testing.T, n uint64) int {
	t.Helper()
	var buf bytes.Buffer
	if err := ecrireULEB128(&buf, n); err != nil {
		t.Fatal(err)
	}
	return buf.Len()
}

// TestULEB128NonMinimal : un encodage non minimal (continuations
// superflues) est rejete.
func TestULEB128NonMinimal(t *testing.T) {
	trame := []byte{0x00, byte(OpPlanReq), 0x81, 0x00, 0x7B}
	if _, err := LireTrame(bytes.NewReader(trame)); err != ErrFrame {
		t.Fatalf("encodage non minimal : attendu E_FRAME, obtenu %v", err)
	}
}

// TestTrameTronquee : troncature du corps ou de l'en-tete = rejet, sans
// ecriture partielle.
func TestTrameTronquee(t *testing.T) {
	if _, err := LireTrame(bytes.NewReader([]byte{0x00})); err != ErrFrame {
		t.Fatalf("en-tete seul : attendu E_FRAME, obtenu %v", err)
	}
	trame := []byte{0x00, byte(OpPlanReq), 0x10, 0x01, 0x02}
	if _, err := LireTrame(bytes.NewReader(trame)); err != ErrFrame {
		t.Fatalf("corps tronque : attendu E_FRAME, obtenu %v", err)
	}
}

// TestBornesCorps : corps vide et corps superieur a 1 Mio rejetes.
func TestBornesCorps(t *testing.T) {
	trame := []byte{0x00, byte(OpPlanReq), 0x00}
	if _, err := LireTrame(bytes.NewReader(trame)); err != ErrFrame {
		t.Fatalf("corps vide : attendu E_FRAME, obtenu %v", err)
	}
	var buf bytes.Buffer
	if err := EcrireTrame(&buf, OpPlanReq, make([]byte, TailleMaxCorps+1)); err != ErrFrame {
		t.Fatalf("corps >1 Mio : attendu E_FRAME, obtenu %v", err)
	}
	trame4 := []byte{0x00, byte(OpPlanReq), 0x80, 0x80, 0x80, 0x01}
	if _, err := LireTrame(bytes.NewReader(trame4)); err != ErrFrame {
		t.Fatalf("ULEB128 4 octets : attendu E_FRAME, obtenu %v", err)
	}
}

// TestCorpsMaximal : un corps d'exactement 1 Mio passe.
func TestCorpsMaximal(t *testing.T) {
	corps := make([]byte, TailleMaxCorps)
	for i := range corps {
		corps[i] = 'a'
	}
	var buf bytes.Buffer
	if err := EcrireTrame(&buf, OpPlanReq, corps); err != nil {
		t.Fatal(err)
	}
	tr, err := LireTrame(&buf)
	if err != nil {
		t.Fatalf("corps 1 Mio rejete : %v", err)
	}
	if len(tr.Corps) != TailleMaxCorps {
		t.Fatalf("corps relus %d octets", len(tr.Corps))
	}
}
