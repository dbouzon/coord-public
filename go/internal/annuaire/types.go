// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Package annuaire : profil coord.directory.v1 (SPEC Coord Lang v0.7, §4).
// Increments 1-4 : hello, heartbeat/TTL, defis de presence, quotas,
// journal, operations de fiche announce/profile.update/withdraw.
// Fail-closed : operation ou filtre inconnu = INVALID_REQUEST, jamais
// d'interpretation implicite. Aucun secret, aucun appel reseau,
// aucune donnee de mission.
package annuaire

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Extension : identifiant du profil (v0.7 §4).
const Extension = "coord.directory.v1"

// Codes fonctionnels (v0.7 §7), ferme, fail-closed.
const (
	CodeOK                   = "OK"
	CodeInvalidRequest       = "INVALID_REQUEST"
	CodeNotAuthorized        = "NOT_AUTHORIZED"
	CodeRateLimited          = "RATE_LIMITED"
	CodeCursorExpired        = "CURSOR_EXPIRED"
	CodeChallengeExpired     = "CHALLENGE_EXPIRED"
	CodeNotFound             = "NOT_FOUND"
	CodePartial              = "PARTIAL"
	CodeProfileRejected      = "PROFILE_REJECTED"
	CodeStaleProfileRevision = "STALE_PROFILE_REVISION"
	// Codes du contrat commun (SPEC-COORD-ANNUAIRE-01 §6) : ajoutés sans
	// modifier le décodeur Lang v0.7.
	CodeResourceExhausted = "RESOURCE_EXHAUSTED"
	CodeAllocationExpired = "ALLOCATION_EXPIRED"
	CodeConflict          = "CONFLICT"
)

// Operations connues du profil (increments 1 a 3).
const (
	OperationHello            = "hello"
	OperationHeartbeat        = "heartbeat"
	OperationPresenceResponse = "presence.response"
	OperationAnnounce         = "announce"
	OperationProfileUpdate    = "profile.update"
	OperationWithdraw         = "withdraw"
	OperationHistory          = "history"
	// Operations de connexion (SPEC-COORD-ANNUAIRE-01 §6, raccord Lang Lot B).
	OperationConnectionRequest = "connection.request"
	OperationConnectionRelease = "connection.release"
)

// Statuts amont (v0.7 §3.4) : jamais deduits du statut rail.
var statutsAmontConnus = map[string]bool{
	"healthy": true, "degraded": true, "unavailable": true,
	"not_checked": true, "unknown": true,
}

// Types de participants (v0.7 §3.1).
var typesConnus = map[string]bool{
	"application": true, "ai_connector": true, "service": true,
	"coordinator": true, "other": true,
}

// Statuts rail (v0.7 §3.4).
var statutsRailConnus = map[string]bool{
	"registered": true, "connected": true, "stale": true,
	"unreachable": true, "disabled": true, "revoked": true,
}

// ErreurAnnuaire : refus fonctionnel represente dans un payload INFO.
type ErreurAnnuaire struct{ Code, Motif string }

func (e *ErreurAnnuaire) Error() string { return e.Code + ": " + e.Motif }

// Filtres : filtres facultatifs de hello (v0.7 §4.6).
type Filtres struct {
	ParticipantType []string `json:"participant_type"`
	RailStatus      []string `json:"rail_status"`
	Capability      []string `json:"capability"`
	// Profiles : filtre par profil (SPEC-COORD-ANNUAIRE-01 §6). Valeurs
	// admises : "lang", "rail". Vide = tous profils.
	Profiles []string `json:"profiles,omitempty"`
}

// Inclusions : options facultatives de hello (v0.7 §4.6).
type Inclusions struct {
	Capabilities       bool `json:"capabilities"`
	Versions           bool `json:"versions"`
	HistorySummary     bool `json:"history_summary"`
	AccessForRequester bool `json:"access_for_requester"`
	Performance        bool `json:"performance"`
}

// Requete : payload d'une DEMANDE annuaire (v0.7 §4).
type Requete struct {
	Extension string      `json:"extension"`
	Operation string      `json:"operation"`
	RequestID string      `json:"request_id"`
	Filtres   *Filtres    `json:"filters,omitempty"`
	Include   *Inclusions `json:"include,omitempty"`
	PageSize  int         `json:"page_size,omitempty"`
	Cursor    string      `json:"cursor,omitempty"`
	// Champs heartbeat (v0.7 §4.2) ; refuses sur hello (fail-closed).
	ParticipantID   string `json:"participant_id,omitempty"`
	ProfileRevision uint64 `json:"profile_revision,omitempty"`
	ReportedAt      string `json:"reported_at,omitempty"`
	UpstreamStatus  string `json:"upstream_status,omitempty"`
	// Champ presence.response (v0.7 §4.3, increment 3).
	ChallengeID string `json:"challenge_id,omitempty"`
	// Champs announce / profile.update (v0.7 §4.1, §4.4, increment 4).
	Participant             *PayloadParticipant `json:"participant,omitempty"`
	ExpectedProfileRevision uint64              `json:"expected_profile_revision,omitempty"`
	// Champs history (v0.7 §4.7, increment 5).
	Since          string   `json:"since,omitempty"`
	Until          string   `json:"until,omitempty"`
	ParticipantIDs []string `json:"participant_ids,omitempty"`
	EventTypes     []string `json:"event_types,omitempty"`
	// Champs connection.request / connection.release (SPEC-COORD-ANNUAIRE-01
	// §6). Refuses sur toute autre operation (fail-closed).
	Target              string `json:"target,omitempty"`
	Profile             string `json:"profile,omitempty"`
	Usage               string `json:"usage,omitempty"`
	RequestedTTLSeconds int    `json:"requested_ttl_seconds,omitempty"`
	AllocationID        string `json:"allocation_id,omitempty"`
}

