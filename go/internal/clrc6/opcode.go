// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Package clrc6 : codec du profil de fil CLRC/6 (SPEC COORD LANG v6,
// Rail Compact). Fail-closed : tout octet, trame ou champ hors liste
// blanche est rejete ; le sidecar ne repare jamais.
package clrc6

import "fmt"

// Versions transportees par les bits b1-b0.
const (
	VersionMarqueur      byte = 0b00 // marqueur de trame, pas un opcode
	VersionV2Historique  byte = 0b01
	VersionV4Laboratoire byte = 0b10
	VersionV6            byte = 0b11
)

// Intentions (b3-b2).
const (
	IntentObs byte = 0b00 // constat sans effet sur les droits ni la phase
	IntentReq byte = 0b01 // demande impliquant une decision d'un autre
	IntentDec byte = 0b10 // acte qui change les droits, la phase ou l'etat
	IntentRej byte = 0b11 // refus ou blocage explicite
)

// Opcode : un octet (verb<<4 | intent<<2 | version).
type Opcode byte

// Registre des 12 opcodes attribues (spec v6, section 5).
const (
	OpPresenceObs Opcode = 0x03 // PRESENCE:OBS hello, announce, withdraw
	OpHB          Opcode = 0x13 // HB:OBS heartbeat, octet seul
	OpMissionDec  Opcode = 0x2B // MISSION:DEC open, close, recv_ack
	OpPlanReq     Opcode = 0x37 // PLAN:REQ submit
	OpCritObs     Opcode = 0x43 // CRIT:OBS open
	OpCritDec     Opcode = 0x4B // CRIT:DEC pass
	OpCritRej     Opcode = 0x4F // CRIT:REJ reject
	OpExecDec     Opcode = 0x5B // EXEC:DEC declare
	OpEvidObs     Opcode = 0x63 // EVID:OBS submit
	OpVerdDec     Opcode = 0x7B // VERD:DEC grant, verdict_ok
	OpVerdRej     Opcode = 0x7F // VERD:REJ deny, verdict_nok, abort
	OpErrRej      Opcode = 0x8F // ERR:REJ reject (hub seul)
)

var listeBlanche = map[Opcode]bool{
	OpPresenceObs: true,
	OpHB:          true,
	OpMissionDec:  true,
	OpPlanReq:     true,
	OpCritObs:     true,
	OpCritDec:     true,
	OpCritRej:     true,
	OpExecDec:     true,
	OpEvidObs:     true,
	OpVerdDec:     true,
	OpVerdRej:     true,
	OpErrRej:      true,
}

var noms = map[Opcode]string{
	OpPresenceObs: "PRESENCE:OBS",
	OpHB:          "HB:OBS",
	OpMissionDec:  "MISSION:DEC",
	OpPlanReq:     "PLAN:REQ",
	OpCritObs:     "CRIT:OBS",
	OpCritDec:     "CRIT:DEC",
	OpCritRej:     "CRIT:REJ",
	OpExecDec:     "EXEC:DEC",
	OpEvidObs:     "EVID:OBS",
	OpVerdDec:     "VERD:DEC",
	OpVerdRej:     "VERD:REJ",
	OpErrRej:      "ERR:REJ",
}

// EncodeOpcode compose l'octet depuis verbe, intention et version.
func EncodeOpcode(verb, intent, version byte) Opcode {
	return Opcode(verb<<4 | intent<<2 | version)
}

// Verb retourne le verbe (b7-b4).
func (o Opcode) Verb() byte { return byte(o) >> 4 }

// Intent retourne l'intention (b3-b2).
func (o Opcode) Intent() byte { return (byte(o) >> 2) & 0b11 }

// Version retourne la version (b1-b0).
func (o Opcode) Version() byte { return byte(o) & 0b11 }

// String retourne le nom symbolique de l'opcode.
func (o Opcode) String() string {
	if n, ok := noms[o]; ok {
		return n
	}
	return fmt.Sprintf("OPCODE_INCONNU(0x%02X)", byte(o))
}

// DecodeOpcode valide un octet d'opcode : version d'abord, puis liste
// blanche (ordre de la spec v6, section 12). Retourne E_VERSION ou
// E_OPCODE en cas de rejet ; jamais de correction implicite.
func DecodeOpcode(o Opcode) (Opcode, error) {
	if o.Version() != VersionV6 {
		return 0, ErrVersion
	}
	if !listeBlanche[o] {
		return 0, ErrOpcode
	}
	return o, nil
}
