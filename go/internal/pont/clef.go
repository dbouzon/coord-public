// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX: AGPL-3.0-only

//go:build unix

package pont

import (
	"fmt"
	"os"
	"path/filepath"
)

// Sécurité du fichier de confiance du token GitHub (spec BRIDGES-01 §2.7,
// héritée de M-COORD-PONT-TOOLS-01) : le montage persistant ne porte pas
// chmod 600, donc le secret persiste dans le dossier de confiance et est
// DÉPLOYÉ vers le fs réel avec permissions réelles 0600. Contrôle fail-closed
// AU CHARGEMENT : permissions non conformes = token refusé, tools gh_* absents,
// jamais de lecture du secret dans ce cas. Jamais loggé, jamais renvoyé au
// modèle. (Windows/DACL : non supporté en J1, refus explicite.)

// DeployerTokenGitHub copie le secret du dépôt de confiance vers le fs réel
// avec 0600. La cible est recréée à chaque déploiement ; une cible non
// régulière (symlink, dossier) est refusée (Lstat, jamais de suivi de lien).
func DeployerTokenGitHub(depot, cible string) error {
	data, err := os.ReadFile(depot)
	if err != nil {
		return fmt.Errorf("dépôt de confiance illisible : %w", err)
	}
	if len(data) == 0 {
		return fmt.Errorf("dépôt de confiance vide")
	}
	if st, err := os.Lstat(cible); err == nil {
		if !st.Mode().IsRegular() {
			return fmt.Errorf("cible non régulière refusée (symlink interdit)")
		}
		if err := os.Remove(cible); err != nil {
			return fmt.Errorf("cible indéployable : %w", err)
		}
	}
	tmp := cible + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("création temporaire : %w", err)
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, cible); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Chmod(cible, 0o600)
}

// TokenGitHubValide : contrôle fail-closed (permissions exactes 0600,
// cible régulière uniquement, jamais un symlink), puis lecture.
func TokenGitHubValide(fichier string) (string, error) {
	if fichier == "" {
		return "", fmt.Errorf("aucun fichier de confiance configuré")
	}
	st, err := os.Lstat(fichier)
	if err != nil {
		return "", fmt.Errorf("token GitHub absent (fail-closed)")
	}
	if !st.Mode().IsRegular() {
		return "", fmt.Errorf("token GitHub : cible non régulière refusée")
	}
	if st.Mode().Perm() != 0o600 {
		return "", fmt.Errorf("token GitHub : permissions %o non conformes (0600 requis, fail-closed)", st.Mode().Perm())
	}
	data, err := os.ReadFile(fichier)
	if err != nil {
		return "", fmt.Errorf("token GitHub illisible (fail-closed)")
	}
	return string(data), nil
}

// RacineDefaut : racine des sessions (~/.pont par défaut, surchargeable).
func RacineDefaut() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(os.TempDir(), "pont")
	}
	return filepath.Join(home, ".pont")
}
