// Copyright © 2026 Denis Bouzon — ORCID https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package pivothub

import (
	"encoding/json"
	"fmt"
	"os"
)

// Voute : voûte monetaire DURABLE du pivot (lot P1b). Reservations en
// centimes d'euro entiers AVANT tout envoi ; une reservation n'est JAMAIS
// liberee automatiquement : seule la matrice de resolution du hub tranche
// (liberation si l'absence d'emission est PROUVEE, rapprochement sinon,
// l'incertitude est payee). Fail-closed : voute illisible = aucun appel.
type Voute struct {
	chemin                   string
	plafondCentimes          int64
	rapprochementMaxSecondes int64
	donnees                  etatVoute
}

type etatVoute struct {
	PlafondCentimes int64            `json:"plafond_centimes"`
	Reserves        map[string]int64 `json:"reserves"`       // echangeID -> reserve
	Regles          map[string]int64 `json:"regles"`         // echangeID -> reglement reel
	ReserveLe       map[string]int64 `json:"reserve_le"`     // echangeID -> heure reservation
	Rapprochements  map[string]int64 `json:"rapprochements"` // echangeID -> heure passage en rapprochement
}

func nouvelleVoute(chemin string, plafond, rapprochementMaxSecondes int64) *Voute {
	return &Voute{
		chemin:                   chemin,
		plafondCentimes:          plafond,
		rapprochementMaxSecondes: rapprochementMaxSecondes,
		donnees: etatVoute{
			PlafondCentimes: plafond,
			Reserves:        map[string]int64{},
			Regles:          map[string]int64{},
			ReserveLe:       map[string]int64{},
			Rapprochements:  map[string]int64{},
		},
	}
}

func (v *Voute) recharger() error {
	v.donnees = etatVoute{
		Reserves:       map[string]int64{},
		Regles:         map[string]int64{},
		ReserveLe:      map[string]int64{},
		Rapprochements: map[string]int64{},
	}
	corps, err := os.ReadFile(v.chemin)
	if err != nil {
		if os.IsNotExist(err) {
			v.donnees.PlafondCentimes = v.plafondCentimes
			return nil
		}
		return fmt.Errorf("voute illisible: %w", err)
	}
	if len(corps) == 0 {
		v.donnees.PlafondCentimes = v.plafondCentimes
		return nil
	}
	if err := json.Unmarshal(corps, &v.donnees); err != nil {
		return fmt.Errorf("voute corrompue: %w", err)
	}
	if v.donnees.Reserves == nil || v.donnees.Regles == nil {
		return fmt.Errorf("voute corrompue: ecritures absentes")
	}
	// Le plafond LIANT est celui de la configuration (decision du pilote) ;
	// la valeur du fichier n'est qu'une trace d'audit, jamais une source.
	v.donnees.PlafondCentimes = v.plafondCentimes
	return nil
}

func (v *Voute) persister() error {
	return sauverAtomique(v.donnees, v.chemin)
}

// encours : somme des centimes reserves non regles. Un echange passe en
// rapprochement reste COMPTÉ EN ENCOURS (l'incertitude est payee).
func (v *Voute) encours() int64 {
	total := int64(0)
	for _, reserve := range v.donnees.Reserves {
		total += reserve
	}
	return total
}

// reserver : reservation DURABLE avant tout envoi. Fail-closed : le plafond
// lie la voûte, aucune depense ne peut le depasser, meme par accumulation.
func (v *Voute) reserver(echangeID string, centimes, maintenant int64) error {
	if _, ok := v.donnees.Reserves[echangeID]; ok {
		// Re-reservation du meme echange (nouvelle tentative apres liberation
		// ou annulation) : l'ancienne ligne a deja ete liberee/reglee.
		delete(v.donnees.Reserves, echangeID)
		delete(v.donnees.Regles, echangeID)
		delete(v.donnees.ReserveLe, echangeID)
		delete(v.donnees.Rapprochements, echangeID)
	}
	if v.encours()+centimes > v.plafondCentimes {
		return fmt.Errorf("plafond de la voute depasse")
	}
	v.donnees.Reserves[echangeID] = centimes
	v.donnees.ReserveLe[echangeID] = maintenant
	return v.persister()
}

// regler : reglement reel durable et FINAL : la reservation quitte
// l'encours (le cout reel est prouve par l'usage declare), le montant regle
// reste en audit dans Regles. Idempotent : re-regler un echange deja regle
// est sans effet.
func (v *Voute) regler(echangeID string, reel int64) error {
	if reel < 0 {
		reel = 0
	}
	if _, ok := v.donnees.Reserves[echangeID]; !ok {
		return nil // deja regle ou jamais reserve
	}
	v.donnees.Regles[echangeID] = reel
	delete(v.donnees.Reserves, echangeID)
	delete(v.donnees.ReserveLe, echangeID)
	delete(v.donnees.Rapprochements, echangeID)
	return v.persister()
}

// liberer : suppression durable d'une reservation, UNIQUEMENT sur decision de
// la matrice de resolution (absence d'emission prouvee). Tracee au journal.
func (v *Voute) liberer(echangeID string) error {
	delete(v.donnees.Reserves, echangeID)
	delete(v.donnees.ReserveLe, echangeID)
	delete(v.donnees.Rapprochements, echangeID)
	return v.persister()
}

// passageRapprochement : marque un echange non regle comme conserve en
// rapprochement (apres rapprochement_max_heures d'incertitude). La somme
// RESTE COMPTÉE EN ENCOURS (jamais liberee).
func (v *Voute) passageRapprochement(echangeID string, maintenant int64) error {
	if _, ok := v.donnees.Reserves[echangeID]; !ok {
		return nil
	}
	if _, regle := v.donnees.Regles[echangeID]; !regle {
		v.donnees.Rapprochements[echangeID] = maintenant
	}
	return v.persister()
}

// reprise : balayage au demarrage (et a chaque ouverture) : toute reservation
// non reglee plus ancienne que rapprochement_max_heures passe en
// rapprochement. Retour : nombre de passages effectues.
func (v *Voute) reprise(maintenant int64) (int, error) {
	passes := 0
	for id := range v.donnees.Reserves {
		reserveLe := v.donnees.ReserveLe[id]
		if _, regle := v.donnees.Regles[id]; regle {
			continue
		}
		if _, deja := v.donnees.Rapprochements[id]; deja {
			continue
		}
		if maintenant-reserveLe >= v.rapprochementMaxSecondes {
			v.donnees.Rapprochements[id] = maintenant
			passes++
		}
	}
	if passes > 0 {
		return passes, v.persister()
	}
	return 0, nil
}

// stats : expose l'encours et le plafond pour l'audit et les tests.
func (v *Voute) stats() (encours, plafond int64, rapprochements int) {
	return v.encours(), v.plafondCentimes, len(v.donnees.Rapprochements)
}
