// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Recettes du codec RAIL (profil 0x02, mission M-COORD-RAIL-NET-MIN-02,
// issue #174) : vecteurs V1/V1b/V3 comparés octet par octet à la référence
// Python (preuves/coord_rail11_stack, Partie I.6), plafond de charge 5 710,
// isolation stricte des profils LANG/RAIL, rejets fail-closed.
package coordrail

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"hash/crc32"
	"net"
	"strings"
	"testing"
)

func dehex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(strings.ReplaceAll(s, " ", ""))
	if err != nil {
		t.Fatalf("hex invalide : %v", err)
	}
	return b
}

var sessionFixtureRail = bytes.Repeat([]byte{0x01, 0x23, 0x45, 0x67, 0x89, 0xab, 0xcd, 0xef}, 2)

// V1 (Partie I.6) : RAIL v1.0, TRAME texte, 28 octets de charge, CRC 0x0A4DDA6A.
const v1RailHex = "01 02 00 01 00 00 00 01 a1 b2 c3 d4 e5 f6 07 18" +
	" 01 23 45 67 89 ab cd ef 01 23 45 67 89 ab cd ef" +
	" 00 00 00 01 00 00 00 02 01 00 00 00 1c" +
	" 44 45 4d 20 50 4c 41 4e 0a 73 c3 a9 63 75 72 69 73 65 72" +
	" 20 6c 27 41 50 49 0a 2e 0a 0a 4d da 6a"

// V1b : RAIL v1.1, TRAME texte ASCII, 26 octets, CRC 0x98D27317.
const v1bRailHex = "01 02 00 01 00 00 00 01 a1 b2 c3 d4 e5 f6 07 18" +
	" 01 23 45 67 89 ab cd ef 01 23 45 67 89 ab cd ef" +
	" 00 00 00 01 00 00 00 02 01 00 00 00 1a 52 45 51" +
	" 20 50 4c 41 4e 0a 73 65 63 75 72 65 20 74 68 65" +
	" 20 41 50 49 0a 2e 0a 98 d2 73 17"

// V3 : RAIL deux-à-deux, charge vide, 49 octets, CRC 0xF7E6B0CD.
const v3RailHex = "01 02 00 01 00 00 00 02 11 22 33 44 55 66 77 88" +
	" 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00" +
	" 00 00 00 03 00 00 00 00 01 00 00 00 00 f7 e6 b0" +
	" cd"

func TestVecteurV1RailByteExact(t *testing.T) {
	raw, err := EncoderTrameTCCRail(TrameTCC{
		Sequence: 1, MessageID: 0xA1B2C3D4E5F60718, SessionID: sessionFixtureRail,
		SourceID: 1, DestID: 2, Opcode: OpRailTrame, Format: 0x01,
		Payload: []byte("DEM PLAN\nsécuriser l'API\n.\n"),
	})
	if err != nil {
		t.Fatal(err)
	}
	want := dehex(t, v1RailHex)
	if !bytes.Equal(raw, want) {
		t.Fatalf("V1 divergent de la référence Python :\n go   %x\n want %x", raw, want)
	}
}

func TestVecteurV1bRailByteExact(t *testing.T) {
	raw, err := EncoderTrameTCCRail(TrameTCC{
		Sequence: 1, MessageID: 0xA1B2C3D4E5F60718, SessionID: sessionFixtureRail,
		SourceID: 1, DestID: 2, Opcode: OpRailTrame, Format: 0x01,
		Payload: []byte("REQ PLAN\nsecure the API\n.\n"),
	})
	if err != nil {
		t.Fatal(err)
	}
	want := dehex(t, v1bRailHex)
	if !bytes.Equal(raw, want) {
		t.Fatalf("V1b divergent de la référence Python :\n go   %x\n want %x", raw, want)
	}
}

func TestVecteurV3RailByteExact(t *testing.T) {
	raw, err := EncoderTrameTCCRail(TrameTCC{
		Sequence: 2, MessageID: 0x1122334455667788,
		SessionID: make([]byte, TailleSession),
		SourceID:  3, DestID: 0, Opcode: OpRailTrame, Format: 0x01,
	})
	if err != nil {
		t.Fatal(err)
	}
	want := dehex(t, v3RailHex)
	if !bytes.Equal(raw, want) {
		t.Fatalf("V3 divergent de la référence Python :\n go   %x\n want %x", raw, want)
	}
}

