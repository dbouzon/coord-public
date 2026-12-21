// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// annuaire_test.go : recette 17 — couche annuaire live v0.7 §5.7.
// announce au NouveauClient, heartbeat pendant Boucle uniquement,
// withdraw à la sortie, interception des réponses INFO (jamais un
// paquet applicatif), désactivation explicite, jamais fatal.
// Horloge à tics bornés : aucun sommeil réel (recette 16).
package coordclient

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"coordengine/internal/coordlang"
)

// horlogeTicsBornes : tics de sondage (courts) immédiats et non
// bornés ; tics de HEARTBEAT (>= seuil) : exactement UN tic au total,
// puis muet — sinon le goroutine heartbeat spinne à vitesse CPU et
// épuise le budget de tics pendant les I/O du consommateur. Un tic
// muet bloque jusqu'à l'annulation du contexte : aucun sommeil réel
// (recette 16), aucun goroutine zombie.
type horlogeTicsBornes struct {
	mu          sync.Mutex
	maintenant  time.Time
	battements  int
	seuilBattem time.Duration
}

func (h *horlogeTicsBornes) Maintenant() time.Time { return h.maintenant }
func (h *horlogeTicsBornes) Ticker(d time.Duration) Ticker {
	if d >= h.seuilBattem && h.seuilBattem > 0 {
		h.mu.Lock()
		h.battements++
		n := h.battements
		h.mu.Unlock()
		if n > 1 {
			return tickMuet{}
		}
	}
	ch := make(chan time.Time, 1)
	ch <- h.maintenant.Add(d)
	return tickFactice{c: ch}
}

// tickMuet : ne tique jamais ; l'attente ne sort que par le contexte.
type tickMuet struct{ c chan time.Time }

func (t tickMuet) C() <-chan time.Time { return t.c }
func (t tickMuet) Stop()               {}

// transportAnnuaireFactice : capture des dépôts ; livraison ACK-OR-
// REDELIVERY (sémantique du vrai bus : un paquet livré non acquitté
// est REDELIVRÉ jusqu'à l'ack). annulerApresAckLivré stoppe la boucle
// une fois le livre acquitté et re-consulté (tests d'interception où
// OnPaquet n'est jamais appelé).
type transportAnnuaireFactice struct {
	mu      sync.Mutex
	depots  [][]byte
	acks    []string
	livre   *coordlang.Livre
	livreOK bool
	appels  int
	annuler func()
}

func (t *transportAnnuaireFactice) Deposer(ctx context.Context, octets []byte) (*ErreurRejet, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.depots = append(t.depots, append([]byte(nil), octets...))
	return nil, nil
}
func (t *transportAnnuaireFactice) Boite(ctx context.Context, adresse string) (*coordlang.Livre, *ErreurRejet, error) {
	t.mu.Lock()
	t.appels++
	n := t.appels
	ok := t.livreOK
	annule := t.annuler
	t.mu.Unlock()
	if t.livre != nil && !ok {
		return t.livre, nil, nil
	}
	if annule != nil && ok && n >= 3 {
		annule() // fin déterministe : rien d'autre à livrer
	}
	return nil, nil, nil // 204
}
func (t *transportAnnuaireFactice) Ack(ctx context.Context, id, adresse string) (int, *ErreurRejet, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.acks = append(t.acks, id)
	if t.livre != nil && t.livre.Paquet.ID == id {
		t.livreOK = true
	}
	return 200, nil, nil
}
func (t *transportAnnuaireFactice) Revalider() error { return nil }
func (t *transportAnnuaireFactice) nbDepots() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.depots)
}
func (t *transportAnnuaireFactice) depotPaquet(tb *testing.T, i int) coordlang.Paquet {
	tb.Helper()
	t.mu.Lock()
	defer t.mu.Unlock()
	var p coordlang.Paquet
	if i >= len(t.depots) {
		tb.Fatalf("dépôt %d absent (%d dépôts)", i, len(t.depots))
	}
	json.Unmarshal(t.depots[i], &p)
	return p
}
func (t *transportAnnuaireFactice) ackListe() []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]string(nil), t.acks...)
}

