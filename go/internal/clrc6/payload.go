// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package clrc6

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
)

// typeChamp : types de valeurs admis dans un payload.
type typeChamp int

const (
	typeChaine typeChamp = iota
	typeEntier
	typeListeChaines
	typeDevise   // "EUR"
	typeScope    // call | mission | session
	typeRevision // entier > 0 ou "__CURRENT__"
)

// champ : specification d'un champ du payload.
type champ struct {
	typ  typeChamp
	min  int64 // borne inferieure toujours appliquee
	max  int64 // 0 : pas de borne superieure
	code error // code d'erreur hors bornes (defaut E_PAYLOAD)
}

// schemas : registre (opcode, sous-type) -> champs, section 6 de la
// spec v6. Tout champ non liste est inconnu -> E_PAYLOAD ; tout
// sous-type hors opcode -> E_OPCODE.
var schemas = map[Opcode]map[string]map[string]champ{
	OpPresenceObs: {
		"hello":    {"t": {typ: typeChaine}},
		"announce": {"t": {typ: typeChaine}, "participant": {typ: typeChaine}, "capabilities": {typ: typeListeChaines}},
		"withdraw": {"t": {typ: typeChaine}},
	},
	OpMissionDec: {
		"open":     {"t": {typ: typeChaine}, "issue": {typ: typeChaine}, "objective": {typ: typeChaine}},
		"close":    {"t": {typ: typeChaine}, "decision_ref": {typ: typeChaine}},
		"recv_ack": {"t": {typ: typeChaine}, "verdict_id": {typ: typeChaine}, "f": {typ: typeEntier, min: 1, max: 2147483647}, "pf": {typ: typeEntier, min: 1, max: 2147483647}},
	},
	OpPlanReq: {
		"submit": {"t": {typ: typeChaine}, "plan": {typ: typeChaine}, "parent_f": {typ: typeEntier, min: 1, max: 2147483647}, "expected_state_rev": {typ: typeRevision}},
	},
	OpCritObs: {
		"open": {"t": {typ: typeChaine}, "f": {typ: typeEntier, min: 1, max: 2147483647}},
	},
	OpCritDec: {
		"pass": {"t": {typ: typeChaine}, "f": {typ: typeEntier, min: 1, max: 2147483647}, "review_ref": {typ: typeChaine}},
	},
	OpCritRej: {
		"reject": {"t": {typ: typeChaine}, "f": {typ: typeEntier, min: 1, max: 2147483647}, "reason_ref": {typ: typeChaine}},
	},
	OpExecDec: {
		"declare": {"t": {typ: typeChaine}, "f": {typ: typeEntier, min: 1, max: 2147483647}, "progress": {typ: typeEntier, min: 0, max: 100}, "expected_state_rev": {typ: typeRevision}},
	},
	OpEvidObs: {
		"submit": {"t": {typ: typeChaine}, "f": {typ: typeEntier, min: 1, max: 2147483647}, "evidence": {typ: typeChaine}, "expected_state_rev": {typ: typeRevision}},
	},
	OpVerdDec: {
		"verdict_ok": {"t": {typ: typeChaine}, "f": {typ: typeEntier, min: 1, max: 2147483647}, "pf": {typ: typeEntier, min: 1, max: 2147483647}, "verdict_id": {typ: typeChaine}, "verdict_ref": {typ: typeChaine}},
		"grant":      {"t": {typ: typeChaine}, "grant_id": {typ: typeChaine}, "f": {typ: typeEntier, min: 1, max: 2147483647}, "pf": {typ: typeEntier, min: 1, max: 2147483647}, "amount_minor": {typ: typeEntier, min: 1, code: ErrPolicy}, "currency": {typ: typeDevise}, "scope": {typ: typeScope}, "ttl_seconds": {typ: typeEntier, min: 1}, "policy_id": {typ: typeChaine}},
	},
	OpVerdRej: {
		"verdict_nok": {"t": {typ: typeChaine}, "f": {typ: typeEntier, min: 1, max: 2147483647}, "pf": {typ: typeEntier, min: 1, max: 2147483647}, "reason_ref": {typ: typeChaine}},
		"deny":        {"t": {typ: typeChaine}, "grant_id": {typ: typeChaine}, "reason_ref": {typ: typeChaine}},
		"abort":       {"t": {typ: typeChaine}, "reason_ref": {typ: typeChaine}},
	},
	OpErrRej: {
		"reject": {"t": {typ: typeChaine}, "ref": {typ: typeChaine}},
	},
}

