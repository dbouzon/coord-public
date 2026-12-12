// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Package coordnet : couche bout-en-bout COORD Net v0.44 (spec figee
// docs/spec/coord-net-v044.md). Le paquet Net, adresse par UUID v7,
// traverse les machines ; il voyage TOUJOURS comme charge utile d'une
// trame coordlan TRANSIT (inversion de l'empilement).
// Fail-closed : toute erreur = ErrPaquetInvalide, jamais de decodage
// au mieux. Aucun appel reseau, aucune cle.
package coordnet

import (
	"errors"
	"regexp"
)

// MTUNet : capacite maximale de charge utile d'une trame etendue
// (A-T1). Un paquet dont le CBOR depasse est refuse par le rail
// emetteur ; pas de fragmentation en v0.44, les gros corps passent
// par les blocs (RefBloc + SHA-256).
const MTUNet = 65535

// Version du paquet (champ 1).
const Version = 42

// Genres valides (champ 7, v0.42 inchange).
var genresValides = map[string]bool{
	"tour1": true, "tour2": true, "fusion": true, "correction": true, "reponse": true,
}

// ErrPaquetInvalide : rejet explicite, motif lisible (fail-closed).
type ErrPaquetInvalide struct{ Motif string }

func (e *ErrPaquetInvalide) Error() string { return "paquet invalide : " + e.Motif }

// ErrResolution : rejet de la table de resolution (A-T3).
type ErrResolution struct{ Motif string }

func (e *ErrResolution) Error() string { return "resolution invalide : " + e.Motif }

// uuidCanonique : UUID v7 canonique texte, 36 caracteres, 8-4-4-4-12.
var uuidCanonique = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// Adresse : adresse canonique (champs 5 et 6). Pas d'alias.
type Adresse struct {
	NetworkID      string `cbor:"1,keyasint"`
	OrganizationID string `cbor:"2,keyasint"`
	NodeID         string `cbor:"3,keyasint"`
	ServiceID      string `cbor:"4,keyasint,omitempty"`
}

// RefBloc : reference de bloc, pour les gros corps (A-T1).
type RefBloc struct {
	Ref    string `cbor:"1,keyasint"`
	SHA256 string `cbor:"2,keyasint"`
}

// Usage : comptabilite d'appel (champ 11, v0.42 inchange).
type Usage struct {
	TokensIn   *int   `cbor:"1,keyasint,omitempty"`
	TokensOut  *int   `cbor:"2,keyasint,omitempty"`
	DureeMs    int64  `cbor:"3,keyasint"`
	Tentatives int    `cbor:"4,keyasint"`
	Tronquee   bool   `cbor:"5,keyasint"`
	Erreur     string `cbor:"6,keyasint,omitempty"`
}

// Paquet : message bout-en-bout COORD Net (A-T2, structure v0.42
// inchangee, renommee selon la clause N4).
type Paquet struct {
	Version  int       `cbor:"1,keyasint"` // 42
	ID       string    `cbor:"2,keyasint"` // UUID v7 aleatoire, 128 bits
	ReponseA string    `cbor:"3,keyasint,omitempty"`
	Passage  string    `cbor:"4,keyasint"`
	De       Adresse   `cbor:"5,keyasint"`
	Vers     Adresse   `cbor:"6,keyasint"`
	Genre    string    `cbor:"7,keyasint"`
	Consigne string    `cbor:"8,keyasint"`
	Blocs    []RefBloc `cbor:"9,keyasint"`
	Corps    string    `cbor:"10,keyasint"`
	Usage    *Usage    `cbor:"11,keyasint,omitempty"`
}

// EstUUIDv7 : true si la chaine est un UUID v7 canonique texte.
func EstUUIDv7(s string) bool { return uuidCanonique.MatchString(s) }

var errGenre = errors.New("genre inconnu")

// Valider : controles normatifs du paquet (fail-closed, A-T1/A-T2).
func (p *Paquet) Valider() error {
	if p.Version != Version {
		return &ErrPaquetInvalide{Motif: "version de paquet non supportee"}
	}
	if !EstUUIDv7(p.ID) {
		return &ErrPaquetInvalide{Motif: "ID doit etre un UUID v7 canonique"}
	}
	if p.ReponseA != "" && !EstUUIDv7(p.ReponseA) {
		return &ErrPaquetInvalide{Motif: "ReponseA doit etre un UUID v7 canonique"}
	}
	if p.De.NetworkID == "" || p.De.OrganizationID == "" || p.De.NodeID == "" {
		return &ErrPaquetInvalide{Motif: "adresse De canonique incomplete"}
	}
	if p.Vers.NetworkID == "" || p.Vers.OrganizationID == "" || p.Vers.NodeID == "" {
		return &ErrPaquetInvalide{Motif: "adresse Vers canonique incomplete"}
	}
	if !genresValides[p.Genre] {
		return &ErrPaquetInvalide{Motif: errGenre.Error()}
	}
	return nil
}
