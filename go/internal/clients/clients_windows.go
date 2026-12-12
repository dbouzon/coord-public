// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

//go:build windows

package clients

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

// preparerFichier (Windows) : les bits POSIX n'existent pas ; la garantie
// est un DACL natif PROTÉGÉ restreint à l'utilisateur courant, appliqué
// AUX ATTRIBUTS DE SÉCURITÉ DE LA CRÉATION (précédent SEC-MCP-01 du
// paquet mcpserver) : aucune fenêtre d'exposition, aucun héritage du
// répertoire parent. Un fichier EXISTANT est contrôlé fail-closed par
// son DACL (protégé, aucun ACE hérité, seul l'utilisateur courant
// habilité) sinon REFUS.
func preparerFichier(chemin string) error {
	if _, err := os.Lstat(chemin); err == nil {
		return verifierDaclFichier(chemin)
	} else if !os.IsNotExist(err) {
		return err
	}
	sid, err := sidUtilisateurCourant()
	if err != nil {
		return fmt.Errorf("identification de l'utilisateur courant impossible : %w", err)
	}
	sddl := "D:P(A;;FA;;;" + sid.String() + ")"
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return fmt.Errorf("descripteur de securite invalide : %w", err)
	}
	sa := &windows.SecurityAttributes{
		Length:             uint32(unsafe.Sizeof(windows.SecurityAttributes{})),
		SecurityDescriptor: sd,
	}
	p16, err := windows.UTF16PtrFromString(chemin)
	if err != nil {
		return err
	}
	h, err := windows.CreateFile(p16, windows.GENERIC_WRITE, 0, sa,
		windows.CREATE_NEW, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		if errors.Is(err, windows.ERROR_FILE_EXISTS) {
			return verifierDaclFichier(chemin)
		}
		return fmt.Errorf("creation de la base clients impossible : %w", err)
	}
	defer windows.CloseHandle(h)
	if err := verifierDaclHandle(chemin, h); err != nil {
		os.Remove(chemin)
		return err
	}
	return nil
}

func sidUtilisateurCourant() (*windows.SID, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	return user.User.Sid, nil
}

// verifierDaclHandle : DACL SUR LE HANDLE — existe, PROTÉGÉ
// (SE_DACL_PROTECTED, aucun héritage), aucun ACE hérité, seul
// l'utilisateur courant habilité — sinon REFUS.
func verifierDaclHandle(chemin string, h windows.Handle) error {
	sid, err := sidUtilisateurCourant()
	if err != nil {
		return fmt.Errorf("%s : identification de l'utilisateur courant impossible", chemin)
	}
	sd, err := windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return fmt.Errorf("%s : lecture du DACL natif impossible", chemin)
	}
	ctrl, _, err := sd.Control()
	if err != nil || ctrl&windows.SE_DACL_PROTECTED == 0 {
		return fmt.Errorf("%s : DACL non protege (heritage du repertoire)", chemin)
	}
	dacl, _, err := sd.DACL()
	if err != nil || dacl == nil {
		return fmt.Errorf("%s : aucun DACL sur la base clients", chemin)
	}
	if dacl.AceCount == 0 {
		return fmt.Errorf("%s : DACL vide (aucun droit explicite)", chemin)
	}
	for i := uint32(0); i < uint32(dacl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &ace); err != nil {
			return fmt.Errorf("%s : lecture des droits natifs impossible", chemin)
		}
		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE ||
			ace.Header.AceFlags&windows.INHERITED_ACE != 0 {
			return fmt.Errorf("%s : droits natifs herites ou non explicites refuses", chemin)
		}
		titulaire := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		if !windows.EqualSid(titulaire, sid) {
			return fmt.Errorf("%s : base accessible par un principal autre que l'utilisateur courant", chemin)
		}
	}
	return nil
}

func verifierDaclFichier(chemin string) error {
	p16, err := windows.UTF16PtrFromString(filepath.Join(chemin))
	if err != nil {
		return err
	}
	h, err := windows.CreateFile(p16, windows.GENERIC_READ,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return fmt.Errorf("%s : ouverture de la base clients impossible", chemin)
	}
	defer windows.CloseHandle(h)
	return verifierDaclHandle(chemin, h)
}
