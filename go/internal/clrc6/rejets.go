// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package clrc6

import "errors"

// Registre interne ferme des codes de rejet (spec v6, section 12).
// E_FRAME, E_VERSION et E_OPCODE sont definis dans frame.go ;
// les treize codes ci-dessous completent les seize du registre.
var (
	ErrProfile   = errors.New("E_PROFILE")
	ErrPayload   = errors.New("E_PAYLOAD")
	ErrRole      = errors.New("E_ROLE")
	ErrState     = errors.New("E_STATE")
	ErrStale     = errors.New("E_STALE")
	ErrSeqGap    = errors.New("E_SEQ_GAP")
	ErrReplay    = errors.New("E_REPLAY")
	ErrAuth      = errors.New("E_AUTH")
	ErrRateLimit = errors.New("E_RATE_LIMIT")
	ErrReference = errors.New("E_REFERENCE")
	ErrConflict  = errors.New("E_CONFLICT")
	ErrPolicy    = errors.New("E_POLICY")
	ErrSelfJudge = errors.New("E_SELF_JUDGE")
)
