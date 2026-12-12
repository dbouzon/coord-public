// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Pont Lang <-> Net : l'inversion de l'empilement (v0.44 T0-T2).
// Le paquet Net voyage TOUJOURS comme charge utile d'une trame coordlan
// TRANSIT ; il n'est jamais ouvert par la couche locale.
package coordnet

import (
	"coordengine/internal/coordlan"
)

// Envelopper : paquet Net -> trame TRANSIT coordlan (B-1/B-2).
// La trame est etendue (charge >= 690 octets mesures), DST doit etre
// un octet unicast resolu (jamais 0xFF), F2 interdit.
func Envelopper(p Paquet, src, dst byte) (coordlan.Trame, error) {
	brut, err := Encoder(p)
	if err != nil {
		return coordlan.Trame{}, err
	}
	return coordlan.Trame{
		Ver:    coordlan.Ver,
		Flags:  coordlan.FlagExtension,
		Src:    src,
		Dst:    dst,
		Classe: coordlan.ClasseControle,
		Op:     coordlan.OpTransit,
		Charge: brut,
	}, nil
}

// Decharger : trame TRANSIT -> paquet Net (B-3.1). Fail-closed sur
// trame non TRANSIT ou CBOR invalide : rejet explicite, jamais de
// decodage au mieux, et le compteur TransitRejectedCBOR du rail est
// incremente (B-3.4).
func Decharger(t coordlan.Trame) (Paquet, error) {
	if !coordlan.EstTransit(t.Classe, t.Op) {
		return Paquet{}, &ErrPaquetInvalide{Motif: "trame non TRANSIT"}
	}
	p, err := Decoder(t.Charge)
	if err != nil {
		coordlan.TransitRejeterCBOR()
		return Paquet{}, err
	}
	return p, nil
}
