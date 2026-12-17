// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordlang

import (
	"fmt"
	"sort"
	"strings"
	"sync"
)

// Compteurs (spec §10) : par process et par tour. Cardinalite des labels
// maitrisee (r3) : seuls process, tour, code et intention sont admis ;
// jamais d'id de paquet, jamais d'adresse d'emetteur.

type cleCompteur struct {
	Nom       string
	Process   string
	Tour      string
	Code      string
	Intention string
}

// Compteurs : garde-fou anti-cardinalite, expose en loopback /metrics.
type Compteurs struct {
	mu sync.Mutex
	c  map[cleCompteur]int64
}

func NouveauxCompteurs() *Compteurs {
	return &Compteurs{c: map[cleCompteur]int64{}}
}

// Incr ajoute un a un compteur.
func (c *Compteurs) Incr(nom, process string, tour int64, code, intention string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.c[cleCompteur{nom, process, fmt.Sprint(tour), code, intention}]++
}

// Valeur lit un compteur.
func (c *Compteurs) Valeur(nom, process string, tour int64, code, intention string) int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.c[cleCompteur{nom, process, fmt.Sprint(tour), code, intention}]
}

// MetricsText : format Prometheus. Les labels vides sont omis.
func (c *Compteurs) MetricsText() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	var b strings.Builder
	cles := make([]cleCompteur, 0, len(c.c))
	for k := range c.c {
		cles = append(cles, k)
	}
	sort.Slice(cles, func(i, j int) bool { return cles[i].Nom < cles[j].Nom })
	for _, k := range cles {
		var labels []string
		if k.Process != "" {
			labels = append(labels, "process="+k.Process)
		}
		if k.Tour != "" {
			labels = append(labels, "tour="+k.Tour)
		}
		if k.Code != "" {
			labels = append(labels, "code="+k.Code)
		}
		if k.Intention != "" {
			labels = append(labels, "intention="+k.Intention)
		}
		if len(labels) > 0 {
			fmt.Fprintf(&b, "coordlang_%s_total{%s} %d\n", strings.ToLower(k.Nom), strings.Join(labels, ","), c.c[k])
		} else {
			fmt.Fprintf(&b, "coordlang_%s_total %d\n", strings.ToLower(k.Nom), c.c[k])
		}
	}
	return b.String()
}
{Ϳ