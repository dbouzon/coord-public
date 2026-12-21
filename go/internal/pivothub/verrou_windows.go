// Copyright © 2026 Denis Bouzon — ORCID https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

//go:build windows

package pivothub

import (
	"fmt"
	"time"
)

// Verrou fichier non supporté sur Windows (flock est POSIX).
// Fail-closed : l'acquisition retourne toujours false.
type Verrou struct{}

func OuvrirVerrou(chemin string) (*Verrou, error) {
	return nil, fmt.Errorf("verrou inter-processus non supporté sur Windows (fail-closed)")
}

func (v *Verrou) Acquerir(delai time.Duration) bool { return false }

func (v *Verrou) Liberer() {}

func (v *Verrou) Fermer() {}
