// Copyright © 2026 Denis Bouzon — ORCID https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package pivot

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// ValiderReponse : validation a deux niveaux (spec v0.5 §3).
// Niveau 1 structurel : cles autorisees = choices, usage + metadonnees
// inertes reconnues (id, object, created, model) verifiees de forme puis
// ignorees. Tout autre champ -> rejet. Les metadonnees inertes proviennent de
// la reponse officielle OpenAI : une reponse standard doit etre acceptee.
// Niveau 2 semantique (validateur Go) : total = prompt + completion,
// model retourne = model du profil, usage sans champ supplementaire.
func ValiderReponse(corps []byte, modeleAttendu string) (*Reponse, *RejetPivot) {
	var brut map[string]json.RawMessage
	dec := json.NewDecoder(bytes.NewReader(corps))
	if err := dec.Decode(&brut); err != nil {
		return nil, rejet(CodePayload, "reponse non JSON")
	}
	if dec.More() {
		return nil, rejet(CodePayload, "residu apres l'objet")
	}
	for k, v := range brut {
		switch k {
		case "choices", "usage":
		case "id":
			var s string
			if json.Unmarshal(v, &s) != nil {
				return nil, rejet(CodePayload, "id invalide")
			}
		case "object":
			var s string
			if json.Unmarshal(v, &s) != nil {
				return nil, rejet(CodePayload, "object invalide")
			}
		case "created":
			var n int64
			if json.Unmarshal(v, &n) != nil || n < 0 {
				return nil, rejet(CodePayload, "created invalide")
			}
		case "model":
			var s string
			if json.Unmarshal(v, &s) != nil {
				return nil, rejet(CodePayload, "model invalide")
			}
			if modeleAttendu != "" && s != modeleAttendu {
				return nil, rejet(CodePayload, "model retourne divergent")
			}
		default:
			return nil, rejet(CodePayload, "champ inconnu "+k)
		}
	}
	if brut["choices"] == nil || brut["usage"] == nil {
		return nil, rejet(CodePayload, "choices ou usage absent")
	}
	var choix []map[string]json.RawMessage
	if json.Unmarshal(brut["choices"], &choix) != nil || len(choix) != 1 {
		return nil, rejet(CodePayload, "choices invalides")
	}
	c := choix[0]
	for k := range c {
		if k != "message" && k != "finish_reason" {
			return nil, rejet(CodePayload, "champ inconnu dans choix "+k)
		}
	}
	var message map[string]json.RawMessage
	if json.Unmarshal(c["message"], &message) != nil || len(message) != 1 {
		return nil, rejet(CodePayload, "message invalide")
	}
	var contenu string
	if json.Unmarshal(message["content"], &contenu) != nil {
		return nil, rejet(CodePayload, "content invalide")
	}
	var finish string
	if json.Unmarshal(c["finish_reason"], &finish) != nil {
		return nil, rejet(CodePayload, "finish_reason invalide")
	}
	switch finish {
	case "stop", "length", "content_filter":
	default:
		return nil, rejet(CodePayload, "finish_reason inconnu "+finish)
	}
	// Niveau 2 : usage, invariant semantique total = prompt + completion.
	var usage map[string]json.RawMessage
	if json.Unmarshal(brut["usage"], &usage) != nil || len(usage) != 3 {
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
	if u.TotalTokens != u.PromptTokens+u.CompletionTokens {
		return nil, rejet(CodePayload, "usage incoherent : total != prompt + completion")
	}
	return &Reponse{Contenu: contenu, FinishReason: finish, Usage: u}, nil
}

// entierStrict : entier decimal seul, ni flottant ni chaine, int64 non negatif.
func entierStrict(brut json.RawMessage) (int64, error) {
	s := strings.TrimSpace(string(brut))
	if len(s) == 0 {
		return 0, fmt.Errorf("vide")
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("invalide")
	}
	return n, nil
}
