// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package annuaire

// accorderLecture : fixture de test. hello exige désormais le droit
// Lecture (constat n°1 du banc #218) ; les tests d'atelier accordent
// explicitement ce droit aux principaux qu'ils utilisent.
func accorderLecture(a *Annuaire, principaux ...string) {
	pol := NouvellePolitique()
	for _, p := range principaux {
		pol.Definir(p, &Droits{Lecture: true})
	}
	a.DefinirPolitique(pol)
}
