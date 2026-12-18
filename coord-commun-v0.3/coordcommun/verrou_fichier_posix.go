// Copyright © 2026 Denis Bouzon — licence du dépôt (AGPL-3.0 ou option commerciale).

// Noyau flock sur fichier DÉJÀ OUVERT (v0.3.2, adoption verrou A2A
// M-COORD-COMMUN-01) : l'extraction T3 (MATRICE-FRONTIERES v0.2 §4) avait
// prouvé l'identité du noyau « flock EXCLUSIF NON BLOQUANT » entre
// Connect (verrou sur <chemin>.lock ouvert par le contrat) et A2A
// (verrou sur le fichier de verrou ouvert par le module). Le contrat
// AcquerirVerrou couvre le premier cas ; ce noyau couvre le second :
// le consommateur ouvre lui-même le fichier et délègue uniquement
// l'acquisition/la libération. Déjà tenu = erreur (fail-closed), jamais
// une attente indéterminée.

//go:build !windows

package coordcommun

import (
	"os"
	"syscall"
)

// VerrouillerFichier : LOCK_EX|LOCK_NB sur un fichier déjà ouvert.
// Déjà tenu = erreur immédiate (le consommateur refuse, fail-closed).
func VerrouillerFichier(f *os.File) error {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
}

// DeverrouillerFichier : relâche le verrou (le fichier est fermé par
// l'appelant, jamais ici).
func DeverrouillerFichier(f *os.File) error {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
}
