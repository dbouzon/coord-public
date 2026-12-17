// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package coordlang

// Export purement additif (spec Coord-Connect v0.5 §9 : « sauf export
// purement additif ») : source unique de la validation de la grammaire
// d'adresse role@process (§3). Aucun connecteur ne ré-implémente ce motif
// localement (double source de vérité interdite, spec §4).

// ValiderForme valide la grammaire d'adresse role@process (§3) :
// [a-z0-9_-]{1,64}@[a-z0-9_-]{1,64}. Source unique pour tout le moteur.
func ValiderForme(adresse string) bool {
	return roleProcessRe.MatchString(adresse)
}
{Ϳ