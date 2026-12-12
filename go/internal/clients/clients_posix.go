// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

//go:build !windows

package clients

import (
	"fmt"
	"os"
	"syscall"
)

// preparerFichier (POSIX) : la base est créée par le paquet en 0600
// (O_EXCL, l'umask ne peut que rétrécir), ou réutilisée après contrôle
// fail-closed : fichier régulier (jamais un lien), permissions 0600,
// propriétaire = utilisateur courant. La garantie précède l'ouverture
// SQLite (le pilote réutilise le fichier tel quel).
func preparerFichier(chemin string) error {
	info, err := os.Lstat(chemin)
	if err != nil {
		if !os.IsNotExist(err) {
			return err
		}
		f, err := os.OpenFile(chemin, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return fmt.Errorf("creation de la base clients impossible : %w", err)
		}
		f.Close()
		return nil
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s : la base clients doit etre un fichier regulier (lien symbolique refuse)", chemin)
	}
	if info.Mode().Perm() != 0o600 {
		return fmt.Errorf("%s : permissions %o invalides : exiger 0600 (chmod 0600)", chemin, info.Mode().Perm())
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok && os.Getuid() >= 0 && uint64(st.Uid) != uint64(os.Getuid()) {
		return fmt.Errorf("%s : la base clients n'appartient pas a l'utilisateur courant", chemin)
	}
	return nil
}
