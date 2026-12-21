// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Package annuaire assemble le sous-module COORD Annuaire de Coord Manager
// (SPEC-COORD-ANNUAIRE-01 §3, §11 etape F ; mission #158, Lot E). D1 acte :
// Manager detient la configuration, les politiques et le cycle de vie ; les
// fiches, baux et decisions d allocation vivent dans le service commun
// (coordengine/internal/annuaire) et sont injectes ici. Aucun reseau au Lot E
// (loopback seul), aucun secret, aucun appel facturable (0 EUR).

package annuaire

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"coordengine/internal/annuaire"
)

// Config : configuration du service Annuaire administree par le pilote via
// Manager. Decodage strict : aucun champ inconnu admis.
type Config struct {
	// Chemin : fichier de persistance du registre. Vide = memoire.
	Chemin string `json:"chemin"`
	// Service : adresse canonique du service Annuaire (§5).
	Service string `json:"service"`
	// Participants preprovisionnes : type, adresse, nom affiche, profil.
	Participants []ConfigParticipant `json:"participants"`
	// Droits : politique par principal (refus par defaut sinon).
	Droits map[string]annuaire.Droits `json:"droits"`
}

// ConfigParticipant : participant preprovisionne.
type ConfigParticipant struct {
	Type    string `json:"type"`
	Adresse string `json:"adresse"`
	Nom     string `json:"nom"`
	Profil  string `json:"profil"`
}

// Service : instance assemblee du sous-module Annuaire.
type Service struct {
	cfg  Config
	reg  *annuaire.Annuaire
	allo annuaire.AllocateurNet
}

// DecoderConfig : decodage strict de la configuration.
func DecoderConfig(payload []byte) (Config, error) {
	var cfg Config
	dec := json.NewDecoder(strings.NewReader(string(payload)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return Config{}, fmt.Errorf("config annuaire invalide : %w", err)
	}
	if cfg.Service == "" {
		cfg.Service = "coord-annuaire@manager"
	}
	for i, p := range cfg.Participants {
		if p.Profil == "" {
			p.Profil = annuaire.ProfilLang
		}
		cfg.Participants[i] = p
	}
	return cfg, nil
}

// Démarrer : ouvre (ou recree) le registre, applique la politique, provisionne
// les participants et RECONCILIE le registre avec la configuration : le profil
// configure prime sur l etat persiste, y compris pour un participant deja
// inscrit, et toute erreur de profil remonte (reception A_CORRIGER de la
// PR #169, point 2). Toute erreur laisse le service arrete (fail-closed).
// L epoch du registre persiste est incrementee a chaque ouverture : les baux
// de l ancienne generation sont invalides (§10).
func Démarrer(cfg Config, allo annuaire.AllocateurNet) (*Service, error) {
	var reg *annuaire.Annuaire
	var err error
	if cfg.Chemin != "" {
		reg, err = annuaire.Ouvrir(cfg.Chemin)
	} else {
		reg = annuaire.Nouveau()
	}
	if err != nil {
		return nil, fmt.Errorf("ouverture du registre : %w", err)
	}
	if allo != nil {
		reg.AvecAllocateur(allo)
	}
	pol := annuaire.NouvellePolitique()
	for principal, d := range cfg.Droits {
		copie := d
		pol.Definir(principal, &copie)
	}
	reg.DefinirPolitique(pol)
	for _, p := range cfg.Participants {
		if !reg.EstInscrit(p.Adresse) {
			if err := reg.Inscrire(p.Type, p.Adresse, p.Nom); err != nil {
				reg.Fermer()
				return nil, fmt.Errorf("provisionnement %s : %w", p.Adresse, err)
			}
		}
		// Coherence registre <-> configuration : le profil configure est
		// reapplique a chaque demarrage (derive persistee corrigee, y compris
		// pour un participant deja inscrit) et l erreur remonte, fail-closed.
		profil := p.Profil
		if profil == "" {
			profil = annuaire.ProfilLang
		}
		if err := reg.DefinirProfil(p.Adresse, profil); err != nil {
			reg.Fermer()
			return nil, fmt.Errorf("profil %s : %w", p.Adresse, err)
		}
	}
	return &Service{cfg: cfg, reg: reg, allo: allo}, nil
}

// Registre : service commun assemble (lecture seule de l assemblage).
func (s *Service) Registre() *annuaire.Annuaire { return s.reg }

// Arrêter : ferme le registre proprement (fail-closed sur l erreur de fermeture).
func (s *Service) Arrêter() error {
	if s.reg == nil {
		return nil
	}
	return s.reg.Fermer()
}

// SauverConfiguration : exporte la configuration en cours (procedure de
// sauvegarde §11 etape F ; la restauration passe par DecoderConfig+Démarrer).
func (s *Service) SauverConfiguration(chemin string) error {
	b, err := json.MarshalIndent(s.cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(chemin, b, 0o600)
}
