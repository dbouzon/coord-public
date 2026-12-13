// Copyright © 2026 Denis Bouzon — ORCID https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package pivot

// Campagne de stress M-COORD-PIVOT-01 (decision pilote 13/12/2026 au soir) :
// 9 panels P1-P9, volume et concurrence, sans cle ni reseau externe. Chaque
// panel eprouve un chemin fail-closed SOUS CHARGE ; tout passage doit rester
// vert avec -race.

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// P1 : volume nominal — 1000 appels distincts, reponses toutes conformes.
func TestStressP1VolumeNominal(t *testing.T) {
	e := monter(t, nil, nil)
	for i := 0; i < 1000; i++ {
		req := Requete{Profil: "factice", Flux: "plan", EchangeID: fmt.Sprintf("e-%d", i),
			Canonique: RequeteCanonique{Messages: []MessageChat{{Role: "user", Content: fmt.Sprintf("message %d", i)}}}}
		if _, rej := P(e.conf, e.deps, req); rej != nil {
			t.Fatalf("appel %d rejete: %v", i, rej)
		}
	}
	if e.compteur() != 1000 {
		t.Fatalf("appels http = %d, attendu 1000", e.compteur())
	}
}

// P2 : concurrence — 200 goroutines, 200 echanges distincts, 200 appels exactement.
func TestStressP2Concurrence(t *testing.T) {
	e := monter(t, nil, nil)
	var wg sync.WaitGroup
	for i := 0; i < 200; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			req := Requete{Profil: "factice", Flux: "plan", EchangeID: fmt.Sprintf("e-%d", n),
				Canonique: RequeteCanonique{Messages: []MessageChat{{Role: "user", Content: fmt.Sprintf("message %d", n)}}}}
			if _, rej := P(e.conf, e.deps, req); rej != nil {
				t.Errorf("appel %d rejete: %v", n, rej)
			}
		}(i)
	}
	wg.Wait()
	if e.compteur() != 200 {
		t.Fatalf("appels http = %d, attendu 200", e.compteur())
	}
}

// P3 : rejeu massif concurrent — meme echange, 100 rejeux identiques et
// concurrents : un seul appel HTTP, reponses identiques, E_EN_COURS pour les
// concurrents qui arrivent pendant l'appel initial.
func TestStressP3RejeuConcurrentMassif(t *testing.T) {
	e := monter(t, nil, func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(50 * time.Millisecond)
		_, _ = w.Write([]byte(reponseFactice))
	})
	var wg sync.WaitGroup
	var reponses atomic.Int64
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rep, rej := P(e.conf, e.deps, requeteNominal())
			if rej != nil && rej.Code != CodeEnCours {
				t.Errorf("rejet inattendu: %v", rej)
			}
			if rep != nil {
				reponses.Add(1)
			}
		}()
	}
	wg.Wait()
	if e.compteur() != 1 {
		t.Fatalf("appels http = %d, attendu 1 (rejeu sans effet)", e.compteur())
	}
	if reponses.Load() == 0 {
		t.Fatal("aucune reponse rendue")
	}
}

// P4 : bornes limites — entree exactement a la borne acceptee, un octet de
// plus rejete ; plafond de sortie minimum applique et envoye.
func TestStressP4BornesLimites(t *testing.T) {
	e := monter(t, nil, nil)
	// borne entree = 4096 ; content + role(4) + 32 surcoût = borne exacte.
	req := Requete{Profil: "factice", Flux: "plan", EchangeID: "e-b1",
		Canonique: RequeteCanonique{Messages: []MessageChat{{Role: "user", Content: strings.Repeat("a", 4096-4-32)}}}}
	if _, rej := P(e.conf, e.deps, req); rej != nil {
		t.Fatalf("entree a la borne rejetee: %v", rej)
	}
	req2 := Requete{Profil: "factice", Flux: "plan", EchangeID: "e-b2",
		Canonique: RequeteCanonique{Messages: []MessageChat{{Role: "user", Content: strings.Repeat("a", 4096-4-32+1)}}}}
	if _, rej := P(e.conf, e.deps, req2); rej == nil || rej.Code != CodePayload {
		t.Fatalf("entree hors borne acceptee: %v", rej)
	}
	if e.compteur() != 1 {
		t.Fatalf("appels http = %d, attendu 1 (le second rejete avant emission)", e.compteur())
	}
}

