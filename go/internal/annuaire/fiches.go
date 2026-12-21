// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Increment 4 (SPEC Coord Lang v0.7 figée) : opérations de fiche announce,
// profile.update et withdraw (§4.1, §4.4, §4.5), quota d'écriture par
// adresse authentifiée (§7), journal des modifications avec révision avant/
// après (§6, correction n°7). Fail-closed : aucune écriture partielle, la
// révision attendue sérialise les mises à jour concurrentes (§5, corr. n°9).
// unreachable ne suspend aucune opération de fiche (§3.5, recette 24).

package annuaire

import (
	"encoding/json"
	"strings"
	"time"
)

// QuotaEcritureMin : announce et profile.update par minute et par adresse
// authentifiée (v0.7 §7).
const QuotaEcritureMin = 10

// champsFicheRefuses : fail-closed, les opérations de fiche n'admettent
// aucun champ des autres opérations (v0.7 §7).
func champsFicheRefuses(r *Requete) *ErreurAnnuaire {
	if r.Filtres != nil || r.Include != nil || r.PageSize != 0 || r.Cursor != "" {
		return &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "champs hello refusés sur " + r.Operation}
	}
	if r.Since != "" || r.Until != "" || len(r.ParticipantIDs) > 0 || len(r.EventTypes) > 0 {
		return &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "champs history refusés sur " + r.Operation}
	}
	if r.ParticipantID != "" || r.ProfileRevision != 0 || r.ReportedAt != "" || r.UpstreamStatus != "" {
		return &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "champs heartbeat refusés sur " + r.Operation}
	}
	if r.ChallengeID != "" {
		return &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "champs défi refusés sur " + r.Operation}
	}
	return nil
}

// validerProfil : rejet du profil avant tout accès au registre et tout
// effet (v0.7 §4.1 : accepted / partial / rejected ; ici tout-ou-rien,
// jamais PARTIAL sans écriture complète). Aucun secret n'y figure.
func validerProfil(pp *PayloadParticipant) *ErreurAnnuaire {
	if pp.ParticipantType == "" || !typesConnus[pp.ParticipantType] {
		return &ErreurAnnuaire{Code: CodeProfileRejected, Motif: "participant_type absent ou inconnu"}
	}
	if pp.CoordAddress != "" && !strings.Contains(pp.CoordAddress, "@") {
		return &ErreurAnnuaire{Code: CodeProfileRejected, Motif: "coord_address invalide"}
	}
	if pp.Compatibility != nil && len(pp.Compatibility.CoordLang) == 0 {
		return &ErreurAnnuaire{Code: CodeProfileRejected, Motif: "compatibility.coord_lang vide"}
	}
	ids := map[string]bool{}
	for _, c := range pp.Capabilities {
		if c.ID == "" || strings.ContainsAny(c.ID, " \t\n") {
			return &ErreurAnnuaire{Code: CodeProfileRejected, Motif: "capacité sans id ou id invalide"}
		}
		if ids[c.ID] {
			return &ErreurAnnuaire{Code: CodeProfileRejected, Motif: "capacité dupliquée"}
		}
		ids[c.ID] = true
		for _, m := range c.Input {
			if m == "" {
				return &ErreurAnnuaire{Code: CodeProfileRejected, Motif: "media d'entrée vide"}
			}
		}
		for _, m := range c.Output {
			if m == "" {
				return &ErreurAnnuaire{Code: CodeProfileRejected, Motif: "media de sortie vide"}
			}
		}
	}
	return nil
}

// journaliserMaj : événement de modification de fiche avec révision avant/
// après (§6, correction n°7). Appelé sous verrou.
func (a *Annuaire) journaliserMaj(typeE string, p *participant, acteur string, avant, apres uint64, now time.Time) {
	ev := Evenement{
		Type:          typeE,
		ParticipantID: p.id,
		Acteur:        acteur,
		Horodatage:    now.UTC().Format(time.RFC3339),
		RevisionAvant: avant,
		RevisionApres: apres,
	}
	a.journal = append(a.journal, ev)
	a.persisterEvenement(ev)
	if len(a.journal) > TailleJournalMax {
		a.journal = append([]Evenement(nil), a.journal[len(a.journal)-TailleJournalMax:]...)
	}
}

