// Verrou fichier commun (lot T3). Noyau extrait des verrous Connect T3
// (coordconnect/verrou.go) et A2A (claudecode/verrou_posix.go) après
// preuve de similitude (arbitrage A2, MATRICE-FRONTIERES v0.2 §T3) :
// flock EXCLUSIF NON BLOQUANT, déjà tenu = refus fail-closed, jamais une
// attente indéterminée. Le fichier <chemin>.lock porte le titulaire.

// Copyright © 2026 Denis Bouzon — licence du dépôt (AGPL-3.0 ou option commerciale).

//go:build !windows

package coordcommun

import (
	"fmt"
	"os"
	"syscall"
)

// Verrou : verrou d'instance inter-processus via flock sur <chemin>.lock.
// FS locaux POSIX uniquement ; tenu pendant toute la vie du consommateur
// (session, registre). Libération idempotente.
type Verrou struct {
	f *os.File
}

// AcquerirVerrou : LOCK_EX|LOCK_NB sur <chemin>.lock ; déjà tenu ->
// ErrVerrouOccupe. Le titulaire est inscrit si le fichier est vide.
func AcquerirVerrou(chemin, titulaire string) (*Verrou, error) {
	if chemin == "" {
		return nil, fmt.Errorf("%w : chemin du verrou vide", ErrJournalInvalide)
	}
	lock := chemin + ".lock"
	f, err := os.OpenFile(lock, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("coordcommun: verrou %s : %w", lock, err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("%w : (%s) : %v", ErrVerrouOccupe, titulaire, err)
	}
	info, _ := os.ReadFile(lock)
	if len(info) == 0 && titulaire != "" {
		f.WriteString(titulaire + "\n")
		f.Sync()
	}
	return &Verrou{f: f}, nil
}

// Liberer : idempotente.
func (v *Verrou) Liberer() error {
	if v == nil || v.f == nil {
		return nil
	}
	syscall.Flock(int(v.f.Fd()), syscall.LOCK_UN)
	err := v.f.Close()
	v.f = nil
	return err
}
