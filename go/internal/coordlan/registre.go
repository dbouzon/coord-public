// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordlan

import "sync"

// Broadcast : DST 0xFF = diffusion aux noeuds enregistres.
const Broadcast byte = 0xFF

// NodeProfile : declaration de capacite d'un noeud du registre.
type NodeProfile struct {
	ID     byte
	Classe byte
	Caps   []string
}

// Capabilities : resultat du handshake entre deux noeuds enregistres.
type Capabilities struct {
	Src, Dst byte
	Retenues byte
}

var (
	regMtx   sync.RWMutex
	registre = map[byte]NodeProfile{}
)

// RegisterNode : enregistre un noeud (0x00-0xFE ; 0xFF = diffusion,
// jamais un identifiant de noeud). Attribution par l'orchestrateur au
// demarrage de session ; pas de nouvel identifiant en cours d'atelier.
func RegisterNode(p NodeProfile) error {
	if p.ID == Broadcast {
		return &ErrNodeInvalide{Motif: "0xFF reserve a la diffusion"}
	}
	if p.ID > Broadcast {
		return &ErrNodeInvalide{Motif: "identifiant > 0xFE hors registre"}
	}
	regMtx.Lock()
	defer regMtx.Unlock()
	if _, dup := registre[p.ID]; dup {
		return &ErrNodeInvalide{Motif: "identifiant deja enregistre"}
	}
	registre[p.ID] = p
	return nil
}

// Node : profil enregistre, ou rejet explicite.
func Node(id byte) (NodeProfile, error) {
	regMtx.RLock()
	defer regMtx.RUnlock()
	p, ok := registre[id]
	if !ok {
		return NodeProfile{}, &ErrNodeInvalide{Motif: "noeud absent du registre"}
	}
	return p, nil
}

// HandshakeNodes : handshake HELLO/ACK entre deux noeuds enregistres.
// Le masque de capacites est derive des Caps declares (bit0 JSON-LD,
// bit1 CBOR, bit2 opcodes v2+, bit3 zstd, bit4 chiffrement) ; les
// capacites retenues sont l'intersection. Fail-closed si un noeud
// est absent du registre.
func HandshakeNodes(src, dst byte) (Capabilities, error) {
	a, err := Node(src)
	if err != nil {
		return Capabilities{}, err
	}
	b, err := Node(dst)
	if err != nil {
		return Capabilities{}, err
	}
	return Capabilities{Src: src, Dst: dst, Retenues: MasqueRetenu(masqueCaps(a), masqueCaps(b))}, nil
}

func masqueCaps(p NodeProfile) byte {
	var m byte
	for _, c := range p.Caps {
		switch c {
		case "jsonld":
			m |= 1 << 0
		case "cbor":
			m |= 1 << 1
		case "opcodesv2":
			m |= 1 << 2
		case "zstd":
			m |= 1 << 3
		case "chiffrement":
			m |= 1 << 4
		case "transit":
			m |= CapTransit // bit 5, v4.3 (clause B-4)
		}
	}
	return m
}
