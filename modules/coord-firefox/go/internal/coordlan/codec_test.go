// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordlan

import (
	"bytes"
	"math/rand"
	"testing"
)

// Vecteurs figes v4.2 : CRC-8/ATM.
func TestCRC8Vecteurs(t *testing.T) {
	if got := CRC8([]byte("123456789")); got != 0xF4 {
		t.Fatalf("CRC8(\"123456789\") = %#x, attendu 0xF4", got)
	}
	if got := CRC8([]byte{0x00}); got != 0x00 {
		t.Fatalf("CRC8([0x00]) = %#x, attendu 0x00", got)
	}
}

func TestRoundTrip1000(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	tailles := []int{8, 64, 512}
	for i := 0; i < 1000; i++ {
		n := tailles[i%len(tailles)]
		charge := make([]byte, n)
		rng.Read(charge)
		src := Trame{Src: byte(1 + i%10), Dst: byte(11 + i%10), Classe: ClasseDonnee, Op: OpPush, Charge: charge}
		b, err := Encoder(src)
		if err != nil {
			t.Fatalf("i=%d : Encoder : %v", i, err)
		}
		dst, err := Decoder(b)
		if err != nil {
			t.Fatalf("i=%d : Decoder : %v", i, err)
		}
		if dst.Ver != Ver || dst.Src != src.Src || dst.Dst != src.Dst ||
			dst.Classe != src.Classe || dst.Op != src.Op ||
			!bytes.Equal(dst.Charge, charge) {
			t.Fatalf("i=%d : round-trip divergent : %+v vs %+v", i, dst, src)
		}
	}
}

func TestTrameEtendue(t *testing.T) {
	charge := bytes.Repeat([]byte{0xA5}, 300)
	b, err := Encoder(Trame{Src: 1, Dst: 2, Classe: ClasseOrdre, Op: OpExec, Charge: charge})
	if err != nil {
		t.Fatal(err)
	}
	if len(b) != 6+300+1 {
		t.Fatalf("en-tete attendu 6 octets (F1=1), longueur %d", len(b))
	}
	if b[0]&FlagExtension == 0 {
		t.Fatal("F1 attendu")
	}
	got, err := Decoder(b)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Charge, charge) {
		t.Fatal("charge etendue divergente")
	}
}

func TestRejetsFailClosed(t *testing.T) {
	b, err := Encoder(Trame{Src: 1, Dst: 2, Classe: ClasseControle, Op: OpPing})
	if err != nil {
		t.Fatal(err)
	}
	// CRC invalide : 1 bit retourne.
	c := append([]byte(nil), b...)
	c[len(c)-1] ^= 0x01
	if _, err := Decoder(c); err == nil {
		t.Fatal("CRC invalide accepte")
	}
	// Version future.
	c = append([]byte(nil), b...)
	c[0] = 0x50
	c[len(c)-1] = CRC8(c[:len(c)-1])
	if _, err := Decoder(c); err == nil {
		t.Fatal("version future acceptee")
	}
	// Trame tronquee.
	if _, err := Decoder(b[:len(b)-2]); err == nil {
		t.Fatal("trame tronquee acceptee")
	}
	// F0 reserve.
	if _, err := Encoder(Trame{Src: 1, Dst: 2, Classe: ClasseControle, Op: OpPing, Flags: FlagReserve}); err == nil {
		t.Fatal("F0 != 0 accepte")
	}
	// Classe inconnue.
	if _, err := Encoder(Trame{Src: 1, Dst: 2, Classe: 0x5, Op: OpPing}); err == nil {
		t.Fatal("classe 0x5 acceptee")
	}
	// Opcode inconnue v1.
	if _, err := Encoder(Trame{Src: 1, Dst: 2, Classe: ClasseControle, Op: 0x5}); err == nil {
		t.Fatal("opcode inconnue acceptee")
	}
	// EXT sans F1.
	if _, err := Encoder(Trame{Src: 1, Dst: 2, Classe: ClasseControle, Op: OpExt}); err == nil {
		t.Fatal("EXT sans F1 acceptee")
	}
	// SRC diffusion.
	if _, err := Encoder(Trame{Src: Broadcast, Dst: 2, Classe: ClasseControle, Op: OpPing}); err == nil {
		t.Fatal("SRC 0xFF accepte")
	}
	// F3 non implante v1.
	if _, err := Encoder(Trame{Src: 1, Dst: 2, Classe: ClasseControle, Op: OpPing, Flags: FlagChiffrement}); err == nil {
		t.Fatal("F3 accepte en v1")
	}
}

