// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Increment 3 (SPEC Coord Lang v0.7 figée) : defis de presence (§4.3, §5,
// §8), quotas et throttling par adresse authentifiée (§7), journal
// d'événements borné (§6). Le défi est léger : aucune inférence LLM, aucune
// action métier, aucune requête fournisseur facturable (§4.3). Horodatages
// serveur exclusivement (§5, recette 22). RATE_LIMITED n'a aucun effet
// d'état : un heartbeat throttled ne rafraîchit pas last_seen_at (§7).

package annuaire

import (
	"fmt"
	"time"
)

// Politique de défis et quotas (v0.7 §7, §8), défauts configurables par rail.
const (
	DelaiReponseDefi  = 5 * time.Second  // délai de réponse au défi (§8)
	DelaiRelanceDefi  = 30 * time.Second // au plus une relance après 30 s (§8)
	TentativesDefiMax = 2                // défi initial + une relance, puis unreachable (§8)
	ArretDefisDefaut  = 24 * time.Hour   // les défis cessent en unreachable (§3.5)
	QuotaHeartbeatMin = 10               // heartbeats par minute et par adresse (§7)
	QuotaHelloMin     = 60               // hello par minute et par adresse (§7)
	QuartIntervalle   = true             // heartbeat accepté si >= 1/4 intervalle (§7)
	TailleJournalMax  = 1024             // journal borné en mémoire (§6)
)

// Evenement : entrée du journal des actions critiques (v0.7 §6). Aucun
// secret, aucun payload de mission ; motifs génériques codés (§7).
type Evenement struct {
	Type          string `json:"type"`
	ParticipantID string `json:"participant_id"`
	Acteur        string `json:"acteur"`
	Horodatage    string `json:"horodatage"`
	Raison        string `json:"raison,omitempty"`
	RevisionAvant uint64 `json:"revision_avant,omitempty"`
	RevisionApres uint64 `json:"revision_apres,omitempty"`
}

// DefiSortant : défi émis par le coordinateur, à livrer au participant
// (v0.7 §4.3). Traitement local uniquement, jamais facturable.
type DefiSortant struct {
	ChallengeID   string `json:"challenge_id"`
	ParticipantID string `json:"participant_id"`
	CoordAddress  string `json:"coord_address"`
	Emis          string `json:"issued_at"`
	Expire        string `json:"expires_at"`
}

// defiEnVol : défi en cours pour un participant (un seul en vol, §8).
type defiEnVol struct {
	id     string
	emis   time.Time
	expire time.Time
}

// compteurQuota : compteur en mémoire par adresse authentifiée (v0.7 §7),
// sans label par participant, sans série métrique.
type compteurQuota struct {
	debut time.Time
	nb    int
}

// journaliser : ajoute un événement au journal borné. Appelé sous verrou.
func (a *Annuaire) journaliser(typeE string, p *participant, acteur, raison string, now time.Time) {
	ev := Evenement{
		Type:          typeE,
		ParticipantID: p.id,
		Acteur:        acteur,
		Horodatage:    now.UTC().Format(time.RFC3339),
		Raison:        raison,
	}
	a.persisterEvenement(ev)
	a.journal = append(a.journal, ev)
	if len(a.journal) > TailleJournalMax {
		a.journal = append([]Evenement(nil), a.journal[len(a.journal)-TailleJournalMax:]...)
	}
}

// Evenements : copie du journal courant (ordre chronologique).
func (a *Annuaire) Evenements() []Evenement {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return append([]Evenement(nil), a.journal...)
}

// evaluePresence : transitions déterministes (v0.7 §5) : TTL connected ->
// stale ; défis légers en stale (émission, expiration, relance) ; stale ->
// unreachable après épuisement des tentatives ; arrêt des défis après 24 h
// en unreachable (§3.5). Évaluation paresseuse à la lecture, atomique sous
// le verrou du registre (§5, correction n°9) : aucun état intermédiaire ni
// événement dupliqué. Appelée sous a.mu.Lock.
func (a *Annuaire) evaluePresence(now time.Time) {
	// Passe 1 : transitions horaires (TTL, arret des defis en unreachable).
	for _, p := range a.part {
		switch p.railStatus {
		case "connected":
			if now.Sub(p.lastSeenAt) > TTLDefaut*time.Second {
				p.railStatus = "stale"
				p.statusSince = p.lastSeenAt.Add(TTLDefaut * time.Second)
				p.statusSource = "ttl"
				p.statusReason = "TTL_EXPIRE"
				p.tentativesDefi = 0
				p.prochainDefi = now // defi immediat a l'entree en stale
				p.arretDefis = false
				a.journaliser("presence.stale", p, "coordinatrice", "TTL_EXPIRE", now)
				a.persister(p)
			}
		case "unreachable":
			if !p.arretDefis && now.Sub(p.injoignableDepuis) > ArretDefisDefaut {
				p.arretDefis = true
				a.journaliser("challenge.stopped", p, "coordinatrice", "ARRET_24H", now)
			}
		}
	}
	// Passe 2 : cycle de vie des defis en stale (emission, expiration,
	// relance, puis unreachable) -- apres la passe TTL pour qu'un passage
	// connected -> stale emette son defi des la meme evaluation.
	for _, p := range a.part {
		if p.railStatus != "stale" {
			continue
		}
		if p.defi != nil && now.After(p.defi.expire) {
			a.journaliser("challenge.result", p, "participant", "EXPIRE", now)
			p.defi = nil
			p.tentativesDefi++
			p.prochainDefi = now.Add(DelaiRelanceDefi) // au plus une relance (§8)
		}
		if p.defi == nil && !p.arretDefis && p.tentativesDefi < TentativesDefiMax && !now.Before(p.prochainDefi) {
			a.compteurDefis++
			id := fmt.Sprintf("ch-%08d", a.compteurDefis)
			p.defi = &defiEnVol{id: id, emis: now, expire: now.Add(DelaiReponseDefi)}
			a.sortants = append(a.sortants, DefiSortant{
				ChallengeID:   id,
				ParticipantID: p.id,
				CoordAddress:  p.coordAddress,
				Emis:          now.UTC().Format(time.RFC3339),
				Expire:        now.Add(DelaiReponseDefi).UTC().Format(time.RFC3339),
			})
			a.journaliser("challenge.issued", p, "coordinatrice", "", now)
			continue
		}
		if p.defi == nil && p.tentativesDefi >= TentativesDefiMax {
			p.railStatus = "unreachable"
			p.statusSince = now
			p.statusSource = "challenge"
			p.statusReason = "CHALLENGE_EXPIRE"
			p.injoignableDepuis = now
			a.journaliser("presence.unreachable", p, "coordinatrice", "CHALLENGE_EXPIRE", now)
			a.persister(p)
		}
	}
}

