// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordlan

import (
	"fmt"
)

// Cinq scenarios de validation consolidés par l'atelier ameliorer-cette
// (spec v4.2, §4bis règle 5).

// Exemple 1 : déclaration de capacité (RegisterNode) puis lecture.
func ExampleRegisterNode() {
	_ = RegisterNode(NodeProfile{ID: 0x01, Classe: ClasseOrdre, Caps: []string{"jsonld", "cbor"}})
	_ = RegisterNode(NodeProfile{ID: 0x02, Classe: ClasseResultat, Caps: []string{"cbor", "zstd", "chiffrement"}})
	err := RegisterNode(NodeProfile{ID: Broadcast, Classe: ClasseControle})
	fmt.Println("rejet diffusion:", err != nil)
	p, err := Node(0x02)
	fmt.Printf("noeud %02X classe %X err=%v", p.ID, p.Classe, err)
	// Output:
	// rejet diffusion: true
	// noeud 02 classe 3 err=<nil>
}

// Exemple 2 : bascule 15/16 octets sur charge textuelle.
func ExampleChargeTexte() {
	court := ChargeTexte("ETIQ:ok")
	long := ChargeTexte("piece de seize octets..")
	fmt.Println(len(court), len(long))
	s, _ := DecodeChargeTexte(long)
	fmt.Println(s)
	// Output:
	// 7 31
	// piece de seize octets..
}

// Exemple 3 : round-trip handshake avec CRC sur chaque segment.
func ExampleHandshakeNodes() {
	_ = RegisterNode(NodeProfile{ID: 0x11, Caps: []string{"cbor", "zstd"}})
	_ = RegisterNode(NodeProfile{ID: 0x12, Caps: []string{"cbor", "chiffrement"}})
	caps, err := HandshakeNodes(0x11, 0x12)
	fmt.Printf("retenues=%02X err=%v", caps.Retenues, err)
	// La trame HELLO porte le masque ; le CRC-8 couvre chaque segment.
	b, err := Encoder(Trame{Src: 0x11, Dst: 0x12, Classe: ClasseControle, Op: OpHello, Charge: []byte{caps.Retenues}})
	t, derr := Decoder(b)
	fmt.Printf(" hello=%d ver=%X err=%v/%v", len(b), t.Ver, err, derr)
	// Output:
	// retenues=02 err=<nil> hello=7 ver=4 err=<nil>/<nil>
}

// Exemple 4 : dégradation gracieuse (nœud absent, fail-closed explicite).
func Example_handshakeAbsent() {
	_, err := HandshakeNodes(0x21, 0xEE)
	fmt.Println("rejet:", err)
	// Output:
	// rejet: noeud invalide : noeud absent du registre
}

// Exemple 5 : bout-en-bout, ordre EXEC, charge Base64-URL (F3 en PHASE_TEST).
func ExampleEncoder() {
	charge := ChargeTexte("O:etiquetter(cible=ATELIER)")
	b, err := Encoder(Trame{Src: 0x01, Dst: 0x02, Classe: ClasseOrdre, Op: OpExec, Charge: charge})
	if err != nil {
		fmt.Println("erreur:", err)
		return
	}
	t, err := Decoder(b)
	if err != nil {
		fmt.Println("erreur:", err)
		return
	}
	s, _ := DecodeChargeTexte(t.Charge)
	fmt.Printf("ver=%X src=%02X dst=%02X classe=%X op=%X charge=%s", t.Ver, t.Src, t.Dst, t.Classe, t.Op, s)
	// Output:
	// ver=4 src=01 dst=02 classe=1 op=0 charge=O:etiquetter(cible=ATELIER)
}
