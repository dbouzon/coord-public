// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

//go:build !windows

package coordconnect

import (
	"fmt"
	"os"
	"syscall"
)

// verrou : verrou d'instance inter-processus via flock sur
// <journal>.lock (reprise du comportement SDK v0.5, §5.3). FS locaux
// POSIX uniquement ; tenu pendant toute la vie de la session.
type verrou struct {
	f *os.File
}

// acquerirVerrou : LOCK_EX|LOCK_NB ; déjà tenu -> ErrVerrouOccupe.
func acquerirVerrou(journalChemin, depart, host string) (*verrou, error) {
	chemin := journalChemin + ".lock"
	f, err := os.OpenFile(chemin, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("%w : verrou %s : %v", ErrConfig, chemin, err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("%w : (depart=%s, host=%s) : %v", ErrVerrouOccupe, depart, host, err)
	}
	info, _ := os.ReadFile(chemin)
	if len(info) == 0 {
		f.WriteString(depart + "\n" + host + "\n")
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
