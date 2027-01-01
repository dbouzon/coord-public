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

// Membre : une adresse d'un process. La file de livraison n'est plus
// volatile : elle vit dans la boite durable du registre (livraisons),
// persistante jusqu'a ACK et relisable apres crash (décision pilote #288).
type Membre struct {
	Adresse string
	Statut  string // ACTIF ou ABSENTE
	Silence int    // tours consecutifs sans signalement
}

func nouveauMembre(adresse string) *Membre {
	return &Membre{Adresse: adresse, Statut: MembreActif}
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

// La livraison, la lecture de boite et l'acquittement sont desormais assurees
// par le registre SQLite (Registre.Livrer / ProchaineLivraison / Acquitter) :
// lecture repetable jusqu'a ACK, ACK idempotent, persistance au redemarrage
// (décision pilote #288). Process ne garde que la presence des membres.
