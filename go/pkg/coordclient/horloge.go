// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package coordclient

import (
	"math/rand/v2"
	"time"
)

// Ticker : canal de tic + arrêt (recette 16 : déterminisme par injection,
// aucun sommeil réel en test).
type Ticker interface {
	C() <-chan time.Time
	Stop()
}

// Horloge : source de temps injectable. Défaut : horloge système.
// Le SDK ne tient jamais de délai par sommeil direct : il consomme
// l'Horloge, ce qui rend les recettes (backoff §8.13, heartbeat §8.17)
// reproductibles sans attente réelle.
type Horloge interface {
	Maintenant() time.Time
	Ticker(d time.Duration) Ticker
}

// Aleatoire : source d'aléa injectable (jitter du backoff ±20 %, §5).
// En test : source fixée ; défaut : source système.
type Aleatoire interface {
	Float64() float64
}

type horlogeSysteme struct{}

func (horlogeSysteme) Maintenant() time.Time { return time.Now() }
func (horlogeSysteme) Ticker(d time.Duration) Ticker {
	return tickerSysteme{t: time.NewTicker(d)}
}

type tickerSysteme struct{ t *time.Ticker }

func (tk tickerSysteme) C() <-chan time.Time { return tk.t.C }
func (tk tickerSysteme) Stop()               { tk.t.Stop() }

type aleatoireSysteme struct{}

func (aleatoireSysteme) Float64() float64 { return rand.Float64() }
