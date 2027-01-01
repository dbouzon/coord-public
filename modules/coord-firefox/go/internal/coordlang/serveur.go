// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordlang

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

// Serveur HTTP du bus v0.6 (spec §5) : loopback uniquement, rejets en JSON
// {"code":...} avec le HTTP exact, 202 sans corps a l'acceptation, /metrics
// sur un listener loopback separe.

// Serveur : Handler principal (API) + Handler metrics.
type Serveur struct {
	Bus     *Bus
	handler http.Handler
	metrics http.Handler
}

// NouveauServeur construit le routeur de l'API.
func NouveauServeur(b *Bus) *Serveur {
	s := &Serveur{Bus: b}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/paquets", s.deposer)
	mux.HandleFunc("/v1/boite", s.boite)
	mux.HandleFunc("/v1/paquets/", s.ack) // POST /v1/paquets/{id}/ack
	s.handler = mux
	s.metrics = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write([]byte(b.Compteurs().MetricsText()))
	})
	return s
}

// ServeHTTP : l'API ne repond qu'en loopback (§5), verifie au demarrage.
func (s *Serveur) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.handler.ServeHTTP(w, r)
}

// MetricsHandler : a monter sur un listener loopback separe (§10).
func (s *Serveur) MetricsHandler() http.Handler { return s.metrics }

// bearer extrait le secret de l'en-tete Authorization.
func bearer(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if strings.HasPrefix(h, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
	}
	return ""
}

// repondreRejet : JSON {"code":...} + HTTP exact. Toujours tracer le rejet
// cote tour (compteur), jamais cote registre (§6).
func (s *Serveur) repondreRejet(w http.ResponseWriter, rj *Rejet, process string, tour int64) {
	if rj == nil {
		return
	}
	if s.Bus.Compteurs() != nil {
		s.Bus.Compteurs().Incr("rejets", process, tour, rj.Code, "")
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(rj.HTTP)
	json.NewEncoder(w).Encode(map[string]string{"code": rj.Code})
}

// deposer : POST /v1/paquets -> 202 sans corps, ou rejet JSON (§5, §6).
func (s *Serveur) deposer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "methode non admise", http.StatusMethodNotAllowed)
		return
	}
	secret := bearer(r)
	body := http.MaxBytesReader(w, r.Body, TailleMaxPaquet)
	var p Paquet
	dec := json.NewDecoder(body)
	if err := dec.Decode(&p); err != nil {
		var tropGros *http.MaxBytesError
		if errors.As(err, &tropGros) {
			s.repondreRejet(w, RejetPayloadTropGros(), "", 0)
			return
		}
		// Indecodable ou JSON tronque : FORMAT_INVALIDE, jamais un 400 flou.
		s.repondreRejet(w, RejetFormatInvalide(), "", 0)
		return
	}
	statut, rj := s.Bus.Deposer(p, secret, r.Header.Get("X-Coord-Lang-Version"))
	if rj != nil {
		s.repondreRejet(w, rj, p.ProcessArrivee(), p.Tour)
		return
	}
	// 202 sans corps ; EN_RETARD est un statut de livraison, pas un rejet.
	w.Header().Set("X-Coord-Statut", statut)
	w.WriteHeader(http.StatusAccepted)
}

// boite : GET /v1/boite?adresse=role@process -> 200 {paquet,statut} ou 204 (§5).
func (s *Serveur) boite(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "methode non admise", http.StatusMethodNotAllowed)
		return
	}
	adresse := r.URL.Query().Get("adresse")
	secret := bearer(r)
	l, rj := s.Bus.Boite(adresse, secret)
	if rj != nil {
		s.repondreRejet(w, rj, adresse, 0)
		return
	}
	if l.Statut == "" && l.Paquet.ID == "" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(l)
}

// ack : POST /v1/paquets/{id}/ack?adresse= -> 200, 403, 404 ou 409 (§5, r3).
func (s *Serveur) ack(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "methode non admise", http.StatusMethodNotAllowed)
		return
	}
	reste := strings.TrimPrefix(r.URL.Path, "/v1/paquets/")
	morceaux := strings.Split(reste, "/")
	if len(morceaux) != 2 || morceaux[1] != "ack" {
		http.NotFound(w, r)
		return
	}
	id := morceaux[0]
	adresse := r.URL.Query().Get("adresse")
	date,rj := s.Bus.AckDate(adresse,id,bearer(r))
    if rj != nil {
		s.repondreRejet(w, rj, adresse, 0)
		return
	}
    w.Header().Set("X-Coord-Ack-Le",date)
    w.WriteHeader(http.StatusOK)
}

