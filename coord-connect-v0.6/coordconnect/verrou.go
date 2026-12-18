// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

//go:build !windows

package coordconnect

import (
	"errors"
	"fmt"

	coordcommun "github.com/dbouzon/coord-public/coord-commun-v0.3/coordcommun"
)

// verrou : verrou d'instance inter-processus, DÉLÉGATION au verrou commun
// coordcommun (adoption M-COORD-COMMUN-01 J4/T5, arbitrage A2 : noyau
// flock EX|NB prouvé identique, MATRICE-FRONTIERES v0.2 §4). Comportement
// conservé : <journal>.lock en 0600, titulaire « depart\nhost » inscrit si
// le fichier est vide, tenu pendant toute la vie de la session,
// libération idempotente.
type verrou struct {
	v *coordcommun.Verrou
}

// acquerirVerrou : LOCK_EX|LOCK_NB ; déjà tenu -> ErrVerrouOccupe.
// Les erreurs du module commun sont traduites vers les sentinelles
// locales (compatibilité batterie et journaux existants).
func acquerirVerrou(journalChemin, depart, host string) (*verrou, error) {
	v, err := coordcommun.AcquerirVerrou(journalChemin, depart+"\n"+host)
	if err != nil {
		if errors.Is(err, coordcommun.ErrVerrouOccupe) {
			return nil, fmt.Errorf("%w : (depart=%s, host=%s)", ErrVerrouOccupe, depart, host)
		}
		return nil, fmt.Errorf("%w : verrou %s.lock : %v", ErrConfig, journalChemin, err)
	}
	return &verrou{v: v}, nil
}

// liberer : idempotent (délégation).
func (v *verrou) liberer() error {
	if v == nil || v.v == nil {
		return nil
	}
	return v.v.Liberer()
}
