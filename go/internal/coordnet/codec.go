// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordnet

import (
	"bytes"

	"github.com/fxamacker/cbor/v2"
)

// Encoder : paquet -> CBOR brut. Refuse (fail-closed, A-T1) tout paquet
// invalide ou dont le CBOR depasse la MTU : les gros corps passent par
// les blocs, jamais par des paquets geants ; pas de fragmentation.
func Encoder(p Paquet) ([]byte, error) {
	if err := p.Valider(); err != nil {
		return nil, err
	}
	brut, err := cbor.Marshal(p)
	if err != nil {
		return nil, &ErrPaquetInvalide{Motif: "encodage CBOR impossible"}
	}
	if len(brut) > MTUNet {
		return nil, &ErrPaquetInvalide{Motif: "CBOR depasse la MTU (65535 octets) : passer par les blocs"}
	}
	return brut, nil
}

// Decoder : CBOR brut -> paquet. Fail-closed : erreur explicite sur
// CBOR invalide ou paquet non conforme, jamais de decodage au mieux.
func Decoder(brut []byte) (Paquet, error) {
	var p Paquet
	dec := cbor.NewDecoder(bytes.NewReader(brut))
	if err := dec.Decode(&p); err != nil {
		return Paquet{}, &ErrPaquetInvalide{Motif: "CBOR invalide"}
	}
	if err := p.Valider(); err != nil {
		return Paquet{}, err
	}
	return p, nil
}
