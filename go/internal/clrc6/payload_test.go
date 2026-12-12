// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package clrc6

import (
	"encoding/json"
	"testing"
)

func verifie(t *testing.T, op Opcode, p string, attendu error) {
	t.Helper()
	if err := ValiderPayload(op, json.RawMessage(p)); err != attendu {
		t.Fatalf("op %02x payload %s : attendu %v, obtenu %v", byte(op), p, attendu, err)
	}
}

// vecteurs valides : un par sous-type du registre.
func TestPayloadValides(t *testing.T) {
	cas := []struct {
		op Opcode
		p  string
	}{
		{OpPresenceObs, `{"t":"hello"}`},
		{OpPresenceObs, `{"t":"announce","participant":"ia-1","capabilities":["llm","vault"]}`},
		{OpPresenceObs, `{"t":"withdraw"}`},
		{OpMissionDec, `{"t":"open","issue":"#97","objective":"Gel CLRC/6"}`},
		{OpMissionDec, `{"t":"close","decision_ref":"REF-1"}`},
		{OpMissionDec, `{"t":"recv_ack","verdict_id":"V-1","f":3,"pf":2}`},
		{OpPlanReq, `{"t":"submit","plan":"P","parent_f":2,"expected_state_rev":7}`},
		{OpPlanReq, `{"t":"submit","plan":"P","parent_f":2,"expected_state_rev":"__CURRENT__"}`},
		{OpCritObs, `{"t":"open","f":4}`},
		{OpCritDec, `{"t":"pass","f":4,"review_ref":"R"}`},
		{OpCritRej, `{"t":"reject","f":4,"reason_ref":"R"}`},
		{OpExecDec, `{"t":"declare","f":5,"progress":0,"expected_state_rev":1}`},
		{OpExecDec, `{"t":"declare","f":5,"progress":100,"expected_state_rev":1}`},
		{OpEvidObs, `{"t":"submit","f":5,"evidence":"E","expected_state_rev":"__CURRENT__"}`},
		{OpVerdDec, `{"t":"verdict_ok","f":5,"pf":4,"verdict_id":"V","verdict_ref":"VR"}`},
		{OpVerdDec, `{"t":"grant","grant_id":"G1","f":5,"pf":4,"amount_minor":500,"currency":"EUR","scope":"call","ttl_seconds":60,"policy_id":"coord-default-v1"}`},
		{OpVerdRej, `{"t":"verdict_nok","f":5,"pf":4,"reason_ref":"R"}`},
		{OpVerdRej, `{"t":"deny","grant_id":"G1","reason_ref":"R"}`},
		{OpVerdRej, `{"t":"abort","reason_ref":"R"}`},
		{OpErrRej, `{"t":"reject","ref":"R"}`},
	}
	for _, c := range cas {
		verifie(t, c.op, c.p, nil)
	}
}

