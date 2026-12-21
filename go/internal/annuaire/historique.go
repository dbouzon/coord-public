// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Opération history (SPEC Coord Lang v0.7 §4.7, incrément 5) : événements
// antérieurs bornés et paginables. La requête fournit une période UTC, un
// ou plusieurs participant_id visibles, les types d'événements souhaités,
// page_size et cursor. Le résumé de hello ne remplace pas cette opération.
// Aucun secret, aucun payload de mission dans les événements (§8).

package annuaire

import (
	"encoding/base64"
	"fmt"
	"time"
)

// typesEvenementsConnus : types journalisés (§6, correction n°7).
// Fail-closed : un type inconnu est refusé.
var typesEvenementsConnus = map[string]bool{
	"participant.registered": true,
	"profile.updated":        true,
	"presence.first":         true,
	"presence.restored":      true,
	"presence.stale":         true,
	"presence.unreachable":   true,
	"challenge.issued":       true,
	"challenge.result":       true,
	"challenge.superseded":   true,
	"challenge.stopped":      true,
	"participant.disabled":   true,
	"participant.revoked":    true,
	"bail.granted":           true,
	"bail.released":          true,
	"bail.expired":           true,
	"bail.revoked":           true,
}

// curseurOffset : curseur opaque simple d'offset pour history (§7).
func curseurOffset(n int) string {
	return base64.StdEncoding.EncodeToString([]byte(fmt.Sprintf("%d", n)))
}

// historique : requête history (§4.7). Période UTC, participant_id
// visibles, types d'événements, pagination. Aucun effet d'état.
func (a *Annuaire) historique(requester string, req Requete) (Reponse, *ErreurAnnuaire) {
	now := a.maintenant()
	a.mu.Lock()
	defer a.mu.Unlock()
	if ea := a.quotaMinute(OperationHistory, requester, now, QuotaHelloMin); ea != nil {
		return Reponse{}, ea
	}
	offset, ea := decodageCurseur(req.Cursor)
	if ea != nil {
		return Reponse{}, ea
	}
	ids := map[string]bool{}
	for _, id := range req.ParticipantIDs {
		if a.parID[id] == nil {
			return Reponse{}, &ErreurAnnuaire{Code: CodeNotFound, Motif: "participant_id inconnu ou non visible"}
		}
		ids[id] = true
	}
	types := map[string]bool{}
	for _, t := range req.EventTypes {
		types[t] = true
	}
	var depuis, jusquA time.Time
	if req.Since != "" {
		depuis, _ = time.Parse(time.RFC3339, req.Since)
	}
	if req.Until != "" {
		jusquA, _ = time.Parse(time.RFC3339, req.Until)
	}
	taille := req.PageSize
	if taille <= 0 {
		taille = 100
	}
	vus := 0
	var page []Evenement
	complete := true
	for _, ev := range a.journal {
		if len(ids) > 0 && !ids[ev.ParticipantID] {
			continue
		}
		if len(types) > 0 && !types[ev.Type] {
			continue
		}
		if req.Since != "" || req.Until != "" {
			h, err := time.Parse(time.RFC3339, ev.Horodatage)
			if err != nil {
				continue
			}
			if req.Since != "" && h.Before(depuis) {
				continue
			}
			if req.Until != "" && h.After(jusquA) {
				continue
			}
		}
		vus++
		if vus <= offset {
			continue
		}
		if len(page) >= taille {
			complete = false
			break
		}
		page = append(page, ev)
	}
	rep := Reponse{
		Extension:   Extension,
		Operation:   "history.result",
		RequestID:   req.RequestID,
		Code:        CodeOK,
		GeneratedAt: now.UTC().Format(time.RFC3339),
		Evenements:  page,
		Page:        PageVue{PageSize: taille, NextCursor: nil, Complete: complete},
	}
	rep.PresencePolicy.IntervalSeconds = IntervalleDefaut
	rep.PresencePolicy.TTLSeconds = TTLDefaut
	if !complete {
		suivant := curseurOffset(offset + taille)
		rep.Page.NextCursor = &suivant
	}
	return rep, nil
}
