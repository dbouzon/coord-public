// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Stress test de l'annuaire v0.7 : charge concurrente multi-opérations
// (hello/snapshots, heartbeat, announce, history, presence.response,
// défis) sur le registre en mémoire et sur le registre persistant, avec
// détection de courses (-race). Aucun réseau, aucun LLM, aucune adresse
// réelle. Objectifs : pas de deadlock, pas de course, invariants tenus
// (journal borné, quotas par adresse, aucune panique).

package annuaire

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
)

// TestStressAnnuaireConcurrent : 16 goroutines x 400 opérations mixtes sur
// 300 participants, plus un évaluateur de présence en parallèle. Horloge
// système (pas d'injection) : conditions réalistes, quotas actifs.
func TestStressAnnuaireConcurrent(t *testing.T) {
	a := Nouveau()
	accorderLecture(a, "p000@atelier")
	for i := 0; i < 300; i++ {
		a.Politique().Definir(fmt.Sprintf("p%03d@atelier", i), &Droits{Lecture: true})
	}
	const nbPart = 300
	for i := 0; i < nbPart; i++ {
		if err := a.Inscrire("application", fmt.Sprintf("p%03d@atelier", i), "atelier"); err != nil {
			t.Fatal(err)
		}
	}
	var ok, refuse atomic.Int64
	var wg sync.WaitGroup
	op := func(addr string) {
		p, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"hello","request_id":"s","page_size":50}`, "s", addr)
		var r Reponse
		if json.Unmarshal([]byte(p), &r) == nil {
			if r.Code == CodeOK {
				ok.Add(1)
			} else {
				refuse.Add(1)
			}
		}
	}
	annoncer := func(addr string) {
		p, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"announce","request_id":"s","participant":{"participant_type":"application","display_name":"charge"}}`, "s", addr)
		var e ReponseErreur
		if json.Unmarshal([]byte(p), &e) == nil {
			if e.Code == CodeOK || e.Code == "" {
				ok.Add(1)
			} else {
				refuse.Add(1)
			}
		}
	}
	battre := func(addr string) {
		p, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"heartbeat","request_id":"s"}`, "s", addr)
		var e ReponseErreur
		if json.Unmarshal([]byte(p), &e) == nil {
			if e.Code == CodeOK || e.Code == "" {
				ok.Add(1)
			} else {
				refuse.Add(1)
			}
		}
	}
	historier := func(addr string) {
		p, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"history","request_id":"s","page_size":10}`, "s", addr)
		var r Reponse
		if json.Unmarshal([]byte(p), &r) == nil {
			if r.Code == CodeOK {
				ok.Add(1)
			} else {
				refuse.Add(1)
			}
		}
	}
	// charge
	for g := 0; g < 16; g++ {
		wg.Add(1)
		go func(seed int) {
			defer wg.Done()
			rg := rand.New(rand.NewSource(int64(seed)))
			for i := 0; i < 400; i++ {
				addr := fmt.Sprintf("p%03d@atelier", rg.Intn(nbPart))
				switch rg.Intn(4) {
				case 0:
					op(addr)
				case 1:
					annoncer(addr)
				case 2:
					battre(addr)
				default:
					historier(addr)
				}
			}
		}(g)
	}
	// évaluateur de présence en parallèle (défis, TTL)
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 2000; i++ {
			a.DefisEnAttente()
		}
	}()
	wg.Wait()
	// invariants : journal borné, aucun participant perdu
	if len(a.Evenements()) > TailleJournalMax {
		t.Fatalf("journal non borné : %d", len(a.Evenements()))
	}
	h, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"hello","request_id":"final","page_size":500}`, "final", "p000@atelier")
	var r Reponse
	if json.Unmarshal([]byte(h), &r) != nil || len(r.Participants) != nbPart {
		t.Fatalf("participants attendus %d : %d", nbPart, len(r.Participants))
	}
	t.Logf("opérations: ok=%d refusées(quota)= %d, journal=%d", ok.Load(), refuse.Load(), len(a.Evenements()))
}

// TestStressPersistanceConcurrente : 8 goroutines x 200 heartbeat/announce
// sur un annuaire persistant (SQLite), puis fermeture/rouverture : fiches
// et révisions cohérentes, historique complet.
func TestStressPersistanceConcurrente(t *testing.T) {
	chemin := filepath.Join(t.TempDir(), "stress.db")
	a, err := Ouvrir(chemin)
	accorderLecture(a, "q000@atelier")
	for i := 0; i < 200; i++ {
		a.Politique().Definir(fmt.Sprintf("q%03d@atelier", i), &Droits{Lecture: true})
	}
	if err != nil {
		t.Fatal(err)
	}
	const nbPart = 50
	for i := 0; i < nbPart; i++ {
		if err := a.Inscrire("application", fmt.Sprintf("q%03d@atelier", i), "atelier"); err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(seed int) {
			defer wg.Done()
			rg := rand.New(rand.NewSource(int64(seed) + 1000))
			for i := 0; i < 200; i++ {
				addr := fmt.Sprintf("q%03d@atelier", rg.Intn(nbPart))
				if rg.Intn(2) == 0 {
					a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"heartbeat","request_id":"s"}`, "s", addr)
				} else {
					a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"announce","request_id":"s","participant":{"participant_type":"application","display_name":"charge-persistante"}}`, "s", addr)
				}
			}
		}(g)
	}
	wg.Wait()
	if err := a.Fermer(); err != nil {
		t.Fatal(err)
	}
	b, err := Ouvrir(chemin)
	accorderLecture(b, "q000@atelier")
	for i := 0; i < 200; i++ {
		b.Politique().Definir(fmt.Sprintf("q%03d@atelier", i), &Droits{Lecture: true})
	}
	if err != nil {
		t.Fatal(err)
	}
	defer b.Fermer()
	h, _ := b.TraiterDemande(`{"extension":"coord.directory.v1","operation":"hello","request_id":"h","page_size":500}`, "h", "q000@atelier")
	var r Reponse
	if json.Unmarshal([]byte(h), &r) != nil || len(r.Participants) != nbPart {
		t.Fatalf("fiches après rouverture : %d", len(r.Participants))
	}
	// chaque annonce acceptée a incrémenté la révision ; aucune fiche corrompue
	for _, p := range r.Participants {
		if p.ProfileRevision == 0 {
			t.Fatalf("révision nulle : %+v", p)
		}
	}
	t.Logf("fiches rechargées : %d, journal : %d", len(r.Participants), len(b.Evenements()))
}

// TestStressCurseursParalleles : création et consommation parallèle de
// snapshots et curseurs : aucun doublon, aucun mélange entre émetteurs.
func TestStressCurseursParalleles(t *testing.T) {
	a := Nouveau()
	for i := 0; i < 100; i++ {
		if err := a.Inscrire("application", fmt.Sprintf("c%03d@atelier", i), "atelier"); err != nil {
			t.Fatal(err)
		}
	}
	accorderLecture(a, "c000@atelier", "c001@atelier", "c002@atelier", "c003@atelier", "c004@atelier", "c005@atelier", "c006@atelier", "c007@atelier")
	var wg sync.WaitGroup
	errs := make(chan string, 64)
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(emetteur string) {
			defer wg.Done()
			ids := map[string]bool{}
			curseur := ""
			for {
				req := `{"extension":"coord.directory.v1","operation":"hello","request_id":"s","page_size":13` + curseur + `}`
				p, _ := a.TraiterDemande(req, "s", emetteur)
				var r Reponse
				if json.Unmarshal([]byte(p), &r) != nil || r.Code != CodeOK {
					errs <- "page refusée"
					return
				}
				for _, part := range r.Participants {
					if ids[part.ParticipantID] {
						errs <- "doublon"
						return
					}
					ids[part.ParticipantID] = true
				}
				if r.Page.Complete {
					break
				}
				if r.Page.NextCursor == nil {
					errs <- "curseur manquant"
					return
				}
				curseur = `,"cursor":"` + *r.Page.NextCursor + `"`
			}
			if len(ids) != 100 {
				errs <- fmt.Sprintf("omission : %d", len(ids))
			}
		}(fmt.Sprintf("c%03d@atelier", g))
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Fatal(e)
	}
}