// PayloadParticipant : profil annoncé par le participant (v0.7 §4.1).
// Les champs système (participant_id, created_at, registration_source,
// rail_status) n'y figurent jamais : le coordinateur les fixe (§4.4) et leur
// présence est rejetée par le décodage strict (§7).
type PayloadParticipant struct {
	ParticipantType string         `json:"participant_type"`
	DisplayName     string         `json:"display_name,omitempty"`
	CoordAddress    string         `json:"coord_address,omitempty"`
	Software        *Logiciel      `json:"software,omitempty"`
	Compatibility   *Compatibilite `json:"compatibility,omitempty"`
	Upstream        *Amont         `json:"upstream,omitempty"`
	Capabilities    []Capacite     `json:"capabilities,omitempty"`
}

// DecodeRequete : JSON strict, champs inconnus rejetés (v0.7 §7). Un
// payload qui ne porte pas l'extension suit le traitement v0.6 normal
// (erreur "pas-annuaire", non fonctionnelle). Un payload du profil annuaire
// mais invalide (champ inconnu, type incorrect, contenu après l'objet) est
// un refus fonctionnel INVALID_REQUEST, jamais un repli v0.6 (recette 15).
func DecodeRequete(payload string) (Requete, error) {
	var sonde struct {
		Extension string `json:"extension"`
	}
	if err := json.Unmarshal([]byte(payload), &sonde); err != nil || sonde.Extension != Extension {
		return Requete{}, fmt.Errorf("pas-annuaire")
	}
	dec := json.NewDecoder(strings.NewReader(payload))
	dec.DisallowUnknownFields()
	var r Requete
	if err := dec.Decode(&r); err != nil {
		return Requete{}, &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "payload invalide ou champ inconnu"}
	}
	if dec.Decode(new(json.RawMessage)) != nil { // rien après l'objet
		return r, nil
	}
	return Requete{}, &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "contenu après l'objet JSON"}
}

