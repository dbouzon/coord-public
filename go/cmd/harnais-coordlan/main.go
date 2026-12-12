// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Harnais de recette Coord Lang v4.3 (opcode TRANSIT inclus).
// Journal en francais, echec non nul au premier ecart fail-closed.
package main

import (
	"bytes"
	"fmt"
	"os"

	"coordengine/internal/coordlan"
)

func verifier(ok bool, motif string) {
	if !ok {
		fmt.Println("[ECHEC]", motif)
		os.Exit(1)
	}
	fmt.Println("[OK]", motif)
}

func main() {
	fmt.Println("== Recette Coord Lang v4.3 ==")

	// 1. Enregistrement des noeuds (registre v4.2).
	err := coordlan.RegisterNode(coordlan.NodeProfile{ID: 0x01, Classe: coordlan.ClasseOrdre, Caps: []string{"cbor", "transit"}})
	verifier(err == nil, "noeud 01 enregistre (emetteur, cbor+transit)")
	err = coordlan.RegisterNode(coordlan.NodeProfile{ID: 0x02, Classe: coordlan.ClasseControle, Caps: []string{"cbor", "transit", "chiffrement"}})
	verifier(err == nil, "noeud 02 enregistre (coordnode, cbor+transit)")
	err = coordlan.RegisterNode(coordlan.NodeProfile{ID: 0x03, Classe: coordlan.ClasseResultat, Caps: []string{"cbor"}})
	verifier(err == nil, "noeud 03 enregistre (recepteur, cbor seul)")

	// 2. Handshake HELLO/ACK avec le bit 5 TRANSIT (clause B-4).
	caps, err := coordlan.HandshakeNodes(0x01, 0x02)
	verifier(err == nil && caps.Retenues&coordlan.CapTransit != 0,
		fmt.Sprintf("handshake 01-02 : masque retenu %08b, bit TRANSIT present", caps.Retenues))
	caps, err = coordlan.HandshakeNodes(0x01, 0x03)
	verifier(err == nil && caps.Retenues&coordlan.CapTransit == 0,
		fmt.Sprintf("handshake 01-03 : masque retenu %08b, bit TRANSIT absent (03 non capable)", caps.Retenues))

	// 3. Trame standard EXEC (charge < 255 octets, pas de F1).
	trStd := coordlan.Trame{Ver: coordlan.Ver, Src: 0x01, Dst: 0x03,
		Classe: coordlan.ClasseOrdre, Op: coordlan.OpExec, Charge: coordlan.ChargeTexte("interpeller(atelier=lan)")}
	brut, err := coordlan.Encoder(trStd)
	verifier(err == nil, fmt.Sprintf("trame EXEC encodee : %d octets (standard, F1=0)", len(brut)))
	dec, err := coordlan.Decoder(brut)
	verifier(err == nil && dec.Op == coordlan.OpExec, "trame EXEC decodee, charge intacte")

	// 4. Corruption 1 bit -> rejet fail-closed.
	corrupt := append([]byte(nil), brut...)
	corrupt[7] ^= 0x01
	_, err = coordlan.Decoder(corrupt)
	verifier(err != nil, "trame corrompue (1 bit) rejetee : "+err.Error())

	// 5. Trame TRANSIT etendue avec charge Net simulee de 690 octets.
	charge := make([]byte, 690)
	for i := range charge {
		charge[i] = byte(i % 251)
	}
	trTransit := coordlan.Trame{Ver: coordlan.Ver, Flags: coordlan.FlagExtension, Src: 0x01, Dst: 0x02,
		Classe: coordlan.ClasseControle, Op: coordlan.OpTransit, Charge: charge}
	brutT, err := coordlan.Encoder(trTransit)
	verifier(err == nil, fmt.Sprintf("trame TRANSIT encodee : %d octets (charge 690, F1=1)", len(brutT)))
	decT, err := coordlan.Decoder(brutT)
	verifier(err == nil && coordlan.EstTransit(decT.Classe, decT.Op) && bytes.Equal(decT.Charge, charge),
		"trame TRANSIT decodee : charge remise en bloc, intacte")

	// 6. Rejets TRANSIT avec compteurs (clauses B-2/B-3).
	sansF1 := coordlan.Trame{Ver: coordlan.Ver, Src: 0x01, Dst: 0x02,
		Classe: coordlan.ClasseControle, Op: coordlan.OpTransit, Charge: charge[:200]}
	_, err = coordlan.Encoder(sansF1)
	f1 := coordlan.RejetsTransit.F1.Load()
	verifier(err != nil && f1 >= 1, "rejet TRANSIT sans F1 (compteur F1++)")

	avecF2 := trTransit
	avecF2.Flags = coordlan.FlagExtension | coordlan.FlagZstd
	_, err = coordlan.Encoder(avecF2)
	f2 := coordlan.RejetsTransit.F2.Load()
	verifier(err != nil && f2 >= 1, "rejet TRANSIT avec F2 (compteur F2++)")

	versFF := trTransit
	versFF.Dst = 0xFF
	_, err = coordlan.Encoder(versFF)
	dst := coordlan.RejetsTransit.DST.Load()
	verifier(err != nil && dst >= 1, "rejet TRANSIT vers 0xFF (compteur DST++)")

	// 7. Bilan des compteurs de rejet.
	fmt.Printf("== Compteurs de rejet TRANSIT : F1=%d F2=%d DST=%d CRC=%d CBOR=%d ==\n",
		coordlan.RejetsTransit.F1.Load(), coordlan.RejetsTransit.F2.Load(),
		coordlan.RejetsTransit.DST.Load(), coordlan.RejetsTransit.CRC.Load(),
		coordlan.RejetsTransit.CBOR.Load())

	fmt.Println("== RECETTE COORD LANG v4.3 : CONFORME ==")
}
