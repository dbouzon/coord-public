// Verrou fichier commun (lot T3) — plateforme Windows.

// Copyright © 2026 Denis Bouzon — licence du dépôt (AGPL-3.0 ou option commerciale).

//go:build windows

package coordcommun

import "fmt"

// Verrou inter-processus non supporté ici : flock est POSIX et ce module
// reste stdlib uniquement (pas de golang.org/x/sys). Fail-closed :
// l'acquisition est refusée explicitement (ErrVerrouNonSupporte), jamais
// silencieuse. A2A claudecode conserve localement son verrou Windows
// LockFileEx (sur-ensemble) ; Connect refuse comme ici. Voir
// MATRICE-FRONTIERES v0.2 §T3 : la divergence Windows est assumée et
// documentée, l'adoption relève de J4 (décision pilote).
type Verrou struct{}

func AcquerirVerrou(chemin, titulaire string) (*Verrou, error) {
	return nil, fmt.Errorf("%w : verrou inter-processus non supporté sur Windows (chemin %s)", ErrVerrouNonSupporte, chemin)
}

func (v *Verrou) Liberer() error { return nil }
