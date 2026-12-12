// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package clrc6

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sync"
)

// Journal : export d'audit JSON Lines chaine par empreinte (spec v6,
// sections 10 et 12). Append-only : aucune entree n'est jamais
// modifiee ni supprimee ; chaque ligne porte l'empreinte SHA-256 de la
// ligne precedente (chaine depuis la genese). Les codes de rejet
// complets (acteur, opcode, cause) sont audites ici, jamais envoyes au
// participant.
type Journal struct {
	mu         sync.Mutex
	lignes     []string
	empreintes []string
	suivant    uint64
}

// Entree : une ligne d'audit. Ordre des champs fixe (struct), donc
// serialisation deterministe.
type Entree struct {
	N       uint64 `json:"n"`
	DateUTC string `json:"date_utc"`
	Type    string `json:"type"`
	Mission string `json:"mission"`
	F       int32  `json:"f,omitempty"`
	Pf      int32  `json:"pf,omitempty"`
	Role    string `json:"role,omitempty"`
	Code    string `json:"code,omitempty"`
	Ref     string `json:"ref,omitempty"`
	Prev    string `json:"prev"`
}

// NewJournal : journal vide, chaine depuis la genese.
func NewJournal() *Journal {
	return &Journal{suivant: 1}
}

// Ajouter : ajoute une entree a la chaine et renvoie son empreinte.
// Fail-closed : aucune erreur n'inscrit quoi que ce soit.
func (j *Journal) Ajouter(e Entree) (string, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if e.Type == "" {
		return "", ErrPayload
	}
	e.N = j.suivant
	var prev string
	if len(j.empreintes) > 0 {
		prev = j.empreintes[len(j.empreintes)-1]
	}
	e.Prev = prev
	ligne, err := json.Marshal(e)
	if err != nil {
		return "", ErrPayload
	}
	emp := empreinte(ligne)
	j.lignes = append(j.lignes, string(ligne))
	j.empreintes = append(j.empreintes, emp)
	j.suivant++
	return emp, nil
}

// DerniereEmpreinte : empreinte de la derniere ligne ("" si vide).
func (j *Journal) DerniereEmpreinte() string {
	j.mu.Lock()
	defer j.mu.Unlock()
	if len(j.empreintes) == 0 {
		return ""
	}
	return j.empreintes[len(j.empreintes)-1]
}

// Lignes : copie des lignes pour relecture operateur.
func (j *Journal) Lignes() []string {
	j.mu.Lock()
	defer j.mu.Unlock()
	out := make([]string, len(j.lignes))
	copy(out, j.lignes)
	return out
}

// ExportJSONL : export canonique JSON Lines, chaque entree liee a la
// precedente par empreinte.
func (j *Journal) ExportJSONL() string {
	l := j.Lignes()
	out := ""
	for i, ligne := range l {
		if i > 0 {
			out += "\n"
		}
		out += ligne
	}
	return out
}

// VerifierLignes : verifie une sequence de lignes : numeros monotones
// depuis 1, chainage des empreintes intact, chaque ligne valide.
// Divergence -> erreur, jamais de silence.
func VerifierLignes(lignes []string) error {
	prev := ""
	for i, ligne := range lignes {
		var e Entree
		if err := json.Unmarshal([]byte(ligne), &e); err != nil {
			return fmt.Errorf("ligne %d : JSON invalide", i+1)
		}
		if e.N != uint64(i+1) {
			return fmt.Errorf("ligne %d : numero %d attendu, %d obtenu", i+1, i+1, e.N)
		}
		if e.Prev != prev {
			return fmt.Errorf("ligne %d : chainage rompu", i+1)
		}
		prev = empreinte([]byte(ligne))
	}
	return nil
}

// Verifier : verifie la chaine du journal.
func (j *Journal) Verifier() error {
	return VerifierLignes(j.Lignes())
}

// empreinte : SHA-256 hexadecimal du contenu exact.
func empreinte(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
