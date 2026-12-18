// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

//go:build !windows

package claudecode

import (
	"os"

	coordcommun "github.com/dbouzon/coord-public/coord-commun-v0.3/coordcommun"
)

// verrouiller : DÉLÉGATION au noyau commun coordcommun.VerrouillerFichier
// (adoption M-COORD-COMMUN-01, qualification J5 : noyau flock EX|NB prouvé
// identique au contrat commun). Sémantique inchangée : un registre déjà
// tenu est REFUSÉ (fail closed), jamais une attente indéterminée
// (CC-CONCUR2).
func verrouiller(f *os.File) error {
	return coordcommun.VerrouillerFichier(f)
}

// deverrouiller : relâche le verrou (défermé par l'appelant).
func deverrouiller(f *os.File) error {
	return coordcommun.DeverrouillerFichier(f)
}
