// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package agent

import (
	"runtime"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"coordengine/internal/coordlang"
	"coordengine/pkg/coordclient"
)

// ---------- transports et hub factices ----------

// transportFactice : enregistre les dépôts, ne délivre rien.
type transportFactice struct {
	mu     sync.Mutex
	depots []coordlang.Paquet
}

func (t *transportFactice) Deposer(ctx context.Context, octets []byte) (*coordclient.ErreurRejet, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var p coordlang.Paquet
	if err := json.Unmarshal(octets, &p); err != nil {
		return nil, err
	}
	t.depots = append(t.depots, p)
	return nil, nil
}

func (t *transportFactice) Boite(ctx context.Context, adresse string) (*coordlang.Livre, *coordclient.ErreurRejet, error) {
	return nil, nil, nil
}

func (t *transportFactice) Ack(ctx context.Context, id, adresse string) (int, *coordclient.ErreurRejet, error) {
	return 200, nil, nil
}

func (t *transportFactice) Revalider() error { return nil }

func (t *transportFactice) dernierDepot() coordlang.Paquet {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.depots) == 0 {
		return coordlang.Paquet{}
	}
	return t.depots[len(t.depots)-1]
}

func (t *transportFactice) nbDepots() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.depots)
}

// hubFactice : verdicts pilotés par le test.
type hubFactice struct {
	mu           sync.Mutex
	appels       []RequeteCompletion
	statut       int
	corps        []byte
	errTransport bool
	nonAcquittes []byte
	journal      []string
	resultats    map[string][]byte
	acquittes    map[string]string
}

func (h *hubFactice) Completion(ctx context.Context, r RequeteCompletion) (int, []byte, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.appels = append(h.appels, r)
	h.journal = append(h.journal, "completion")
	if h.errTransport {
		return 0, nil, errors.New("hub injoignable (test)")
	}
	return h.statut, h.corps, nil
}

func (h *hubFactice) Resultat(ctx context.Context, idAppel string) (int, []byte, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	c, ok := h.resultats[idAppel]
	if !ok {
		return 404, nil, errors.New("résultat inconnu (test)")
	}
	return 200, c, nil
}

func (h *hubFactice) NonAcquittes(ctx context.Context) (int, []byte, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return 200, h.nonAcquittes, nil
}

func (h *hubFactice) Acquitter(ctx context.Context, idAppel, resultat string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.acquittes == nil {
		h.acquittes = map[string]string{}
	}
	h.acquittes[idAppel] = resultat
	h.journal = append(h.journal, "acquitter:"+resultat)
	return 202
}

func (h *hubFactice) nbAppels() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.appels)
}

// ---------- montage ----------

const (
	adresseFacade = "facade@coord-connectd"
	empreinteTest = "abc123def456abc123def456abc123def456abc123def456abc123def456abcd"
)

func nouveauTest(t *testing.T) (*Agent, *transportFactice, *hubFactice) {
	t.Helper()
	skipSiWindows(t)
	dir := t.TempDir()
	t.Setenv("COORD_JETON_BUS_T2", "jeton-bus-t2-secret")
	tr := &transportFactice{}
	h := &hubFactice{statut: 200, resultats: map[string][]byte{}}
	h.corps = []byte(`{"choices":[{"message":{"content":"bonjour pilote"}}]}`)
	a, err := Nouveau(Config{
		Adresse:       "agent@coord-agent",
		BusURL:        "http://127.0.0.1:1",
		Journal:       filepath.Join(dir, "journal.jsonl"),
		Jeton:         coordclient.JetonEnvironnement{Variable: "COORD_JETON_BUS_T2"},
		Transport:     tr,
		ArriveeFacade: adresseFacade,
		Modele:        "mistral/tiny",
		MaxTokens:     500,
		MargeExpire:   30 * time.Second,
		Hub:           h,
		Horloge:       func() time.Time { return time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC) },
	})
	if err != nil {
		t.Fatalf("Nouveau : %v", err)
	}
	t.Cleanup(func() { _ = a.Fermer() })
	return a, tr, h
}

