// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordconnect

import (
	"errors"
	"fmt"
)

// Erreurs sentinelles (fail-closed), testables par errors.Is.
var (
	// ErrJournalInvalide : refus d'ouvrir, journal non conforme (aucune
	// réparation automatique ; récupération manuelle = pilote).
	ErrJournalInvalide = errors.New("coordconnect: JOURNAL_INVALIDE — journal non conforme, ouverture refusée")
	// ErrJournalInviable : arrêt immédiat fail-closed, échec
	// d'écriture/fsync du journal.
	ErrJournalInviable = errors.New("coordconnect: JOURNAL_INVIABLE — écriture/fsync du journal échoué")
	// ErrVerrouOccupe : une autre instance tient déjà le journal
	// (machine + host), démarrage refusé.
	ErrVerrouOccupe = errors.New("coordconnect: VERROU_OCCUPE — une autre session tient déjà ce journal")
	// ErrConfig : configuration invalide (chemins, plafonds).
	ErrConfig = errors.New("coordconnect: configuration invalide")
)

// ErreurIncertaine : émission interrompue, issue inconnue. Expose le
// request_id et la charge exacte : l'application conserve l'identifiant,
// la reprise (Session.Reprendre) rejoue la même clé sans double effet
// (contrat SPEC-COORD-LANG-APPEL-01).
type ErreurIncertaine struct {
	RequestID string
	Charge    []byte
}

func (e *ErreurIncertaine) Error() string {
	return fmt.Sprintf("appel incertain (émission interrompue), request_id=%s", e.RequestID)
}

// RésultatAppel : issue d'un appel, en direct ou après reprise. Status est
// l'un des statuts du contrat (SUCCEEDED, FAILED, UNKNOWN) ou INCERTAIN
// (local : issue indéterminée après échéance, jamais rejouée automatiquement).
type RésultatAppel struct {
	RequestID string
	Status    string
	Result    []byte
	Code      string
}
