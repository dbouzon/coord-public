// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package clrc6

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
)

// vecteur : un vecteur machine-readable du banc codec (P7).
type vecteur struct {
	Nom           string          `json:"nom"`
	Operation     string          `json:"operation"`
	Octet         int             `json:"octet"`
	Opcode        int             `json:"opcode"`
	Corps         string          `json:"corps"`
	CorpsHex      string          `json:"corps_hex"`
	CorpsHexPad   int             `json:"corps_hex_pad"`
	OctetsHex     string          `json:"octets_hex"`
	Distant       bool            `json:"distant"`
	Ok            bool            `json:"ok"`
	Attendu       json.RawMessage `json:"attendu"`
	AttenduHex    string          `json:"attendu_hex"`
	AttenduPrefix string          `json:"attendu_prefix_hex"`
	AttenduErreur string          `json:"attendu_erreur"`
	AttenduChamps json.RawMessage `json:"attendu_champs"`
}

// attenduTrame : champ attendu d'un frame_dec.
type attenduTrame struct {
	Opcode   int    `json:"opcode"`
	HB       bool   `json:"hb"`
	CorpsHex string `json:"corps_hex"`
}

// erreurParCode : code du registre ferme -> erreur du codec.
func erreurParCode(code string) error {
	switch code {
	case "E_FRAME":
		return ErrFrame
	case "E_VERSION":
		return ErrVersion
	case "E_OPCODE":
		return ErrOpcode
	case "E_PROFILE":
		return ErrProfile
	case "E_PAYLOAD":
		return ErrPayload
	case "E_POLICY":
		return ErrPolicy
	}
	return nil
}

// TestVecteursCodec : rejoue le banc de vecteurs partagé Go ⇄ Python
// (recette/clrc6/vecteurs_codec.json). Toute divergence entre les
// deux implémentations sur ces vecteurs est un defaut de conformité.
func TestVecteursCodec(t *testing.T) {
	donnees, err := os.ReadFile("../../../recette/clrc6/vecteurs_codec.json")
	if err != nil {
		t.Skip("banc de vecteurs absent : ", err)
	}
	var banc struct {
		Vecteurs []vecteur `json:"vecteurs"`
	}
	if err := json.Unmarshal(donnees, &banc); err != nil {
		t.Fatalf("banc illisible: %v", err)
	}
	if len(banc.Vecteurs) == 0 {
		t.Fatalf("banc vide")
	}
	kos := 0
	for _, v := range banc.Vecteurs {
		if ok, detail := rejouerVecteur(v); !ok {
			kos++
			t.Errorf("[KO] %s : %s", v.Nom, detail)
		}
	}
	if kos > 0 {
		t.Fatalf("%d/%d vecteurs non conformes", kos, len(banc.Vecteurs))
	}
	t.Logf("Bilan : %d/%d vecteurs conformes", len(banc.Vecteurs)-kos, len(banc.Vecteurs))
}

// rejouerVecteur : rejoue un vecteur contre le codec Go.
func rejouerVecteur(v vecteur) (bool, string) {
	switch v.Operation {
	case "opcode":
		op, err := DecodeOpcode(Opcode(v.Octet))
		if err != nil {
			return verifierErreur(err, v.AttenduErreur)
		}
		if len(v.Attendu) > 0 && v.Attendu[0] == '"' {
			var nom string
			if err := json.Unmarshal(v.Attendu, &nom); err != nil {
				return false, "attendu illisible"
			}
			if op.String() != nom {
				return false, "nom " + op.String() + " attendu " + nom
			}
		}
		return true, ""
	case "frame_enc":
		var corps []byte
		if v.CorpsHex != "" {
			var err error
			corps, err = hexDec(v.CorpsHex)
			if err != nil {
				return false, "corps_hex illisible"
			}
		} else {
			corps = bytes.Repeat([]byte("x"), v.CorpsHexPad)
		}
		var buf bytes.Buffer
		if err := EcrireTrame(&buf, Opcode(v.Opcode), corps); err != nil {
			return verifierErreur(err, v.AttenduErreur)
		}
		trame := buf.Bytes()
		if v.AttenduHex != "" {
			want, err := hexDec(v.AttenduHex)
			if err != nil {
				return false, "attendu_hex illisible"
			}
			if !bytes.Equal(trame, want) {
				return false, "trame " + hex.EncodeToString(trame)
			}
		}
		if v.AttenduPrefix != "" {
			prefix, err := hexDec(v.AttenduPrefix)
			if err != nil {
				return false, "prefix illisible"
			}
			if !bytes.HasPrefix(trame, prefix) || len(trame) != len(corps)+4 {
				return false, "prefix " + hex.EncodeToString(trame[:8])
			}
		}
		return true, ""
	case "frame_dec":
		octets, err := hexDec(v.OctetsHex)
		if err != nil {
			return false, "octets_hex illisible"
		}
		tr, err := LireTrame(bytes.NewReader(octets))
		if err != nil {
			return verifierErreur(err, v.AttenduErreur)
		}
		var at attenduTrame
		if err := json.Unmarshal(v.Attendu, &at); err != nil {
			return false, "attendu illisible"
		}
		if int(tr.Opcode) != at.Opcode || tr.HB != at.HB {
			return false, "trame inattendue"
		}
		if at.CorpsHex != "" {
			want, err := hexDec(at.CorpsHex)
			if err != nil {
				return false, "corps_hex illisible"
			}
			if !bytes.Equal(tr.Corps, want) {
				return false, "corps " + hex.EncodeToString(tr.Corps)
			}
		}
		return true, ""
	case "enveloppe":
		e, err := DecodeEnveloppe([]byte(v.Corps), v.Distant)
		if err != nil {
			return verifierErreur(err, v.AttenduErreur)
		}
		if len(v.AttenduChamps) > 0 {
			var champs struct {
				M *string `json:"m"`
				V int64   `json:"v"`
				Q uint64  `json:"q"`
			}
			if err := json.Unmarshal(v.AttenduChamps, &champs); err != nil {
				return false, "attendu_champs illisible"
			}
			if champs.M == nil && e.M != nil {
				return false, "m attendu null"
			}
			if champs.M != nil && (e.M == nil || *e.M != *champs.M) {
				return false, "m inattendu"
			}
			if champs.V != 0 && e.V != champs.V {
				return false, "v inattendu"
			}
			if champs.Q != 0 && e.Q != champs.Q {
				return false, "q inattendu"
			}
		}
		return true, ""
	case "payload":
		if err := ValiderPayload(Opcode(v.Opcode), json.RawMessage(v.Corps)); err != nil {
			return verifierErreur(err, v.AttenduErreur)
		}
		if v.AttenduErreur != "" {
			return false, "rejet attendu " + v.AttenduErreur
		}
		return true, ""
	}
	return false, "operation inconnue: " + v.Operation
}

// verifierErreur : l'erreur du codec correspond au code attendu.
func verifierErreur(err error, attendu string) (bool, string) {
	if attendu == "" {
		return false, "rejet inattendu " + err.Error()
	}
	want := erreurParCode(attendu)
	if want == nil || !errors.Is(err, want) {
		return false, "rejet " + err.Error() + " attendu " + attendu
	}
	return true, ""
}

// hexDec : hex tolerante aux espaces de lisibilite.
func hexDec(s string) ([]byte, error) {
	return hex.DecodeString(strings.ReplaceAll(s, " ", ""))
}
