// Copyright © 2026 Denis Bouzon — ORCID https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

//go:build !windows

package pivothub

import (
	"os"
	"syscall"
	"time"
)

// Verrou : verrou fichier exclusif MULTI-PROCESSUS (flock) qui protege le
// registre et la voute (lot P1b). Fail-closed : un verrou non obtenu dans le
// delai est refuse (E_EN_COURS), jamais une attente infinie, jamais un appel
// hors verrou.
type Verrou struct {
	f *os.File
}

func OuvrirVerrou(chemin string) (*Verrou, error) {
	f, err := os.OpenFile(chemin, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	return &Verrou{f: f}, nil
}

// Acquerir : LOCK_EX avec reessais jusqu'au delai. Faux = verrou occupe.
func (v *Verrou) Acquerir(delai time.Duration) bool {
	deadline := time.Now().Add(delai)
	for {
		if err := syscall.Flock(int(v.f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err == nil {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (v *Verrou) Liberer() {
	_ = syscall.Flock(int(v.f.Fd()), syscall.LOCK_UN)
}

func (v *Verrou) Fermer() {
	v.Liberer()
	_ = v.f.Close()
}
