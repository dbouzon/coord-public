// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package clrc6

import (
	"encoding/json"
	"testing"
)

// enveloppe locale valide minimale.
func TestEnveloppeLocaleValide(t *testing.T) {
	e, err := DecodeEnveloppe([]byte(`{"m":null,"p":{"t":"hello"}}`), false)
	if err != nil {
		t.Fatalf("enveloppe locale valide rejetee : %v", err)
	}
	if e.M != nil {
		t.Fatalf("m attendu null, obtenu %v", *e.M)
	}
	var p map[string]json.RawMessage
	if err := json.Unmarshal(e.P, &p); err != nil {
		t.Fatalf("p non JSON : %v", err)
	}
	if e.Distant {
		t.Fatal("enveloppe locale marquee distante")
	}
}

// m present avec mission_id.
func TestEnveloppeLocaleMission(t *testing.T) {
	e, err := DecodeEnveloppe([]byte(`{"m":"M-01","p":{"t":"open"}}`), false)
	if err != nil {
		t.Fatalf("enveloppe avec m rejetee : %v", err)
	}
	if e.M == nil || *e.M != "M-01" {
		t.Fatalf("m attendu M-01")
	}
}

// m = "__NEW__" autorise (ouverture de mission).
func TestEnveloppeLocaleMNew(t *testing.T) {
	if _, err := DecodeEnveloppe([]byte(`{"m":"__NEW__","p":{"t":"open"}}`), false); err != nil {
		t.Fatalf("__NEW__ dans m doit passer : %v", err)
	}
}

func rechets(t *testing.T, corps string, distant bool, attendu error) {
	t.Helper()
	_, err := DecodeEnveloppe([]byte(corps), distant)
	if err != attendu {
		t.Fatalf("corps %s : attendu %v, obtenu %v", corps, attendu, err)
	}
}

func TestEnveloppeLocaleRejets(t *testing.T) {
	cas := []struct {
		corps   string
		attendu error
	}{
		{`{"p":{"t":"hello"}}`, ErrPayload},                // m manquant
		{`{"m":null}`, ErrPayload},                         // p manquant
		{`{"m":null,"p":[1]}`, ErrPayload},                 // p non objet
		{`{"m":null,"p":"x"}`, ErrPayload},                 // p string
		{`{"m":null,"p":{"t":"hello"},"x":1}`, ErrPayload}, // cle inconnue
		{`{"m":null,"m":"M","p":{}}`, ErrPayload},          // doublon de cle
		{`{"m":1,"p":{}}`, ErrPayload},                     // m non string
		{`{"m":"","p":{}}`, ErrPayload},                    // m vide
		{`{"m":"__NEXT__","p":{}}`, ErrPayload},            // placeholder interdit
		{`{"m":"__SIGN__","p":{}}`, ErrPayload},            // placeholder interdit
		{`{"m":"__CURRENT__","p":{}}`, ErrPayload},         // placeholder interdit
		{`{"m":null,"p":{"t":"__NEW__"}}`, ErrPayload},     // __NEW__ dans p
		{`{"m":null,"p":{"t":"__NEXT__"}}`, ErrPayload},    // __NEXT__ dans p
		{`{"m":null,"p":{"t":"__SIGN__"}}`, ErrPayload},    // __SIGN__ dans p
		{`{"m":null,"p":{}} {}`, ErrPayload},               // residu
		{`{"m":null,"p":{}} x`, ErrPayload},                // residu mal forme (revue P2)
		{`{"m":null,"p":{}}garbage`, ErrPayload},           // residu colle (revue P2)
		{`{"m":null,"p":{}} ]`, ErrPayload},                // residu ponctuation
		{`{`, ErrPayload},                                  // JSON malforme
		{`{"m":null,"p":1.5}`, ErrPayload},                 // p flottant (non objet)
	}
	for _, c := range cas {
		rechets(t, c.corps, false, c.attendu)
	}
}

// enveloppe distante valide.
func TestEnveloppeDistantValide(t *testing.T) {
	e, err := DecodeEnveloppe([]byte(`{"m":null,"p":{"t":"hello"},"v":6,"s":"sess","i":"inst","q":1,"k":"alice"}`), true)
	if err != nil {
		t.Fatalf("enveloppe distante valide rejetee : %v", err)
	}
	if !e.Distant || e.V != 6 || e.S != "sess" || e.I != "inst" || e.Q != 1 || e.K != "alice" {
		t.Fatalf("champs distants mal extraits : %+v", e)
	}
}

func TestEnveloppeDistantRejets(t *testing.T) {
	ok := `"p":{"t":"hello"}`
	cas := []struct {
		corps   string
		attendu error
	}{
		{`{"m":null,` + ok + `,"v":5,"s":"s","i":"i","q":1,"k":"a"}`, ErrVersion},       // mauvaise version
		{`{"m":null,` + ok + `,"s":"s","i":"i","q":1,"k":"a"}`, ErrPayload},             // v manquant
		{`{"m":null,` + ok + `,"v":6.0,"s":"s","i":"i","q":1,"k":"a"}`, ErrPayload},     // v flottant
		{`{"m":null,` + ok + `,"v":"6","s":"s","i":"i","q":1,"k":"a"}`, ErrPayload},     // v string
		{`{"m":null,` + ok + `,"v":6,"i":"i","q":1,"k":"a"}`, ErrPayload},               // s manquant
		{`{"m":null,` + ok + `,"v":6,"s":"","i":"i","q":1,"k":"a"}`, ErrPayload},        // s vide
		{`{"m":null,` + ok + `,"v":6,"s":"s","q":1,"k":"a"}`, ErrPayload},               // i manquant
		{`{"m":null,` + ok + `,"v":6,"s":"s","i":"i","k":"a"}`, ErrPayload},             // q manquant
		{`{"m":null,` + ok + `,"v":6,"s":"s","i":"i","q":0,"k":"a"}`, ErrPayload},       // q nul
		{`{"m":null,` + ok + `,"v":6,"s":"s","i":"i","q":1}`, ErrProfile},               // k manquant
		{`{"m":null,` + ok + `,"v":6,"s":"s","i":"i","q":1,"k":"","x":1}`, ErrPayload},  // cle inconnue + k vide
		{`{"m":null,` + ok + `,"v":6,"s":"s","i":"i","q":1,"k":"a","q":2}`, ErrPayload}, // doublon
	}
	for _, c := range cas {
		rechets(t, c.corps, true, c.attendu)
	}
}

// payload non modifie par le decodage (verbatim apres trim).
func TestEnveloppePVerbatim(t *testing.T) {
	p := `{"t":"hello"}`
	e, err := DecodeEnveloppe([]byte(`{"m":null,"p":`+p+`}`), false)
	if err != nil {
		t.Fatalf("rejet inattendu : %v", err)
	}
	if string(e.P) != p {
		t.Fatalf("p altere : %s", e.P)
	}
}
