// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordnet

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

// Hub : API HTTP du coordhub (spec v0.41 T3). Pendant le développement :
// loopback uniquement (127.0.0.1) ; la mise en service TLS (Caddy) est une
// décision du pilote, hors périmètre. Toutes les routes exigent
// « Authorization: Bearer <jeton> » (401 sinon) ; aucun jeton n'est journalisé.
type Hub struct {
	reg       *Registre
	delaiPoll time.Duration // attente longue du poll (30 s, T3)
	mux       *http.ServeMux
}

// NouveauHub : construit le hub sur son registre. delaiPoll <= 0 => 30 s.
func NouveauHub(reg *Registre, delaiPoll time.Duration) *Hub {
	if delaiPoll <= 0 {
		delaiPoll = 30 * time.Second
	}
	h := &Hub{reg: reg, delaiPoll: delaiPoll, mux: http.NewServeMux()}
	h.mux.HandleFunc("GET /v1/paquets/suivant", h.avecAuth(h.suivant))
	h.mux.HandleFunc("POST /v1/paquets/{id}/ack", h.avecAuth(h.ack))
	h.mux.HandleFunc("POST /v1/reponses", h.avecAuth(h.reponses))
	h.mux.HandleFunc("GET /v1/blocs/{sha256}", h.avecAuth(h.bloc))
	return h
}

// Handler : handler HTTP (httptest en loopback, ou ListenAndServe).
func (h *Hub) Handler() http.Handler { return h.mux }

func ecrireJSON(w http.ResponseWriter, code int, v map[string]string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// avecAuth : extrait et vérifie le jeton Bearer ; injecte le nom du nœud.
// 401 fail-closed, sans jamais révéler ni journaliser le jeton.
func (h *Hub) avecAuth(suivant func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if !strings.HasPrefix(auth, "Bearer ") {
			ecrireJSON(w, http.StatusUnauthorized, map[string]string{"erreur": "jeton Bearer requis"})
			return
		}
		jeton := strings.TrimPrefix(auth, "Bearer ")
		nom, err := h.reg.Authentifier(jeton)
		if err != nil {
			ecrireJSON(w, http.StatusUnauthorized, map[string]string{"erreur": "jeton refusé"})
			return
		}
		suivant(w, r, nom)
	}
}

// suivant : GET /v1/paquets/suivant — attente longue (30 s) d'un paquet
// EN_ATTENTE adressé au nœud. 200 + CBOR (application/cbor), ou 204.
func (h *Hub) suivant(w http.ResponseWriter, r *http.Request, nom string) {
	deadline := time.Now().Add(h.delaiPoll)
	for {
		brut, ok, err := h.reg.ProchainPaquet(nom)
		if err != nil {
			ecrireJSON(w, http.StatusInternalServerError, map[string]string{"erreur": "registre indisponible"})
			return
		}
		if ok {
			w.Header().Set("Content-Type", "application/cbor")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(brut)
			return
		}
		if time.Now().After(deadline) {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// ack : POST /v1/paquets/{id}/ack — 200, 404 (inconnu), 409 (état incompatible).
func (h *Hub) ack(w http.ResponseWriter, r *http.Request, nom string) {
	err := h.reg.AckPaquet(nom, r.PathValue("id"))
	switch {
	case errors.Is(err, ErrPaquetInconnu):
		ecrireJSON(w, http.StatusNotFound, map[string]string{"erreur": "paquet inconnu"})
	case errors.Is(err, ErrConflit):
		ecrireJSON(w, http.StatusConflict, map[string]string{"erreur": "paquet non PRIS par ce noeud"})
	case err != nil:
		ecrireJSON(w, http.StatusInternalServerError, map[string]string{"erreur": "registre indisponible"})
	default:
		ecrireJSON(w, http.StatusOK, map[string]string{"etat": EtatAcquitte})
	}
}

// reponses : POST /v1/reponses — dépose la réponse (paquet CBOR, champ
// ReponseA). 200, 404, 409 (réponse différente), 413 (> MTU), 403 (De != jeton).
func (h *Hub) reponses(w http.ResponseWriter, r *http.Request, nom string) {
	brut, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MTUNet+1))
	if err != nil || len(brut) > MTUNet {
		ecrireJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"erreur": "corps depassant la MTU"})
		return
	}
	p, err := Decoder(brut) // fail-closed : CBOR invalide = 400
	if err != nil {
		ecrireJSON(w, http.StatusBadRequest, map[string]string{"erreur": "CBOR invalide"})
		return
	}
	if p.De.NodeID != nom { // le hub remplace De par l'identité du jeton (T3)
		ecrireJSON(w, http.StatusForbidden, map[string]string{"erreur": "emetteur different de l'identite du jeton"})
		return
	}
	etat, err := h.reg.DeposerReponse(nom, p, brut)
	switch {
	case errors.Is(err, ErrPaquetInconnu):
		ecrireJSON(w, http.StatusNotFound, map[string]string{"erreur": "paquet original inconnu"})
	case errors.Is(err, ErrConflit):
		ecrireJSON(w, http.StatusConflict, map[string]string{"erreur": "reponse différente pour ce paquet, ou paquet non ACQUITTE"})
	case errors.Is(err, ErrDeInterdit):
		ecrireJSON(w, http.StatusForbidden, map[string]string{"erreur": "emetteur different de l'identite du jeton"})
	case err != nil:
		ecrireJSON(w, http.StatusBadRequest, map[string]string{"erreur": err.Error()})
	default:
		ecrireJSON(w, http.StatusOK, map[string]string{"etat": etat})
	}
}

// bloc : GET /v1/blocs/{sha256} — 200 texte, 404 (inconnu ou non cité).
func (h *Hub) bloc(w http.ResponseWriter, r *http.Request, nom string) {
	texte, err := h.reg.LireBloc(nom, r.PathValue("sha256"))
	if err != nil {
		ecrireJSON(w, http.StatusNotFound, map[string]string{"erreur": "bloc introuvable"})
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(texte))
}
