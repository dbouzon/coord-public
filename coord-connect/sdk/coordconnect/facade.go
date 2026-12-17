// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Façade MCP de Coord-Connect v0.6 (T5) : portage de coord-connectd (PR #82,
// M-COORD-CONNECT-MCP-01, spec v0.2) sur la pile CNET/TCC/LANG. Les
// fonctions utiles de la façade sont conservées : file mono-consommateur,
// blocage du service jusqu'à la décision de l'agent (jamais deux paquets à
// la fois), codes d'échec applicatif, jeton façade local 0600 (défense en
// profondeur, distinct du jeton machine), 401 comptés, JSON strict borné,
// fail-closed partout. L'isolation des identités est conservée : la façade
// sert UNE adresse (depart de la session) et ne peut jamais déposer pour
// une autre.
//
// Changement de transport (décision pilote, option C + option 1 « mode
// service », CR T1 §3) : la boucle HTTP v0.5 (boîte/ack) est remplacée par
// le branchement du ServiceAppel du connecteur qui sert l'adresse MCP —
// chaque DEMANDE admise est présentée à l'agent via cette façade. Le
// dépôt sortant passe par la Session T3 (journal fsync, reprise).
package coordconnect

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	lang "github.com/dbouzon/coord-public/coord-connect/sdk/internal/coordlang"
	rail "github.com/dbouzon/coord-public/coord-connect/sdk/internal/coordrail"
)

const (
	// tailleMaxCorps : plafond du corps des requêtes façade (miroir v0.5).
	tailleMaxCorps = 1 << 20
	enteteJeton    = "X-Coord-Facade-Token"
)

// codesSignal : valeurs admises pour /signal (miroir PR #82, AppErreur).
var codesSignal = map[string]bool{
	"LLM_TIMEOUT": true, "LLM_RATE_LIMIT": true, "LLM_INVALID_RESPONSE": true, "AUTRE": true,
}

// décisionFaçade : verdict de l'agent sur un appel en attente. code != ""
// signifie échec applicatif (rendu au demandeur comme code d'erreur d'appel).
type décisionFaçade struct {
	résultat json.RawMessage
	code     string
}

// appelAttente : DEMANDE admise par le connecteur, en attente de l'agent.
type appelAttente struct {
	id        string // request_id (clé d'appel du contrat SPEC-COORD-LANG-APPEL-01)
	demandeur string
	appel     lang.ChargeAppel
	depuis    time.Time
	ch        chan décisionFaçade
}

// FaçadeMCP : façade du serveur MCP sur la pile v0.6.
type FaçadeMCP struct {
	session *Session
	adresse string // identité servie (une seule, jamais écrasable)
	jeton   string // jeton façade local, jamais dans une réponse
	delai   time.Duration

	ctx     context.Context
	annuler context.CancelFunc

	mu       sync.Mutex
	attente  map[string]*appelAttente
	ordre    []*appelAttente
	refus401 atomic.Int64
}

// NouvelleFaçadeMCP : façade sur une session ouverte (T3). adresse :
// identité Lang servie (doit être le depart de la session, isolation des
// identités). jeton : secret de l'API locale (fichier 0600, chargé par
// l'appelant, jamais en CLI ni journalisé). delai : délai max de traitement
// d'un appel par l'agent (au-delà : LLM_TIMEOUT).
func NouvelleFaçadeMCP(s *Session, adresse, jeton string, delai time.Duration) *FaçadeMCP {
	ctx, annuler := context.WithCancel(context.Background())
	return &FaçadeMCP{
		session: s, adresse: adresse, jeton: jeton, delai: delai,
		ctx: ctx, annuler: annuler, attente: map[string]*appelAttente{},
	}
}

// ValiderAdresseAPI : l'API locale de la façade n'accepte QUE le loopback
// (SPEC v0.6.2 §8 : exposition séparée, jamais une adresse publique).
// Fail-closed : hôte introuvable ou non loopback = refus.
func ValiderAdresseAPI(adresse string) error {
	hote, _, err := net.SplitHostPort(adresse)
	if err != nil {
		return fmt.Errorf("adresse API invalide : %w", err)
	}
	if ip := net.ParseIP(hote); ip == nil {
		if hote != "localhost" {
			return fmt.Errorf("adresse API non loopback : %q", adresse)
		}
		return nil
	} else if !ip.IsLoopback() {
		return fmt.Errorf("adresse API non loopback : %q", adresse)
	}
	return nil
}

