// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordlang

// Tour de controle : annuaire, livraison, compteurs (spec §2, §7).
// Seule la tour incremente le tour d'un process ; EN_RETARD est un statut
// de livraison immediat, sans modification ni relance (r2/r4).

// Statuts de livraison (§7).
const (
	StatutNormal   = "NORMAL"
	StatutEnRetard = "EN_RETARD"
)

// StatutMembre : presence (§7).
const (
	MembreActif  = "ACTIF"
	MembreAbsent = "ABSENTE"
)

// Livre : une copie livree a une adresse, avec son statut.
type Livre struct {
	Paquet Paquet `json:"paquet"`
	Statut string `json:"statut"`
}

// Membre : une adresse d'un process.
type Membre struct {
	Adresse  string
	Statut   string // ACTIF ou ABSENTE
	Silence  int    // tours consecutifs sans signalement
	aTraiter []Livre
	enAck    map[string]Livre // livrés, acquittement attendu
	ackFait  map[string]bool
}

func nouveauMembre(adresse string) *Membre {
	return &Membre{Adresse: adresse, Statut: MembreActif, enAck: map[string]Livre{}, ackFait: map[string]bool{}}
}

// Process : un atelier et ses membres.
type Process struct {
	Nom      string
	Tour     int64
	Membres  map[string]*Membre
	actifite map[string]bool // activite constatee au tour courant
}

func nouveauProcess(nom string) *Process {
	return &Process{Nom: nom, Membres: map[string]*Membre{}, actifite: map[string]bool{}}
}

// Inscrire ajoute une adresse au process.
func (pr *Process) Inscrire(adresse string) {
	if _, ok := pr.Membres[adresse]; !ok {
		pr.Membres[adresse] = nouveauMembre(adresse)
	}
}

// toucher marque l'activite d'une adresse pour le tour courant.
func (pr *Process) toucher(adresse string) {
	pr.actifite[adresse] = true
}

// IncrementerTour : seul acte de progression, reserve a la tour (§7).
// Une adresse muette sans signalement pendant seuil tours devient ABSENTE ;
// un ECHEC_TECHNIQUE ne compte pas comme silence ; seul le pilote reactive.
func (pr *Process) IncrementerTour(seuil int) {
	pr.Tour++
	for a, m := range pr.Membres {
		if pr.actifite[a] {
			m.Silence = 0
		} else {
			m.Silence++
			if m.Silence >= seuil {
				m.Statut = MembreAbsent
			}
		}
	}
	pr.actifite = map[string]bool{}
}

// Reactiver : acte du pilote seul.
func (pr *Process) Reactiver(adresse string) {
	if m, ok := pr.Membres[adresse]; ok {
		m.Statut = MembreActif
		m.Silence = 0
	}
}

// livrer depose une copie dans la file d'une adresse.
func (pr *Process) livrer(adresse string, l Livre) {
	if m, ok := pr.Membres[adresse]; ok {
		m.aTraiter = append(m.aTraiter, l)
	}
}

// boite : le prochain paquet de l'adresse, ou rien (200/204).
func (pr *Process) boite(adresse string) (Livre, bool) {
	m, ok := pr.Membres[adresse]
	if !ok {
		return Livre{}, false
	}
	if len(m.aTraiter) == 0 {
		return Livre{}, false
	}
	l := m.aTraiter[0]
	m.aTraiter = m.aTraiter[1:]
	m.enAck[l.Paquet.ID] = l
	return l, true
}

// ack : accuse la reception d'un id par une adresse (§5, r3).
func (pr *Process) ack(adresse, id string) *Rejet {
	m, ok := pr.Membres[adresse]
	if !ok {
		return RejetAdresseInconnue()
	}
	if _, attendu := m.enAck[id]; attendu {
		delete(m.enAck, id)
		m.ackFait[id] = true
		return nil
	}
	if m.ackFait[id] {
		return RejetAckDejaFait()
	}
	return RejetAckIdInconnu()
}

// reproposer : les paquets non acquittes repassent en tete de file (§5).
func (pr *Process) reproposer() {
	for _, m := range pr.Membres {
		if len(m.enAck) == 0 {
			continue
		}
		var tete []Livre
		for _, l := range m.aTraiter {
			tete = append(tete, l)
		}
		m.aTraiter = nil
		for _, l := range m.enAck {
			m.aTraiter = append(m.aTraiter, l)
		}
		m.aTraiter = append(m.aTraiter, tete...)
		m.enAck = map[string]Livre{}
	}
}
{Ϳ