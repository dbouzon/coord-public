// Copyright © 2026 Denis Bouzon — ORCID https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package pivot

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
)

// ValiderReponse : validation stricte du contrat openai-chat-v1 (spec §3).
// Cles autorisees au premier niveau : choices, usage. Aucune cle inconnue
// n'est admise (additionalProperties false), aucune reparation.
func ValiderReponse(corps []byte) (*Reponse, *RejetPivot) {
	var brut map[string]json.RawMessage
	dec := json.NewDecoder(bytes.NewReader(corps))
	dec.UseNumber()
	if err := dec.Decode(&brut); err != nil {
		return nil, rejet(CodePayload, "reponse non JSON")
	}
	if dec.More() {
		return nil, rejet(CodePayload, "residu apres l'objet")
	}
	if len(brut) != 2 {
		return nil, rejet(CodePayload, "cles de premier niveau invalides")
	}
	for k := range brut {
		if k != "choices" && k != "usage" {
			return nil, rejet(CodePayload, "champ inconnu "+k)
		}
	}
	var choix []map[string]json.RawMessage
	if err := json.Unmarshal(brut["choices"], &choix); err != nil || len(choix) != 1 {
		return nil, rejet(CodePayload, "choices invalides")
	}
	c := choix[0]
	if len(c) != 2 {
		return nil, rejet(CodePayload, "choix a cles invalides")
	}
	for k := range c {
		if k != "message" && k != "finish_reason" {
			return nil, rejet(CodePayload, "champ inconnu dans choix "+k)
		}
	}
	var message map[string]json.RawMessage
	if err := json.Unmarshal(c["message"], &message); err != nil || len(message) != 1 {
		return nil, rejet(CodePayload, "message invalide")
	}
	var contenu string
	if err := json.Unmarshal(message["content"], &contenu); err != nil {
		return nil, rejet(CodePayload, "content invalide")
	}
	var finish string
	if err := json.Unmarshal(c["finish_reason"], &finish); err != nil {
		return nil, rejet(CodePayload, "finish_reason invalide")
	}
	switch finish {
	case "stop", "length", "content_filter":
	default:
		return nil, rejet(CodePayload, "finish_reason inconnu "+finish)
	}
	var usage map[string]json.RawMessage
	if err := json.Unmarshal(brut["usage"], &usage); err != nil || len(usage) != 3 {
		return nil, rejet(CodePayload, "usage invalide")
	}
	u := UsageTokens{}
	for k, v := range usage {
		n, err := entierStrict(v)
		if err != nil {
			return nil, rejet(CodePayload, "usage non entier "+k)
		}
		switch k {
		case "prompt_tokens":
			u.PromptTokens = n
		case "completion_tokens":
			u.CompletionTokens = n
		case "total_tokens":
			u.TotalTokens = n
		default:
			return nil, rejet(CodePayload, "champ inconnu dans usage "+k)
		}
	}
	return &Reponse{Contenu: contenu, FinishReason: finish, Usage: u}, nil
}

// entierStrict : entier decimal seul, ni flottant ni chaine, borne 2^31-1.
func entierStrict(brut json.RawMessage) (int, error) {
	s := string(brut)
	if len(s) == 0 {
		return 0, fmt.Errorf("vide")
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, err
	}
	if n < 0 {
		return 0, fmt.Errorf("negatif")
	}
	return n, nil
}

[exit 0]