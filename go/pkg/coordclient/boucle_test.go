// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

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

// transportBoucleFactice : transport scripté pour la boucle (recette 16).
type transportBoucleFactice struct {
	mu        sync.Mutex
	depots    [][]byte
	acks      []string
	ackStatut int
	boite     func(appel int) (*coordlang.Livre, *ErreurRejet, error)
	appels    int
}

func (t *transportBoucleFactice) Deposer(ctx context.Context, octets []byte) (*ErreurRejet, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.depots = append(t.depots, append([]byte(nil), octets...))
	return nil, nil
}
func (t *transportBoucleFactice) Boite(ctx context.Context, adresse string) (*coordlang.Livre, *ErreurRejet, error) {
	t.mu.Lock()
	t.appels++
	n := t.appels
	t.mu.Unlock()
	if t.boite != nil {
		return t.boite(n)
	}
	return nil, nil, nil // 204
}
func (t *transportBoucleFactice) Ack(ctx context.Context, id, adresse string) (int, *ErreurRejet, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.acks = append(t.acks, id)
	if t.ackStatut == 0 {
		t.ackStatut = 200
	}
	return t.ackStatut, nil, nil
}
func (t *transportBoucleFactice) Revalider() error { return nil }
func (t *transportBoucleFactice) nbDepots() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.depots)
}
func (tr *transportBoucleFactice) depotPaquet(tb *testing.T, i int) coordlang.Paquet {
	tb.Helper()
	var p coordlang.Paquet
	json.Unmarshal(tr.depots[i], &p)
	return p
}

func paquetTest(id string) coordlang.Paquet {
	return coordlang.Paquet{
		ID: id, LangVersion: "0.7", Tour: 14,
		Depart: "tour@atelier", Arrivee: "test@atelier",
		Intention: "CONTRIBUTION", Payload: "contenu",
	}
}

func configBoucle(t *testing.T, tr *transportBoucleFactice) Config {
	t.Helper()
	return Config{
		Adresse:   "test@atelier",
		BusURL:    "http://127.0.0.1:8787",
		Journal:   filepath.Join(t.TempDir(), "journal.jsonl"),
		Jeton:     jetonFactice{v: "secret"},
		Horloge:   horlogeFactice{maintenant: time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)},
		Aleatoire: aleatoireFige{v: 0.5},
		Transport: tr,
		// T4 : la boucle applicative 5.4 est testée ici ; l'annuaire
		// live 5.7 (actif par défaut) a ses tests dédiés
		// (annuaire_test.go, recette 17).
		Annuaire: ConfigAnnuaire{Desactive: true},
	}
}

// appCompteur : appelle une callback à chaque OnPaquet.
type appCompteur struct {
	mu     sync.Mutex
	appels int
	f      func(n int) (*coordlang.Paquet, error)
}

func (a *appCompteur) OnPaquet(ctx context.Context, p PaquetRecu) (*coordlang.Paquet, error) {
	a.mu.Lock()
	a.appels++
	n := a.appels
	a.mu.Unlock()
	return a.f(n)
}

