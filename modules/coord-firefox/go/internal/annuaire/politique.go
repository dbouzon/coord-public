// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Politique d'accès du contrat commun (SPEC-COORD-ANNUAIRE-01 §4, §10) :
// droits administrés par Manager, refus par défaut. Le demandeur est dérivé
// de la connexion authentifiée, jamais déclaré par le client. Aucun secret
// n'est stocké ni journalisé ici.

package annuaire

import "sync"

// Profils et usages du contrat commun (§6).
const (
	ProfilLang = "lang"
	ProfilRail = "rail"

	UsageShared = "shared"
	UsageDedie  = "dedicated"
)

var profilsConnus = map[string]bool{ProfilLang: true, ProfilRail: true}
var usagesConnus = map[string]bool{UsageShared: true, UsageDedie: true}

// Droits : droits d'un principal. Refus par défaut : tout champ falsy
// signifie refus. Connexion[cible][profil] = droit de joindre la cible avec
// le profil ; le droit de créer un listener dédié (CreationDedie) est distinct
// du droit de partager (Partage).
type Droits struct {
	Lecture       bool
	Connexion     map[string]map[string]bool
	Partage       bool
	CreationDedie bool
}

// Politique : table des droits par principal, administrée par Manager.
type Politique struct {
	mu     sync.RWMutex
	droits map[string]*Droits
}

// NouvellePolitique : politique vide, donc tout refus par défaut.
func NouvellePolitique() *Politique {
	return &Politique{droits: map[string]*Droits{}}
}

// Definir : fixe les droits d'un principal (action opérateur Manager).
func (p *Politique) Definir(principal string, d *Droits) {
	p.mu.Lock()
	defer p.mu.Unlock()
	copie := &Droits{Lecture: d.Lecture, Partage: d.Partage, CreationDedie: d.CreationDedie}
	if d.Connexion != nil {
		copie.Connexion = make(map[string]map[string]bool, len(d.Connexion))
		for cible, profils := range d.Connexion {
			cp := make(map[string]bool, len(profils))
			for pr, ok := range profils {
				cp[pr] = ok
			}
			copie.Connexion[cible] = cp
		}
	}
	p.droits[principal] = copie
}

// Revoquer : supprime tous les droits d'un principal (révocation opérateur).
func (p *Politique) Revoquer(principal string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.droits, principal)
}

// droitsDe : copie des droits du principal ; refus par défaut si absent.
func (p *Politique) droitsDe(principal string) *Droits {
	p.mu.RLock()
	defer p.mu.RUnlock()
	d, ok := p.droits[principal]
	if !ok || d == nil {
		return &Droits{}
	}
	copie := &Droits{Lecture: d.Lecture, Partage: d.Partage, CreationDedie: d.CreationDedie}
	if d.Connexion != nil {
		copie.Connexion = make(map[string]map[string]bool, len(d.Connexion))
		for cible, profils := range d.Connexion {
			cp := make(map[string]bool, len(profils))
			for pr, ok := range profils {
				cp[pr] = ok
			}
			copie.Connexion[cible] = cp
		}
	}
	return copie
}

// PeutLire : droit de lecture du registre (hello/resolve).
func (p *Politique) PeutLire(principal string) bool {
	return p.droitsDe(principal).Lecture
}

// PeutConnecter : droit de joindre la cible avec le profil. La visibilité
// dans le registre ne confère pas ce droit (§6).
func (p *Politique) PeutConnecter(principal, cible, profil string) bool {
	d := p.droitsDe(principal)
	if d.Connexion == nil {
		return false
	}
	return d.Connexion[cible][profil]
}

// PeutUtiliser : droit pour le mode d'usage demandé. dedicated exige le
// droit supplémentaire CreationDedie ; shared exige Partage.
func (p *Politique) PeutUtiliser(principal, usage string) bool {
	d := p.droitsDe(principal)
	switch usage {
	case UsageShared:
		return d.Partage
	case UsageDedie:
		return d.CreationDedie
	}
	return false
}