// Lecture retourne la trame et les octets filaires exacts (retransmission §9.1).
func TestLireTrameTCCRailRetour(t *testing.T) {
	raw, err := EncoderTrameTCCRail(TrameTCC{
		Sequence: 1, MessageID: 0xA1B2C3D4E5F60718, SessionID: sessionFixtureRail,
		SourceID: 1, DestID: 2, Opcode: OpRailTrame, Format: 0x01,
		Payload: []byte("DEM PLAN\nsécuriser l'API\n.\n"),
	})
	if err != nil {
		t.Fatal(err)
	}
	cSrv, cCli := net.Pipe()
	go func() {
		_, _ = cSrv.Write(raw)
		_ = cSrv.Close()
	}()
	tr, wire, err := LireTrameTCCRail(cCli)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(wire, raw) {
		t.Fatal("octets filaires divergents")
	}
	if tr.Sequence != 1 || tr.MessageID != 0xA1B2C3D4E5F60718 ||
		tr.SourceID != 1 || tr.DestID != 2 || tr.Opcode != OpRailTrame ||
		tr.Format != 0x01 || !bytes.Equal(tr.SessionID, sessionFixtureRail) {
		t.Fatalf("champs mal décodés : %+v", tr)
	}
	if string(tr.Payload) != "DEM PLAN\nsécuriser l'API\n.\n" {
		t.Fatalf("charge mal décodée : %q", tr.Payload)
	}
}

// Plafond métier RAIL : 5 710 acceptés, 5 711 refusés (encodage et lecture).
func TestRailPlafondCharge5710(t *testing.T) {
	ok, err := EncoderTrameTCCRail(TrameTCC{
		Sequence: 1, SessionID: sessionFixtureRail, SourceID: 1,
		Opcode: OpRailTrame, Format: 0x01, Payload: make([]byte, 5710),
	})
	if err != nil {
		t.Fatalf("charge 5710 refusee a tort : %v", err)
	}
	cSrv, cCli := net.Pipe()
	go func() {
		_, _ = cSrv.Write(ok)
		_ = cSrv.Close()
	}()
	if _, _, err := LireTrameTCCRail(cCli); err != nil {
		t.Fatalf("charge 5710 illisible : %v", err)
	}
	if _, err := EncoderTrameTCCRail(TrameTCC{
		Sequence: 1, SessionID: sessionFixtureRail, SourceID: 1,
		Opcode: OpRailTrame, Format: 0x01, Payload: make([]byte, 5711),
	}); err == nil {
		t.Fatal("charge 5711 acceptee a tort a l encodage")
	}
	// lecture : PAYLOAD_LENGTH 5711 annonce doit etre refuse avant allocation
	head := make([]byte, EntêteTCC)
	copy(head, ok[:EntêteTCC])
	head[41], head[42], head[43], head[44] = 0x00, 0x00, 0x16, 0x5F // 5711
	cSrv2, cCli2 := net.Pipe()
	go func() {
		_, _ = cSrv2.Write(head)
		_ = cSrv2.Close()
	}()
	if _, _, err := LireTrameTCCRail(cCli2); err == nil {
		t.Fatal("charge 5711 acceptee a tort a la lecture")
	}
}

// Isolation stricte des profils : LANG refuse par le lecteur RAIL et réciproquement.
func TestRailIsolationProfils(t *testing.T) {
	lang, err := EncoderTrameTCC(TrameTCC{
		Sequence: 1, MessageID: 7, SessionID: sessionFixtureRail,
		SourceID: SourceConnecteur, DestID: DestinationPair,
		Opcode: OpContribution, Format: FormatJSON, Payload: []byte("{}"),
	})
	if err != nil {
		t.Fatal(err)
	}
	cSrv, cCli := net.Pipe()
	go func() {
		_, _ = cSrv.Write(lang)
		_ = cSrv.Close()
	}()
	if _, _, err := LireTrameTCCRail(cCli); err == nil {
		t.Fatal("trame LANG acceptee a tort par le lecteur RAIL")
	}
	rail, err := EncoderTrameTCCRail(TrameTCC{
		Sequence: 1, SessionID: sessionFixtureRail, SourceID: 1,
		Opcode: OpRailTrame, Format: 0x01, Payload: []byte("REQ PLAN\n.\n"),
	})
	if err != nil {
		t.Fatal(err)
	}
	cSrv2, cCli2 := net.Pipe()
	go func() {
		_, _ = cSrv2.Write(rail)
		_ = cSrv2.Close()
	}()
	if _, _, err := LireTrameTCC(cCli2); err == nil {
		t.Fatal("trame RAIL acceptee a tort par le lecteur LANG")
	}
}

