// Persistage local des actions d'écriture : idempotence et traçabilité
// (spec §8). Enregistrement PENDING persisté AVANT l'appel réseau ;
// jamais de re-POST automatique sur résultat inconnu.
//
// Copyright © 2026 Denis Bouzon — ORCID 0009-0007-8894-8902 — SPDX: AGPL-3.0-only
package outils

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// EtatAction est l'état local d'une action d'écriture.
const (
	ActionPENDING  = "PENDING"  // persistée, appel réseau émis sans résultat confirmé, ou en attente
	ActionAPPLIED  = "APPLIED"  // succès confirmé, identifiant externe persisté avant marquage
	ActionREJECTED = "REJECTED" // refusée avant tout appel réseau
)

// EnregistrementAction est la trace locale d'une action (spec §8).
type EnregistrementAction struct {
	RunID          string
	RequestID      string
	IdempotencyKey string
	Kind           string
	Repository     string
	Target         string
	Digest         string
	ApprovalID     string
	Etat           string    // PENDING | APPLIED | REJECTED
	Erreur         string    // code typé du dernier échec, "" sinon
	EtatDistant     string    // APPLIED | UNKNOWN après appel réseau
	ExternalID     string
	RefURL         string
	CreeLe         time.Time
	ModifieLe      time.Time
}

// Store persiste les enregistrements d'action de manière atomique.
type Store interface {
	// Enregistrer persiste l'enregistrement AVANT l'appel réseau. Retourne
	// ErrIDEMPOTENCYConflict si la clé existe avec un digest différent.
	Enregistrer(rec EnregistrementAction) error
	// Charger retourne l'enregistrement d'une clé d'idempotence.
	Charger(idempotencyKey string) (EnregistrementAction, bool, error)
	// ConsommerApprobation marque l'approbation consommée, atomiquement.
	ConsommerApprobation(approvalID string) error
	// ApprobationConsommee indique si une approbation a déjà servi.
	ApprobationConsommee(approvalID string) (bool, error)
}

// StoreFichier est un Store JSON sur disque, écriture atomique (temp+rename).
type StoreFichier struct {
	chemin   string
	mu       sync.Mutex
	actions  map[string]EnregistrementAction
	approvals map[string]bool
	charge   bool
}

// NouveauStoreFichier crée le store. Le fichier est créé si absent ;
// lecture intégrale au premier accès sous verrou.
func NouveauStoreFichier(chemin string) (*StoreFichier, error) {
	s := &StoreFichier{
		chemin:    chemin,
		actions:   map[string]EnregistrementAction{},
		approvals: map[string]bool{},
	}
	if err := s.charger(); err != nil {
		return nil, err
	}
	return s, nil
}

type storeJSON struct {
	Actions   map[string]EnregistrementAction `json:"actions"`
	Approvals map[string]bool                 `json:"approbations_consommees"`
}

func (s *StoreFichier) charger() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.charge {
		return nil
	}
	data, err := os.ReadFile(s.chemin)
	if err != nil {
		if os.IsNotExist(err) {
			s.charge = true
			return nil
		}
		return fmt.Errorf("lecture store: %w", err)
	}
	var sj storeJSON
	if err := json.Unmarshal(data, &sj); err != nil {
		return fmt.Errorf("store corrompu %s: %w", s.chemin, err)
	}
	if sj.Actions != nil {
		s.actions = sj.Actions
	}
	if sj.Approvals != nil {
		s.approvals = sj.Approvals
	}
	s.charge = true
	return nil
}

// persister écrit le store de manière atomique (spec §8 : persister
// l'identifiant externe AVANT de marquer APPLIED est garanti par l'appelant ;
// ici l'écriture globale est atomique).
func (s *StoreFichier) persister() error {
	sj := storeJSON{Actions: s.actions, Approvals: s.approvals}
	data, err := json.MarshalIndent(sj, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.chemin), 0o700); err != nil {
		return err
	}
	tmp := s.chemin + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.chemin)
}

// Enregistrer persiste l'action sous verrou, clé = IdempotencyKey.
func (s *StoreFichier) Enregistrer(rec EnregistrementAction) error {
	if err := s.charger(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if exist, ok := s.actions[rec.IdempotencyKey]; ok {
		if exist.Digest != rec.Digest {
			return &Erreur{Code: ErrIDEMPOTENCYConflict,
				Detail: "clé d'idempotence réutilisée avec un contenu différent"}
		}
		if exist.Etat == ActionAPPLIED {
			// Déjà appliqué : retour du résultat enregistré sans nouvel appel (spec §8).
			return errDejaApplique(exist)
		}
		if exist.Etat == ActionREJECTED {
			// Refusée avant tout appel réseau : rejouable (aucun effet distant).
			// On remplace l'enregistrement et on laisse passer.
		} else {
			// PENDING avec même digest : l'appelant réconcilie (jamais de re-POST aveugle).
			return errDejaEnAttente(exist)
		}
	}
	now := time.Now().UTC()
	rec.CreeLe = now
	rec.ModifieLe = now
	s.actions[rec.IdempotencyKey] = rec
	return s.persister()
}

// Marquer met à jour un enregistrement existant (après appel réseau).
func (s *StoreFichier) Marquer(idempotencyKey string, maj func(*EnregistrementAction)) error {
	if err := s.charger(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.actions[idempotencyKey]
	if !ok {
		return fmt.Errorf("action inconnue %s", idempotencyKey)
	}
	maj(&rec)
	rec.ModifieLe = time.Now().UTC()
	s.actions[idempotencyKey] = rec
	return s.persister()
}

// ConsommerApprobation marque l'usage unique, atomiquement (spec §5.1).
func (s *StoreFichier) ConsommerApprobation(approvalID string) error {
	if err := s.charger(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.approvals[approvalID] {
		return &Erreur{Code: ErrAPPROVALStale, Detail: "approbation déjà consommée"}
	}
	s.approvals[approvalID] = true
	return s.persister()
}

func (s *StoreFichier) ApprobationConsommee(approvalID string) (bool, error) {
	if err := s.charger(); err != nil {
		return false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.approvals[approvalID], nil
}

func (s *StoreFichier) Charger(idempotencyKey string) (EnregistrementAction, bool, error) {
	if err := s.charger(); err != nil {
		return EnregistrementAction{}, false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.actions[idempotencyKey]
	return rec, ok, nil
}

// dejaApplique signale à l'appelant qu'il doit retourner le résultat enregistré.
type dejaApplique struct{ rec EnregistrementAction }

func (d *dejaApplique) Error() string { return "action déjà APPLIED" }

func errDejaApplique(rec EnregistrementAction) error { return &dejaApplique{rec: rec} }

// dejaEnAttente signale un état ambigu : réconciliation obligatoire,
// JAMAIS de re-POST automatique (spec §8, §10).
type dejaEnAttente struct{ rec EnregistrementAction }

func (d *dejaEnAttente) Error() string { return "action PENDING : résultat ambigu" }

func errDejaEnAttente(rec EnregistrementAction) error { return &dejaEnAttente{rec: rec} }
