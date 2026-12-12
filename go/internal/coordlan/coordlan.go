// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Package coordlan : codec COORD Lang v4.2 (spec M-COORD-LAN-01, figee).
// Trame binaire : 5 octets d'en-tete (6 si F1=1), charge, CRC-8.
// Fail-closed : toute erreur de decodage = ErrTrameInvalide, jamais de
// reprise au mieux. Aucun appel reseau, aucune cle, aucune dependance
// hors stdlib.
package coordlan

import "sync/atomic"


// Version de trame (4 bits hauts de l'octet 0).
const Ver byte = 0x4

// Flags (4 bits bas de l'octet 0).
const (
	FlagChiffrement byte = 0x08 // F3 : AES-256-GCM (charge seule)
	FlagZstd        byte = 0x04 // F2 : compression zstd (non impl v1)
	FlagExtension   byte = 0x02 // F1 : trame etendue (octet 5 = LEN_H)
	FlagReserve     byte = 0x01 // F0 : reserve, toujours 0
)

// Classes d'opcodes (4 bits hauts de l'octet 3).
const (
	ClasseControle    byte = 0x0
	ClasseOrdre       byte = 0x1
	ClasseDonnee      byte = 0x2
	ClasseResultat    byte = 0x3
	ClasseRaisonnement byte = 0x4
)

// OpCodes v1 (4 bits bas de l'octet 3).
const (
	OpHello   byte = 0x0
	OpAck     byte = 0x1
	OpPing    byte = 0x2
	OpPong    byte = 0x3
	OpErreur  byte = 0xE
	OpExt     byte = 0xF
	OpExec    byte = 0x0
	OpStop    byte = 0x1
	OpParam   byte = 0x2
	OpPush    byte = 0x0
	OpArtifact byte = 0x1
	OpOk      byte = 0x0
	OpKo      byte = 0x1
	OpPartial byte = 0x2
	OpTrace   byte = 0x0
	OpJustif  byte = 0x1
)

// opcodesV1 : opcodes definies par classe ; 0xF = EXT, legitime
// uniquement avec F1=1 (opcode etendu sur 2 octets, a partir de v2).
var opcodesV1 = map[byte]map[byte]bool{
	ClasseControle:     {OpHello: true, OpAck: true, OpPing: true, OpPong: true, OpErreur: true, OpExt: true},
	ClasseOrdre:        {OpExec: true, OpStop: true, OpParam: true, OpExt: true},
	ClasseDonnee:       {OpPush: true, OpArtifact: true, OpExt: true},
	ClasseResultat:     {OpOk: true, OpKo: true, OpPartial: true, OpExt: true},
	ClasseRaisonnement: {OpTrace: true, OpJustif: true, OpExt: true},
}

// Trame : representation logique d'une trame COORD Lang.
type Trame struct {
	Ver   byte
	Flags byte
	Src   byte
	Dst   byte
	Classe byte
	Op    byte
	Charge []byte
}

// ErrTrameInvalide : rejet explicite, motif lisible (fail-closed).
type ErrTrameInvalide struct{ Motif string }

func (e *ErrTrameInvalide) Error() string { return "trame invalide : " + e.Motif }

// ErrNodeInvalide : rejet d'enregistrement de noeud (registre).
type ErrNodeInvalide struct{ Motif string }

func (e *ErrNodeInvalide) Error() string { return "noeud invalide : " + e.Motif }

// opcodeValide : classe <= 0x4, op connue en v1, EXT seulement avec F1.
func opcodeValide(classe, op byte, flags byte) error {
	ops, ok := opcodesV1[classe]
	if !ok {
		return &ErrTrameInvalide{Motif: "classe inconnue en v1"}
	}
	if !ops[op] {
		return &ErrTrameInvalide{Motif: "opcode inconnue en v1"}
	}
	if op == OpExt && flags&FlagExtension == 0 {
		return &ErrTrameInvalide{Motif: "opcode 0xF reservee aux trames etendues (F1=1)"}
	}
	return nil
}

// MasqueRetenu : HELLO/ACK, intersection des masques de capacites.
func MasqueRetenu(a, b byte) byte { return a & b }



// ---------------------------------------------------------------------------
// Patch v4.3 (COORD Net v0.44, figee le 10/12/2026) : opcode TRANSIT.

// OpTransit : opcode TRANSIT (classe Controle, op 0xF). Charge utile =
// un paquet COORD Net CBOR complet, brut. Legitime uniquement en trame
// etendue F1=1 ; F2 interdit ; DST != 0xFF (spec v0.44, clauses B-1 a B-4).
const OpTransit = OpExt

// CapTransit : bit 5 du masque HELLO = "TRANSIT/Net capable".
// Bits 6-7 restent reserves 0.
const CapTransit byte = 0x20

// RejetsTransit : compteurs de rejet TRANSIT (clause B-3.4) : diagnostic
// en zone grise, sans aucune donnee identifiable.
var RejetsTransit struct {
	F1, F2, DST, CRC, CBOR atomic.Int64
}

// EstTransit : true si l'opcode est TRANSIT (classe Controle, op 0xF).
func EstTransit(classe, op byte) bool {
	return classe == ClasseControle && op == OpTransit
}

// TransitRejeterCBOR : a appeler par le module de routage lorsque la
// charge d'une trame TRANSIT n'est pas un CBOR valide (B-3.1 : rejet
// explicite, sans panic, compteur dedie).
func TransitRejeterCBOR() { RejetsTransit.CBOR.Add(1) }
