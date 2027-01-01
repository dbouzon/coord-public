package coordrail

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"hash/crc32"
	"net"
	"testing"
)

// Mission #170 (R2/R3) : contrat TCC LANG au niveau trame. Le vecteur V2 LANG
// est le vecteur historique de la Partie I.6, compare octet pour octet, CRC
// compris, avec la reference Python (preuves/coord_rail11_stack, batterie
// inchangee). V1, V1b et V3 (profil RAIL) restent en batterie Python : le
// codec Go LANG ne peut pas les encoder a l identique.

var fixtureSession = bytes.Repeat([]byte{0x01, 0x23, 0x45, 0x67, 0x89, 0xab, 0xcd, 0xef}, 2)

func lire(raw []byte) (TrameTCC, []byte, error) {
	cSrv, cCli := net.Pipe()
	go func() {
		_, _ = cSrv.Write(raw)
		_ = cSrv.Close()
	}()
	t, r, err := LireTrameTCC(cCli)
	_ = cCli.Close()
	return t, r, err
}

func vecteurV2LANG(t *testing.T) []byte {
	t.Helper()
	payload := []byte(`{"intention":"INFO","objet":"annuaire","session":"live"}`)
	raw, err := EncoderTrameTCC(TrameTCC{
		Sequence: 7, MessageID: 0x18273645AABBCCDD, SessionID: fixtureSession,
		SourceID: 1, DestID: 0, Opcode: 0x04, Format: 0x02, Payload: payload,
	})
	if err != nil {
		t.Fatalf("encodage V2 : %v", err)
	}
	return raw
}

func TestVecteurV2LANGByteExact(t *testing.T) {
	raw := vecteurV2LANG(t)
	want, err := hex.DecodeString("010100040000000718273645aabbccdd0123456789abcdef0123456789abcdef000000010000000002000000387b22696e74656e74696f6e223a22494e464f222c226f626a6574223a22616e6e7561697265222c2273657373696f6e223a226c697665227da5a00503")
	if err != nil {
		t.Fatalf("vecteur de reference illisible : %v", err)
	}
	if len(raw) != 105 {
		t.Fatalf("V2 : %d octets, attendu 105", len(raw))
	}
	if !bytes.Equal(raw, want) {
		t.Fatalf("V2 : octets differs de la reference Python\nGo  : %x\nRef : %x", raw, want)
	}
	if crc := binary.BigEndian.Uint32(raw[len(raw)-4:]); crc != 0xA5A00503 {
		t.Fatalf("V2 : CRC %08x, attendu a5a00503", crc)
	}
	trame, raw2, err := lire(raw)
	if err != nil {
		t.Fatalf("relecture V2 : %v", err)
	}
	if !bytes.Equal(raw2, raw) {
		t.Fatal("V2 : octets bruts non conserves")
	}
	if trame.Sequence != 7 || trame.MessageID != 0x18273645AABBCCDD || trame.Opcode != 0x04 || trame.Format != 0x02 {
		t.Fatal("V2 : champs mal relus")
	}
}

func TestRejetsTrameTCC(t *testing.T) {
	valide := vecteurV2LANG(t)
	cas := []struct {
		nom   string
		mut   func([]byte) []byte
		motif string
		fixe  bool // recalculer le CRC apres mutation (rejets non-CRC)
	}{{
		nom: "profil RAIL refuse",
		mut: func(b []byte) []byte { b[1] = 0x02; return b }, motif: "profil", fixe: true,
	}, {
		nom: "profil inconnu refuse",
		mut: func(b []byte) []byte { b[1] = 0x7F; return b }, motif: "profil", fixe: true,
	}, {
		nom: "version invalide",
		mut: func(b []byte) []byte { b[0] = 0x02; return b }, motif: "version", fixe: true,
	}, {
		nom: "flags invalides",
		mut: func(b []byte) []byte { b[2] = 0x01; return b }, motif: "flags", fixe: true,
	}, {
		nom: "CRC altere",
		mut: func(b []byte) []byte { b[len(b)-1] ^= 0xFF; return b }, motif: "CRC",
	}, {
		nom: "trame tronquee",
		mut: func(b []byte) []byte { return b[:60] }, motif: "",
	}}
	for _, c := range cas {
		b := c.mut(append([]byte(nil), valide...))
		if c.fixe {
			// CRC recalcule apres mutation : sinon le rejet CRC masquerait le
			// rejet vise (profil, version, flags). Ordre documente : CRC d abord.
			binary.BigEndian.PutUint32(b[len(b)-4:], crc32.ChecksumIEEE(b[:len(b)-4]))
		}
		_, _, err := lire(b)
		if err == nil {
			t.Fatalf("%s : acceptee a tort", c.nom)
		}
		if c.motif != "" && !bytes.Contains([]byte(err.Error()), []byte(c.motif)) {
			t.Fatalf("%s : erreur inattendue : %v", c.nom, err)
		}
	}
}

func TestBornesChargeTCC(t *testing.T) {
	// charge metier RAIL 5 710 : acceptee par le codec LANG (spec Rail I.2)
	raw, err := EncoderTrameTCC(TrameTCC{Sequence: 1, SessionID: fixtureSession, SourceID: 1, Format: 0x02, Payload: make([]byte, 5710)})
	if err != nil {
		t.Fatalf("charge 5710 refusee a tort : %v", err)
	}
	if _, _, err := lire(raw); err != nil {
		t.Fatalf("charge 5710 illisible : %v", err)
	}
	// charge > TCCChargeMax : refusee a l encodage
	if _, err := EncoderTrameTCC(TrameTCC{Sequence: 1, SessionID: fixtureSession, SourceID: 1, Payload: make([]byte, TCCChargeMax+1)}); err == nil {
		t.Fatal("charge hors borne acceptee a l encodage")
	}
	// PAYLOAD_LENGTH hors borne : refuse avant allocation, sans lire le reste
	ent := make([]byte, 45)
	ent[0] = TCCVersion
	ent[1] = ProfilLang
	binary.BigEndian.PutUint32(ent[41:45], TCCChargeMax+1)
	_, _, err = lire(ent)
	if err == nil || !bytes.Contains([]byte(err.Error()), []byte("PAYLOAD_LENGTH")) {
		t.Fatalf("PAYLOAD_LENGTH hors borne : erreur attendue, obtenu %v", err)
	}
}
