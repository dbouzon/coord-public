// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

//go:build !windows

package coordclient

import (
	"fmt"
	"os"
	"syscall"
)

// verrou : verrou d'instance inter-processus via flock sur
// <journal>.lock, nommé par (adresse, busURL) (§5.3). FS locaux POSIX
// uniquement ; tenu pendant toute la vie du client (libéré par Close
// ou par la sortie de Boucle).
type verrou struct {
	f *os.File
}

// acquerirVerrou : LOCK_EX|LOCK_NB ; déjà tenu -> ErrVerrouOccupe
// (démarrage refusé, aucun OnPaquet, recette 6).
func acquerirVerrou(journalChemin, adresse, busURL string) (*verrou, error) {
	chemin := journalChemin + ".lock"
	f, err := os.OpenFile(chemin, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("%w : verrou %s : %v", ErrConfig, chemin, err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("%w : (adresse=%s, bus=%s) : %v", ErrVerrouOccupe, adresse, busURL, err)
	}
	// Contenu informatif : (adresse, busURL) qui tient le verrou.
	info, _ := os.ReadFile(chemin)
	if len(info) == 0 {
		f.WriteString(adresse + "\n" + busURL + "\n")
		f.Sync()
	}
	return &verrou{f: f}, nil
}

// liberer : idempotent.
func (v *verrou) liberer() error {
	if v == nil || v.f == nil {
		return nil
	}
	syscall.Flock(int(v.f.Fd()), syscall.LOCK_UN)
	err := v.f.Close()
	v.f = nil
	return err
}
