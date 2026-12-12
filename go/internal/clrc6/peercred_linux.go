// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

//go:build linux

package clrc6

import (
	"net"
	"syscall"
)

// identifiantPair : identite du pair d'une socket de domaine Unix via
// SO_PEERCRED, relevee a la connexion. Toute erreur ou socket non
// Unix renvoie E_AUTH (fail-closed : pas d'identite, pas de session).
func identifiantPair(conn net.Conn) (int, int, error) {
	uc, ok := conn.(*net.UnixConn)
	if !ok {
		return 0, 0, ErrAuth
	}
	var uid, gid = -1, -1
	rc, err := uc.SyscallConn()
	if err != nil {
		return 0, 0, ErrAuth
	}
	cerr := rc.Control(func(fd uintptr) {
		ucred, e := syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
		if e == nil {
			uid = int(ucred.Uid)
			gid = int(ucred.Gid)
		}
	})
	if cerr != nil || uid < 0 || gid < 0 {
		return 0, 0, ErrAuth
	}
	return uid, gid, nil
}