// Opcode hors espace RAIL (0x07) : rejet a l encodage ET a la lecture
// (verdict A_CORRIGER #175 : l encodeur refuse des l emission).
func TestRailOpcodeInvalide(t *testing.T) {
	if _, err := EncoderTrameTCCRail(TrameTCC{
		Sequence: 1, SessionID: sessionFixtureRail, SourceID: 1,
		Opcode: 0x07, Format: 0x01, Payload: []byte("x"),
	}); err == nil {
		t.Fatal("opcode 0x07 accepte a tort a l encodage")
	}
	// lecture : trame valide dont l opcode est corrompu puis CRC recalcule
	raw, err := EncoderTrameTCCRail(TrameTCC{
		Sequence: 1, SessionID: sessionFixtureRail, SourceID: 1,
		Opcode: OpRailTrame, Format: 0x01, Payload: []byte("REQ PLAN\n.\n"),
	})
	if err != nil {
		t.Fatal(err)
	}
	raw[3] = 0x07
	recalerCRC(t, raw)
	cSrv, cCli := net.Pipe()
	go func() {
		_, _ = cSrv.Write(raw)
		_ = cSrv.Close()
	}()
	if _, _, err := LireTrameTCCRail(cCli); err == nil {
		t.Fatal("opcode 0x07 accepte a tort a la lecture")
	}
}

// recalerCRC : recalcule le CRC-32 d une trame encodee apres corruption
// volontaire d un champ (pour atteindre la branche de rejet visee).
func recalerCRC(t *testing.T, raw []byte) {
	t.Helper()
	binary.BigEndian.PutUint32(raw[len(raw)-4:], crc32.ChecksumIEEE(raw[:len(raw)-4]))
}

// Version ou flags invalides : rejet fail-closed (CRC recalcule pour isoler
// la branche version/flags, verdict A_CORRIGER #175).
func TestRailVersionFlagsInvalides(t *testing.T) {
	for i, cas := range []struct {
		nom string
		pos int
		val byte
	}{{"version 0x02", 0, 0x02}, {"flags 0x01", 2, 0x01}} {
		raw, err := EncoderTrameTCCRail(TrameTCC{
			Sequence: 1, SessionID: sessionFixtureRail, SourceID: 1,
			Opcode: OpRailTrame, Format: 0x01, Payload: []byte("REQ PLAN\n.\n"),
		})
		if err != nil {
			t.Fatal(err)
		}
		raw[cas.pos] = cas.val
		recalerCRC(t, raw)
		cSrv, cCli := net.Pipe()
		go func() {
			_, _ = cSrv.Write(raw)
			_ = cSrv.Close()
		}()
		if _, _, err := LireTrameTCCRail(cCli); err == nil {
			t.Fatalf("cas %d (%s) accepte a tort", i, cas.nom)
		}
	}
}

// Troncature : en-tete incomplet ou charge annoncee jamais recue -> erreur
// definitive, l appelant ferme la connexion (verdict A_CORRIGER #175).
func TestRailTroncature(t *testing.T) {
	raw, err := EncoderTrameTCCRail(TrameTCC{
		Sequence: 1, SessionID: sessionFixtureRail, SourceID: 1,
		Opcode: OpRailTrame, Format: 0x01, Payload: []byte("REQ PLAN\n.\n"),
	})
	if err != nil {
		t.Fatal(err)
	}
	// en-tete tronque (30 octets sur 45)
	cSrv, cCli := net.Pipe()
	go func() {
		_, _ = cSrv.Write(raw[:30])
		_ = cSrv.Close()
	}()
	if _, _, err := LireTrameTCCRail(cCli); err == nil {
		t.Fatal("en-tete tronque accepte a tort")
	}
	// charge annoncee jamais recue (en-tete seul)
	cSrv2, cCli2 := net.Pipe()
	go func() {
		_, _ = cSrv2.Write(raw[:EntêteTCC])
		_ = cSrv2.Close()
	}()
	if _, _, err := LireTrameTCCRail(cCli2); err == nil {
		t.Fatal("charge tronquee acceptee a tort")
	}
}

// CRC invalide : rejet fail-closed.
func TestRailCRCInvalide(t *testing.T) {
	raw, err := EncoderTrameTCCRail(TrameTCC{
		Sequence: 1, SessionID: sessionFixtureRail, SourceID: 1,
		Opcode: OpRailTrame, Format: 0x01, Payload: []byte("REQ PLAN\n.\n"),
	})
	if err != nil {
		t.Fatal(err)
	}
	raw[len(raw)-1] ^= 0xFF
	cSrv, cCli := net.Pipe()
	go func() {
		_, _ = cSrv.Write(raw)
		_ = cSrv.Close()
	}()
	if _, _, err := LireTrameTCCRail(cCli); err == nil {
		t.Fatal("CRC invalide accepte a tort")
	}
}
