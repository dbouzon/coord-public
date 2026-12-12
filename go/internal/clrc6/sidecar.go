// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package clrc6

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"strings"
	"sync"
	"time"
)

// Sidecar : resolution des placeholders et attribution des identifiants
// deterministes (spec v6, sections 6-7). Le LLM propose la structure et
// le contenu metier ; il ne choisit jamais les valeurs deterministes.
// Le sidecar remplace, il ne repare jamais : toute erreur laisse
// l'enveloppe d'entree intacte et ne produit rien (resolution
// atomique : echec = aucune partie appliquee).
type Sidecar struct {
	RevisionDe func(mission string) (string, error) // revision d'etat courante
	GenererId  func() string                        // identifiants generes par le hub

	journal *Journal
	horloge func() time.Time
	mu      sync.Mutex
}

// NewSidecar : sidecar sur un journal donne. revision est obligatoire
// (resolution de __CURRENT__) ; generer peut etre nil (generateur
// cryptographique par defaut). Horloge injectee pour les tests.
func NewSidecar(revision func(mission string) (string, error), generer func() string, j *Journal, horloge func() time.Time) (*Sidecar, error) {
	if revision == nil {
		return nil, ErrProfile
	}
	if generer == nil {
		generer = genererIdDefaut
	}
	if horloge == nil {
		horloge = time.Now
	}
	return &Sidecar{RevisionDe: revision, GenererId: generer, journal: j, horloge: horloge}, nil
}

// genererIdDefaut : identifiant de mission aleatoire, format M-<hex 16 octets>.
func genererIdDefaut() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return ""
	}
	return "M-" + hex.EncodeToString(b)
}

// Resoudre : resolution atomique d'une enveloppe locale DECODEE.
// Retourne une nouvelle enveloppe ; l'entree n'est jamais mutee.
//
// Regles (spec v6, section 7) :
//   - __NEW__ dans m : uniquement pour MISSION:DEC de sous-type open ;
//     remplace par un identifiant genere par le hub.
//   - __CURRENT__ dans p : uniquement comme valeur de
//     expected_state_rev (garanti par le decodage) ; remplace par la
//     revision d'etat courante de la mission.
//   - toute occurrence de __NEXT__ ou __SIGN__ (defensive, le decodage
//     les interdit deja), ou placeholder hors emplacement → ErrPayload.
//   - mission inconnue → ErrReference ; m nul avec __CURRENT__ → ErrPayload.
func (s *Sidecar) Resoudre(op Opcode, e *Enveloppe) (*Enveloppe, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	res := *e
	// __NEW__ dans m : uniquement pour MISSION:DEC open.
	if e.M != nil && *e.M == PlaceholderNew {
		if op != OpMissionDec {
			s.auditer("sidecar_rejet", ErrPayload.Error(), e.mission())
			return nil, ErrPayload
		}
		if !s.sousTypeOpen(e.P) {
			s.auditer("sidecar_rejet", ErrPayload.Error(), e.mission())
			return nil, ErrPayload
		}
		id := s.GenererId()
		if id == "" || strings.ContainsAny(id, "\"\\") {
			s.auditer("sidecar_rejet", ErrReference.Error(), e.mission())
			return nil, ErrReference
		}
		m := id
		res.M = &m
	}
	// __CURRENT__ : uniquement comme valeur de expected_state_rev
	// (garanti par le decodage strict ; verifie defensivement ici).
	if bytes.Contains(e.P, []byte(PlaceholderCurrent)) {
		mission := res.mission()
		if mission == "" {
			s.auditer("sidecar_rejet", ErrPayload.Error(), "")
			return nil, ErrPayload
		}
		if !estValeurDeCle(e.P, "expected_state_rev", PlaceholderCurrent) {
			s.auditer("sidecar_rejet", ErrPayload.Error(), mission)
			return nil, ErrPayload
		}
		rev, err := s.RevisionDe(mission)
		if err != nil {
			s.auditer("sidecar_rejet", codeDe(err), mission)
			return nil, err
		}
		if rev == "" || strings.ContainsAny(rev, "\"\\") {
			s.auditer("sidecar_rejet", ErrReference.Error(), mission)
			return nil, ErrReference
		}
		res.P = json.RawMessage(bytes.ReplaceAll(e.P,
			[]byte("\""+PlaceholderCurrent+"\""), []byte("\""+rev+"\"")))
	}
	// Defensive : __NEXT__ et __SIGN__ ne sont jamais dans p ni dans m.
	if bytes.Contains(res.P, []byte(PlaceholderNext)) || bytes.Contains(res.P, []byte(PlaceholderSign)) {
		s.auditer("sidecar_rejet", ErrPayload.Error(), res.mission())
		return nil, ErrPayload
	}
	s.auditer("sidecar_resolution", "", res.mission())
	return &res, nil
}

// sousTypeOpen : vrai si p est un payload MISSION open.
func (s *Sidecar) sousTypeOpen(p []byte) bool {
	champs, err := collecterObjet(p)
	if err != nil {
		return false
	}
	t, err := valChaine(champs["t"])
	if err != nil {
		return false
	}
	return t == "open"
}

// estValeurDeCle : vrai si cle vaut exactement la valeur passee.
func estValeurDeCle(p []byte, cle, valeur string) bool {
	champs, err := collecterObjet(p)
	if err != nil {
		return false
	}
	v, err := valChaine(champs[cle])
	if err != nil {
		return false
	}
	return v == valeur
}

// mission : identifiant de mission d'une enveloppe ("" si nul).
func (e *Enveloppe) mission() string {
	if e.M == nil {
		return ""
	}
	return *e.M
}

// codeDe : code d'erreur en chaine.
func codeDe(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// auditer : entree d'audit du sidecar, role technique hub.
func (s *Sidecar) auditer(t, code, mission string) {
	if s.journal == nil {
		return
	}
	_, _ = s.journal.Ajouter(Entree{
		DateUTC: s.horloge().UTC().Format(time.RFC3339),
		Type:    t,
		Mission: mission,
		Role:    RoleHub,
		Code:    code,
	})
}