func TestPayloadRejets(t *testing.T) {
	cas := []struct {
		op      Opcode
		p       string
		attendu error
	}{
		// HB : jamais de corps JSON (spec 17).
		{OpHB, `{"t":"hello"}`, ErrPayload},
		// sous-type hors opcode.
		{OpCritObs, `{"t":"pass","f":1,"review_ref":"R"}`, ErrOpcode},
		{OpPresenceObs, `{"t":"submit","plan":"P"}`, ErrOpcode},
		// opcode sans payload (observations hors PRESENCE/EVID... registre ferme).
		{0x99, `{"t":"hello"}`, ErrOpcode},
		// t manquant, non string, doublon.
		{OpPresenceObs, `{"participant":"x","capabilities":["a"]}`, ErrPayload},
		{OpPresenceObs, `{"t":1}`, ErrPayload},
		{OpPresenceObs, `{"t":"hello","t":"hello"}`, ErrPayload},
		// champ inconnu, requis manquant.
		{OpCritObs, `{"t":"open","f":1,"x":1}`, ErrPayload},
		{OpCritObs, `{"t":"open"}`, ErrPayload},
		{OpCritObs, `{"t":"open","f":1,"f":1}`, ErrPayload},
		// entiers : flottant, bornes.
		{OpCritObs, `{"t":"open","f":1.5}`, ErrPayload},
		{OpCritObs, `{"t":"open","f":"1"}`, ErrPayload},
		{OpCritObs, `{"t":"open","f":0}`, ErrPayload},
		{OpCritObs, `{"t":"open","f":-3}`, ErrPayload},
		{OpCritObs, `{"t":"open","f":2147483648}`, ErrPayload},
		{OpExecDec, `{"t":"declare","f":1,"progress":101,"expected_state_rev":1}`, ErrPayload},
		{OpExecDec, `{"t":"declare","f":1,"progress":-1,"expected_state_rev":1}`, ErrPayload},
		{OpExecDec, `{"t":"declare","f":1,"progress":1.0,"expected_state_rev":1}`, ErrPayload},
		// voûte : amount_minor 0 -> E_POLICY ; devise, scope, ttl.
		{OpVerdDec, `{"t":"grant","grant_id":"G","f":1,"pf":1,"amount_minor":0,"currency":"EUR","scope":"call","ttl_seconds":60,"policy_id":"P"}`, ErrPolicy},
		{OpVerdDec, `{"t":"grant","grant_id":"G","f":1,"pf":1,"amount_minor":-5,"currency":"EUR","scope":"call","ttl_seconds":60,"policy_id":"P"}`, ErrPolicy},
		{OpVerdDec, `{"t":"grant","grant_id":"G","f":1,"pf":1,"amount_minor":500,"currency":"USD","scope":"call","ttl_seconds":60,"policy_id":"P"}`, ErrPayload},
		{OpVerdDec, `{"t":"grant","grant_id":"G","f":1,"pf":1,"amount_minor":500,"currency":"EUR","scope":"global","ttl_seconds":60,"policy_id":"P"}`, ErrPayload},
		{OpVerdDec, `{"t":"grant","grant_id":"G","f":1,"pf":1,"amount_minor":500,"currency":"EUR","scope":"call","ttl_seconds":0,"policy_id":"P"}`, ErrPayload},
		{OpVerdDec, `{"t":"grant","grant_id":"G","f":1,"pf":1,"amount_minor":500,"currency":"EUR","scope":"call","ttl_seconds":60}`, ErrPayload},
		// placeholders dans p.
		{OpPresenceObs, `{"t":"hello","participant":"__NEXT__","capabilities":["a"]}`, ErrPayload},
		{OpPresenceObs, `{"t":"hello","participant":"__SIGN__","capabilities":["a"]}`, ErrPayload},
		{OpPresenceObs, `{"t":"hello","participant":"__NEW__","capabilities":["a"]}`, ErrPayload},
		{OpCritObs, `{"t":"open","f":"__CURRENT__"}`, ErrPayload}, // __CURRENT__ hors expected_state_rev
		{OpCritRej, `{"t":"reject","f":1,"reason_ref":"__CURRENT__"}`, ErrPayload},
		// expected_state_rev : __CURRENT__ OK, 0 refuse, flottant refuse.
		{OpPlanReq, `{"t":"submit","plan":"P","parent_f":1,"expected_state_rev":0}`, ErrPayload},
		{OpPlanReq, `{"t":"submit","plan":"P","parent_f":1,"expected_state_rev":2.5}`, ErrPayload},
		// capabilities : vide, non string, non liste.
		{OpPresenceObs, `{"t":"announce","participant":"p","capabilities":[]}`, ErrPayload},
		{OpPresenceObs, `{"t":"announce","participant":"p","capabilities":["a",1]}`, ErrPayload},
		{OpPresenceObs, `{"t":"announce","participant":"p","capabilities":[""]}`, ErrPayload}, // chaine vide (revue P2)
		{OpPresenceObs, `{"t":"announce","participant":"p","capabilities":"llm"}`, ErrPayload},
		{OpPresenceObs, `{"t":"announce","participant":"p","capabilities":["__NEXT__"]}`, ErrPayload},
		// chaines vides.
		{OpMissionDec, `{"t":"close","decision_ref":""}`, ErrPayload},
		// p non objet.
		{OpPresenceObs, `[1]`, ErrPayload},
		{OpPresenceObs, `null`, ErrPayload},
		{OpPresenceObs, `{`, ErrPayload},
	}
	for _, c := range cas {
		verifie(t, c.op, c.p, c.attendu)
	}
}

// grant complet : bornes spec v6 (call 500, mission 10000, session
// 20000 centimes). Les bornes par scope relevent de la voûte (P4) ;
// ici le schema accepte, la voûte decidera.
func TestPayloadGrantBornesSchema(t *testing.T) {
	for _, minor := range []int{1, 500, 10000, 20000} {
		p := `{"t":"grant","grant_id":"G","f":1,"pf":1,"amount_minor":` + itoa(minor) + `,"currency":"EUR","scope":"call","ttl_seconds":60,"policy_id":"coord-default-v1"}`
		verifie(t, OpVerdDec, p, nil)
	}
}

func itoa(n int) string {
	return string(jsonInt(n))
}

func jsonInt(n int) []byte {
	b, _ := json.Marshal(n)
	return b
}
