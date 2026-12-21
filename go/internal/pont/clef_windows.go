// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX: AGPL-3.0-only

//go:build windows

package pont

import (
	"fmt"
	"os"
	"path/filepath"
)

// J1 : POSIX uniquement. Sur Windows, le déploiement du token est refusé
// explicitement (fail-closed) ; la protection DACL est prévue par la spec
// (§2.7) et sera livrée avec l'étude Windows du produit (J3).
func DeployerTokenGitHub(depot, cible string) error {
	return fmt.Errorf("déploiement du token non supporté sur Windows en J1 (fail-closed)")
}

func TokenGitHubValide(fichier string) (string, error) {
	return "", fmt.Errorf("token GitHub non supporté sur Windows en J1 (fail-closed)")
}

// RacineDefaut : racine des sessions sous Windows (%USERPROFILE%\.pont).
func RacineDefaut() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(os.TempDir(), "pont")
	}
	return filepath.Join(home, ".pont")
}
