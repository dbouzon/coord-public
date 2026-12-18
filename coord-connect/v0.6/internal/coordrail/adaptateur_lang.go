// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordrail

// Adaptateur Lang–TCC (patch SPEC-PATCH-COORD-NET-TCC-01 §7.C) : branche un
// Bus COORD Lang derrière un connecteur Net v2. Le reçu d'admission ne part
// qu'après le résultat d'admission ; la corrélation se fait par id et
// empreinte Lang, stables à la réémission après reconnexion.

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"sync"

	"github.com/dbouzon/coord-public/coord-connect/v0.6/internal/coordlang"
)

// Statuts du reçu d'admission (contrat Lang figé) et code OK.
const (
	StatutAccepté   = "ACCEPTED"
	StatutDéjàAdmis = "ALREADY_ADMITTED"
	StatutRejeté    = "REJECTED"
	StatutInconnu   = "UNKNOWN"
	CodeOK          = "OK"
	CodeInconnu     = "UNKNOWN"
	IntentionInfo   = coordlang.IntentionInfo
	// TypeAdmission : type figé du reçu d'admission (spec Lang–TCC).
	TypeAdmission = "coord.lang.admission.v1"
)

// ReçuAdmission : charge JSON du reçu, schéma figé de la spec Lang–TCC :
// {type, packet_id, packet_fingerprint, status, code}.
type ReçuAdmission struct {
	Type              string `json:"type"`
	PacketID          string `json:"packet_id"`
	PacketFingerprint string `json:"packet_fingerprint"`
	Status            string `json:"status"`
	Code              string `json:"code"`
}

// AdaptateurLang : un Bus et le secret émetteur utilisé pour Bus.Deposer.
// livrés mémorise, pour ce processus, les id dont la remise est achevée :
// une ligne du registre seule ne prouve pas une remise complète (§5).
type AdaptateurLang struct {
	Bus    *coordlang.Bus
	Secret string

	mu     sync.Mutex
	livrés map[string]string // id -> empreinte, remise achevée dans ce processus
}

// NouveauAdaptateurLang : branche l'adaptateur sur un bus existant.
func NouveauAdaptateurLang(bus *coordlang.Bus, secret string) *AdaptateurLang {
	return &AdaptateurLang{Bus: bus, Secret: secret, livrés: map[string]string{}}
}

func reçuJSON(id, empreinte, statut, code string) ([]byte, bool) {
	raw, err := json.Marshal(ReçuAdmission{
		Type: TypeAdmission, PacketID: id, PacketFingerprint: empreinte, Status: statut, Code: code,
	})
	if err != nil {
		return nil, false
	}
	return raw, true
}

// décoderJSONStrict : décodage JSON fail-closed du paquet Lang — un seul
// objet racine, aucune clé dupliquée, aucun octet après l'objet.
func décoderJSONStrict(payload []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(payload))
	t, err := dec.Token()
	if err != nil {
		return err
	}
	if d, ok := t.(json.Delim); !ok || d != '{' {
		return errors.New("paquet : objet JSON racine attendu")
	}
	vus := map[string]bool{}
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return err
		}
		cle, ok := kt.(string)
		if !ok {
			return errors.New("paquet : clé non textuelle")
		}
		if vus[cle] {
			return errors.New("paquet : clé JSON dupliquée")
		}
		vus[cle] = true
		var brut json.RawMessage
		if err := dec.Decode(&brut); err != nil {
			return err
		}
	}
	if _, err := dec.Token(); err != nil { // '}' fermant
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		return errors.New("paquet : octets après l'objet")
	}
	return json.Unmarshal(payload, v)
}

// Traiter : traite la charge JSON d'une demande INFO et rend celle du reçu.
// ok=false signifie « fermer la connexion sans reçu » (§9.2 : données de
// corrélation illisibles).
func (a *AdaptateurLang) Traiter(payload []byte) (reçu []byte, ok bool) {
	var p coordlang.Paquet
	if err := décoderJSONStrict(payload, &p); err != nil {
		return nil, false
	}
	if p.ID == "" || p.Empreinte == "" {
		return nil, false // paquet non identifiable : fermeture sans reçu
	}
	// La concordance opcode / intention est vérifiée par l'appelant, qui connaît
	// l'opcode de la trame (boucle Net et AdaptateurAppel), avant cet appel.
	emp, connu, err := a.Bus.EmpreinteEnregistrée(p.ID)
	if err != nil {
		return nil, false // fail-closed
	}
	if connu {
		if emp != p.Empreinte {
			// id déjà accepté avec une autre empreinte (§6 Lang).
			return reçuJSON(p.ID, p.Empreinte, StatutRejeté, coordlang.CodeIDConflit)
		}
		a.mu.Lock()
		livré := a.livrés[p.ID] == p.Empreinte
		a.mu.Unlock()
		if livré {
			// preuve d'admission achevée : une seule remise, pas de nouvel appel au bus.
			return reçuJSON(p.ID, p.Empreinte, StatutDéjàAdmis, CodeOK)
		}
		// seule l'inscription SQLite subsiste : issue indéterminée (§9.3).
		return reçuJSON(p.ID, p.Empreinte, StatutInconnu, CodeInconnu)
	}
	_, rejet := a.Bus.Deposer(p, a.Secret, p.LangVersion)
	if rejet != nil {
		return reçuJSON(p.ID, p.Empreinte, StatutRejeté, rejet.Code)
	}
	a.mu.Lock()
	a.livrés[p.ID] = p.Empreinte
	a.mu.Unlock()
	return reçuJSON(p.ID, p.Empreinte, StatutAccepté, CodeOK)
}
