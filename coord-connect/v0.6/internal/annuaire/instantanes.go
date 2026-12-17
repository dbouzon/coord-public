// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Instantanés hello (SPEC Coord Lang v0.7 §4.6, correction n°5, incrément 5) :
// la première page fixe un snapshot_id et fige la liste ordonnée des
// participant_id visibles avec leurs données de profil ; les pages suivantes
// servent le même instantané jusqu'à expiration. Les états de présence
// sont, par exception, lus à l'heure de service de chaque page ; la
// révocation est prioritaire sur la stabilité du snapshot.

package annuaire

import (
	"fmt"
	"time"
)

const (
	DureeInstantaneDefaut = 5 * time.Minute // expiration des snapshots et curseurs (§7)
	InstantanesMax        = 64              // bornage mémoire des instantanés
)

// instantane : photographie figée servant toutes les pages d'un même
// snapshot_id (§4.6, correction n°5).
type instantane struct {
	id        string
	requester string
	cree      time.Time
	expire    time.Time
	ids       []string                  // ordre figé des participants visibles
	fiches    map[string]ParticipantVue // profils figés (sans présence)
}

// curseurInfo : curseur opaque lié à l'émetteur authentifié, à l'instantané
// et à sa durée de vie (§7) ; non mélangeable entre snapshots.
type curseurInfo struct {
	instantane string
	offset     int
	requester  string
	expire     time.Time
}

// creerInstantane : fige la photographie filtrée. Appelé sous verrou.
func (a *Annuaire) creerInstantane(requester string, f *Filtres, now time.Time) *instantane {
	a.nettoyerInstantanes(now)
	a.compteurInstantanes++
	inst := &instantane{
		id:        fmt.Sprintf("snap-%08d", a.compteurInstantanes),
		requester: requester,
		cree:      now,
		expire:    now.Add(DureeInstantaneDefaut),
		fiches:    map[string]ParticipantVue{},
	}
	for _, addr := range a.ordre {
		p := a.part[addr]
		if p.railStatus == "revoked" {
			continue // jamais listable (§8)
		}
		if !passeFiltres(p, f) {
			continue
		}
		inst.ids = append(inst.ids, p.id)
		v := vue(p, nil) // profil complet figé
		v.Presence = PresenceVue{}
		v.AccessForRequester = nil
		inst.fiches[p.id] = v
	}
	a.instantanes[inst.id] = inst
	if len(a.instantanes) > InstantanesMax {
		var plusAncien string
		for id, in := range a.instantanes {
			if plusAncien == "" || in.cree.Before(a.instantanes[plusAncien].cree) {
				plusAncien = id
			}
		}
		delete(a.instantanes, plusAncien)
		for t, c := range a.curseurs {
			if c.instantane == plusAncien {
				delete(a.curseurs, t)
			}
		}
	}
	return inst
}

// nouveauCurseur : curseur opaque propre à l'émetteur et à l'instantané.
func (a *Annuaire) nouveauCurseur(inst *instantane, offset int, now time.Time) string {
	a.compteurCurseurs++
	token := fmt.Sprintf("cur-%08d", a.compteurCurseurs)
	a.curseurs[token] = &curseurInfo{
		instantane: inst.id,
		offset:     offset,
		requester:  inst.requester,
		expire:     inst.expire,
	}
	return token
}

// nettoyerInstantanes : purge des instantanés et curseurs expirés.
func (a *Annuaire) nettoyerInstantanes(now time.Time) {
	for id, in := range a.instantanes {
		if !now.Before(in.expire) {
			delete(a.instantanes, id)
		}
	}
	for t, c := range a.curseurs {
		if !now.Before(c.expire) {
			delete(a.curseurs, t)
		}
	}
}

// rendre : page servie depuis l'instantané. Profil figé à la création,
// présence lue à l'heure de service de la page (exception explicite,
// correction n°5 : la fraîcheur ne ment pas).
func (inst *instantane) rendre(id string, p *participant, inc *Inclusions) ParticipantVue {
	v := inst.fiches[id]
	if inc != nil && !inc.Versions {
		v.Software, v.Compatibility, v.Upstream = nil, nil, nil
	}
	if inc != nil && !inc.Capabilities {
		v.Capabilities = nil
	}
	depuis := p.statusSince.UTC().Format(time.RFC3339)
	vu := p.lastSeenAt.UTC().Format(time.RFC3339)
	var dernier *string
	if !p.lastSeenAt.IsZero() {
		dernier = &vu
	}
	v.Presence = PresenceVue{
		RailStatus:         p.railStatus,
		UpstreamStatus:     p.upstreamStatus,
		LastSeenAt:         dernier,
		StatusSince:        &depuis,
		PresenceTTLSeconds: TTLDefaut,
		StatusSource:       p.statusSource,
		StatusReason:       p.statusReason,
	}
	if inc == nil || inc.AccessForRequester {
		v.AccessForRequester = &AccesVue{CanAddress: true, AllowedActions: []string{"send"}}
	}
	return v
}
{Ϳ