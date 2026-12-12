// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package coordclient

import (
	"fmt"
	"os"
	"strings"
	"sync"
)

// FournisseurJeton : lecture du jeton (§5.2). Jamais en argument CLI,
// jamais en journal ; le SDK expurge sa valeur par remplacement
// avant toute écriture ([EXPURGE], §5.3).
type FournisseurJeton interface {
	Jeton() (string, error)
}

// JetonEnvironnement : le jeton vient d'une variable d'environnement.
type JetonEnvironnement struct{ Variable string }

func (j JetonEnvironnement) Jeton() (string, error) {
	v, ok := os.LookupEnv(j.Variable)
	if !ok || strings.TrimSpace(v) == "" {
		return "", fmt.Errorf("jeton indisponible : variable %s absente ou vide", j.Variable)
	}
	return strings.TrimSpace(v), nil
}

// JetonFichier : fichier de confiance relu à CHAQUE appel (rotation du
// jeton possible sans redémarrage, §5.2), permissions strictement 0600.
type JetonFichier struct{ Chemin string }

func (j JetonFichier) Jeton() (string, error) {
	info, err := os.Stat(j.Chemin)
	if err != nil {
		return "", fmt.Errorf("jeton_indisponible : %w", err)
	}
	if info.Mode().Perm() != 0o600 {
		return "", fmt.Errorf("jeton_indisponible : permissions %o != 0600", info.Mode().Perm())
	}
	b, err := os.ReadFile(j.Chemin)
	if err != nil {
		return "", fmt.Errorf("jeton_indisponible : %w", err)
	}
	s := strings.TrimSpace(string(b))
	if s == "" {
		return "", fmt.Errorf("jeton_indisponible : fichier vide")
	}
	return s, nil
}

// jetonMutex : lecture protégée par mutex (§5 : relecture atomique
// après 401, concurrence interne).
type jetonMutex struct {
	f  FournisseurJeton
	mu sync.Mutex
}

func nouveauJetonMutex(f FournisseurJeton) *jetonMutex { return &jetonMutex{f: f} }

func (j *jetonMutex) Jeton() (string, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.f.Jeton()
}

// secretsExpurgables : valeurs de configuration à expurger par valeur
// (§5.3 : jeton uniquement en v1 ; aucune découverte dynamique).
func (j *jetonMutex) ValeursSecretes() []string {
	v, err := j.Jeton()
	if err != nil || v == "" {
		return nil
	}
	return []string{v}
}