// TestBoucleTraitementComplet : RESERVE -> OnPaquet -> dépôt de la
// réponse -> ack -> ACQUITTE (§5.4, recette 2/4).
func TestBoucleTraitementComplet(t *testing.T) {
	skipSiWindows(t)
	tr := &transportBoucleFactice{}
	p := paquetTest("id-trt-1")
	tr.boite = func(n int) (*coordlang.Livre, *ErreurRejet, error) {
		if n == 1 {
			return &coordlang.Livre{Paquet: p}, nil, nil
		}
		return nil, nil, nil // 204
	}
	ctx, annuler := context.WithCancel(context.Background())
	app := &appCompteur{f: func(n int) (*coordlang.Paquet, error) {
		annuler() // fin déterministe du test
		return &coordlang.Paquet{Tour: 14, Arrivee: "tour@atelier", Intention: "VERDICT", Payload: "réponse"}, nil
	}}
	c, err := NouveauClient(configBoucle(t, tr))
	if err != nil {
		t.Fatalf("NouveauClient : %v", err)
	}
	if err := c.Boucle(ctx, app); !errors.Is(err, context.Canceled) {
		t.Fatalf("Boucle : %v, want ctx.Err()", err)
	}
	if app.appels != 1 {
		t.Fatalf("OnPaquet appelé %d fois", app.appels)
	}
	if tr.nbDepots() != 1 {
		t.Fatalf("dépôts = %d, want 1 (la réponse)", tr.nbDepots())
	}
	rep := tr.depotPaquet(t, 0)
	if rep.Intention != "VERDICT" || rep.Depart != "test@atelier" || rep.Empreinte == "" {
		t.Fatalf("réponse déposée incorrecte : %+v", rep)
	}
	if len(tr.acks) != 1 || tr.acks[0] != "id-trt-1" {
		t.Fatalf("acks = %v", tr.acks)
	}
	if e := c.journal.lire("id-trt-1"); e == nil || e.Etat != EtatAcquitte {
		t.Fatalf("état final : %+v", e)
	}
	// Après retour de Boucle : état terminal, méthode réseau refusée.
	if _, err := c.Deposer(context.Background(), "14", "CONTRIBUTION", "a@b", "p"); !errors.Is(err, ErrBoucleTerminee) {
		t.Fatalf("Deposer après Boucle : %v", err)
	}
}

// TestBoucleNilReponseAckDirect : (nil, nil) = aucun dépôt, ack direct.
func TestBoucleNilReponseAckDirect(t *testing.T) {
	skipSiWindows(t)
	tr := &transportBoucleFactice{}
	p := paquetTest("id-nil-1")
	tr.boite = func(n int) (*coordlang.Livre, *ErreurRejet, error) {
		if n == 1 {
			return &coordlang.Livre{Paquet: p}, nil, nil
		}
		return nil, nil, nil
	}
	ctx, annuler := context.WithCancel(context.Background())
	app := &appCompteur{f: func(int) (*coordlang.Paquet, error) {
		annuler()
		return nil, nil
	}}
	c, _ := NouveauClient(configBoucle(t, tr))
	if err := c.Boucle(ctx, app); !errors.Is(err, context.Canceled) {
		t.Fatalf("Boucle : %v", err)
	}
	if tr.nbDepots() != 0 {
		t.Fatalf("aucun dépôt attendu, got %d", tr.nbDepots())
	}
	if len(tr.acks) != 1 {
		t.Fatalf("ack direct attendu : %v", tr.acks)
	}
	if e := c.journal.lire("id-nil-1"); e == nil || e.Etat != EtatAcquitte {
		t.Fatalf("état : %+v", e)
	}
}

// TestBoucleErreurDeuxFois (recettes 7, 8a) : 1re erreur -> ERREUR_1
// sans signal ; re-proposition -> 2e exécution -> ECHEC_TECHNIQUE
// (tentatives=2) + ECHEC_SIGNALE + ack.
func TestBoucleErreurDeuxFois(t *testing.T) {
	skipSiWindows(t)
	tr := &transportBoucleFactice{}
	p := paquetTest("id-err-1")
	tr.boite = func(n int) (*coordlang.Livre, *ErreurRejet, error) {
		if n == 1 || n == 2 {
			return &coordlang.Livre{Paquet: p}, nil, nil // re-proposition
		}
		return nil, nil, nil
	}
	ctx, annuler := context.WithCancel(context.Background())
	app := &appCompteur{f: func(n int) (*coordlang.Paquet, error) {
		if n == 2 {
			annuler()
		}
		return nil, AppErreur{Code: "LLM_TIMEOUT", Detail: "timeout"}
	}}
	c, _ := NouveauClient(configBoucle(t, tr))
	if err := c.Boucle(ctx, app); !errors.Is(err, context.Canceled) {
		t.Fatalf("Boucle : %v", err)
	}
	if app.appels != 2 {
		t.Fatalf("OnPaquet appelé %d fois, want 2 (jamais 3)", app.appels)
	}
	if tr.nbDepots() != 1 {
		t.Fatalf("dépôts = %d, want 1 (le signal)", tr.nbDepots())
	}
	signal := tr.depotPaquet(t, 0)
	if signal.Intention != coordlang.IntentionEchecTechnique {
		t.Fatalf("intention = %s, want ECHEC_TECHNIQUE", signal.Intention)
	}
	var pl struct {
		Tentatives     int    `json:"tentatives"`
		DerniereErreur string `json:"derniere_erreur"`
	}
	json.Unmarshal([]byte(signal.Payload), &pl)
	if pl.Tentatives != 2 || pl.DerniereErreur == "" {
		t.Fatalf("payload signal : %+v", pl)
	}
	if e := c.journal.lire("id-err-1"); e == nil || e.Etat != EtatEchecSignale || e.Tentatives != 2 {
		t.Fatalf("état final : %+v", e)
	}
}

