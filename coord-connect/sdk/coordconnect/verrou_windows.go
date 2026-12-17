// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

//go:build windows

package coordconnect

import "fmt"

// verrou inter-processus non supporté sur Windows (flock est POSIX).
// Fail-closed : l'acquisition est refusée explicitement.
type verrou struct{}

func acquerirVerrou(journalChemin, depart, host string) (*verrou, error) {
	return nil, fmt.Errorf("%w : verrou inter-processus non supporté sur Windows", ErrConfig)
}

func (v *verrou) liberer() error { return nil }
