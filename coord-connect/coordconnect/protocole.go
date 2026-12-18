// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordconnect

import "encoding/json"

// Interface locale du mode déporté (T4), SPEC-COORD-CONNECT v0.6.2 §4.
//
// Cadrage des requêtes : une requête locale est UN objet JSON par ligne
// (LF final), réponses symétriques un objet JSON par ligne. Les octets
// au-delà de LimiteRequete sont refusés (E_LIMITE) et la connexion est
// fermée (fail-closed, aucune accumulation).
//
// Authentification : la PREMIÈRE requête doit être {"op":"auth"} et porter
// le jeton client (fichier 0600, fail-closed à l'ouverture du démon) et
// l'identité applicative servie. Comparaison en temps constant. Toute
// requête avant authentification, tout jeton invalide et toute identité
// non servie refusent ET ferment la connexion. Le jeton n'est JAMAIS
// reproduit dans une réponse, une erreur ou un journal (R6).
//
// Identité : le démon sert exactement l'identité (depart) de sa session.
// Une identité applicative ne peut jamais émettre pour une autre : le
// champ identite de auth doit être identique au depart configuré, aucune
// requête ne peut surcharger le départ des paquets émis.
//
// Erreurs : codes locaux E_AUTH, E_IDENTITE, E_REQUETE, E_LIMITE,
// E_TRANSPORT, E_INCERTAIN. Ils sont propres à l'interface locale et
// ne créent AUCUN nouveau code filaire ; les erreurs distantes restent
// exposées via statut/code de la réponse.

// LimiteRequete : taille maximale d'une requête locale, alignée sur le
// plafond Net d'une trame complète (65 535 octets, en-tête et CRC inclus).
const LimiteRequete = 65535

// Codes d'erreur locaux de l'interface déportée.
const (
	ErrLocaleAuth      = "E_AUTH"      // jeton absent ou invalide
	ErrLocaleIdentite  = "E_IDENTITE"  // identité non servie par ce démon
	ErrLocaleRequete   = "E_REQUETE"   // requête mal cadrée ou op inconnue
	ErrLocaleLimite    = "E_LIMITE"    // requête au-delà de la limite d'octets
	ErrLocaleTransport = "E_TRANSPORT" // échange réseau COORD échoué
	ErrLocaleIncertain = "E_INCERTAIN" // émission interrompue, reprise requise
)

// requeteLocale : une requête de l'application raccordée. Op :
// "auth" (jeton, identite), "appel" (arrivee, operation, params, delai_ms),
// "info" (arrivee, payload), "etat" (arrivee, request_id), "reprendre",
// "en_attente", "fermer".
type requeteLocale struct {
	Op        string          `json:"op"`
	ID        string          `json:"id,omitempty"`
	Identite  string          `json:"identite,omitempty"`
	Jeton     string          `json:"jeton,omitempty"`
	Arrivee   string          `json:"arrivee,omitempty"`
	Operation string          `json:"operation,omitempty"`
	Params    json.RawMessage `json:"params,omitempty"`
	Payload   string          `json:"payload,omitempty"`
	RequestID string          `json:"request_id,omitempty"`
	DelaiMs   int64           `json:"delai_ms,omitempty"`
}

// reponseLocale : réponse symétrique, corrélée par id. Le jeton client
// n'y figure jamais (R6 : aucune fuite de secret).
type reponseLocale struct {
	ID        string            `json:"id,omitempty"`
	OK        bool              `json:"ok"`
	Erreur    string            `json:"erreur,omitempty"`
	Detail    string            `json:"detail,omitempty"`
	RequestID string            `json:"request_id,omitempty"`
	Statut    string            `json:"statut,omitempty"`
	Code      string            `json:"code,omitempty"`
	Resultat  json.RawMessage   `json:"resultat,omitempty"`
	EnAttente []string          `json:"en_attente,omitempty"`
	Reprises  []resultatReprise `json:"reprises,omitempty"`
}

// resultatReprise : issue d'une entrée rejouée par l'op "reprendre".
type resultatReprise struct {
	RequestID string          `json:"request_id"`
	Statut    string          `json:"statut"`
	Code      string          `json:"code,omitempty"`
	Resultat  json.RawMessage `json:"resultat,omitempty"`
}
