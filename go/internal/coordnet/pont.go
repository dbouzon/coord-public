// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Pont Lang <-> Net (M-COORD-NET-03, spec v0.5.4 section 13) :
// DepotLocal (paquet Net arrive -> paquet du bus local) et
// SortieLocale (paquet local -> paquet Net resolu par l'annuaire).
// Fail-closed partout ; aucun secret ; aucune intention dans le wire Net.
package coordnet

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
)

// Intentions applicatives Coord Lang (v0.5.3 3.2, v0.5.4 13.2.5) :
// semantique portee par la charge utile ; les genres restent le transport.
const (
	IntentionContribution   = "CONTRIBUTION"
	IntentionVerdict        = "VERDICT"
	IntentionDemande        = "DEMANDE"
	IntentionInfo           = "INFO"
	IntentionEchecTechnique = "ECHEC_TECHNIQUE"
	IntentionGouvernance    = "GOUVERNANCE"
)

var intentionsValides = map[string]bool{
	IntentionContribution:   true,
	IntentionVerdict:        true,
	IntentionDemande:        true,
	IntentionInfo:           true,
	IntentionEchecTechnique: true,
	IntentionGouvernance:    true,
}

// ErrGouvernanceInterdit : GOUVERNANCE ne circule jamais IA -> IA (SEC-01).
var ErrGouvernanceInterdit = errors.New("GOUVERNANCE inter-IA interdit")

// ErrEmpreinteInvalide : empreinte locale non conforme au calcul canonique.
var ErrEmpreinteInvalide = errors.New("empreinte locale invalide")

// PaquetCoordLocal : en-tete du bus local (spec v0.5.3 3 / 12.3).
type PaquetCoordLocal struct {
	ID         string
	Tour       string
	Depart     string
	Arrivee    string
	Intention  string
	Empreinte  string
	Horodatage string
	Payload    string
}

// sourceEmpreinte : forme canonique du hachage : ordre fixe des champs,
// UTF-8, CRLF normalise en LF dans le payload (v0.5.3 11.1 / 12.1).
type sourceEmpreinte struct {
	ID        string `json:"id"`
	Tour      string `json:"tour"`
	Depart    string `json:"depart"`
	Arrivee   string `json:"arrivee"`
	Intention string `json:"intention"`
	Payload   string `json:"payload"`
}

// EmpreinteLocale : sha256 canonique des six champs couverts (anti-replay).
func EmpreinteLocale(id, tour, depart, arrivee, intention, payload string) string {
	src := sourceEmpreinte{
		ID:        id,
		Tour:      tour,
		Depart:    depart,
		Arrivee:   arrivee,
		Intention: intention,
		Payload:   strings.ReplaceAll(payload, "\r\n", "\n"),
	}
	b, err := json.Marshal(src)
	if err != nil {
		return ""
	}
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// verifierGouvernance : GOUVERNANCE uniquement vers coordinatrice ou pilote.
func verifierGouvernance(depart, arrivee, intention string) error {
	if intention != IntentionGouvernance {
		return nil
	}
	role := strings.SplitN(arrivee, "@", 2)[0]
	if role == "coordinatrice" || role == "pilote" {
		return nil
	}
	return ErrGouvernanceInterdit
}

// NouveauPaquetLocal : paquet du bus local, empreinte canonique calculee.
func NouveauPaquetLocal(id, tour, depart, arrivee, intention, payload, horodatage string) (PaquetCoordLocal, error) {
	if !EstRoleProcess(depart) || !EstRoleProcess(arrivee) {
		return PaquetCoordLocal{}, &ErrPaquetInvalide{Motif: "depart/arrivee doivent etre role@process"}
	}
	if !intentionsValides[intention] {
		return PaquetCoordLocal{}, &ErrPaquetInvalide{Motif: "intention inconnue : " + intention}
	}
	if !EstUUIDv7(id) {
		return PaquetCoordLocal{}, &ErrPaquetInvalide{Motif: "id doit etre un UUID v7 canonique"}
	}
	if horodatage == "" {
		return PaquetCoordLocal{}, &ErrPaquetInvalide{Motif: "horodatage requis (ISO 8601)"}
	}
	if err := verifierGouvernance(depart, arrivee, intention); err != nil {
		return PaquetCoordLocal{}, err
	}
	return PaquetCoordLocal{
		ID:         id,
		Tour:       tour,
		Depart:     depart,
		Arrivee:    arrivee,
		Intention:  intention,
		Empreinte:  EmpreinteLocale(id, tour, depart, arrivee, intention, payload),
		Horodatage: horodatage,
		Payload:    payload,
	}, nil
}

// DepotLocal : paquet Net arrive -> paquet du bus local. Le transport Net
// ne porte pas d'intention (v0.5.4 13.2.5) : la couche locale qui recoit
// l'affirme ; vocabulaire ferme, fail-closed.
func DepotLocal(p Paquet, intention, horodatage string) (PaquetCoordLocal, error) {
	if !EstRoleProcess(p.De.ServiceID) || !EstRoleProcess(p.Vers.ServiceID) {
		return PaquetCoordLocal{}, &ErrPaquetInvalide{Motif: "ServiceID doit etre role@process (v0.5.4)"}
	}
	if !intentionsValides[intention] {
		return PaquetCoordLocal{}, &ErrPaquetInvalide{Motif: "intention inconnue : " + intention}
	}
	if horodatage == "" {
		return PaquetCoordLocal{}, &ErrPaquetInvalide{Motif: "horodatage requis (ISO 8601)"}
	}
	loc := PaquetCoordLocal{
		ID:         p.ID,
		Tour:       p.Passage,
		Depart:     p.De.ServiceID,
		Arrivee:    p.Vers.ServiceID,
		Intention:  intention,
		Horodatage: horodatage,
		Payload:    p.Corps,
	}
	if err := verifierGouvernance(loc.Depart, loc.Arrivee, intention); err != nil {
		return loc, err
	}
	loc.Empreinte = EmpreinteLocale(loc.ID, loc.Tour, loc.Depart, loc.Arrivee, loc.Intention, loc.Payload)
	return loc, nil
}

// SortieLocale : paquet du bus local -> paquet Net. Resolution canonique
// par l'annuaire (adresse abregee -> NetworkID/OrganizationID/NodeID) ;
// empreinte verifiee ; emetteur coherents avec le depart ; genre = transport.
func SortieLocale(loc PaquetCoordLocal, ann *Annuaire, emetteur Adresse, genre, reponseA string) (Paquet, error) {
	if loc.Empreinte != EmpreinteLocale(loc.ID, loc.Tour, loc.Depart, loc.Arrivee, loc.Intention, loc.Payload) {
		return Paquet{}, ErrEmpreinteInvalide
	}
	vers, err := ann.Resoudre(loc.Arrivee)
	if err != nil {
		return Paquet{}, err
	}
	if emetteur.ServiceID != loc.Depart {
		return Paquet{}, ErrDeInterdit
	}
	if !genresValides[genre] {
		return Paquet{}, &ErrPaquetInvalide{Motif: "genre de transport inconnu : " + genre}
	}
	if reponseA != "" && !EstUUIDv7(reponseA) {
		return Paquet{}, &ErrPaquetInvalide{Motif: "ReponseA doit etre un UUID v7 canonique"}
	}
	return Paquet{
		Version:  Version,
		ID:       loc.ID,
		ReponseA: reponseA,
		Passage:  loc.Tour,
		De:       emetteur,
		Vers:     vers,
		Genre:    genre,
		Corps:    loc.Payload,
	}, nil
}