// ValiderOperation : operation et champs connus, sinon INVALID_REQUEST.
// Fail-closed : chaque operation n'admet que ses propres champs.
func (r *Requete) ValiderOperation() *ErreurAnnuaire {
	switch r.Operation {
	case OperationHello:
		if r.ParticipantID != "" || r.ProfileRevision != 0 || r.ReportedAt != "" || r.UpstreamStatus != "" || r.ChallengeID != "" || r.Participant != nil || r.ExpectedProfileRevision != 0 || r.Since != "" || r.Until != "" || len(r.ParticipantIDs) > 0 || len(r.EventTypes) > 0 || r.Target != "" || r.Profile != "" || r.Usage != "" || r.RequestedTTLSeconds != 0 || r.AllocationID != "" {
			return &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "champs heartbeat, defi ou connection refuses sur hello"}
		}
		if r.Filtres != nil {
			for _, t := range r.Filtres.ParticipantType {
				if !typesConnus[t] {
					return &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "participant_type inconnu : " + t}
				}
			}
			for _, s := range r.Filtres.RailStatus {
				if !statutsRailConnus[s] {
					return &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "rail_status inconnu : " + s}
				}
			}
			// SPEC-COORD-ANNUAIRE-01 §6 : profiles admis = lang | rail.
			for _, pr := range r.Filtres.Profiles {
				if pr != "lang" && pr != "rail" {
					return &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "profile inconnu : " + pr}
				}
			}
		}
		if r.PageSize < 0 || r.PageSize > 500 {
			return &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "page_size hors bornes (1..500)"}
		}
		return nil
	case OperationConnectionRequest:
		if r.Target == "" || r.Profile == "" || r.Usage == "" {
			return &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "connection.request exige target, profile et usage"}
		}
		if r.Profile != ProfilLang && r.Profile != ProfilRail {
			return &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "profile inconnu : " + r.Profile}
		}
		if r.Usage != UsageShared && r.Usage != UsageDedie {
			return &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "usage inconnu : " + r.Usage}
		}
		if r.RequestedTTLSeconds < 0 || r.RequestedTTLSeconds > 300 {
			return &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "requested_ttl_seconds hors bornes (1..300)"}
		}
		if r.ParticipantID != "" || r.ProfileRevision != 0 || r.ReportedAt != "" || r.UpstreamStatus != "" || r.ChallengeID != "" || r.Participant != nil || r.ExpectedProfileRevision != 0 || r.Since != "" || r.Until != "" || len(r.ParticipantIDs) > 0 || len(r.EventTypes) > 0 || r.Filtres != nil || r.Include != nil || r.PageSize != 0 || r.Cursor != "" || r.AllocationID != "" {
			return &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "champs étrangers refusés sur connection.request"}
		}
		return nil
	case OperationConnectionRelease:
		if r.AllocationID == "" {
			return &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "connection.release exige allocation_id"}
		}
		if r.Target != "" || r.Profile != "" || r.Usage != "" || r.RequestedTTLSeconds != 0 || r.ParticipantID != "" || r.ProfileRevision != 0 || r.ReportedAt != "" || r.UpstreamStatus != "" || r.ChallengeID != "" || r.Participant != nil || r.ExpectedProfileRevision != 0 || r.Since != "" || r.Until != "" || len(r.ParticipantIDs) > 0 || len(r.EventTypes) > 0 || r.Filtres != nil || r.Include != nil || r.PageSize != 0 || r.Cursor != "" {
			return &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "champs étrangers refusés sur connection.release"}
		}
		return nil
	case OperationHeartbeat:
		if r.UpstreamStatus != "" && !statutsAmontConnus[r.UpstreamStatus] {
			return &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "upstream_status inconnu : " + r.UpstreamStatus}
		}
		if r.ReportedAt != "" {
			if _, err := time.Parse(time.RFC3339, r.ReportedAt); err != nil {
				return &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "reported_at invalide (RFC 3339)"}
			}
		}
		if r.ChallengeID != "" {
			return &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "champs defi refuses sur heartbeat"}
		}
		if r.Participant != nil || r.ExpectedProfileRevision != 0 {
			return &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "champs de fiche refuses sur heartbeat"}
		}
		if r.Since != "" || r.Until != "" || len(r.ParticipantIDs) > 0 || len(r.EventTypes) > 0 {
			return &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "champs history refuses sur heartbeat"}
		}
		return nil
	case OperationPresenceResponse:
		if r.ChallengeID == "" {
			return &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "challenge_id requis sur presence.response"}
		}
		if r.UpstreamStatus != "" && !statutsAmontConnus[r.UpstreamStatus] {
			return &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "upstream_status inconnu : " + r.UpstreamStatus}
		}
		if r.ReportedAt != "" || r.ProfileRevision != 0 || r.Filtres != nil || r.Include != nil || r.PageSize != 0 || r.Cursor != "" || r.Participant != nil || r.ExpectedProfileRevision != 0 || r.Since != "" || r.Until != "" || len(r.ParticipantIDs) > 0 || len(r.EventTypes) > 0 {
			return &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "champs hello ou heartbeat refuses sur presence.response"}
		}
		return nil
	case OperationAnnounce, OperationProfileUpdate:
		if ea := champsFicheRefuses(r); ea != nil {
			return ea
		}
		if r.Participant == nil {
			return &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "participant requis sur " + r.Operation}
		}
		if r.Operation == OperationAnnounce && r.ExpectedProfileRevision != 0 {
			return &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "expected_profile_revision refuse sur announce"}
		}
		if r.Operation == OperationProfileUpdate && r.ExpectedProfileRevision == 0 {
			return &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "expected_profile_revision requis sur profile.update"}
		}
		return validerProfil(r.Participant)
	case OperationWithdraw:
		if ea := champsFicheRefuses(r); ea != nil {
			return ea
		}
		if r.Participant != nil || r.ExpectedProfileRevision != 0 {
			return &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "champs de fiche refuses sur withdraw"}
		}
		return nil
	case OperationHistory:
		if r.Participant != nil || r.ExpectedProfileRevision != 0 || r.ChallengeID != "" || r.ParticipantID != "" || r.ProfileRevision != 0 || r.ReportedAt != "" || r.UpstreamStatus != "" {
			return &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "champs d autres operations refuses sur history"}
		}
		if r.Filtres != nil || r.Include != nil {
			return &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "champs hello refuses sur history"}
		}
		if (r.Since == "") != (r.Until == "") {
			return &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "periode incomplete : since et until ensemble"}
		}
		for _, s := range []string{r.Since, r.Until} {
			if s != "" {
				if _, err := time.Parse(time.RFC3339, s); err != nil {
					return &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "horodatage invalide (RFC 3339)"}
				}
			}
		}
		if r.Since != "" {
			d, _ := time.Parse(time.RFC3339, r.Since)
			u, _ := time.Parse(time.RFC3339, r.Until)
			if d.After(u) {
				return &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "since posterieur a until"}
			}
		}
		for _, et := range r.EventTypes {
			if !typesEvenementsConnus[et] {
				return &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "event_type inconnu : " + et}
			}
		}
		if r.PageSize < 0 || r.PageSize > 500 {
			return &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "page_size hors bornes (1..500)"}
		}
		return nil
	default:
		return &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "operation inconnue : " + r.Operation}
	}
}