// ValiderPayload : validation stricte d'un payload p pour un opcode.
// Le heartbeat n'a jamais de corps : tout payload sur HB -> E_PAYLOAD.
// Fail-closed : sous-type hors opcode -> E_OPCODE ; champ inconnu,
// requis manquant, doublon de cle, flottant, borne ou placeholder
// viole -> rejet, sans reparation.
func ValiderPayload(op Opcode, p json.RawMessage) error {
	if op == OpHB {
		return ErrPayload // HB avec enveloppe JSON -> E_PAYLOAD (spec 17)
	}
	if _, ok := schemas[op]; !ok {
		return ErrOpcode
	}
	champs, err := collecterObjet(p)
	if err != nil {
		return err
	}
	brutT, ok := champs["t"]
	if !ok {
		return ErrPayload
	}
	sousType, err := valChaine(brutT)
	if err != nil {
		return err
	}
	schemaOp, ok := schemas[op][sousType]
	if !ok {
		return ErrOpcode // sous-type non attribue a cet opcode
	}
	for cle := range champs {
		if cle == "t" {
			continue
		}
		if _, connu := schemaOp[cle]; !connu {
			return ErrPayload // champ inconnu
		}
	}
	for cle, spec := range schemaOp {
		brut, present := champs[cle]
		if !present {
			return ErrPayload // requis manquant
		}
		if err := validerChamp(cle, brut, spec); err != nil {
			return err
		}
	}
	return nil
}

// validerChamp : valide une valeur brute selon sa specification.
func validerChamp(cle string, brut json.RawMessage, spec champ) error {
	switch spec.typ {
	case typeChaine:
		s, err := valChaine(brut)
		if err != nil {
			return err
		}
		return validerPlaceholder(cle, s)
	case typeEntier:
		n, err := valNombre(brut)
		if err != nil {
			return err
		}
		code := spec.code
		if code == nil {
			code = ErrPayload
		}
		if n < spec.min {
			return code
		}
		if spec.max != 0 && n > spec.max {
			return code
		}
		return nil
	case typeListeChaines:
		return valListeChaines(brut)
	case typeDevise:
		s, err := valChaine(brut)
		if err != nil {
			return err
		}
		if s != "EUR" {
			return ErrPayload
		}
		return nil
	case typeScope:
		s, err := valChaine(brut)
		if err != nil {
			return err
		}
		switch s {
		case "call", "mission", "session":
			return nil
		}
		return ErrPayload
	case typeRevision:
		// entier > 0, ou exactement "__CURRENT__" (spec section 7).
		if bytes.Equal(bytes.TrimSpace(brut), []byte("\""+PlaceholderCurrent+"\"")) {
			return nil
		}
		n, err := valNombre(brut)
		if err != nil {
			return err
		}
		if n < 1 {
			return ErrPayload
		}
		return nil
	}
	return ErrPayload
}

// validerPlaceholder : __NEXT__ et __SIGN__ jamais dans p ; __NEW__
// jamais dans p ; __CURRENT__ uniquement comme valeur de
// expected_state_rev (verifie au typeRevision, interdit ailleurs).
func validerPlaceholder(cle string, s string) error {
	if strings.Contains(s, PlaceholderNext) || strings.Contains(s, PlaceholderSign) {
		return ErrPayload
	}
	if strings.Contains(s, PlaceholderNew) {
		return ErrPayload
	}
	if strings.Contains(s, PlaceholderCurrent) {
		return ErrPayload // __CURRENT__ hors expected_state_rev
	}
	return nil
}

// valListeChaines : tableau JSON de chaines non vides, rien d'autre.
func valListeChaines(brut json.RawMessage) error {
	dec := json.NewDecoder(bytes.NewReader(brut))
	dec.UseNumber()
	tk, err := dec.Token()
	if err != nil {
		return ErrPayload
	}
	if d, ok := tk.(json.Delim); !ok || d != '[' {
		return ErrPayload
	}
	n := 0
	for dec.More() {
		tk, err := dec.Token()
		if err != nil {
			return ErrPayload
		}
		s, ok := tk.(string)
		if !ok {
			return ErrPayload
		}
		if s == "" {
			return ErrPayload // chaine vide refusee
		}
		if strings.Contains(s, PlaceholderNext) || strings.Contains(s, PlaceholderSign) || strings.Contains(s, PlaceholderNew) || strings.Contains(s, PlaceholderCurrent) {
			return ErrPayload
		}
		n++
	}
	if n == 0 {
		return ErrPayload
	}
	tk, err = dec.Token()
	if err != nil {
		return ErrPayload
	}
	if d, ok := tk.(json.Delim); !ok || d != ']' {
		return ErrPayload
	}
	if _, err := dec.Token(); err != io.EOF {
		return ErrPayload // residu (token valide OU syntaxe invalide)
	}
	return nil
}