// operationsDepots : ensemble des opérations annuaire déposées
// (extension + operation du payload DEMANDE).
func (t *transportAnnuaireFactice) operationsDepots(tb *testing.T) map[string]bool {
	tb.Helper()
	t.mu.Lock()
	defer t.mu.Unlock()
	vus := map[string]bool{}
	for _, oct := range t.depots {
		var p coordlang.Paquet
		if err := json.Unmarshal(oct, &p); err != nil {
			continue
		}
		if p.Intention != "DEMANDE" {
			continue
		}
		var sonde struct {
			Extension string `json:"extension"`
			Operation string `json:"operation"`
		}
		if err := json.Unmarshal([]byte(p.Payload), &sonde); err == nil && sonde.Extension == extensionAnnuaire {
			vus[sonde.Operation] = true
		}
	}
	return vus
}

func configAnnuaire(t *testing.T, tr Transport, h Horloge) Config {
	t.Helper()
	return Config{
		Adresse: "sdk@atelier", BusURL: "http://127.0.0.1:8787",
		Journal: filepath.Join(t.TempDir(), "journal.jsonl"),
		Jeton:   jetonFactice{v: "secret"}, Horloge: h,
		Aleatoire: aleatoireFige{v: 0.5}, Transport: tr,
	}
}

// TestR17AnnonceEtRetrait : announce émis au NouveauClient (après
// verrou + auto-test), withdraw au Close, et un seul de chaque.
func TestR17AnnonceEtRetrait(t *testing.T) {
	skipSiWindows(t)
	tr := &transportAnnuaireFactice{}
	h := &horlogeTicsBornes{maintenant: time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC), seuilBattem: 25 * time.Second}
	c, err := NouveauClient(configAnnuaire(t, tr, h))
	if err != nil {
		t.Fatalf("NouveauClient : %v", err)
	}
	vus := tr.operationsDepots(t)
	if len(vus) != 1 || !vus["announce"] {
		t.Fatalf("opérations = %v, want announce seul", vus)
	}
	if err := c.Close(); err != nil {
		t.Fatalf("Close : %v", err)
	}
	vus = tr.operationsDepots(t)
	if len(vus) != 2 || !vus["announce"] || !vus["withdraw"] {
		t.Fatalf("opérations = %v, want announce+withdraw", vus)
	}
	// Close idempotent : pas de second withdraw.
	_ = c.Close()
	if ops := tr.operationsDepots(t); len(ops) != 2 {
		t.Fatalf("opérations après double Close = %v, want toujours 2", ops)
	}
}

// TestR17HeartbeatPuisRetraitALaSortie : heartbeat pendant Boucle
// uniquement ; withdraw à la sortie de Boucle ; le paquet applicatif
// n'est jamais volé par l'announce (redelivery jusqu'à ack).
func TestR17HeartbeatPuisRetraitALaSortie(t *testing.T) {
	skipSiWindows(t)
	tr := &transportAnnuaireFactice{livre: &coordlang.Livre{Paquet: paquetTest("id-17-1")}}
	h := &horlogeTicsBornes{maintenant: time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC), seuilBattem: 25 * time.Second}
	ctx, annuler := context.WithCancel(context.Background())
	app := &appCompteur{f: func(n int) (*coordlang.Paquet, error) {
		annuler()
		return &coordlang.Paquet{Tour: 15, Arrivee: "tour@atelier", Intention: "VERDICT", Payload: "ok"}, nil
	}}
	c, err := NouveauClient(configAnnuaire(t, tr, h))
	if err != nil {
		t.Fatalf("NouveauClient : %v", err)
	}
	if err := c.Boucle(ctx, app); !errors.Is(err, context.Canceled) {
		t.Fatalf("Boucle : %v, want ctx.Err()", err)
	}
	if app.appels != 1 {
		t.Fatalf("OnPaquet appelé %d fois, want 1", app.appels)
	}
	if acks := tr.ackListe(); len(acks) != 1 || acks[0] != "id-17-1" {
		t.Fatalf("acks = %v, want [id-17-1] (paquet applicatif seul)", acks)
	}
	vus := tr.operationsDepots(t)
	if !vus["announce"] || !vus["heartbeat"] || !vus["withdraw"] {
		t.Fatalf("opérations = %v, want announce+heartbeat+withdraw", vus)
	}
}