// TestBoucleRepropositionAcquitte (recette 4) : entrée ACQUITTE
// re-proposée -> ack immédiat, sans OnPaquet.
func TestBoucleRepropositionAcquitte(t *testing.T) {
	skipSiWindows(t)
	tr := &transportBoucleFactice{}
	p := paquetTest("id-deja-1")
	ctx, annuler := context.WithCancel(context.Background())
	tr.boite = func(n int) (*coordlang.Livre, *ErreurRejet, error) {
		if n >= 3 {
			annuler()
			return nil, nil, nil
		}
		return &coordlang.Livre{Paquet: p}, nil, nil
	}
	app := &appCompteur{f: func(int) (*coordlang.Paquet, error) {
		t.Fatalf("OnPaquet ne doit jamais être rappelé sur entrée ACQUITTE")
		return nil, nil
	}}
	c, _ := NouveauClient(configBoucle(t, tr))
	// Pré-remplir le journal : entrée déjà ACQUITTE.
	sourceJSON, _ := json.Marshal(p)
	c.journal.reserver("id-deja-1", sourceJSON)
	e := c.journal.lire("id-deja-1")
	c.marquer(e, EtatAcquitte)
	if err := c.Boucle(ctx, app); !errors.Is(err, context.Canceled) {
		t.Fatalf("Boucle : %v", err)
	}
	if app.appels != 0 {
		t.Fatalf("OnPaquet appelé %d fois, want 0", app.appels)
	}
	if len(tr.acks) != 2 {
		t.Fatalf("acks = %v, want 2 acks immédiats", tr.acks)
	}
}

// TestBoucleRepriseExecuteRejeu (recette 8) : EXECUTE + reponse_pending
// au redémarrage -> rejeu à l'identique (DUPLICATE_ID = succès) puis
// ack -> ACQUITTE.
func TestBoucleRepriseExecuteRejeu(t *testing.T) {
	skipSiWindows(t)
	tr := &transportBoucleFactice{}
	ctx0, annuler0 := context.WithCancel(context.Background())
	tr.boite = func(n int) (*coordlang.Livre, *ErreurRejet, error) {
		if n >= 2 {
			annuler0()
		}
		return nil, nil, nil
	}
	reponse := coordlang.Paquet{ID: "rep-1", Tour: 14, Depart: "test@atelier",
		Arrivee: "tour@atelier", Intention: "VERDICT", Payload: "réponse"}
	repJSON, _ := json.Marshal(reponse)
	emp, _ := coordlang.EmpreinteJCS(reponse)
	reponse.Empreinte = emp
	repJSON, _ = json.Marshal(reponse)
	_ = ctx0
	app := &appCompteur{f: func(int) (*coordlang.Paquet, error) {
		t.Fatalf("OnPaquet ne doit pas être appelé dans ce scénario")
		return nil, nil
	}}
	c, _ := NouveauClient(configBoucle(t, tr))
	source := paquetTest("id-exec-1")
	sourceJSON, _ := json.Marshal(source)
	c.journal.reserver("id-exec-1", sourceJSON)
	e := c.journal.lire("id-exec-1")
	e.Etat = EtatExecute
	e.ReponsePending = repJSON
	e.ReponseID = "rep-1"
	e.Arrivee = "atelier"
	c.journal.transition(e)
	c.Close() // redémarrage simulé

	cfg := configBoucle(t, tr)
	cfg.Journal = c.cfg.Journal
	c2, err := NouveauClient(cfg)
	if err != nil {
		t.Fatalf("redémarrage : %v", err)
	}
	if err := c2.Boucle(ctx0, app); !errors.Is(err, context.Canceled) {
		t.Fatalf("Boucle : %v", err)
	}
	if tr.nbDepots() != 1 {
		t.Fatalf("dépôts = %d, want 1 (le rejeu)", tr.nbDepots())
	}
	if string(tr.depots[0]) != string(repJSON) {
		t.Fatalf("rejeu non identique octet à octet (recette 8b)")
	}
	if e := c2.journal.lire("id-exec-1"); e == nil || e.Etat != EtatAcquitte {
		t.Fatalf("état final : %+v", e)
	}
}

