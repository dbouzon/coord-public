// Copyright © 2026 Denis Bouzon — ORCID https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package pivothub

import (
	"encoding/json"
	"fmt"
	"os"

	"coordengine/internal/persist"
	"coordengine/internal/pivot"
)

// Etats durables d'un echange (spec v0.5 §5.2, lot P1b).
const (
	EtatReserve = "RESERVE" // reservation durable effectuee, rien n'a ete emis
	EtatEmis    = "EMIS"    // envoi HTTP PROUVE durablement AVANT l'appel reseau
	EtatRecu    = "RECU"    // reponse validee et persistee
	EtatCloture = "CLOTURE" // reglement durablement enregistre, echange termine
	EtatAnnule  = "ANNULE"  // tentative echouee AVANT toute emission : rejeu permis
)

// Enregistrement : fiche durable d'un echange. Jamais purgee : le registre
// entier fait office de tombstones (spec v0.5 §5.3).
type Enregistrement struct {
	EchangeID       string         `json:"echange_id"`
	Empreinte       string         `json:"empreinte"`
	Etat            string         `json:"etat"`
	ReserveCentimes int64          `json:"reserve_centimes"`
	ReserveLe       int64          `json:"reserve_le"`
	EmetLe          int64          `json:"emet_le,omitempty"`
	Reponse         *pivot.Reponse `json:"reponse,omitempty"`
	Resolution      string         `json:"resolution,omitempty"`
}

type etatRegistre struct {
	Echanges map[string]*Enregistrement `json:"echanges"`
}

// Registre : registre d'idempotence DURABLE. Toutes les operations ont lieu
// sous le verrou du hub, qui recharge l'etat depuis le disque au debut de
// chaque transaction. Fail-closed : un registre corrompu interdit tout appel.
type Registre struct {
	chemin  string
	donnees etatRegistre
}

func nouveauRegistre(chemin string) *Registre {
	return &Registre{chemin: chemin, donnees: etatRegistre{Echanges: map[string]*Enregistrement{}}}
}

// recharger : relit le fichier sous verrou. Toute incoherence = erreur (le
// hub refuse l'appel, il ne "repare" jamais).
func (r *Registre) recharger() error {
	r.donnees = etatRegistre{Echanges: map[string]*Enregistrement{}}
	corps, err := os.ReadFile(r.chemin)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("registre illisible: %w", err)
	}
	if len(corps) == 0 {
		return nil
	}
	if err := json.Unmarshal(corps, &r.donnees); err != nil {
		return fmt.Errorf("registre corrompu: %w", err)
	}
	if r.donnees.Echanges == nil {
		return fmt.Errorf("registre corrompu: echanges absents")
	}
	for id, e := range r.donnees.Echanges {
		if e == nil || e.EchangeID != id || e.Empreinte == "" {
			return fmt.Errorf("registre corrompu: fiche invalide %s", id)
		}
	}
	return nil
}

func (r *Registre) persister() error {
	return sauverAtomique(r.donnees, r.chemin)
}

func (r *Registre) fiche(echangeID string) *Enregistrement { return r.donnees.Echanges[echangeID] }

// ouvrirReserve : nouvelle tentative durable (ou rejeu d'une tentative
// annulee AVANT emission : rien n'a jamais ete envoye sous cet ID).
func (r *Registre) ouvrirReserve(echangeID, empreinte string, maintenant int64) {
	e := &Enregistrement{
		EchangeID:       echangeID,
		Empreinte:       empreinte,
		Etat:            EtatReserve,
		ReserveCentimes: 0,
		ReserveLe:       maintenant,
	}
	r.donnees.Echanges[echangeID] = e
}

// signaler : etat d'un echange persiste, pour l'audit et les tests.
func (r *Registre) signaler(echangeID string) (string, string, bool) {
	e, ok := r.donnees.Echanges[echangeID]
	if !ok {
		return "", "", false
	}
	return e.Etat, e.Resolution, true
}

// sauverAtomique : persist.SaveAtomic exige une valeur DECODEE (jcs), pas une
// structure Go ; passage par JSON neutre avant l ecriture atomique.
func sauverAtomique(v any, chemin string) error {
	corps, err := json.Marshal(v)
	if err != nil {
		return err
	}
	var neutre any
	if err := json.Unmarshal(corps, &neutre); err != nil {
		return err
	}
	return persist.SaveAtomic(neutre, chemin, "")
}