// paquetDemande : paquet DEMANDE facade bien formé.
func paquetDemande(t *testing.T, requestID string, expire time.Time) coordclient.PaquetRecu {
	t.Helper()
	payload, err := json.Marshal(map[string]any{
		"request_id":   requestID,
		"type_demande": "inférence",
		"expire_at":    expire.Format(time.RFC3339Nano),
		"charge":       map[string]string{"question": "statut du hub ?"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return coordclient.PaquetRecu{Paquet: coordlang.Paquet{
		ID: "paq-1", Intention: "DEMANDE", Empreinte: empreinteTest,
		Payload: string(payload)}}
}

// codeEchec : extrait code_echec du payload de réponse (absent si succès).
func codeEchec(t *testing.T, payload string) string {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(payload), &m); err != nil {
		t.Fatalf("payload non JSON : %v", err)
	}
	raw, ok := m["code_echec"]
	if !ok {
		return ""
	}
	var c string
	_ = json.Unmarshal(raw, &c)
	return c
}

// ---------- tests ----------

func TestNominal(t *testing.T) {
	a, _, h := nouveauTest(t)
	exp := a.maintenant().Add(10 * time.Minute)
	rep, err := a.OnPaquet(context.Background(), paquetDemande(t, "req-1", exp))
	if err != nil {
		t.Fatalf("OnPaquet : %v", err)
	}
	if rep == nil {
		t.Fatal("réponse attendue")
	}
	if rep.Arrivee != adresseFacade || rep.Intention != "CONTRIBUTION" {
		t.Fatalf("paquet mal adressé : %+v", rep)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(rep.Payload), &m); err != nil {
		t.Fatalf("payload : %v", err)
	}
	var rid string
	_ = json.Unmarshal(m["request_id"], &rid)
	if rid != "req-1" {
		t.Fatalf("request_id = %q", rid)
	}
	if _, ok := m["reponse"]; !ok {
		t.Fatalf("reponse absente : %s", rep.Payload)
	}
	if h.nbAppels() != 1 {
		t.Fatalf("appels hub = %d", h.nbAppels())
	}
	ap := h.appels[0]
	if len(ap.Cle) != 64 {
		t.Fatalf("cle non SHA-256 hex : %q", ap.Cle)
	}
	if ap.EnTete.Tentative != 1 || ap.EnTete.Empreinte != empreinteTest {
		t.Fatalf("en-tête : %+v", ap.EnTete)
	}
	if !strings.Contains(string(ap.Corps), "max_tokens") {
		t.Fatalf("corps : %s", ap.Corps)
	}
}

func TestDemandeExpiree(t *testing.T) {
	a, _, h := nouveauTest(t)
	exp := a.maintenant().Add(10 * time.Second) // < marge 30 s
	rep, err := a.OnPaquet(context.Background(), paquetDemande(t, "req-2", exp))
	if err != nil {
		t.Fatalf("OnPaquet : %v", err)
	}
	if rep == nil || codeEchec(t, rep.Payload) != CodeDemandeExpiree {
		t.Fatalf("DEMANDE_EXPIREE attendu : %+v", rep)
	}
	if h.nbAppels() != 0 {
		t.Fatalf("aucun appel hub attendu, %d effectué(s)", h.nbAppels())
	}
}

func TestQuotaDepasse(t *testing.T) {
	a, _, h := nouveauTest(t)
	h.statut = 429
	h.corps = []byte(`{"error":{"type":"QUOTA_DEPASSE","message":"plafond"}}`)
	rep, _ := a.OnPaquet(context.Background(), paquetDemande(t, "req-3", a.maintenant().Add(time.Hour)))
	if rep == nil || codeEchec(t, rep.Payload) != CodeQuotaDepasse {
		t.Fatalf("QUOTA_DEPASSE attendu : %+v", rep)
	}
}

func TestRateLimite(t *testing.T) {
	a, _, h := nouveauTest(t)
	h.statut = 429
	h.corps = []byte(`{"error":{"type":"RATE_TRANSITOIRE"}}`)
	rep, _ := a.OnPaquet(context.Background(), paquetDemande(t, "req-4", a.maintenant().Add(time.Hour)))
	if rep == nil || codeEchec(t, rep.Payload) != CodeLLMRateLimit {
		t.Fatalf("LLM_RATE_LIMIT attendu : %+v", rep)
	}
}

func TestReponseInvalide(t *testing.T) {
	a, _, h := nouveauTest(t)
	h.statut = 200
	h.corps = []byte(`{"choices":[]}`)
	rep, _ := a.OnPaquet(context.Background(), paquetDemande(t, "req-5", a.maintenant().Add(time.Hour)))
	if rep == nil || codeEchec(t, rep.Payload) != CodeLLMInvalide {
		t.Fatalf("LLM_INVALID_RESPONSE attendu : %+v", rep)
	}
}

func TestTransportCoupe(t *testing.T) {
	a, _, h := nouveauTest(t)
	h.errTransport = true
	rep, _ := a.OnPaquet(context.Background(), paquetDemande(t, "req-6", a.maintenant().Add(time.Hour)))
	if rep == nil || codeEchec(t, rep.Payload) != CodeLLMTimeout {
		t.Fatalf("LLM_TIMEOUT attendu : %+v", rep)
	}
	if a.chercher(empreinteTest) != nil {
		t.Fatal("l'appel en échec doit sortir de la file d'attente")
	}
}

func TestHorsDemande(t *testing.T) {
	a, _, h := nouveauTest(t)
	p := paquetDemande(t, "req-7", a.maintenant().Add(time.Hour))
	p.Paquet.Intention = "INFO"
	rep, err := a.OnPaquet(context.Background(), p)
	if err != nil || rep != nil {
		t.Fatalf("ack sans réponse attendu : %+v %v", rep, err)
	}
	if h.nbAppels() != 0 {
		t.Fatal("aucun appel hub attendu")
	}
}

func TestDemandeNonCorrelable(t *testing.T) {
	a, _, h := nouveauTest(t)
	p := paquetDemande(t, "req-8", a.maintenant().Add(time.Hour))
	p.Paquet.Payload = string([]byte(`{"type_demande":"x"}`)) // request_id absent
	rep, err := a.OnPaquet(context.Background(), p)
	if err != nil || rep != nil {
		t.Fatalf("ack sans réponse attendu : %+v %v", rep, err)
	}
	if h.nbAppels() != 0 {
		t.Fatal("aucun appel hub attendu")
	}
}

// preparerIndetermine : pousse un appel en quarantaine (504 DELAI_DEPASSE).
func preparerIndetermine(t *testing.T, a *Agent, h *hubFactice) {
	t.Helper()
	h.statut = 504
	h.corps = []byte(`{"error":{"type":"DELAI_DEPASSE"}}`)
	rep, err := a.OnPaquet(context.Background(), paquetDemande(t, "req-9", a.maintenant().Add(time.Hour)))
	if err != nil || rep != nil {
		t.Fatalf("attente silencieuse attendue : %+v %v", rep, err)
	}
	h.statut = 200
	h.corps = []byte(`{"choices":[{"message":{"content":"resultat tardif"}}]}`)
}

func TestResolutionConsommee(t *testing.T) {
	a, tr, h := nouveauTest(t)
	preparerIndetermine(t, a, h)
	h.nonAcquittes = []byte(fmt.Sprintf(
		`{"appels":[{"id_appel":"app-1","etat":"resolu_consomme","empreinte_paquet":"%s"}]}`,
		empreinteTest))
	h.resultats["app-1"] = h.corps
	if err := a.TraiterResolutions(context.Background()); err != nil {
		t.Fatalf("TraiterResolutions : %v", err)
	}
	d := tr.dernierDepot()
	if d.Arrivee != adresseFacade {
		t.Fatalf("dépôt mal adressé : %+v", d)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(d.Payload), &m); err != nil {
		t.Fatalf("payload : %v", err)
	}
	if _, ok := m["reponse"]; !ok {
		t.Fatalf("reponse attendue : %s", d.Payload)
	}
	if h.acquittes["app-1"] != acquitDepose {
		t.Fatalf("acquittement = %q", h.acquittes["app-1"])
	}
	if a.chercher(empreinteTest) != nil {
		t.Fatal("l'appel résolu doit sortir de la file")
	}
}

func TestResolutionAbandonnee(t *testing.T) {
	a, tr, h := nouveauTest(t)
	preparerIndetermine(t, a, h)
	h.nonAcquittes = []byte(fmt.Sprintf(
		`{"appels":[{"id_appel":"app-2","etat":"resolu_abandonne","empreinte_paquet":"%s"}]}`,
		empreinteTest))
	if err := a.TraiterResolutions(context.Background()); err != nil {
		t.Fatalf("TraiterResolutions : %v", err)
	}
	if codeEchec(t, tr.dernierDepot().Payload) != CodeLLMAbandonne {
		t.Fatalf("LLM_ABANDONNE attendu : %s", tr.dernierDepot().Payload)
	}
	if h.acquittes["app-2"] != acquitDepose {
		t.Fatalf("acquittement = %q", h.acquittes["app-2"])
	}
}

func TestResolutionRelance(t *testing.T) {
	a, tr, h := nouveauTest(t)
	preparerIndetermine(t, a, h)
	h.nonAcquittes = []byte(fmt.Sprintf(
		`{"appels":[{"id_appel":"app-3","etat":"resolu_relance","empreinte_paquet":"%s"}]}`,
		empreinteTest))
	if err := a.TraiterResolutions(context.Background()); err != nil {
		t.Fatalf("TraiterResolutions : %v", err)
	}
	if h.nbAppels() != 2 {
		t.Fatalf("relance attendue, appels = %d", h.nbAppels())
	}
	if h.appels[1].EnTete.Tentative != 2 {
		t.Fatalf("tentative 2 attendue : %+v", h.appels[1].EnTete)
	}
	if h.appels[1].Cle == h.appels[0].Cle {
		t.Fatal("la relance doit changer l'Idempotency-Key (tentative)")
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(tr.dernierDepot().Payload), &m); err != nil {
		t.Fatalf("payload : %v", err)
	}
	if _, ok := m["reponse"]; !ok {
		t.Fatalf("reponse attendue : %s", tr.dernierDepot().Payload)
	}
	if h.acquittes["app-3"] != acquitDepose {
		t.Fatalf("acquittement = %q", h.acquittes["app-3"])
	}
	n := len(h.journal)
	if n < 2 || h.journal[n-2] != "completion" || h.journal[n-1] != "acquitter:"+acquitDepose {
		t.Fatalf("ordre relance/acquittement incorrect : %v", h.journal)
	}
}

func TestResolutionInconnue(t *testing.T) {
	a, tr, h := nouveauTest(t)
	h.nonAcquittes = []byte(
		`{"appels":[{"id_appel":"app-4","etat":"resolu_consomme","empreinte_paquet":"empreinte-inconnue"}]}`)
	if err := a.TraiterResolutions(context.Background()); err != nil {
		t.Fatalf("TraiterResolutions : %v", err)
	}
	if tr.nbDepots() != 0 {
		t.Fatal("aucune publication attendue pour une empreinte inconnue")
	}
	if h.acquittes["app-4"] != acquitNonExecute {
		t.Fatalf("acquittement = %q", h.acquittes["app-4"])
	}
}

func TestCleDeterministe(t *testing.T) {
	e := EnTeteMission{Mission: "m", Paquet: "p", Empreinte: "e", Tentative: 1}
	if cleDeterministe(e, "mod") != cleDeterministe(e, "mod") {
		t.Fatal("la cle doit être déterministe")
	}
	e.Tentative = 2
	if cleDeterministe(e, "mod") == cleDeterministe(EnTeteMission{Mission: "m", Paquet: "p", Empreinte: "e", Tentative: 1}, "mod") {
		t.Fatal("la tentative doit distinguer les cles")
	}
}

func TestNouveauRefusMaxTokens(t *testing.T) {
	skipSiWindows(t)
	dir := t.TempDir()
	t.Setenv("COORD_JETON_BUS_T2", "jeton-bus-t2-secret")
	_, err := Nouveau(Config{
		Adresse: "a@b", BusURL: "http://127.0.0.1:1",
		Journal:       filepath.Join(dir, "j.jsonl"),
		Jeton:         coordclient.JetonEnvironnement{Variable: "COORD_JETON_BUS_T2"},
		ArriveeFacade: adresseFacade, Modele: "m",
		MaxTokens: 5000, Hub: &hubFactice{},
	})
	if err == nil {
		t.Fatal("max_tokens > 2000 doit être refusé")
	}
}

func TestHubHTTPHorsLoopback(t *testing.T) {
	_, err := NouveauHubHTTP("http://203.0.113.9:8080",
		coordclient.JetonEnvironnement{Variable: "X"}, time.Second)
	if err == nil {
		t.Fatal("hub hors loopback doit être refusé")
	}
}
func TestRejeuResultatDisponible(t *testing.T) {
	a, _, h := nouveauTest(t)
	// Premier appel : réussi, résultat au magasin.
	rep, _ := a.OnPaquet(context.Background(),
		paquetDemande(t, "req-10", a.maintenant().Add(time.Hour)))
	if rep == nil || codeEchec(t, rep.Payload) != "" {
		t.Fatalf("premier appel réussi attendu : %+v", rep)
	}
	// Rejeu de la même demande (redélivrance bus) : le hub répond 409
	// RESULTAT_DISPONIBLE ; l'agent récupère le résultat au magasin et
	// publie le même contenu, sans nouvel appel amont.
	h.statut = 409
	h.corps = []byte(`{"error":{"type":"RESULTAT_DISPONIBLE"}}`)
	id := idAppelHub(EnTeteMission{Mission: "hub-t2", Paquet: "paq-1",
		Empreinte: empreinteTest, Tentative: 1}, "mistral/tiny")
	h.resultats[id] = []byte(`{"choices":[{"message":{"content":"resultat conserve"}}]}`)
	rep2, err := a.OnPaquet(context.Background(),
		paquetDemande(t, "req-10", a.maintenant().Add(time.Hour)))
	if err != nil {
		t.Fatalf("OnPaquet : %v", err)
	}
	if rep2 == nil || codeEchec(t, rep2.Payload) != "" {
		t.Fatalf("résultat récupéré attendu : %+v", rep2)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(rep2.Payload), &m); err != nil {
		t.Fatalf("payload : %v", err)
	}
	if !strings.Contains(string(m["reponse"]), "resultat conserve") {
		t.Fatalf("contenu du magasin attendu : %s", string(m["reponse"]))
	}
	if a.chercher(empreinteTest) != nil {
		t.Fatal("l'appel récupéré doit sortir de la file")
	}
}

// TestTypeDepuisCorps : format réel du hub (error.type imbriqué) et
// compatibilité avec l'ancien format racine.
func TestTypeDepuisCorps(t *testing.T) {
	if typ := typeDepuisCorps([]byte(`{"error":{"type":"QUOTA_DEPASSE"}}`)); typ != "QUOTA_DEPASSE" {
		t.Fatalf("format hub attendu : %q", typ)
	}
	if typ := typeDepuisCorps([]byte(`{"type":"DELAI_DEPASSE"}`)); typ != "DELAI_DEPASSE" {
		t.Fatalf("compatibilité racine attendue : %q", typ)
	}
}

// TestPersistanceAttente : le registre d'appels en attente survit à un
// redémarrage de l'agent (fichier JSON, écriture atomique).
func TestPersistanceAttente(t *testing.T) {
	skipSiWindows(t)
	dir := t.TempDir()
	t.Setenv("COORD_JETON_BUS_T2", "jeton-bus-t2-secret")
	tr := &transportFactice{}
	h := &hubFactice{statut: 200, resultats: map[string][]byte{}}
	chemin := filepath.Join(dir, "etats.json")
	mk := func() *Agent {
		a, err := Nouveau(Config{
			Adresse:       "agent@coord-agent",
			BusURL:        "http://127.0.0.1:1",
			Journal:       filepath.Join(dir, "journal.jsonl"),
			Jeton:         coordclient.JetonEnvironnement{Variable: "COORD_JETON_BUS_T2"},
			Transport:     tr,
			ArriveeFacade: adresseFacade,
			Modele:        "mistral/tiny",
			MaxTokens:     500,
			MargeExpire:   30 * time.Second,
			Hub:           h,
			Etats:         chemin,
			Horloge:       func() time.Time { return time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC) },
		})
		if err != nil {
			t.Fatalf("Nouveau : %v", err)
		}
		return a
	}
	// Quarantaine : l'appel passe en file et sur disque.
	a := mk()
	h.statut = 504
	h.corps = []byte(`{"error":{"type":"DELAI_DEPASSE"}}`)
	if rep, err := a.OnPaquet(context.Background(), paquetDemande(t, "req-p", a.maintenant().Add(time.Hour))); rep != nil || err != nil {
		t.Fatalf("quarantaine attendue : %+v %v", rep, err)
	}
	if a.chercher(empreinteTest) == nil {
		t.Fatal("appel attendu en file")
	}
	b, err := os.ReadFile(chemin)
	if err != nil {
		t.Fatalf("registre : %v", err)
	}
	if !strings.Contains(string(b), "request_id") {
		t.Fatalf("registre inattendu : %s", b)
	}
	if err := a.Fermer(); err != nil {
		t.Fatalf("Fermer : %v", err)
	}
	// Redémarrage : le registre est rechargé.
	a2 := mk()
	if a2.chercher(empreinteTest) == nil {
		t.Fatal("l'appel doit être rechargé au démarrage")
	}
	// Résolution (relance réussie) : la file et le registre se vident.
	h.statut = 200
	h.corps = []byte(`{"choices":[{"message":{"content":"resultat tardif"}}]}`)
	h.nonAcquittes = []byte(fmt.Sprintf(
		`{"appels":[{"id_appel":"app-p","etat":"resolu_relance","empreinte_paquet":"%s"}]}`,
		empreinteTest))
	if err := a2.TraiterResolutions(context.Background()); err != nil {
		t.Fatalf("TraiterResolutions : %v", err)
	}
	if a2.chercher(empreinteTest) != nil {
		t.Fatal("file vidée attendue après résolution")
	}
	b2, err := os.ReadFile(chemin)
	if err != nil {
		t.Fatalf("registre : %v", err)
	}
	if strings.Contains(string(b2), "request_id") {
		t.Fatalf("registre doit être vide : %s", b2)
	}
}

// TestPersistanceEchecAppelRefuse : si le registre d'attente ne peut pas
// être écrit, l'agent ne lance AUCUN appel hub (fail-closed).
func TestPersistanceEchecAppelRefuse(t *testing.T) {
	skipSiWindows(t)
	dir := t.TempDir()
	t.Setenv("COORD_JETON_BUS_T2", "jeton-bus-t2-secret")
	tr := &transportFactice{}
	h := &hubFactice{statut: 200, resultats: map[string][]byte{}}
	h.corps = []byte(`{"choices":[{"message":{"content":"bonjour pilote"}}]}`)
	a, err := Nouveau(Config{
		Adresse:       "agent@coord-agent",
		BusURL:        "http://127.0.0.1:1",
		Journal:       filepath.Join(dir, "journal.jsonl"),
		Jeton:         coordclient.JetonEnvironnement{Variable: "COORD_JETON_BUS_T2"},
		Transport:     tr,
		ArriveeFacade: adresseFacade,
		Modele:        "mistral/tiny",
		MaxTokens:     500,
		MargeExpire:   30 * time.Second,
		Hub:           h,
		Etats:         filepath.Join(dir, "etats.json"),
		Horloge:       func() time.Time { return time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC) },
	})
	if err != nil {
		t.Fatalf("Nouveau : %v", err)
	}
	// Après le démarrage : le chemin du registre devient un répertoire,
	// l écriture atomique (rename) échouera à chaque persistance.
	if err := os.Mkdir(filepath.Join(dir, "etats.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	rep, err := a.OnPaquet(context.Background(), paquetDemande(t, "req-e", a.maintenant().Add(time.Hour)))
	if err != nil {
		t.Fatalf("OnPaquet : %v", err)
	}
	if rep == nil || codeEchec(t, rep.Payload) != CodeAutre {
		t.Fatalf("échec stable LLM_AUTRE attendu : %+v", rep)
	}
	if h.nbAppels() != 0 {
		t.Fatalf("aucun appel hub ne doit partir sans persistance (fail-closed), appels = %d", h.nbAppels())
	}
	if a.chercher(empreinteTest) != nil {
		t.Fatal("aucune entrée ne doit rester en file")
	}
}

func skipSiWindows(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("coordclient: verrou inter-processus POSIX uniquement")
	}
}