// DefisEnAttente : évalue la présence puis draine les défis émis. Point
// d'appel du coordinateur (runtime) ; aucun appel réseau ici.
func (a *Annuaire) DefisEnAttente() []DefiSortant {
	now := a.maintenant()
	a.mu.Lock()
	a.evaluePresence(now)
	sortants := a.sortants
	a.sortants = nil
	a.mu.Unlock()
	if sortants == nil {
		return []DefiSortant{}
	}
	return sortants
}

// quotaMinute : compteur glissant par adresse authentifiée (v0.7 §7).
// Appelé sous verrou. Aucun effet d'état en cas de refus.
func (a *Annuaire) quotaMinute(operation, adresse string, now time.Time, limite int) *ErreurAnnuaire {
	cle := operation + "|" + adresse
	c := a.compteurs[cle]
	if c == nil || now.Sub(c.debut) >= time.Minute {
		c = &compteurQuota{debut: now}
		a.compteurs[cle] = c
	}
	if c.nb >= limite {
		return &ErreurAnnuaire{Code: CodeRateLimited, Motif: "quota depasse, reessayer plus tard"}
	}
	c.nb++
	return nil
}

// quotaHeartbeat : heartbeat accepté seulement si le dernier heartbeat
// accepté date d'au moins un quart d'intervalle (7,5 s par défaut), puis
// dans la limite de 10 par minute et par adresse (v0.7 §7). Appelé sous
// verrou après vérification d'autorisation (§4) : RATE_LIMITED n'a aucun
// effet d'état, last_seen_at n'est pas rafraîchi.
func (a *Annuaire) quotaHeartbeat(adresse string, now time.Time) *ErreurAnnuaire {
	if QuartIntervalle {
		if d, ok := a.dernierHeartbeat[adresse]; ok && now.Sub(d) < (IntervalleDefaut/4)*time.Second {
			return &ErreurAnnuaire{Code: CodeRateLimited, Motif: "interval minimum entre heartbeats"}
		}
	}
	return a.quotaMinute(OperationHeartbeat, adresse, now, QuotaHeartbeatMin)
}

// quotaHello : 60 hello par minute et par adresse authentifiée (v0.7 §7).
func (a *Annuaire) quotaHello(adresse string, now time.Time) *ErreurAnnuaire {
	return a.quotaMinute(OperationHello, adresse, now, QuotaHelloMin)
}

// reponseDefi : réponse du participant à son défi (v0.7 §4.3, §2 : réponse
// au défi). L'identité authentifiée fait foi : la réponse ne porte que sur
// le défi en vol du demandeur. Un défi inconnu, déjà expiré ou supersedé
// est refusé sans effet d'état (CHALLENGE_EXPIRED, §7). Un défi réussi
// rétablit connected directement depuis stale ou unreachable, avec
// presence.restored (§5, correction n°1 : retour direct, sans quarantaine).
func (a *Annuaire) reponseDefi(requester string, req Requete) (Reponse, *ErreurAnnuaire) {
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
	if p.defi == nil || req.ChallengeID != p.defi.id {
		return Reponse{}, &ErreurAnnuaire{Code: CodeChallengeExpired, Motif: "defi inconnu, expire ou supersede"}
	}
	a.journaliser("challenge.result", p, requester, "SUCCES", now)
	p.defi = nil
	if req.UpstreamStatus != "" {
		p.upstreamStatus = req.UpstreamStatus // observation explicite (§5)
	}
	ancien := p.railStatus
	p.railStatus = "connected"
	p.lastSeenAt = now
	p.statusSince = now
	p.statusSource = "challenge"
	p.statusReason = "CHALLENGE_OK"
	a.persister(p)
	if ancien == "stale" || ancien == "unreachable" {
		a.journaliser("presence.restored", p, requester, "CHALLENGE_OK", now)
	}
	v := vue(p, nil)
	v.AccessForRequester = &AccesVue{CanAddress: true, AllowedActions: []string{"send"}}
	rep := Reponse{
		Extension:    Extension,
		Operation:    "presence.result",
		RequestID:    req.RequestID,
		Code:         CodeOK,
		GeneratedAt:  now.UTC().Format(time.RFC3339),
		Participants: []ParticipantVue{v},
		Page:         PageVue{PageSize: 1, NextCursor: nil, Complete: true},
	}
	rep.PresencePolicy.IntervalSeconds = IntervalleDefaut
	rep.PresencePolicy.TTLSeconds = TTLDefaut
	return rep, nil
}
{Ϳ