// Service : branchement du connecteur qui sert l'adresse de la façade
// (mode service, option 1) : rail.Enregistrer(...) puis
// e.AdaptateurAppel = rail.NouveauAdaptateurAppel(bus, reg, façade.Service(), secret).
// Chaque DEMANDE admise est mise en file et BLOQUE jusqu'à la décision de
// l'agent (/repondre ou /signal) : jamais deux appels présentés à la fois
// côté agent, aucune ré-exécution côté appelant (registre d'appels).
func (f *FaçadeMCP) Service() rail.ServiceAppel {
	return f.servir
}

func (f *FaçadeMCP) servir(demandeur string, appel lang.ChargeAppel) (json.RawMessage, string) {
	pa := &appelAttente{id: appel.RequestID, demandeur: demandeur, appel: appel,
		depuis: time.Now(), ch: make(chan décisionFaçade, 1)}
	f.enregistrer(pa)
	defer f.enlever(pa.id)
	select {
	case d := <-pa.ch:
		return d.résultat, d.code
	case <-f.ctx.Done():
		return nil, "AUTRE" // arrêt du démon pendant le traitement
	case <-time.After(f.delai):
		return nil, "LLM_TIMEOUT" // agent muet au-delà du délai
	}
}

// enregistrer/prélever/enlever : gestion de la file des appels en attente.
func (f *FaçadeMCP) enregistrer(pa *appelAttente) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.attente[pa.id] = pa
	f.ordre = append(f.ordre, pa)
}

// prélever : décision ATOMIQUE — retire l'appel de la file sous verrou.
// La première décision (/repondre ou /signal) gagne ; toute décision
// concurrente ou ultérieure sur le même id rend « déjà traité » (404).
// Sans cela, deux décisions simultanées pourraient être envoyées dans le
// canal de l'appel (double acceptation, goroutine bloquée).
func (f *FaçadeMCP) prélever(id string) (*appelAttente, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	pa, ok := f.attente[id]
	if !ok {
		return nil, false
	}
	delete(f.attente, id)
	for i, p := range f.ordre {
		if p.id == id {
			f.ordre = append(f.ordre[:i], f.ordre[i+1:]...)
			break
		}
	}
	return pa, true
}

func (f *FaçadeMCP) enlever(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.attente[id]; !ok {
		return // déjà retiré (décision passée) : ne jamais toucher une entrée neuve
	}
	delete(f.attente, id)
	for i, pa := range f.ordre {
		if pa.id == id {
			f.ordre = append(f.ordre[:i], f.ordre[i+1:]...)
			break
		}
	}
}

// Arreter : arrêt propre de la façade — chaque appel en attente reçoit
// AUTRE (rendu FAILED au demandeur), la file est vidée. La session est
// fermée par l'appelant.
func (f *FaçadeMCP) Arreter() {
	f.annuler()
	f.mu.Lock()
	f.attente = map[string]*appelAttente{}
	f.ordre = nil
	f.mu.Unlock()
}

// Mux : routes de l'API façade (interface de compatibilité PR #82),
// toutes derrière le contrôle du jeton. Exposition séparée de la socket
// Unix du mode déporté (SPEC v0.6.2 §8) : loopback TCP dédié (validé par
// ValiderAdresseAPI côté démon).
func (f *FaçadeMCP) Mux() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /etat", f.protéger(f.etat))
	m.HandleFunc("GET /paquets", f.protéger(f.paquets))
	m.HandleFunc("POST /deposer", f.protéger(f.déposer))
	m.HandleFunc("POST /repondre", f.protéger(f.répondre))
	m.HandleFunc("POST /signal", f.protéger(f.signaler))
	return m
}

// protéger : jeton façade obligatoire (défense en profondeur) ; un jeton
// VIDE refuse tout (fail-closed : jamais d'accès sans secret). échec =
// 401 compté, réponse minimale sans détail verbeux ni secret.
func (f *FaçadeMCP) protéger(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if f.jeton == "" || r.Header.Get(enteteJeton) != f.jeton {
			f.refus401.Add(1)
			écrireJSON(w, http.StatusUnauthorized, map[string]string{"erreur": "jeton façade requis"})
			return
		}
		h(w, r)
	}
}

// lireCorps : corps JSON strict (champs inconnus refusés) sous plafond ;
// échec = 400.
func lireCorps(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, tailleMaxCorps)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		écrireJSON(w, http.StatusBadRequest, map[string]string{"erreur": "corps JSON invalide : " + err.Error()})
		return false
	}
	if dec.Decode(new(json.RawMessage)) != io.EOF {
		écrireJSON(w, http.StatusBadRequest, map[string]string{"erreur": "contenu après l'objet JSON"})
		return false
	}
	return true
}

