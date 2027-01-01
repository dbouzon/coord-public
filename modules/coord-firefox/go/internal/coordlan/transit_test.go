package coordlan

import (
	"bytes"
	"testing"
)

// Tests du patch v4.3 (COORD Net v0.44, clauses B-1 a B-5).

func trameTransit(n int) Trame {
	charge := bytes.Repeat([]byte{0xA5}, n)
	return Trame{Ver: Ver, Flags: FlagExtension, Src: 0x01, Dst: 0x02, Classe: ClasseControle, Op: OpTransit, Charge: charge}
}

// B-1/B-5 : round-trip sur les vecteurs mesures (690, 755, 65535).
func TestTransitRoundTripVecteurs(t *testing.T) {
	for _, n := range []int{690, 755, 65535} {
		tr := trameTransit(n)
		brut, err := Encoder(tr)
		if err != nil {
			t.Fatalf("Encoder TRANSIT %d octets : %v", n, err)
		}
		if brut[0]&FlagExtension == 0 {
			t.Fatalf("TRANSIT %d : F1=1 attendu", n)
		}
		if brut[3] != OpTransit {
			t.Fatalf("TRANSIT %d : octet 3 != 0x0F", n)
		}
		dec, err := Decoder(brut)
		if err != nil {
			t.Fatalf("Decoder TRANSIT %d octets : %v", n, err)
		}
		if !bytes.Equal(dec.Charge, tr.Charge) {
			t.Fatalf("TRANSIT %d : charge alteree", n)
		}
		if !EstTransit(dec.Classe, dec.Op) {
			t.Fatalf("TRANSIT %d : opcode perdue", n)
		}
	}
}

// B-2.1 : TRANSIT sans F1 (charge <= 255) rejetee, compteur F1.
func TestTransitRejetF1(t *testing.T) {
	avant := RejetsTransit.F1.Load()
	_, err := Encoder(trameTransit(200))
	if err == nil {
		t.Fatal("TRANSIT 200 octets doit etre rejetee (F1=1 obligatoire)")
	}
	if RejetsTransit.F1.Load() != avant+1 {
		t.Fatal("compteur TransitRejectedF1 non incremente")
	}
}

// B-2.2 : F2 interdit sur TRANSIT, compteur F2 (cote encodeur et decodeur).
func TestTransitRejetF2(t *testing.T) {
	tr := trameTransit(690)
	tr.Flags = FlagZstd | FlagExtension
	avant := RejetsTransit.F2.Load()
	if _, err := Encoder(tr); err == nil {
		t.Fatal("TRANSIT avec F2 doit etre rejetee")
	}
	if RejetsTransit.F2.Load() != avant+1 {
		t.Fatal("compteur TransitRejectedF2 non incremente (Encoder)")
	}
	brut, err := Encoder(trameTransit(690))
	if err != nil {
		t.Fatal(err)
	}
	brut[0] |= FlagZstd
	brut[len(brut)-1] = CRC8(brut[:len(brut)-1]) // CRC recalculé : seul F2 est en cause
	RejetsTransit.F2.Store(avant)
	if _, err := Decoder(brut); err == nil {
		t.Fatal("Decoder TRANSIT avec F2 doit rejeter")
	}
	if RejetsTransit.F2.Load() != avant+1 {
		t.Fatal("compteur TransitRejectedF2 non incremente (Decoder)")
	}
}

// B-3.2 : DST 0xFF interdit, compteur DST (cote encodeur et decodeur).
func TestTransitRejetDST(t *testing.T) {
	tr := trameTransit(690)
	tr.Dst = 0xFF
	avant := RejetsTransit.DST.Load()
	if _, err := Encoder(tr); err == nil {
		t.Fatal("TRANSIT vers 0xFF doit etre rejetee (Encoder)")
	}
	if RejetsTransit.DST.Load() != avant+1 {
		t.Fatal("compteur TransitRejectedDST non incremente (Encoder)")
	}
	brut, err := Encoder(trameTransit(690))
	if err != nil {
		t.Fatal(err)
	}
	brut[2] = 0xFF
	brut[len(brut)-1] = CRC8(brut[:len(brut)-1])
	RejetsTransit.DST.Store(avant)
	if _, err := Decoder(brut); err == nil {
		t.Fatal("TRANSIT vers 0xFF doit etre rejetee (Decoder)")
	}
	if RejetsTransit.DST.Load() != avant+1 {
		t.Fatal("compteur TransitRejectedDST non incremente (Decoder)")
	}
}

