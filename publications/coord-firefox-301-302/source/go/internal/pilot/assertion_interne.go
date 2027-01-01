// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package pilot

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"time"

	"coordengine/internal/manager/mission"
)

// AvecCleAssertionFichier arme la passerelle comme SIGNATAIRE des assertions
// mission-firefox (issue #299) : fichier contenant la clé privée Ed25519 en
// hex (64 octets), mode 0600, jamais journalisée. Sans cette clé, la route
// /internal/assertion refuse (503 fail closed).
func AvecCleAssertionFichier(chemin string) Option {
	return func(s *Service) {
		brut, err := os.ReadFile(strings.TrimSpace(chemin))
		if err != nil {
			return
		}
		b, err := hex.DecodeString(strings.TrimSpace(string(brut)))
		if err != nil || len(b) != ed25519.PrivateKeySize {
			return
		}
		s.cleAssertion = ed25519.PrivateKey(b)
	}
}

type demandeAssertion struct {
	OwnerID       string         `json:"owner_id"` // ignoré si divergent : le propriétaire est dérivé du jeton
	Cle           string         `json:"cle_idempotence"`
	Configuration map[string]any `json:"configuration"` // configuration COMPLÈTE
	Operation     string         `json:"operation"`
}

// assertionInterne : POST /internal/assertion (loopback). Authentification par
// JETON CLIENT Firefox (X-Coord-Client-Token) : jeton inconnu ou révoqué ->
// 401, aucune assertion. Le propriétaire est DÉTERMINÉ CÔTÉ SERVEUR via la
// carte protégée empreinte_jeton -> owner_id ; un owner_id du corps divergent
// -> 403. L'empreinte JCS de la configuration complète est recalculée et
// vérifiée avant signature. Seule la passerelle signe.
func (s *Service) assertionInterne(w http.ResponseWriter, r *http.Request) {
	if s.cleAssertion == nil {
		http.Error(w, "cle de signature non configurée (503)", http.StatusServiceUnavailable)
		return
	}
	wRec := httptest.NewRecorder()
	proprietaire, ok := s.authClientV2(wRec, r)
	if !ok {
		w.WriteHeader(wRec.Code)
		w.Write(wRec.Body.Bytes())
		return
	}
	var d demandeAssertion
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		http.Error(w, "corps invalide (400)", http.StatusBadRequest)
		return
	}
	if d.Cle == "" || len(d.Configuration) == 0 {
		http.Error(w, "cle_idempotence et configuration requis (400)", http.StatusBadRequest)
		return
	}
	if d.OwnerID != "" && d.OwnerID != proprietaire {
		http.Error(w, "propriétaire divergent de l'identifié (403)", http.StatusForbidden)
		return
	}
	if d.Operation != "mission-firefox.open" && d.Operation != "mission-firefox.lookup" {
		http.Error(w, "operation refusee (400)", http.StatusBadRequest)
		return
	}
	// Empreinte complète de la configuration, recalculée côté serveur (JCS).
	emp, err := mission.EmpreinteCanonique(d.Configuration)
	if err != nil {
		http.Error(w, "empreinte incalculable (400)", http.StatusBadRequest)
		return
	}
    // Le même registre persistant est monté en lecture seule côté passerelle.
    // Sans registre vérifiable, aucune assertion n'est émise.
    if err := mission.AutoriserSignature(os.Getenv("COORD_MISSION_FIREFOX_REGISTRE"), proprietaire, d.Cle, emp, d.Operation); err != nil {
        http.Error(w, "reservation non autorisee ou registre indisponible (403)", http.StatusForbidden)
        return
    }
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		http.Error(w, "uuid indisponible (500)", http.StatusInternalServerError)
		return
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	charge := mission.ChargeAssertion{
		OwnerID:    proprietaire,
		Cle:        d.Cle,
		Empreinte:  emp,
		Audience:   "coordinatrice@systeme",
		Operation:  d.Operation,
		RequestID:  hex.EncodeToString(b[:8]) + "-" + hex.EncodeToString(b[8:10]) + "-" + hex.EncodeToString(b[10:12]) + "-" + hex.EncodeToString(b[12:14]) + "-" + hex.EncodeToString(b[14:]),
		ExpireLe:   time.Now().UTC().Add(time.Hour).Format(time.RFC3339),
	}
	signe, err := mission.SignerAssertion(s.cleAssertion, charge)
	if err != nil {
		http.Error(w, "signature indisponible (500)", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(map[string]string{"assertion": signe})
}