// annonce : création/mise à jour de la fiche (v0.7 §4.1). Autorisée pour
// l'adresse authentifiée préprovisionnée uniquement : pas de participant_id
// choisi par l'annonceur, pas d'usurpation d'une autre adresse. Une annonce
// ne rend pas le participant connected (§4.1) : seul un signal authentifié
// (heartbeat, défi réussi) le peut.
func (a *Annuaire) annonce(requester string, req Requete) (Reponse, *ErreurAnnuaire) {
	return a.majProfil(requester, req, false)
}

// majProfilDirect : modification de fiche sérialisée par
// expected_profile_revision (v0.7 §4.4, §5 correction n°9).
func (a *Annuaire) majProfilDirect(requester string, req Requete) (Reponse, *ErreurAnnuaire) {
	return a.majProfil(requester, req, true)
}

// majProfil : chemin commun announce / profile.update. Le coordinateur
// fixe participant_id, registration_source, les timestamps et
// profile_revision ; les champs système ne sont jamais modifiables par
// l'annonceur (§4.4). unreachable ne suspend pas l'opération (§3.5).
// L'idempotence de request_id s'applique à announce (constat n°2 du banc
// #218) : répétition identique = même réponse, sans nouvelle révision ni
// événement ; request_id réutilisé avec un contenu différent = CONFLICT.
func (a *Annuaire) majProfil(requester string, req Requete, avecRevision bool) (Reponse, *ErreurAnnuaire) {
	now := a.maintenant()
	a.mu.Lock()
	defer a.mu.Unlock()
	// Idempotence announce (constat n°2) : avant tout contrôle, une demande
	// rejouée à l'identique rend la décision mémorisée.
	if !avecRevision && req.RequestID != "" {
		cle := cleRequete(requester, req.RequestID)
		if rf, ok := a.requetesFiche[cle]; ok && now.Before(rf.expire) {
			contenu, errC := json.Marshal(req.Participant)
			if errC != nil {
				return Reponse{}, &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "erreur interne de sérialisation"}
			}
			if rf.contenu != string(contenu) {
				return Reponse{}, &ErreurAnnuaire{Code: CodeConflict, Motif: "request_id réutilisé avec un contenu différent"}
			}
			return rf.reponse, nil
		}
	}
	p, ok := a.part[requester]
	if !ok {
		return Reponse{}, &ErreurAnnuaire{Code: CodeNotAuthorized, Motif: "adresse non préprovisionnée"}
	}
	if p.railStatus == "revoked" || p.railStatus == "disabled" {
		// révocation définitive et désactivation : réactivation opérateur
		// uniquement (§4.5) ; l'annonceur ne peut pas se réactiver seul.
		return Reponse{}, &ErreurAnnuaire{Code: CodeNotAuthorized, Motif: "participant " + p.railStatus}
	}
	if req.Participant.CoordAddress != "" && req.Participant.CoordAddress != requester {
		return Reponse{}, &ErreurAnnuaire{Code: CodeNotAuthorized, Motif: "adresse de fiche différente de l'adresse authentifiée"}
	}
	if avecRevision && req.ExpectedProfileRevision != p.profileRevision {
		// deux mises à jour concurrentes : exactement un succès, l'autre
		// STALE_PROFILE_REVISION, sans écriture partielle (§5, corr. n°9).
		return Reponse{}, &ErreurAnnuaire{Code: CodeStaleProfileRevision, Motif: "expected_profile_revision périmée"}
	}
	if ea := a.quotaMinute("ecriture", requester, now, QuotaEcritureMin); ea != nil {
		return Reponse{}, ea // RATE_LIMITED : aucun effet (§7)
	}
	avant := p.profileRevision
	p.typeP = req.Participant.ParticipantType
	p.displayName = req.Participant.DisplayName
	p.software = req.Participant.Software
	p.compat = req.Participant.Compatibility
	p.amont = req.Participant.Upstream
	p.capacites = append([]Capacite(nil), req.Participant.Capabilities...)
	p.profileRevision++
	a.journaliserMaj("profile.updated", p, requester, avant, p.profileRevision, now)
	a.persister(p)
	op := "announce.result"
	if avecRevision {
		op = "profile.update.result"
	}
	v := vue(p, nil)
	v.AccessForRequester = &AccesVue{CanAddress: true, AllowedActions: []string{"send"}}
	rep := Reponse{
		Extension:    Extension,
		Operation:    op,
		RequestID:    req.RequestID,
		Code:         CodeOK,
		GeneratedAt:  now.UTC().Format(time.RFC3339),
		Participants: []ParticipantVue{v},
		Page:         PageVue{PageSize: 1, NextCursor: nil, Complete: true},
	}
	rep.PresencePolicy.IntervalSeconds = IntervalleDefaut
	rep.PresencePolicy.TTLSeconds = TTLDefaut
	if !avecRevision && req.RequestID != "" {
		contenu, _ := json.Marshal(req.Participant)
		expire := now.Add(TTLMaxBail * time.Second)
		a.requetesFiche[cleRequete(requester, req.RequestID)] = &requeteFiche{
			contenu: string(contenu), reponse: rep, expire: expire,
		}
		if a.prochainExpir.IsZero() || expire.Before(a.prochainExpir) {
			a.prochainExpir = expire
		}
	}
	return rep, nil
}

