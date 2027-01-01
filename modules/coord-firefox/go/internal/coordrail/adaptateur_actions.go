// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordrail

// Adaptateur d'actions Lang (contrat C, SPEC-COORD-LANG-C-01) : sert les
// actions deposer_lot / boite_lot / ack sur la voie TCC DEMANDE, au-dessus
// de l'admission Lang (reçu d'admission INFO corrélé). C'est le pendant Go
// du host Python coord_lang_c.traiter_demande + hote_lang_c : le connecteur
// coord-linear (#286) de production s'y branche sans aucun pont.
//
// Statuts de dépôt : DEPOSE (nouveau), DOUBLON (même id + même empreinte,
// y compris après crash : issue UNKNOWN du jalon 1), CONFLIT (même id,
// empreinte différente), REFUS (rejet d'admission). ACK : ACQUITTE avec
// ack_le = date durable du premier acquittement (retournée à chaque rejeu),
// ou REFUSE avec le code de rejet.

import (
	"encoding/json"

	"coordengine/internal/coordlang"
)

// AdaptateurActions : bus + résolution machine -> jeton (secret d'admission).
type AdaptateurActions struct {
	Bus   *coordlang.Bus
	Jeton func(machine string) (string, bool) // machine -> secret émetteur
}

// NouveauAdaptateurActions : branche l'adaptateur d'actions sur un bus.
func NouveauAdaptateurActions(bus *coordlang.Bus, jeton func(machine string) (string, bool)) *AdaptateurActions {
	return &AdaptateurActions{Bus: bus, Jeton: jeton}
}

// traiter : point d'entrée par trame DEMANDE. Retourne le reçu d'admission
// (trame INFO {"status":"ACCEPTED"}) et la trame retour applicative.
func (a *AdaptateurActions) traiter(t TrameTCC, machine string) (reçu []byte, rep *RéponseAppel, ok bool) {
	if t.Opcode != OpDemande {
		return nil, nil, false
	}
	secret, okJeton := a.Jeton(machine)
	if !okJeton {
		return nil, nil, false // machine inconnue : fermeture sans reçu
	}
	var req map[string]json.RawMessage
	if err := décoderJSONStrict(t.Payload, &req); err != nil {
		return nil, nil, false
	}
	var requestID, action string
	if err := json.Unmarshal(req["request_id"], &requestID); err != nil || requestID == "" {
		return nil, nil, false
	}
	if err := json.Unmarshal(req["action"], &action); err != nil {
		return nil, nil, false
	}
	repMap := map[string]any{"request_id": requestID}
	switch action {
	case "deposer_lot":
		var paquets []json.RawMessage
		if err := json.Unmarshal(req["paquets"], &paquets); err != nil || len(paquets) < 1 || len(paquets) > 64 {
			return nil, nil, false
		}
		if len(req) != 3 { // request_id, action, paquets
			return nil, nil, false
		}
		ad := NouveauAdaptateurLang(a.Bus, secret)
		statuts := make([]string, 0, len(paquets))
		for _, brut := range paquets {
			statuts = append(statuts, statutAdmission(ad, brut))
		}
		repMap["statuts"] = statuts
	case "boite_lot":
		var adresse string
		var n int
		if err := json.Unmarshal(req["adresse"], &adresse); err != nil {
			return nil, nil, false
		}
		if err := json.Unmarshal(req["n"], &n); err != nil || n < 1 || n > 64 {
			return nil, nil, false
		}
		if len(req) != 4 { // request_id, action, adresse, n
			return nil, nil, false
		}
		l, rj := a.Bus.Boite(adresse, secret)
		if rj != nil {
			repMap["erreur"] = rj.Code
			repMap["livres"] = []any{}
		} else if l.Paquet.ID == "" {
			repMap["livres"] = []any{}
		} else {
			repMap["livres"] = []any{map[string]any{"id": l.Paquet.ID, "paquet": l.Paquet}}
		}
	case "ack":
		var adresse, ident string
		if err := json.Unmarshal(req["adresse"], &adresse); err != nil {
			return nil, nil, false
		}
		if err := json.Unmarshal(req["ident"], &ident); err != nil || ident == "" {
			return nil, nil, false
		}
		if len(req) != 4 { // request_id, action, adresse, ident
			return nil, nil, false
		}
		date, rj := a.Bus.AckDate(adresse, ident, secret)
		if rj != nil {
			repMap["statut"] = "REFUSE"
			repMap["code"] = rj.Code
		} else {
			repMap["statut"] = "ACQUITTE"
			repMap["ack_le"] = date // date du premier ACK, stable au rejeu
		}
	default:
		return nil, nil, false
	}
	rawReçu, err := json.Marshal(map[string]string{"status": "ACCEPTED"})
	if err != nil {
		return nil, nil, false
	}
	rawRep, err := json.Marshal(repMap)
	if err != nil {
		return nil, nil, false
	}
	return rawReçu, &RéponseAppel{Opcode: OpInfo, Payload: rawRep}, true
}

// statutAdmission : traduit le reçu d'admission Lang en statut contrat C.
func statutAdmission(ad *AdaptateurLang, brut json.RawMessage) string {
	r, ok := ad.Traiter(brut)
	if !ok {
		return "REFUS"
	}
	var recu ReçuAdmission
	if err := json.Unmarshal(r, &recu); err != nil {
		return "REFUS"
	}
	switch recu.Status {
	case StatutAccepté:
		return "DEPOSE"
	case StatutDéjàAdmis, StatutInconnu:
		return "DOUBLON"
	case StatutRejeté:
		if recu.Code == coordlang.CodeIDConflit {
			return "CONFLIT"
		}
		return "REFUS"
	}
	return "REFUS"
}
