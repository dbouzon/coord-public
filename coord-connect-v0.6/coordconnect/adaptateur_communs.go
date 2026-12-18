// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Adaptateur local au contrat commun coordcommun.Reprise (adoption
// M-COORD-COMMUN-01 J4/T5, arbitrages A2/B2). La session Connect EXPOSE
// le contrat de reprise commun SANS changer son stockage : le journal
// d'appels JSONL reste le stockage propre au module (B2, aucune
// migration automatique des journaux existants, R7 : retours arrière
// possibles). Mapping documenté (MATRICE-FRONTIERES v0.3 §5) :
//
//	clé       = RequestID (l'identité de session est implicite : un
//	           journal par session, verrou inter-processus T3)
//	empreinte = coordcommun.Empreinte256(charge) — un conflit
//	           d'empreinte sur la même clé est refusé (contrat T3)
//	échéance  = DeadlineAt (RFC3339)
//
// Les cinq états RESERVE/EMIS/RESOLU/ECHEC/INCERTAIN sont identiques au
// contrat commun (alignement T3, aucune traduction d'état).
package coordconnect

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	coordcommun "github.com/dbouzon/coord-public/coord-commun-v0.3/coordcommun"
)

// L'adaptateur satisfait le contrat commun (assertion à la compilation).
var _ coordcommun.Reprise = (*adaptateurReprise)(nil)

// adaptateurReprise : expose coordcommun.Reprise sur le journal d'appels.
// Chaque opération est sérialisée : au plus une première émission par clé
// (garantie du contrat, jamais deux MarquerEmis concurrents admis).
type adaptateurReprise struct {
	journal *journalAppels
	mu      sync.Mutex
}

// AdaptateurReprise : adaptateur du contrat commun pour une session
// ouverte. L'adaptateur ne modifie pas le comportement de la Session
// (aucun changement de chemin d'exécution applicatif).
func AdaptateurReprise(s *Session) coordcommun.Reprise {
	return &adaptateurReprise{journal: s.journal}
}

// convertir : entreeAppel (stockage Connect) -> EntreeReprise (contrat).
func convertir(e *entreeAppel) *coordcommun.EntreeReprise {
	return &coordcommun.EntreeReprise{
		SchemaVersion: e.SchemaVersion,
		Cle:           e.RequestID,
		Empreinte:     coordcommun.Empreinte256(e.Charge),
		Etat:          e.Etat,
		Tentatives:    e.Tentatives,
		CreeLe:        e.CreatedAt,
		Charge:        e.Charge,
		Echeance:      e.DeadlineAt,
		Detail:        e.Detail,
	}
}

// Reserver : réservation durable de la clé (fsync AVANT émission).
// Conflit d'empreinte refusé ; même empreinte = idempotent (l'entrée
// existante est rendue, aucune nouvelle écriture).
func (a *adaptateurReprise) Reserver(cle, empreinte string, charge []byte, echeance string) (*coordcommun.EntreeReprise, error) {
	if strings.TrimSpace(cle) == "" {
		return nil, coordcommun.ErrIdentifiantVide
	}
	if strings.TrimSpace(empreinte) == "" {
		return nil, coordcommun.ErrEmpreinteVide
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if existante := a.journal.lire(cle); existante != nil {
		if coordcommun.Empreinte256(existante.Charge) != empreinte {
			return nil, fmt.Errorf("%w : clé %s déjà réservée avec une autre empreinte", coordcommun.ErrConflitIdentifiant, cle)
		}
		return convertir(existante), nil
	}
	if err := a.journal.reserver(cle, "", json.RawMessage(charge), echeance); err != nil {
		return nil, err
	}
	return convertir(a.journal.lire(cle)), nil
}

// MarquerEmis : passage unique RESERVE -> EMIS (armement de la première
// émission). Refus sur entrée EMIS (ErrTransitionInvalide) ou terminale
// (ErrEntreeTerminale) ; inconnue (ErrEntreeInconnue).
func (a *adaptateurReprise) MarquerEmis(cle string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	e := a.journal.lire(cle)
	if e == nil {
		return coordcommun.ErrEntreeInconnue
	}
	if e.terminal() {
		return coordcommun.ErrEntreeTerminale
	}
	if e.Etat != etatReserve {
		return fmt.Errorf("%w : %s -> EMIS", coordcommun.ErrTransitionInvalide, e.Etat)
	}
	e.Etat = etatEmis
	return a.journal.transition(e)
}

// Terminer : passage vers un état terminal (RESOLU/ECHEC/INCERTAIN),
// refus sur état non terminal ou entrée déjà terminale.
func (a *adaptateurReprise) Terminer(cle, etat, detail string) error {
	if !coordcommun.EtatTerminal(etat) {
		return fmt.Errorf("%w : %s n'est pas un état terminal", coordcommun.ErrTransitionInvalide, etat)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	e := a.journal.lire(cle)
	if e == nil {
		return coordcommun.ErrEntreeInconnue
	}
	if e.terminal() {
		return coordcommun.ErrEntreeTerminale
	}
	e.Etat = etat
	e.Detail = detail
	return a.journal.transition(e)
}

// Consulter : copie de l'entrée d'une clé (ErrEntreeInconnue si absente).
func (a *adaptateurReprise) Consulter(cle string) (*coordcommun.EntreeReprise, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	e := a.journal.lire(cle)
	if e == nil {
		return nil, coordcommun.ErrEntreeInconnue
	}
	return convertir(e), nil
}

// EnAttente : entrées non terminales, triées par création.
func (a *adaptateurReprise) EnAttente() []coordcommun.EntreeReprise {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := []coordcommun.EntreeReprise{}
	for _, e := range a.journal.toutes() {
		if !e.terminal() {
			out = append(out, *convertir(e))
		}
	}
	return out
}

// Fermer : clôture du journal du module.
func (a *adaptateurReprise) Fermer() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.journal.fermer()
}