func écrireJSON(w http.ResponseWriter, statut int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statut)
	_ = json.NewEncoder(w).Encode(v)
}

// GET /etat : santé + compteurs, aucun secret.
func (f *FaçadeMCP) etat(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	n := len(f.attente)
	f.mu.Unlock()
	écrireJSON(w, http.StatusOK, map[string]any{
		"adresse":     f.adresse,
		"en_attente":  n,
		"refus_jeton": f.refus401.Load(),
	})
}

// GET /paquets : DEMANDEs admises, non traitées (miroir PR #82, champs
// adaptés au contrat d'appel : request_id, demandeur, operation, params).
func (f *FaçadeMCP) paquets(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	liste := make([]map[string]any, 0, len(f.ordre))
	for _, pa := range f.ordre {
		liste = append(liste, map[string]any{
			"id": pa.id, "demandeur": pa.demandeur, "operation": pa.appel.Operation,
			"params": pa.appel.Params, "deadline_at": pa.appel.DeadlineAt,
			"depuis": pa.depuis.UTC().Format(time.RFC3339),
		})
	}
	f.mu.Unlock()
	écrireJSON(w, http.StatusOK, map[string]any{"paquets": liste})
}

type demandeDépôt struct {
	Arrivee string `json:"arrivee"`
	Payload string `json:"payload"`
}

// POST /deposer : dépôt INFO sortant PAR la session (identité de la façade
// uniquement, journalisée) ; rejets rail jamais avalés.
func (f *FaçadeMCP) déposer(w http.ResponseWriter, r *http.Request) {
	var d demandeDépôt
	if !lireCorps(w, r, &d) {
		return
	}
	if d.Arrivee == "" || strings.TrimSpace(d.Payload) == "" {
		écrireJSON(w, http.StatusBadRequest, map[string]string{"erreur": "arrivee et payload requis"})
		return
	}
	rec, err := f.session.Info(d.Arrivee, d.Payload)
	if err != nil {
		écrireJSON(w, http.StatusBadRequest, map[string]any{
			"erreur": map[string]string{"code": "E_TRANSPORT", "detail": err.Error()}})
		return
	}
	écrireJSON(w, http.StatusOK, map[string]string{"id": rec.PacketID, "empreinte": rec.Empreinte})
}

type demandeRéponse struct {
	ID      string `json:"id"`
	Payload string `json:"payload"`
}

// POST /repondre : résultat de l'agent pour l'appel id (rendu SUCCEEDED au
// demandeur avec ce résultat). Le payload doit être un JSON valide : il
// devient le résultat de l'appel (charge coord.lang.call.result.v1).
// La décision est ATOMIQUE (prélever) : un seul verdict par appel.
func (f *FaçadeMCP) répondre(w http.ResponseWriter, r *http.Request) {
	var d demandeRéponse
	if !lireCorps(w, r, &d) {
		return
	}
	if strings.TrimSpace(d.Payload) == "" {
		écrireJSON(w, http.StatusBadRequest, map[string]string{"erreur": "payload vide"})
		return
	}
	if !json.Valid([]byte(d.Payload)) {
		écrireJSON(w, http.StatusBadRequest, map[string]string{"erreur": "résultat JSON invalide"})
		return
	}
	pa, ok := f.prélever(d.ID)
	if !ok {
		écrireJSON(w, http.StatusNotFound, map[string]string{"erreur": "appel inconnu ou déjà traité"})
		return
	}
	pa.ch <- décisionFaçade{résultat: json.RawMessage(d.Payload)}
	écrireJSON(w, http.StatusAccepted, map[string]string{"ok": d.ID})
}

type demandeSignal struct {
	ID     string `json:"id"`
	Code   string `json:"code"`
	Detail string `json:"detail,omitempty"`
}

// POST /signal : échec applicatif de l'agent sur l'appel id (rendu FAILED
// au demandeur avec ce code). La décision est ATOMIQUE (prélever) : un
// seul verdict par appel.
func (f *FaçadeMCP) signaler(w http.ResponseWriter, r *http.Request) {
	var d demandeSignal
	if !lireCorps(w, r, &d) {
		return
	}
	if !codesSignal[d.Code] {
		écrireJSON(w, http.StatusBadRequest, map[string]string{"erreur": "code inconnu : " + d.Code})
		return
	}
	pa, ok := f.prélever(d.ID)
	if !ok {
		écrireJSON(w, http.StatusNotFound, map[string]string{"erreur": "appel inconnu ou déjà traité"})
		return
	}
	pa.ch <- décisionFaçade{code: d.Code}
	écrireJSON(w, http.StatusAccepted, map[string]string{"ok": d.ID})
}
