// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package clrc6

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
)

// Version attendue du champ v de l'enveloppe distante (spec v6).
const VersionEnveloppe = 6

// Placeholders (spec v6, section 7) : le LLM ne choisit jamais les
// valeurs deterministes.
const (
	PlaceholderCurrent = "__CURRENT__"
	PlaceholderNew     = "__NEW__"
	PlaceholderNext    = "__NEXT__"
	PlaceholderSign    = "__SIGN__"
)

// Enveloppe : locale {"m", "p"} ; distante {"m", "p", "v", "s", "i",
// "q", "k"} (champs ajoutes par le sidecar, jamais par le LLM).
type Enveloppe struct {
	M       *string // mission_id ; nil si null ; __NEW__ pour open
	P       json.RawMessage
	V       int64
	S       string
	I       string
	Q       uint64
	K       string
	Distant bool
}

// DecodeEnveloppe : decodage strict d'un corps de trame. Fail-closed :
// JSON malforme, cle inconnue, doublon de cle, champ manquant, nombre
// flottant ou placeholder hors emplacement autorise -> rejet, sans
// reparation ni interpretation.
func DecodeEnveloppe(corps []byte, distant bool) (*Enveloppe, error) {
	champs, err := collecterObjet(corps)
	if err != nil {
		return nil, err
	}
	e := &Enveloppe{Distant: distant}
	// cle "m" : mission_id ou null ; __NEW__ uniquement ici (open).
	if brut, ok := champs["m"]; !ok {
		return nil, ErrPayload
	} else if !estNull(brut) {
		s, err := valChaine(brut)
		if err != nil {
			return nil, err
		}
		if strings.Contains(s, PlaceholderNext) || strings.Contains(s, PlaceholderSign) || strings.Contains(s, PlaceholderCurrent) {
			return nil, ErrPayload
		}
		e.M = &s
	}
	// cle "p" : objet payload obligatoire.
	brutP, ok := champs["p"]
	if !ok {
		return nil, ErrPayload
	}
	if !estObjet(brutP) {
		return nil, ErrPayload
	}
	if bytes.Contains(bytes.TrimSpace(brutP), []byte(PlaceholderNext)) ||
		bytes.Contains(bytes.TrimSpace(brutP), []byte(PlaceholderSign)) ||
		bytes.Contains(bytes.TrimSpace(brutP), []byte(PlaceholderNew)) {
		return nil, ErrPayload
	}
	e.P = json.RawMessage(bytes.TrimSpace(brutP))
	if !distant {
		if len(champs) != 2 {
			return nil, ErrPayload // cle locale inconnue
		}
		return e, nil
	}
	// Enveloppe distante : v, s, i, q, k requis.
	brutV, ok := champs["v"]
	if !ok {
		return nil, ErrPayload
	}
	n, err := valNombre(brutV)
	if err != nil {
		return nil, err
	}
	if n != VersionEnveloppe {
		return nil, ErrVersion
	}
	e.V = n
	if brut, ok := champs["s"]; !ok {
		return nil, ErrPayload
	} else if s, err := valChaine(brut); err != nil {
		return nil, err
	} else {
		e.S = s
	}
	if brut, ok := champs["i"]; !ok {
		return nil, ErrPayload
	} else if s, err := valChaine(brut); err != nil {
		return nil, err
	} else {
		e.I = s
	}
	if brut, ok := champs["q"]; !ok {
		return nil, ErrPayload
	} else if qn, err := valNombre(brut); err != nil {
		return nil, err
	} else if qn < 1 {
		return nil, ErrPayload
	} else {
		e.Q = uint64(qn)
	}
	// k : coherent avec v ; incoherence v<->k -> E_PROFILE.
	if brut, ok := champs["k"]; !ok {
		return nil, ErrProfile
	} else if k, err := valChaine(brut); err != nil {
		return nil, err
	} else {
		e.K = k
	}
	if len(champs) != 7 {
		return nil, ErrPayload // cle distante inconnue
	}
	return e, nil
}

// collecterObjet : objet JSON strict sans doublon de cle, sans residu.
func collecterObjet(corps []byte) (map[string]json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(corps))
	dec.UseNumber()
	tk, err := dec.Token()
	if err != nil {
		return nil, ErrPayload
	}
	if d, ok := tk.(json.Delim); !ok || d != '{' {
		return nil, ErrPayload
	}
	m := map[string]json.RawMessage{}
	for dec.More() {
		tk, err := dec.Token()
		if err != nil {
			return nil, ErrPayload
		}
		cle, ok := tk.(string)
		if !ok {
			return nil, ErrPayload
		}
		if _, dup := m[cle]; dup {
			return nil, ErrPayload // doublon de cle
		}
		var brut json.RawMessage
		if err := dec.Decode(&brut); err != nil {
			return nil, ErrPayload
		}
		m[cle] = brut
	}
	if _, err := dec.Token(); err != nil {
		return nil, ErrPayload // pas d'accolade fermante
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, ErrPayload // residu apres l'objet (token valide OU syntaxe invalide)
	}
	return m, nil
}

// valChaine : une valeur string non vide, un seul token, rien apres.
func valChaine(brut json.RawMessage) (string, error) {
	dec := json.NewDecoder(bytes.NewReader(brut))
	dec.UseNumber()
	tk, err := dec.Token()
	if err != nil {
		return "", ErrPayload
	}
	s, ok := tk.(string)
	if !ok {
		return "", ErrPayload
	}
	if s == "" {
		return "", ErrPayload
	}
	if _, err := dec.Token(); err != io.EOF {
		return "", ErrPayload // residu (token valide OU syntaxe invalide)
	}
	return s, nil
}

// valNombre : entier strict (jamais flottant, jamais avec exposant).
func valNombre(brut json.RawMessage) (int64, error) {
	dec := json.NewDecoder(bytes.NewReader(brut))
	dec.UseNumber()
	tk, err := dec.Token()
	if err != nil {
		return 0, ErrPayload
	}
	n, ok := tk.(json.Number)
	if !ok {
		return 0, ErrPayload
	}
	s := n.String()
	if strings.ContainsAny(s, ".eE") {
		return 0, ErrPayload // flottant
	}
	v, err := n.Int64()
	if err != nil {
		return 0, ErrPayload
	}
	if _, err := dec.Token(); err != io.EOF {
		return 0, ErrPayload // residu (token valide OU syntaxe invalide)
	}
	return v, nil
}

// estNull : la valeur JSON exacte null.
func estNull(brut json.RawMessage) bool {
	return bytes.Equal(bytes.TrimSpace(brut), []byte("null"))
}

// estObjet : la valeur est un objet JSON.
func estObjet(brut json.RawMessage) bool {
	return bytes.HasPrefix(bytes.TrimSpace(brut), []byte("{"))
}
