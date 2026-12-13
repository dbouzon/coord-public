// Copyright © 2026 Denis Bouzon — ORCID https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Package pivot : adaptateur API LLM HTTP JSON (profil canonique openai-chat-v1)
// appelé par le hub, sans trame CLRC/6, sans état entre deux appels (spec
// M-COORD-PIVOT-01 v0.3). Fail-closed : toute vérification échouée court-circuite
// les suivantes. Le registre d'idempotence, le journal et le budget appartiennent
// au hub : le pivot ne reçoit que des interfaces.
package pivot

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
)

// Codes du domaine pivot (registre fermé, spec v0.3 §7).
const (
	CodeProfilInconnu = "E_PROFIL_INCONNU"
	CodeAnnexeRefusee = "E_ANNEXE_REFUSEE"
	CodeEnCours       = "E_EN_COURS"
	CodeRejeu         = "E_REJEU"
	CodePayload       = "E_PAYLOAD"
	CodePolicy        = "E_POLICY"
	CodeTimeout       = "E_TIMEOUT"
	CodeIssueInconnue = "E_ISSUE_INCONNUE"
)

// RequeteCanonique : sous-ensemble fermé du profil openai-chat-v1 (spec §3).
// Aucun autre champ n'existe ; stream, tools, n, logprobs sont rejetés au décodage.
type RequeteCanonique struct {
	Model       string        `json:"model"`
	Messages    []MessageChat `json:"messages"`
	Temperature *float64      `json:"temperature,omitempty"`
	MaxTokens   int           `json:"max_tokens,omitempty"`
}

// MessageChat : role fermé system|user|assistant.
type MessageChat struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Requete : entrée du pivot, fournie par le hub.
type Requete struct {
	Profil    string
	Canonique RequeteCanonique
	EchangeID string
}

// UsageTokens : alimente la résolution budgétaire.
type UsageTokens struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// Reponse : sortie normalisée ; le hub l'encapsule dans un payload de gouvernance.
type Reponse struct {
	Contenu      string
	FinishReason string
	Usage        UsageTokens
}

// RejetPivot : rejet structuré du domaine pivot, jamais de réparation.
type RejetPivot struct {
	Code   string
	Detail string
}

func (r *RejetPivot) Error() string { return "pivot: " + r.Code + " " + r.Detail }

func rejet(code, detail string) *RejetPivot { return &RejetPivot{Code: code, Detail: detail} }

// Annuaire : vérifie que le profil pivot est annoncé et autorisé (capacité llm-chat).
type Annuaire interface {
	Autorise(profilID, capacite string) bool
}

// RegistreEchanges : idempotence par EchangeID, portée par le hub (spec §2.3).
type RegistreEchanges interface {
	// Verifier : échange connu à empreinte identique -> réponse enregistrée
	// (effet non rejoué) ; empreinte différente -> E_REJEU ; échange en cours
	// -> E_EN_COURS ; inconnu -> nil/nil, l'échange est marqué en cours.
	Verifier(echangeID, empreinte string) (*Reponse, *RejetPivot)
	Enregistrer(echangeID, empreinte string, rep *Reponse)
	// Abandonner libère le verrou « en cours » après un échec propre.
	Abandonner(echangeID string)
}

// Budget : voûte monétaire, portée par le hub (spec §5).
type Budget interface {
	// Reserver : réservation pré-appel en centimes ; refus -> E_POLICY.
	Reserver(echangeID string, centimes int64) *RejetPivot
	// Regler : règlement au réel, borné par la réservation.
	Regler(echangeID string, reelCentimes int64)
	Liberer(echangeID string)
}

// Deps : dépendances injectées (hub, tests).
type Deps struct {
	Annuaire  Annuaire
	Registre  RegistreEchanges
	Budget    Budget
	Transport http.RoundTripper
}

// EmpreinteEchange : sha256 du JSON canonique de la requête ; base du rejeu.
func EmpreinteEchange(c RequeteCanonique) string {
	b, _ := json.Marshal(c)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// ValiderCanonique : validation stricte du sous-ensemble fermé (spec §3).
func ValiderCanonique(c RequeteCanonique) *RejetPivot {
	if c.Model == "" {
		return rejet(CodePayload, "model vide")
	}
	if len(c.Messages) == 0 {
		return rejet(CodePayload, "messages vides")
	}
	for i, m := range c.Messages {
		switch m.Role {
		case "system", "user", "assistant":
		default:
			return rejet(CodePayload, "role inconnu message "+strconv.Itoa(i))
		}
		if m.Content == "" {
			return rejet(CodePayload, "content vide message "+strconv.Itoa(i))
		}
	}
	if c.Temperature != nil && (*c.Temperature < 0 || *c.Temperature > 2) {
		return rejet(CodePayload, "temperature hors bornes")
	}
	if c.MaxTokens < 0 {
		return rejet(CodePayload, "max_tokens negatif")
	}
	return nil
}

// DecoderRequeteStrict : decode une requete canonique depuis JSON brut avec
// champs fermes (DisallowUnknownFields) : stream, tools, n, logprobs et tout
// champ inconnu sont rejetes E_PAYLOAD, jamais repares.
func DecoderRequeteStrict(corps []byte) (RequeteCanonique, *RejetPivot) {
	var c RequeteCanonique
	dec := json.NewDecoder(bytes.NewReader(corps))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return c, rejet(CodePayload, "requete non conforme")
	}
	if dec.More() {
		return c, rejet(CodePayload, "residu apres l'objet")
	}
	if rej := ValiderCanonique(c); rej != nil {
		return c, rej
	}
	return c, nil
}

[exit 0]