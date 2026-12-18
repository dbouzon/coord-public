// Copyright © 2026 Denis Bouzon — licence du dépôt (AGPL-3.0 ou option commerciale).

// Noyau flock sur fichier déjà ouvert, variante Windows (v0.3.2) :
// stdlib uniquement, flock est POSIX — l'acquisition est REFUSÉE
// explicitement (fail-closed). Les modules Windows conservent leur
// mécanisme propre (ex. LockFileEx côté A2A) : aucun comportement
// n'est silencieusement modifié.

//go:build windows

package coordcommun

import (
	"fmt"
	"os"
)

// VerrouillerFichier : refusé sur Windows (flock indisponible, stdlib
// uniquement — le module consommateur garde son implémentation).
func VerrouillerFichier(*os.File) error {
	return fmt.Errorf("%w : flock sur fichier ouvert indisponible sur Windows", ErrVerrouNonSupporte)
}

// DeverrouillerFichier : sans objet (aucune acquisition possible).
func DeverrouillerFichier(*os.File) error { return nil }
