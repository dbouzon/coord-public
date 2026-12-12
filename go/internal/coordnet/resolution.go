// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordnet

import (
	"sync"
	"time"
)

// OctetDiffusion : 0xFF reserve a la diffusion locale (coordlan),
// jamais attribue (A-T3.3).
const OctetDiffusion byte = 0xFF

// TableResolution : table locale au coordnode, UUID canonique (Net) ->
// identifiant d'agent sur un octet (Lang). Allocation STATIQUE a
// l'enregistrement (A-T3) : pas de bail, pas d'expiration, pas de
// diffusion ; le hub pousse la table a l'enregistrement et a chaque
// rotation. Saturation : 255 unicast max, le 256e est refuse.
// Fail-closed partout : jamais de livraison au mieux.
type TableResolution struct {
	mu          sync.RWMutex
	uuidVers    map[string]byte
	octetOccupe map[byte]string
	grace       time.Duration // delai de grace avant reutilisation (A-T3.4)
	liberes     map[byte]time.Time
}

// NouvelleTable : delai de grace fixe par le pilote (A-T3.4, propose
// 24 h ; valeur parametrable).
func NouvelleTable(delaiGrace time.Duration) *TableResolution {
	if delaiGrace < 0 {
		delaiGrace = 0
	}
	return &TableResolution{
		uuidVers:    make(map[string]byte),
		octetOccupe: make(map[byte]string),
		grace:       delaiGrace,
		liberes:     make(map[byte]time.Time),
	}
}

// Enregistrer : attribue l'octet libre le plus bas a l'agent UUID.
// Refus fail-closed : UUID invalide, deja enregistre, 256e agent
// (saturation), octet libre encore en delai de grace.
func (t *TableResolution) Enregistrer(uuid string) (byte, error) {
	if !EstUUIDv7(uuid) {
		return 0, &ErrResolution{Motif: "UUID v7 canonique requis"}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, ok := t.uuidVers[uuid]; ok {
		return 0, &ErrResolution{Motif: "agent deja enregistre"}
	}
	if len(t.uuidVers) >= 255 {
		return 0, &ErrResolution{Motif: "saturation : 255 adresses unicast max, 256e agent refuse"}
	}
	for octet := byte(0); ; octet++ {
		if octet == OctetDiffusion {
			break // 0xFF : diffusion, jamais attribue
		}
		if u, occupe := t.octetOccupe[octet]; !occupe {
			if libreDepuis, ok := t.liberes[octet]; ok && time.Since(libreDepuis) < t.grace {
				continue // delai de grace non ecoule
			}
			t.uuidVers[uuid] = octet
			t.octetOccupe[octet] = uuid
			delete(t.liberes, octet)
			return octet, nil
		} else if u == "" {
			return 0, &ErrResolution{Motif: "etat incoherent"}
		}
	}
	return 0, &ErrResolution{Motif: "aucun octet libre"}
}

// Resoudre : UUID -> octet local. Rejet explicite si l'agent n'est pas
// resolu (A-T3.5 : jamais de livraison au mieux).
func (t *TableResolution) Resoudre(uuid string) (byte, error) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	octet, ok := t.uuidVers[uuid]
	if !ok {
		return 0, &ErrResolution{Motif: "destinataire sans octet local resolu : rejet"}
	}
	return octet, nil
}

// Revoquer : le hub retire l'entree ; l'octet devient reutilisable
// apres le delai de grace (A-T3.4).
func (t *TableResolution) Revoquer(uuid string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	octet, ok := t.uuidVers[uuid]
	if !ok {
		return &ErrResolution{Motif: "agent inconnu"}
	}
	delete(t.uuidVers, uuid)
	delete(t.octetOccupe, octet)
	t.liberes[octet] = time.Now()
	return nil
}
