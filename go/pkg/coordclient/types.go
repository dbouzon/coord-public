// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package coordclient

import (
	"context"

	"coordengine/internal/coordlang"
)

// StatutBoite : statut de livraison optionnel de la boîte (§4).
// STATUT_INCONNU est réservé au SDK (journalisation WARN), jamais exposé.
type StatutBoite string

const (
	StatutVide     StatutBoite = ""
	StatutEnRetard StatutBoite = "EN_RETARD"
)

// PaquetRecu : paquet livré + statut (§5).
type PaquetRecu struct {
	Paquet coordlang.Paquet
	Statut StatutBoite
}

// AppAdapter : surface que le driver implémente. Toute la logique
// métier est ici ; le SDK gère le filière, les acks, la reprise (§5).
type AppAdapter interface {
	OnPaquet(ctx context.Context, p PaquetRecu) (reponse *coordlang.Paquet, err error)
}
