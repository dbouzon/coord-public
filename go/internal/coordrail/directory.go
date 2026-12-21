// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordrail

// Adaptateur Rail DIRECTORY (SPEC-COORD-ANNUAIRE-01 §7, Lot C de la mission
// M-COORD-MANAGER-ANNUAIRE-01, issue #158) : expose le service Annuaire commun
// au profil Rail (extension coord.directory.rail.v1). Le présentateur local
// ("REQ DIRECTORY", "ANS #n VIA DIRECTORY") est consommé ici ; sur le fil, le
// moteur Rail encode la trame en UTF-8 dans TCC profil 0x02, opcode TRAME,
// PAYLOAD_FORMAT 0x01. Le plafond Rail de trame reste applicable.
// Aucun réseau, aucun secret, aucune modification des protocoles figés.

import (
	"encoding/json"
	"fmt"
	"strings"

	"coordengine/internal/annuaire"
)

const (
	ExtensionRail = "coord.directory.rail.v1"
	CommandeREQ   = "REQ DIRECTORY"
	// TailleRequêteMax : charge utile JSON max d une requête DIRECTORY.
	// Le plafond de trame TCC Rail (5710 octets) domine sur le fil ; ici nous
	// bornons la charge seule, le reste de la trame étant réservé aux en-têtes.
	TailleRequêteMax = 5120
)

// RequêteDirectory : charge JSON d une requête DIRECTORY (§6/§7). Les champs
// sont les mêmes que le contrat commun ; l extension fait foi du profil.
type RequêteDirectory struct {
	annuaire.Requete
}

// TraiterDirectory : corps REQ (une ligne JSON, extension
// coord.directory.rail.v1) -> corps ANS (une ligne JSON). Fail-closed : toute
// anomalie -> INVALID_REQUEST, jamais d interprétation implicite.
func TraiterDirectory(a *annuaire.Annuaire, corps, requestID, requester string) (string, bool) {
	if len(corps) > TailleRequêteMax {
		return ErreurDirectory(requestID, annuaire.CodeInvalidRequest, "charge DIRECTORY trop volumineuse"), true
	}
	if strings.ContainsAny(corps, "\n\r") {
		return ErreurDirectory(requestID, annuaire.CodeInvalidRequest, "le corps DIRECTORY est une seule ligne JSON"), true
	}
	var sonde struct {
		Extension string `json:"extension"`
	}
	if err := json.Unmarshal([]byte(corps), &sonde); err != nil || sonde.Extension != ExtensionRail {
		return ErreurDirectory(requestID, annuaire.CodeInvalidRequest, "extension requise : "+ExtensionRail), true
	}
	// Le service commun valide et traite ; l extension rail est traduite en
	// interne vers le profil commun sans toucher au fil Lang.
	réq, err := annuaire.DecodeRequete(strings.Replace(corps, ExtensionRail, annuaire.Extension, 1))
	if err != nil {
		if ea, ok := err.(*annuaire.ErreurAnnuaire); ok {
			return ErreurDirectory(requestID, ea.Code, ea.Motif), true
		}
		return ErreurDirectory(requestID, annuaire.CodeInvalidRequest, "payload non annuaire"), true
	}
	réq.Extension = annuaire.Extension
	payload, _ := a.TraiterDemande(payloadJSON(réq), requestID, requester)
	// réponse du service commun, reflétée au profil rail (§7 : l ANS porte
	// l extension coord.directory.rail.v1)
	var rep map[string]any
	if err := json.Unmarshal([]byte(payload), &rep); err != nil {
		return ErreurDirectory(requestID, annuaire.CodeInvalidRequest, "réponse incohérente"), true
	}
	rep["extension"] = ExtensionRail
	b, _ := json.Marshal(rep)
	return string(b), true
}

// payloadJSON : ré-encode la requête validée (lignes strictes conservées).
func payloadJSON(r annuaire.Requete) string {
	b, _ := json.Marshal(r)
	return string(b)
}

// ErreurDirectory : réponse d erreur en une ligne JSON (§6).
func ErreurDirectory(requestID, code, motif string) string {
	b, _ := json.Marshal(map[string]string{
		"extension":  ExtensionRail,
		"request_id": requestID,
		"code":       code,
		"motif":      motif,
	})
	return string(b)
}

// PresentateurREQ : présentateur local consommé par l adaptateur (§7).
// ">TO" est avalé par le bus Rail ; jamais retransmis.
func PresentateurREQ(destinataire string) string {
	return fmt.Sprintf(">TO %s\nREQ DIRECTORY\n.", destinataire)
}

// PresentateurANS : réponse attendue côté Rail, # et VIA attribués par le
// moteur de session (§7).
func PresentateurANS(numéro int, auteur string) string {
	return fmt.Sprintf("ANS #%d VIA %s\n.\n.", numéro, auteur)
}
