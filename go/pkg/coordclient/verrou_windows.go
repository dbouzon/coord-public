// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

//go:build windows

package coordclient

import "fmt"

// verrou inter-processus non supporté sur Windows (flock est POSIX).
// Fail-closed : l'acquisition est refusée explicitement.
type verrou struct{}

func acquerirVerrou(journalChemin, adresse, busURL string) (*verrou, error) {
	return nil, fmt.Errorf("%w : verrou inter-processus non supporté sur Windows", ErrConfig)
}

func (v *verrou) liberer() error { return nil }