// requeteFiche : réponse announce mémorisée pour l'idempotence de
// request_id (même contrat que les baux : répétition identique = même
// décision ; contenu différent = CONFLICT).
type requeteFiche struct {
	contenu string
	reponse Reponse
	expire  time.Time
}

// retrait : retrait volontaire (v0.7 §4.5). La fiche passe à disabled, les
// défis cessent, l'historique est conservé. Seul un opérateur autorisé peut
// réactiver ; la révocation reste une action administrative distincte.
func (a *Annuaire) retrait(requester string, req Requete) (Reponse, *ErreurAnnuaire) {
	now := a.maintenant()
	a.mu.Lock()
	defer a.mu.Unlock()
	p, ok := a.part[requester]
	if !ok {
		return Reponse{}, &ErreurAnnuaire{Code: CodeNotAuthorized, Motif: "adresse non inscrite"}
	}
	if p.railStatus == "revoked" || p.railStatus == "disabled" {
		return Reponse{}, &ErreurAnnuaire{Code: CodeNotAuthorized, Motif: "participant " + p.railStatus}
	}
	if ea := a.quotaMinute("ecriture", requester, now, QuotaEcritureMin); ea != nil {
		return Reponse{}, ea
	}
	p.railStatus = "disabled"
	p.statusSince = now
	p.statusSource = "participant"
	p.statusReason = "RETRAIT_VOLONTAIRE"
	p.defi = nil        // cesse les défis en vol (§4.5)
	p.arretDefis = true // plus aucun défi tant que la fiche est disabled
	a.journaliser("participant.disabled", p, requester, "RETRAIT_VOLONTAIRE", now)
	a.persister(p)
	rep := Reponse{
		Extension:    Extension,
		Operation:    "withdraw.result",
		RequestID:    req.RequestID,
		Code:         CodeOK,
		GeneratedAt:  now.UTC().Format(time.RFC3339),
		Participants: []ParticipantVue{},
		Page:         PageVue{PageSize: 0, NextCursor: nil, Complete: true},
	}
	rep.PresencePolicy.IntervalSeconds = IntervalleDefaut
	rep.PresencePolicy.TTLSeconds = TTLDefaut
	return rep, nil
}
