// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package clrc6

import (
	"errors"
	"io"
)

// Erreurs du codec (registre ferme, section 12 de la spec v6).
var (
	ErrFrame   = errors.New("E_FRAME")
	ErrVersion = errors.New("E_VERSION")
	ErrOpcode  = errors.New("E_OPCODE")
)

// Constantes de framing (spec v6, section 4).
const (
	MarqueurTrame     byte = 0x00 // debut de trame ordinaire, jamais un opcode
	TailleMaxCorps         = 1 << 20
	MaxOctetsLongueur      = 3 // ULEB128 : 3 octets au plus, encodage minimal
)

// Trame : une trame lue sur le flux. HB vrai uniquement pour le
// heartbeat d'un seul octet (ni longueur ni corps).
type Trame struct {
	Opcode Opcode
	Corps  []byte
	HB     bool
}

// LireTrame lit exactement une trame depuis un flux d'octets.
// 0x13 isole = heartbeat ; 0x00 = debut de trame ordinaire ;
// tout autre premier octet = erreur de trame. Le lecteur consomme
// exactement le nombre d'octets annonces : un 0x13 dans le corps
// d'une trame n'est jamais ambigu.
func LireTrame(r io.Reader) (Trame, error) {
	var premier [1]byte
	if _, err := io.ReadFull(r, premier[:]); err != nil {
		return Trame{}, ErrFrame
	}
	if premier[0] == byte(OpHB) {
		return Trame{Opcode: OpHB, HB: true}, nil
	}
	if premier[0] != MarqueurTrame {
		return Trame{}, ErrFrame
	}
	var opOctet [1]byte
	if _, err := io.ReadFull(r, opOctet[:]); err != nil {
		return Trame{}, ErrFrame
	}
	op, err := DecodeOpcode(Opcode(opOctet[0]))
	if err != nil {
		return Trame{}, err
	}
	n, err := lireULEB128(r)
	if err != nil {
		return Trame{}, err
	}
	if n < 1 || n > TailleMaxCorps {
		return Trame{}, ErrFrame
	}
	corps := make([]byte, n)
	if _, err := io.ReadFull(r, corps); err != nil {
		return Trame{}, ErrFrame
	}
	return Trame{Opcode: op, Corps: corps}, nil
}

// EcrireTrame emet une trame ordinaire : marqueur, opcode, ULEB128
// minimal de la longueur, corps. Rejete un corps vide (n >= 1 requis).
func EcrireTrame(w io.Writer, op Opcode, corps []byte) error {
	if _, err := DecodeOpcode(op); err != nil {
		return err
	}
	if len(corps) < 1 || len(corps) > TailleMaxCorps {
		return ErrFrame
	}
	if _, err := w.Write([]byte{MarqueurTrame, byte(op)}); err != nil {
		return err
	}
	if err := ecrireULEB128(w, uint64(len(corps))); err != nil {
		return err
	}
	_, err := w.Write(corps)
	return err
}

// EcrireHB emet le heartbeat d'un seul octet, dans les deux profils.
func EcrireHB(w io.Writer) error {
	_, err := w.Write([]byte{byte(OpHB)})
	return err
}

// lireULEB128 : entier non signe, encodage minimal, 3 octets au plus.
// Un encodage non minimal (dernier octet nul apres continuation) est
// rejete, de meme qu'une longueur de plus de 3 octets.
func lireULEB128(r io.Reader) (uint64, error) {
	var valeur uint64
	octets := 0
	for {
		var un [1]byte
		if _, err := io.ReadFull(r, un[:]); err != nil {
			return 0, ErrFrame
		}
		octets++
		if octets > MaxOctetsLongueur {
			return 0, ErrFrame
		}
		b := un[0]
		valeur |= uint64(b&0x7f) << (7 * uint(octets-1))
		if b&0x80 == 0 {
			if b == 0 && octets > 1 {
				return 0, ErrFrame // encodage non minimal
			}
			return valeur, nil
		}
	}
}

// ecrireULEB128 : encodage minimal du nombre de octets du corps.
func ecrireULEB128(w io.Writer, n uint64) error {
	var buf [MaxOctetsLongueur]byte
	i := 0
	for n > 0 {
		b := byte(n & 0x7f)
		n >>= 7
		if n > 0 {
			b |= 0x80
		}
		if i >= MaxOctetsLongueur {
			return ErrFrame
		}
		buf[i] = b
		i++
	}
	_, err := w.Write(buf[:i])
	return err
}
