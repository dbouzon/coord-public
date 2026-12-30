// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordlang

import "fmt"

// Codes de rejet (§6) et leur HTTP exact. Jamais un 400 generique a la place.
const (
	CodeEmetteurNonAutorise  = "EMETTEUR_NON_AUTORISE"  // 401 ou 403
	CodeVersionLangInconnue  = "VERSION_LANG_INCONNUE"  // 400
	CodeFormatInvalide       = "FORMAT_INVALIDE"        // 400
	CodePayloadTropGros      = "PAYLOAD_TROP_GROS"      // 413
	CodeIntentionInconnue    = "INTENTION_INCONNUE"     // 400
	CodeEmpreinteInvalide    = "EMPREINTE_INVALIDE"     // 400
	CodeEmpreinteAlgoInconnu = "EMPREINTE_ALGO_INCONNU" // 400
	CodeDuplicateID          = "DUPLICATE_ID"           // 409
	CodeIDConflit            = "ID_CONFLIT"             // 409
	CodeTourInvalide         = "TOUR_INVALIDE"          // 409
	CodeAdresseInconnue      = "ADRESSE_INCONNUE"       // 404
	CodeDestinataireAbsent   = "DESTINATAIRE_ABSENT"    // 409
	CodeDiffusionLimitee     = "DIFFUSION_LIMITEE"      // 429
	CodeVersionLangNonFigee  = "VERSION_LANG_NON_FIGEE" // 403
	CodeAckIdInconnu         = "ACK_ID_INCONNU"         // 404
	CodeAckDejaFait          = "ACK_DEJA_FAIT"          // 409
)

// Rejet : un rejet n'est jamais livre, sa trace reste cote tour.
type Rejet struct {
	Code string
	HTTP int
}

func (r *Rejet) Error() string { return fmt.Sprintf("rejet %s (HTTP %d)", r.Code, r.HTTP) }

func rejeter(code string, http int) *Rejet { return &Rejet{Code: code, HTTP: http} }

func RejetEmetteurNonAutorise401() *Rejet { return rejeter(CodeEmetteurNonAutorise, 401) }
func RejetEmetteurNonAutorise403() *Rejet { return rejeter(CodeEmetteurNonAutorise, 403) }
func RejetVersionLangInconnue() *Rejet    { return rejeter(CodeVersionLangInconnue, 400) }
func RejetVersionLangNonFigee() *Rejet    { return rejeter(CodeVersionLangNonFigee, 403) }
func RejetFormatInvalide() *Rejet         { return rejeter(CodeFormatInvalide, 400) }
func RejetPayloadTropGros() *Rejet        { return rejeter(CodePayloadTropGros, 413) }
func RejetIntentionInconnue() *Rejet      { return rejeter(CodeIntentionInconnue, 400) }
func RejetEmpreinteInvalide() *Rejet      { return rejeter(CodeEmpreinteInvalide, 400) }
func RejetAlgoInconnu() *Rejet            { return rejeter(CodeEmpreinteAlgoInconnu, 400) }
func RejetDuplicateID() *Rejet            { return rejeter(CodeDuplicateID, 409) }
func RejetIDConflit() *Rejet              { return rejeter(CodeIDConflit, 409) }
func RejetTourInvalide() *Rejet           { return rejeter(CodeTourInvalide, 409) }
func RejetAdresseInconnue() *Rejet        { return rejeter(CodeAdresseInconnue, 404) }
func RejetDestinataireAbsent() *Rejet     { return rejeter(CodeDestinataireAbsent, 409) }
func RejetDiffusionLimitee() *Rejet       { return rejeter(CodeDiffusionLimitee, 429) }
func RejetAckIdInconnu() *Rejet           { return rejeter(CodeAckIdInconnu, 404) }
func RejetAckDejaFait() *Rejet            { return rejeter(CodeAckDejaFait, 409) }


// RejetStockage signale un echec du registre durable.
func RejetStockage() *Rejet { return &Rejet{Code: "STOCKAGE_INDISPONIBLE", HTTP: 500} }
