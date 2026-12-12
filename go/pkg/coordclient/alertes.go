// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package coordclient

import (
	"fmt"
	"os"
	"sync"
	"time"
)

// alertes : journalisation WARN du SDK avec déduplication temporelle
// (§5.3 JOURNAL_SATURE, §5.7 erreurs d'annuaire : 1 alerte par code et
// par heure maximum). Sortie stderr, jamais de secret.
type alertes struct {
	mu      sync.Mutex
	horloge Horloge
	dernier map[string]time.Time
}

func nouvellesAlertes(h Horloge) *alertes {
	return &alertes{horloge: h, dernier: map[string]time.Time{}}
}

// warn : journalise si aucune alerte du même code dans la dernière heure.
func (a *alertes) warn(code, message string) {
	a.mu.Lock()
	maintenant := a.horloge.Maintenant()
	if d, ok := a.dernier[code]; ok && maintenant.Sub(d) < time.Hour {
		a.mu.Unlock()
		return
	}
	a.dernier[code] = maintenant
	a.mu.Unlock()
	fmt.Fprintf(os.Stderr, "[coordclient] WARN %s : %s\n", code, message)
}

// erreur : journalise toujours (les erreurs fatales ne sont pas dédupliquées).
func (a *alertes) erreur(code, message string) {
	fmt.Fprintf(os.Stderr, "[coordclient] ERREUR %s : %s\n", code, message)
}