// Integrite : corpus de trames corrompues (1 bit, 1 octet, inversion
// d'octets) -> 100 % rejet.
func TestCorpusCorrompu(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	base, err := Encoder(Trame{Src: 1, Dst: 2, Classe: ClasseDonnee, Op: OpPush, Charge: []byte("charge-de-test-integrite")})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 200; i++ {
		c := append([]byte(nil), base...)
		switch i % 3 {
		case 0: // 1 bit retourne dans le corps
			p := rng.Intn(len(c) - 1)
			c[p] ^= 1 << uint(rng.Intn(8))
		case 1: // 1 octet ecrase
			c[rng.Intn(len(c)-1)] = byte(rng.Intn(256))
		case 2: // inversion de deux octets du corps
			p := rng.Intn(len(c) - 2)
			c[p], c[p+1] = c[p+1], c[p]
		}
		if _, err := Decoder(c); err == nil {
			t.Fatalf("corruption i=%d acceptee", i)
		}
	}
}

func TestBascule15Octets(t *testing.T) {
	court := "ETIQ court"
	long := "piece tres longue au-dela de quinze octets"
	if got := ChargeTexte(court); !bytes.Equal(got, []byte(court)) {
		t.Fatal("charge <= 15 octets doit rester brute")
	}
	if s, err := DecodeChargeTexte(ChargeTexte(court)); err != nil || s != court {
		t.Fatal("round-trip court divergent")
	}
	if s, err := DecodeChargeTexte(ChargeTexte(long)); err != nil || s != long {
		t.Fatal("round-trip long divergent")
	}
	if got := len(ChargeTexte(long)); got <= 15 {
		t.Fatal("charge longue doit passer en Base64-URL")
	}
}

func TestHandshakeMasque(t *testing.T) {
	hello := byte(0x1F) // tout sauf bits reserves
	hello &= 0x1F
	ret, err := Handshake(hello)
	if err != nil {
		t.Fatal(err)
	}
	if ret != hello {
		t.Fatal("masque retenu divergent")
	}
	if _, err := Handshake(0x40); err == nil {
		t.Fatal("bit reserve accepte")
	}
	if MasqueRetenu(0x1F, 0x03) != 0x03 {
		t.Fatal("intersection incorrecte")
	}
}


// LEN_H doit etre couvert par le CRC : un LEN_H altere est rejete.
func TestTrameEtendueCRCCouvreLENH(t *testing.T) {
	b, err := Encoder(Trame{Src: 1, Dst: 2, Classe: ClasseOrdre, Op: OpExec, Charge: bytes.Repeat([]byte{0x42}, 300)})
	if err != nil {
		t.Fatal(err)
	}
	c := append([]byte(nil), b...)
	c[5] ^= 0xFF // LEN_H altere, CRC non recalcule
	if _, err := Decoder(c); err == nil {
		t.Fatal("LEN_H altere sans CRC valide accepte")
	}
	c[5] ^= 0xFF
	c[5] -= 1 // LEN_H coherent avec une charge plus courte
	if _, err := Decoder(c); err == nil {
		t.Fatal("LEN_H incoherent accepte")
	}
}

// EXT sans F1 cote Decoder : rejet explicite meme avec un CRC valide.
func TestDecoderExtSansF1(t *testing.T) {
	b, err := Encoder(Trame{Src: 1, Dst: 2, Classe: ClasseControle, Op: OpPing})
	if err != nil {
		t.Fatal(err)
	}
	b[3] = ClasseControle<<4 | OpExt // op 0xF, F1 reste 0
	b[len(b)-1] = CRC8(b[:len(b)-1])
	if _, err := Decoder(b); err == nil {
		t.Fatal("EXT sans F1 acceptee par Decoder")
	}
}

// Toute entree de moins de 6 octets est rejetee.
func TestDecoderTropCourt(t *testing.T) {
	for n := 0; n < 6; n++ {
		if _, err := Decoder(make([]byte, n)); err == nil {
			t.Fatalf("entree de %d octets acceptee", n)
		}
	}
	if _, err := Decoder(nil); err == nil {
		t.Fatal("entree vide acceptee")
	}
}