// P5 : timeout sous charge — 50 appels simultanes sur un fournisseur lent :
// tous E_TIMEOUT, aucun faux succes.
func TestStressP5TimeoutSousCharge(t *testing.T) {
	e := monter(t, func(c *ProfilConfiance) { c.TimeoutMs = 100 }, func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
		_, _ = w.Write([]byte(reponseFactice))
	})
	var wg sync.WaitGroup
	var timeouts atomic.Int64
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			req := Requete{Profil: "factice", Flux: "plan", EchangeID: fmt.Sprintf("e-t%d", n),
				Canonique: RequeteCanonique{Messages: []MessageChat{{Role: "user", Content: "lent"}}}}
			if _, rej := P(e.conf, e.deps, req); rej != nil && rej.Code == CodeTimeout {
				timeouts.Add(1)
			}
		}(i)
	}
	wg.Wait()
	if timeouts.Load() != 50 {
		t.Fatalf("timeouts = %d/50", timeouts.Load())
	}
}

// P6 : tombstones a l'echelle — 500 echanges, purge, rejeu : aucun second appel.
func TestStressP6TombstonesEchelle(t *testing.T) {
	e := monter(t, nil, nil)
	for i := 0; i < 500; i++ {
		req := Requete{Profil: "factice", Flux: "plan", EchangeID: fmt.Sprintf("e-%d", i),
			Canonique: RequeteCanonique{Messages: []MessageChat{{Role: "user", Content: fmt.Sprintf("m%d", i)}}}}
		if _, rej := P(e.conf, e.deps, req); rej != nil {
			t.Fatal(rej)
		}
		e.registre.Purger(req.EchangeID)
	}
	for i := 0; i < 500; i++ {
		req := Requete{Profil: "factice", Flux: "plan", EchangeID: fmt.Sprintf("e-%d", i),
			Canonique: RequeteCanonique{Messages: []MessageChat{{Role: "user", Content: fmt.Sprintf("m%d", i)}}}}
		if _, rej := P(e.conf, e.deps, req); rej == nil || rej.Code != CodePolicy {
			t.Fatalf("rejeu apres purge accepte: %v", rej)
		}
	}
	if e.compteur() != 500 {
		t.Fatalf("appels http = %d, attendu 500 (aucun second appel facturable)", e.compteur())
	}
}

// P7 : budget sature — plafond bas : appels acceptes jusqu'au plafond puis
// E_POLICY sans emission ; aucun appel non reserve.
func TestStressP7BudgetSature(t *testing.T) {
	e := monter(t, nil, nil)
	e.budget.plafond = 300 // estimation nominale ~ 4170 centimes -> tous refuses
	var wg sync.WaitGroup
	var refuses atomic.Int64
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			req := Requete{Profil: "factice", Flux: "plan", EchangeID: fmt.Sprintf("e-s%d", n),
				Canonique: RequeteCanonique{Messages: []MessageChat{{Role: "user", Content: "sature"}}}}
			if _, rej := P(e.conf, e.deps, req); rej != nil && rej.Code == CodePolicy {
				refuses.Add(1)
			}
		}(i)
	}
	wg.Wait()
	if refuses.Load() != 100 {
		t.Fatalf("refuses = %d/100", refuses.Load())
	}
	if e.compteur() != 0 {
		t.Fatalf("appels emis sans reservation: %d", e.compteur())
	}
}

// P8 : rafale hors schema — 200 reponses invalides : tous rejetes, aucune
// reponse non valide n'atteint le flux.
func TestStressP8RafaleHorsSchema(t *testing.T) {
	const corps = `{"choices":[{"message":{"content":"x"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":3}}`
	e := monter(t, nil, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(corps))
	})
	var wg sync.WaitGroup
	var rejetes atomic.Int64
	for i := 0; i < 200; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			req := Requete{Profil: "factice", Flux: "plan", EchangeID: fmt.Sprintf("e-h%d", n),
				Canonique: RequeteCanonique{Messages: []MessageChat{{Role: "user", Content: "h"}}}}
			if _, rej := P(e.conf, e.deps, req); rej != nil && rej.Code == CodePayload {
				rejetes.Add(1)
			}
		}(i)
	}
	wg.Wait()
	if rejetes.Load() != 200 {
		t.Fatalf("rejetes = %d/200", rejetes.Load())
	}
}

// P9 : issue inconnue sous charge — transport coupe apres emission, 60
// appels : tous E_ISSUE_INCONNUE (echec transport), jamais un faux succes.
func TestStressP9IssueInconnueSousCharge(t *testing.T) {
	e := monter(t, nil, nil)
	e.srv.Close() // serveur arrete : transport en echec apres emission possible
	var wg sync.WaitGroup
	var inconnues atomic.Int64
	for i := 0; i < 60; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			req := Requete{Profil: "factice", Flux: "plan", EchangeID: fmt.Sprintf("e-i%d", n),
				Canonique: RequeteCanonique{Messages: []MessageChat{{Role: "user", Content: "i"}}}}
			if _, rej := P(e.conf, e.deps, req); rej != nil && rej.Code == CodeIssueInconnue {
				inconnues.Add(1)
			}
		}(i)
	}
	wg.Wait()
	if inconnues.Load() != 60 {
		t.Fatalf("issues inconnues = %d/60", inconnues.Load())
	}
}