// B-2.4 : CRC invalide sur TRANSIT rejetee, compteur CRC.
func TestTransitRejetCRC(t *testing.T) {
	brut, err := Encoder(trameTransit(690))
	if err != nil {
		t.Fatal(err)
	}
	brut[10] ^= 0x01
	avant := RejetsTransit.CRC.Load()
	if _, err := Decoder(brut); err == nil {
		t.Fatal("CRC invalide doit etre rejetee")
	}
	if RejetsTransit.CRC.Load() != avant+1 {
		t.Fatal("compteur TransitRejectedCRC non incremente")
	}
}

// B-3.4 : compteur CBOR incremente par le module routage.
func TestTransitCompteurCBOR(t *testing.T) {
	avant := RejetsTransit.CBOR.Load()
	TransitRejeterCBOR()
	if RejetsTransit.CBOR.Load() != avant+1 {
		t.Fatal("compteur TransitRejectedCBOR non incremente")
	}
}

// B-3.1 : aucune panic Go sur entrees invalides portant 0x0F.
func TestTransitSansPanic(t *testing.T) {
	cas := [][]byte{
		{0x4F, 0x01, 0x02, 0x0F},
		bytes.Repeat([]byte{0x0F}, 64),
		append(append([]byte{0x40, 0x01, 0x02, 0x0F, 0x00}, bytes.Repeat([]byte{0xEE}, 32)...), 0x00),
	}
	for _, brut := range cas {
		func() {
			defer func() {
				if rec := recover(); rec != nil {
					t.Fatalf("panic inacceptable : %v", rec)
				}
			}()
			if _, err := Decoder(brut); err == nil {
				t.Fatal("entree invalide doit etre rejetee")
			}
		}()
	}
}

// B-4 : bit 5 du masque HELLO accepte, bits 6-7 rejetes.
func TestHandshakeBitTransit(t *testing.T) {
	ret, err := Handshake(CapTransit)
	if err != nil || ret != CapTransit {
		t.Fatalf("bit 5 (TRANSIT) doit etre accepte : ret=%#x err=%v", ret, err)
	}
	if _, err := Handshake(CapTransit | 0x01); err != nil {
		t.Fatalf("bit 5 + bit 0 doit etre accepte : %v", err)
	}
	if _, err := Handshake(0x40); err == nil {
		t.Fatal("bit 6 doit etre rejete")
	}
	if _, err := Handshake(0x80); err == nil {
		t.Fatal("bit 7 doit etre rejete")
	}
}

// B-3.1 : charge TRANSIT remise en bloc, jamais interpretee par Lang.
func TestTransitRemiseEnBloc(t *testing.T) {
	charge := bytes.Repeat([]byte{0xA5}, 690)
	brut, err := Encoder(trameTransit(690))
	if err != nil {
		t.Fatal(err)
	}
	dec, err := Decoder(brut)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(dec.Charge, charge) {
		t.Fatal("la charge doit etre remise intacte, sans parsing Lang")
	}
}

// Ajustement pre-fusion v0.44 : l'appelant n'a plus a poser F1 ; les
// flags effectifs (F1 selon la longueur reelle) precedent la validation.
func TestTransitSansFlagsAppelant(t *testing.T) {
	charge := bytes.Repeat([]byte{0xA5}, 690)
	tr := Trame{Ver: Ver, Src: 0x01, Dst: 0x02, Classe: ClasseControle, Op: OpTransit, Charge: charge}
	brut, err := Encoder(tr) // Flags volontairement non poses par l'appelant
	if err != nil {
		t.Fatalf("TRANSIT 690 octets doit etre encodee sans F1 pose par l'appelant : %v", err)
	}
	if brut[0]&FlagExtension == 0 {
		t.Fatal("F1 effectif attendu dans la trame emise")
	}
	dec, err := Decoder(brut)
	if err != nil || !EstTransit(dec.Classe, dec.Op) {
		t.Fatalf("round-trip TRANSIT sans flags appelant : err=%v", err)
	}
}
