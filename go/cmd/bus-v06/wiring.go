// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Montage de l'annuaire live v0.7 (M-COORD-HUB-T3-01, issue #87, spec
// SPEC-ARCH-HUB-01 §9 T3). Fail-closed : la persistance (annuaire.Ouvrir,
// SQLite write-through §6 incrément 5) est EXIGÉE dès que la v0.7 sort du
// mode draft ou que le bus tourne en production ; sans chemin déclaré,
// seul l'annuaire EN MÉMOIRE du mode draft est admis.
package main

import (
	"errors"
	"fmt"

	"coordengine/internal/annuaire"
)

// configAnnuaire : section "annuaire" du fichier de config du bus.
type configAnnuaire struct {
	Chemin string `json:"chemin"` // chemin SQLite (vide = mémoire)
}

// monterAnnuaire : choisit l'annuaire selon la config, fail-closed.
// Retourne l'annuaire, sa fonction de fermeture, et une erreur explicite.
func monterAnnuaire(prod bool, versions map[string]string, cfg configAnnuaire) (*annuaire.Annuaire, func(), error) {
	etat07 := versions["0.7"]
	persistantRequis := (etat07 != "" && etat07 != "draft") || prod
	if cfg.Chemin == "" {
		if persistantRequis {
			return nil, nil, fmt.Errorf(
				"annuaire 0.7 %q sans chemin de persistance : activer v0.7 hors draft ou la production exige un annuaire persistant (fail closed)",
				etat07)
		}
		return annuaire.Nouveau(), func() {}, nil
	}
	dir, err := annuaire.Ouvrir(cfg.Chemin)
	if err != nil {
		return nil, nil, fmt.Errorf("annuaire persistant %s : %w", cfg.Chemin, err)
	}
	return dir, func() { _ = dir.Fermer() }, nil
}

// validerVersions07 : la production n'admet que frozen (contrôle bus déjà
// existant §14) ; ici on refuse explicitement toute déclaration incohérente
// (0.7 absente en production, valeurs inconnues) avant l'ouverture du bus.
func validerVersions07(prod bool, versions map[string]string) error {
	for _, v := range versions {
		if v != "draft" && v != "pending" && v != "frozen" {
			return errors.New("version déclarée inconnue (draft|pending|frozen) : " + v)
		}
	}
	if prod && versions["0.7"] != "frozen" {
		return errors.New("production exige versions 0.7 frozen (ou absence de la v0.7)")
	}
	return nil
}
