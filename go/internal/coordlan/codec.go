// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordlan

import "encoding/base64"

// Encoder : trame logique -> octets. Applique la bascule 15 octets
// (deja refletee dans Charge par l'appelant ou ChargeTexte), pose F1
// automatiquement si la charge depasse 255 octets, calcule le CRC-8
// (LEN_H inclus), refuse Classe > 0x4, op inconnue v1, F0 != 0,
// F3/F2 non implantees en v1 (fail-closed, report PHASE_TEST).
func Encoder(t Trame) ([]byte, error) {
	if t.Ver > Ver {
		return nil, &ErrTrameInvalide{Motif: "version de trame non supportee"}
	}
	if t.Flags&FlagReserve != 0 {
		return nil, &ErrTrameInvalide{Motif: "F0 reserve doit valoir 0"}
	}
	if t.Flags&(FlagChiffrement|FlagZstd) != 0 {
		if t.Flags&FlagZstd != 0 && EstTransit(t.Classe, t.Op) {
			RejetsTransit.F2.Add(1)
		}
		return nil, &ErrTrameInvalide{Motif: "F3/F2 non implantes en v1 (PHASE_TEST)"}
	}
	if t.Src == 0xFF {
		return nil, &ErrTrameInvalide{Motif: "SRC 0xFF reserve a la diffusion"}
	}
	if EstTransit(t.Classe, t.Op) && t.Dst == 0xFF {
		RejetsTransit.DST.Add(1)
		return nil, &ErrTrameInvalide{Motif: "TRANSIT vers 0xFF interdit (diffusion reservee a la couche Net)"}
	}
	n := len(t.Charge)
	if n > 0xFFFF {
		return nil, &ErrTrameInvalide{Motif: "charge > 65535 octets"}
	}
	// Flags EFFECTIFS : F1 pose selon la longueur reelle de la charge,
	// AVANT toute validation (ajustement pre-fusion v0.44) : l'opcode
	// 0xF (EXT/TRANSIT) est valide des que la trame emise sera etendue,
	// sans exiger que l'appelant pose F1 lui-meme. Une opcode 0xF dont
	// la charge tient en trame standard reste rejetee (F1 effectif = 0).
	flags := t.Flags
	hdrLen := 5
	if n > 255 {
		flags |= FlagExtension
		hdrLen = 6
	} else {
		flags &^= FlagExtension
	}
	if err := opcodeValide(t.Classe, t.Op, flags); err != nil {
		if EstTransit(t.Classe, t.Op) && flags&FlagExtension == 0 {
			RejetsTransit.F1.Add(1) // rejet F1 : charge trop courte pour une trame etendue
		}
		return nil, err
	}
	out := make([]byte, 0, hdrLen+n+1)
	out = append(out, Ver<<4|flags, t.Src, t.Dst, t.Classe<<4|t.Op, byte(n))
	if flags&FlagExtension != 0 {
		out = append(out, byte(n>>8))
	}
	out = append(out, t.Charge...)
	return append(out, CRC8(out)), nil
}

// Decoder : octets -> trame logique. Rejet explicite (fail-closed) si
// longueur insuffisante, CRC invalide, VER > 0x4, F0 != 0, longueur
// declaree != longueur reelle, ou opcode inconnue v1.
func Decoder(b []byte) (Trame, error) {
	if len(b) < 6 {
		return Trame{}, &ErrTrameInvalide{Motif: "longueur < 6 octets"}
	}
	ver := b[0] >> 4
	flags := b[0] & 0x0F
	transit := len(b) > 3 && b[3] == OpTransit
	if ver > Ver {
		return Trame{}, &ErrTrameInvalide{Motif: "version de trame future"}
	}
	if flags&FlagReserve != 0 {
		return Trame{}, &ErrTrameInvalide{Motif: "F0 reserve doit valoir 0"}
	}
	if flags&(FlagChiffrement|FlagZstd) != 0 {
		if transit && flags&FlagZstd != 0 {
			RejetsTransit.F2.Add(1)
		}
		return Trame{}, &ErrTrameInvalide{Motif: "F3/F2 non implantes en v1 (PHASE_TEST)"}
	}
	hdrLen := 5
	declared := int(b[4])
	if flags&FlagExtension != 0 {
		hdrLen = 6
		declared += int(b[5]) << 8
	}
	if CRC8(b[:len(b)-1]) != b[len(b)-1] {
		if transit {
			RejetsTransit.CRC.Add(1)
		}
		return Trame{}, &ErrTrameInvalide{Motif: "CRC-8 invalide"}
	}
	if len(b) != hdrLen+declared+1 {
		return Trame{}, &ErrTrameInvalide{Motif: "longueur declaree != longueur reelle"}
	}
	t := Trame{
		Ver:    ver,
		Flags:  flags,
		Src:    b[1],
		Dst:    b[2],
		Classe: b[3] >> 4,
		Op:     b[3] & 0x0F,
	}
	if err := opcodeValide(t.Classe, t.Op, flags); err != nil {
		if transit && flags&FlagExtension == 0 {
			RejetsTransit.F1.Add(1)
		}
		return Trame{}, err
	}
	if transit && t.Dst == 0xFF {
		RejetsTransit.DST.Add(1)
		return Trame{}, &ErrTrameInvalide{Motif: "TRANSIT vers 0xFF interdit (diffusion reservee a la couche Net)"}
	}
	t.Charge = append([]byte(nil), b[hdrLen:hdrLen+declared]...)
	return t, nil
}

// ChargeTexte : bascule 15 octets (regle v3.1 inchangee). <= 15 octets
// = octets bruts ; >= 16 octets = Base64-URL sur canal texte.
func ChargeTexte(s string) []byte {
	if len(s) <= 15 {
		return []byte(s)
	}
	return []byte(base64.RawURLEncoding.EncodeToString([]byte(s)))
}

// DecodeChargeTexte : inverse de ChargeTexte.
func DecodeChargeTexte(c []byte) (string, error) {
	if len(c) <= 15 {
		return string(c), nil
	}
	d, err := base64.RawURLEncoding.DecodeString(string(c))
	if err != nil {
		return "", &ErrTrameInvalide{Motif: "charge Base64-URL invalide"}
	}
	return string(d), nil
}

// Handshake : HELLO/ACK, intersection des masques de capacites.
// Le message HELLO porte le masque emetteur, ACK le masque retenu.
func Handshake(mesCapacites byte) (retenues byte, err error) {
	if mesCapacites&0xC0 != 0 {
		return 0, &ErrTrameInvalide{Motif: "bits 6-7 du masque reserves (bit 5 = TRANSIT depuis v4.3)"}
	}
	return mesCapacites, nil
}