// TestBoucleRepriseReserveOrpheline (recette 8) : jamais ré-exécutée,
// jamais acquittée, échec signalé (tentatives=1, résultat inconnu).
func TestBoucleRepriseReserveOrpheline(t *testing.T) {
	skipSiWindows(t)
	tr := &transportBoucleFactice{}
	ctx, annuler := context.WithCancel(context.Background())
	tr.boite = func(n int) (*coordlang.Livre, *ErreurRejet, error) {
		if n >= 2 {
			annuler()
		}
		return nil, nil, nil
	}
	app := &appCompteur{f: func(int) (*coordlang.Paquet, error) {
		t.Fatalf("RESERVE orpheline : jamais de ré-exécution (frontière facturable)")
		return nil, nil
	}}
	c, _ := NouveauClient(configBoucle(t, tr))
	source := paquetTest("id-orph-1")
	sourceJSON, _ := json.Marshal(source)
	c.journal.reserver("id-orph-1", sourceJSON)
	c.Close() // crash simulé : l'entrée reste RESERVE

	cfg := configBoucle(t, tr)
	cfg.Journal = c.cfg.Journal
	c2, err := NouveauClient(cfg)
	if err != nil {
		t.Fatalf("redémarrage : %v", err)
	}
	if err := c2.Boucle(ctx, app); !errors.Is(err, context.Canceled) {
		t.Fatalf("Boucle : %v", err)
	}
	if app.appels != 0 {
		t.Fatalf("OnPaquet appelé %d fois, want 0", app.appels)
	}
	if tr.nbDepots() != 1 {
		t.Fatalf("dépôts = %d, want 1 (le signal)", tr.nbDepots())
	}
	signal := tr.depotPaquet(t, 0)
	if signal.Intention != coordlang.IntentionEchecTechnique {
		t.Fatalf("intention = %s", signal.Intention)
	}
	if signal.Arrivee != "atelier" || signal.Depart != "test@atelier" {
		t.Fatalf("signal mal adressé : %+v", signal)
	}
	var pl struct {
		Tentatives       int    `json:"tentatives"`
		CoutEstimeJetons int    `json:"cout_estime_jetons"`
		DerniereErreur   string `json:"derniere_erreur"`
	}
	json.Unmarshal([]byte(signal.Payload), &pl)
	if pl.Tentatives != 1 || pl.CoutEstimeJetons <= 0 {
		t.Fatalf("signal orpheline : %+v (tentatives=1, coût prudent non nul)", pl)
	}
	// Jamais acquittée : aucun ack pour l'orpheline.
	for _, id := range tr.acks {
		if id == "id-orph-1" {
			t.Fatalf("RESERVE orpheline ne doit jamais être acquittée")
		}
	}
	if e := c2.journal.lire("id-orph-1"); e == nil || e.Etat != EtatEchecSignale {
		t.Fatalf("état final : %+v", e)
	}
}

// TestBoucleBusInjoignable (recette 10/13) : N cycles consécutifs ->
// re-résolution -> arrêt déterministe ErrBusInjoignable.
func TestBoucleBusInjoignable(t *testing.T) {
	skipSiWindows(t)
	tr := &transportBoucleFactice{}
	tr.boite = func(int) (*coordlang.Livre, *ErreurRejet, error) {
		return nil, nil, errors.New("bus muet")
	}
	c, _ := NouveauClient(configBoucle(t, tr))
	err := c.Boucle(context.Background(), &appCompteur{f: func(int) (*coordlang.Paquet, error) { return nil, nil }})
	if !errors.Is(err, ErrBusInjoignable) {
		t.Fatalf("Boucle : %v, want ErrBusInjoignable", err)
	}
}