// TestR17InterceptionReponseAnnuaire : une réponse INFO de l'annuaire
// est interceptée : ack direct, AUCUN OnPaquet, jamais fatal.
func TestR17InterceptionReponseAnnuaire(t *testing.T) {
	skipSiWindows(t)
	rep := coordlang.Paquet{ID: "rep-17", LangVersion: "0.7", Tour: 14,
		Depart: "coordinatrice@systeme", Arrivee: "sdk@atelier", Intention: "INFO",
		Payload: `{"extension":"coord.directory.v1","operation":"announce","request_id":"req-x","code":"OK"}`}
	tr := &transportAnnuaireFactice{livre: &coordlang.Livre{Paquet: rep}}
	h := &horlogeTicsBornes{maintenant: time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC), seuilBattem: 25 * time.Second}
	ctx, annuler := context.WithCancel(context.Background())
	tr.annuler = annuler
	app := &appCompteur{f: func(n int) (*coordlang.Paquet, error) {
		t.Error("OnPaquet ne doit jamais voir une réponse annuaire")
		return nil, nil
	}}
	c, err := NouveauClient(configAnnuaire(t, tr, h))
	if err != nil {
		t.Fatalf("NouveauClient : %v", err)
	}
	_ = c.Boucle(ctx, app) // sortie par annuler(), aucune erreur d'assertion
	if app.appels != 0 {
		t.Fatalf("OnPaquet appelé %d fois, want 0", app.appels)
	}
	if acks := tr.ackListe(); len(acks) == 0 || acks[0] != "rep-17" {
		t.Fatalf("acks = %v, want [rep-17]", acks)
	}
	_ = c.Close()
}

// TestR17Desactive : Annuaire.Desactive = true : aucun dépôt annuaire,
// aucune erreur (no-op totale).
func TestR17Desactive(t *testing.T) {
	skipSiWindows(t)
	tr := &transportAnnuaireFactice{}
	h := &horlogeTicsBornes{maintenant: time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC), seuilBattem: 25 * time.Second}
	cfg := configAnnuaire(t, tr, h)
	cfg.Annuaire.Desactive = true
	c, err := NouveauClient(cfg)
	if err != nil {
		t.Fatalf("NouveauClient : %v", err)
	}
	if tr.nbDepots() != 0 {
		t.Fatalf("dépôts = %d, want 0 (annuaire désactivé)", tr.nbDepots())
	}
	if err := c.Close(); err != nil {
		t.Fatalf("Close : %v", err)
	}
	if tr.nbDepots() != 0 {
		t.Fatalf("dépôts = %d, want 0 après Close", tr.nbDepots())
	}
}

// transportRejetAnnuaire : le dépôt est rejeté par le serveur
// (ADRESSE_INCONNUE, 404) — premier retour non nil, error nil.
type transportRejetAnnuaire struct{ transportAnnuaireFactice }

func (t *transportRejetAnnuaire) Deposer(ctx context.Context, octets []byte) (*ErreurRejet, error) {
	return &ErreurRejet{Code: coordlang.CodeAdresseInconnue, HTTP: 404, Detail: "coordinatrice@systeme inconnue"}, nil
}

// TestR17RejetDepotAvale : un rejet serveur du dépôt d'announce est
// compté et WARN, JAMAIS avalé (fail-closed ; régression : le rejet
// était ignoré et l'attente partait en 50 sondes).
func TestR17RejetDepotAvale(t *testing.T) {
	skipSiWindows(t)
	tr := &transportRejetAnnuaire{}
	h := &horlogeTicsBornes{maintenant: time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC), seuilBattem: 25 * time.Second}
	c, err := NouveauClient(configAnnuaire(t, tr, h))
	if err != nil {
		t.Fatalf("NouveauClient : %v", err)
	}
	compteurs := c.AnnuaireCompteurs()
	if compteurs["annuaire.announce.ADRESSE_INCONNUE"] != 1 {
		t.Fatalf("compteurs = %v, want annuaire.announce.ADRESSE_INCONNUE=1", compteurs)
	}
	_ = c.Close()
	if compteurs = c.AnnuaireCompteurs(); compteurs["annuaire.withdraw.ADRESSE_INCONNUE"] != 1 {
		t.Fatalf("compteurs = %v, want annuaire.withdraw.ADRESSE_INCONNUE=1", compteurs)
	}
	if tr.nbDepots() != 0 {
		t.Fatalf("dépôts = %d, want 0", tr.nbDepots())
	}
}
