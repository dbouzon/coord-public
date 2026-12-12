// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

//go:build !linux

package clrc6

import "net"

// identifiantPair : hors Linux, SO_PEERCRED n'est pas disponible.
// Fail-closed : aucune identite ne peut etre prouvee, donc aucun pair
// n'est autorise (E_AUTH). Les sessions locales ne tournent que sur
// Linux (CI Ubuntu) ; ce repli garantit le refus partout ailleurs.
func identifiantPair(conn net.Conn) (int, int, error) {
	return 0, 0, ErrAuth
}
