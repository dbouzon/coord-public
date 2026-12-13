// Copyright © 2026 Denis Bouzon — ORCID https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Package pivot : adaptateur interne du moteur vers une API LLM (profil ferme
// openai-chat-v1, spec M-COORD-PIVOT-01 v0.5). Fail-closed : toute verification
// echouee court-circuite les suivantes. Le registre d'idempotence, le journal
// et le budget appartiennent au hub : le pivot ne recoit que des interfaces.
// La sortie est une donnee opaque : aucun texte de modele ne peut muter la
// machine d'etats du hub.
package pivot

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strconv"
)

// Codes du domaine pivot (causes internes uniquement, jamais transmis sur le
// fil ; le rejet CLRC/6 ne porte que t et ref, spec v0.5 §7).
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

// RequeteCanonique : sous-ensemble ferme spec v0.5 §3. PAS de model : le profil
// de confiance l'impose. stream, tools, n, logprobs et tout champ inconnu sont
// rejetes au decodage.
type RequeteCanonique struct {
	Messages    []MessageChat `json:"messages"`
	Temperature *float64      `json:"temperature,omitempty"`
	MaxTokens   int           `json:"max_tokens,omitempty"`
}

type MessageChat struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Requete : entree fournie par le hub.
type Requete struct {
	Profil    string
	Flux      string // flux habilite (plan | preuve), registre interne
	EchangeID string
	Canonique RequeteCanonique
}

type UsageTokens struct {
	PromptTokens     int64 `json:"prompt_tokens"`
	CompletionTokens int64 `json:"completion_tokens"`
	TotalTokens      int64 `json:"total_tokens"`
}

type Reponse struct {
	Contenu      string
	FinishReason string
	Usage        UsageTokens
}

type RejetPivot struct {
	Code   string
	Detail string
}

func (r *RejetPivot) Error() string { return "pivot: " + r.Code + " " + r.Detail }

func rejet(code, detail string) *RejetPivot { return &RejetPivot{Code: code, Detail: detail} }

// RegistreInterne : profils enregistres et flux habilites (spec v0.5 §1).
type RegistreInterne interface {
	Autorise(profilID, flux, demandeur string) bool
}

// RegistreEchanges : idempotence par cle (mission+flux+profil+autorisation via
// l'empreinte), portee par le hub ; tombstones jamais purges (spec v0.5 §5.3).
type RegistreEchanges interface {
	Verifier(echangeID, empreinte string) (*Reponse, *RejetPivot)
	Enregistrer(echangeID, empreinte string, rep *Reponse)
	Abandonner(echangeID string)
}

// Budget : voute, portee par le hub (spec v0.5 §5).
type Budget interface {
	Reserver(echangeID string, centimes int64) *RejetPivot
	Regler(echangeID string, reelCentimes int64)
	Liberer(echangeID string)
}

// NotifieurEmission : interface OPTIONNELLE implementee par le registre durable
// du hub (P1b) : l'etat EMIS est persiste AVANT l'appel reseau. Un rejet non
// nil interrompt l'appel : l'envoi n'a jamais lieu. Sans cette interface, le
// comportement P1a est inchange (aucune notification d'emission).
type NotifieurEmission interface {
	NotifierEmission(echangeID string) *RejetPivot
}

type Deps struct {
	RegistreInterne RegistreInterne
	Registre        RegistreEchanges
	Budget          Budget
	Demandeur       string // identite qui demande l'appel (registre interne)
}

// EmpreinteEchange : mission implicite via EchangeID ; sha256 du contexte
// complet (flux + profil + version + requete canonique), spec v0.5 §2.3.
func EmpreinteEchange(flux, profil string, c RequeteCanonique) string {
	b, _ := json.Marshal(struct {
		Flux      string           `json:"flux"`
		Profil    string           `json:"profil"`
		Canonique RequeteCanonique `json:"canonique"`
	}{Flux: flux, Profil: profil, Canonique: c})
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// ValiderCanonique : validation stricte du sous-ensemble ferme.
func ValiderCanonique(c RequeteCanonique) *RejetPivot {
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

// DecoderRequeteStrict : decodage a champs fermes ; model, stream, tools, n,
// logprobs et tout champ inconnu sont rejetes E_PAYLOAD, jamais repares.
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
