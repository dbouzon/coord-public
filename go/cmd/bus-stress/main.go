// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Commande bus-stress : stress test A/B du bus COORD Lang v0.6 (spec §12.7).
// Deux ateliers (atelier-a, atelier-b) echangent de vrais paquets HTTP sur le
// serveur loopback du bus, depot + boite + ack en charge, duree limitee.
// Aucun appel LLM : ce harnais mesure le bus, pas les modeles.
package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"coordengine/internal/coordlang"
)

// uuid4 : identifiant aleatoire conforme a la forme §3.
func uuid4() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

var (
	acceptes atomic.Int64
	rejets   atomic.Int64
	livres   atomic.Int64
	acks     atomic.Int64
	erreurs  atomic.Int64
	rejetPar sync.Map // code -> compteur
)

func main() {
	duree := flag.Duration("duree", 3*time.Minute, "duree du stress (defaut 3m)")
	db := flag.String("db", "/tmp/bus-stress-reg.db", "chemin SQLite du registre")
	flag.Parse()

	bus, err := coordlang.NouveauBus(coordlang.Config{DB: *db})
	if err != nil {
		panic(err)
	}
	defer bus.Fermer()
	bus.InscrireProcess("atelier-a", []string{"a1@atelier-a", "a2@atelier-a"})
	bus.InscrireProcess("atelier-b", []string{"b1@atelier-b", "b2@atelier-b"})
	bus.InscrireProcess("coord", []string{coordlang.AdressePilote})
	bus.InscrireProcess("systeme", []string{coordlang.AdresseTour})
	// Jetons : un secret par emetteur, jamais ecrit dans les journaux.
	bus.EmettreJeton("stress-a1", []string{"a1@atelier-a"}, time.Time{})
	bus.EmettreJeton("stress-a2", []string{"a2@atelier-a"}, time.Time{})
	bus.EmettreJeton("stress-b1", []string{"b1@atelier-b"}, time.Time{})
	bus.EmettreJeton("stress-b2", []string{"b2@atelier-b"}, time.Time{})

	srv := &http.Server{Addr: "127.0.0.1:8799", Handler: coordlang.NouveauServeur(bus)}
	go func() { _ = srv.ListenAndServe() }()
	time.Sleep(200 * time.Millisecond)

	client := &http.Client{Timeout: 10 * time.Second}

	// Emetteurs : 8 workers qui deposent des paquet A->B et B->A.
	var wg sync.WaitGroup
	// Canal de fin : fermeture diffusee a TOUS les workers (time.After ne
	// reveille qu'un seul recepteur, bug du premier harnais).
	stop := make(chan struct{})
	go func() {
		time.Sleep(*duree)
		close(stop)
	}()
	emetteurs := [][2]string{
		{"a1@atelier-a", "b1@atelier-b"}, {"a2@atelier-a", "b2@atelier-b"},
		{"b1@atelier-b", "a1@atelier-a"}, {"b2@atelier-b", "a2@atelier-a"},
	}
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			dep, arr := emetteurs[i%4][0], emetteurs[i%4][1]
			secret := "stress-" + strings.Split(dep, "@")[0]
			for {
				select {
				case <-stop:
					return
				default:
				}
				p := coordlang.Paquet{
					ID:          uuid4(),
					LangVersion: coordlang.LangVersion,
					Tour:        0,
					Depart:      dep,
					Arrivee:     arr,
					Intention:   coordlang.IntentionVerdict,
					Horodatage:  time.Now().UTC().Format(time.RFC3339),
					Payload:     strings.Repeat("stress A/B v0.6 ", 60),
				}
				e, err := coordlang.EmpreinteJCS(p)
				if err != nil {
					erreurs.Add(1)
					continue
				}
				p.Empreinte = e
				corps, _ := json.Marshal(p)
				req, _ := http.NewRequest("POST", "http://127.0.0.1:8799/v1/paquets", bytes.NewReader(corps))
				req.Header.Set("Authorization", "Bearer "+secret)
				req.Header.Set("X-Coord-Lang-Version", coordlang.LangVersion)
				rep, err := client.Do(req)
				if err != nil {
					erreurs.Add(1)
					continue
				}
				io.Copy(io.Discard, rep.Body)
				rep.Body.Close()
				switch rep.StatusCode {
				case 202:
					acceptes.Add(1)
				case 409, 400, 401, 403, 404, 429:
					rejets.Add(1)
					var r struct {
						Code string `json:"code"`
					}
					body, _ := io.ReadAll(rep.Body)
					json.Unmarshal(body, &r)
					v, _ := rejetPar.LoadOrStore(r.Code, new(atomic.Int64))
					v.(*atomic.Int64).Add(1)
				default:
					erreurs.Add(1)
				}
			}
		}(i)
	}

	// Consommateurs : boite + ack par adresse, 4 workers.
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			adresse := []string{"a1@atelier-a", "a2@atelier-a", "b1@atelier-b", "b2@atelier-b"}[i]
			secret := "stress-" + strings.Split(adresse, "@")[0]
			for {
				select {
				case <-stop:
					return
				default:
				}
				req, _ := http.NewRequest("GET", "http://127.0.0.1:8799/v1/boite?adresse="+adresse, nil)
				req.Header.Set("Authorization", "Bearer "+secret)
				rep, err := client.Do(req)
				if err != nil {
					erreurs.Add(1)
					continue
				}
				var l struct {
					Paquet coordlang.Paquet `json:"paquet"`
					Statut string           `json:"statut"`
				}
				body, _ := io.ReadAll(rep.Body)
				rep.Body.Close()
				if rep.StatusCode == 200 {
					livres.Add(1)
					json.Unmarshal(body, &l)
					reqA, _ := http.NewRequest("POST", "http://127.0.0.1:8799/v1/paquets/"+l.Paquet.ID+"/ack?adresse="+adresse, nil)
					reqA.Header.Set("Authorization", "Bearer "+secret)
					repA, err := client.Do(reqA)
					if err != nil {
						erreurs.Add(1)
						continue
					}
					io.Copy(io.Discard, repA.Body)
					repA.Body.Close()
					if repA.StatusCode == 200 {
						acks.Add(1)
					} else {
						rejets.Add(1)
					}
				} else if rep.StatusCode != 204 {
					rejets.Add(1)
				}
				time.Sleep(2 * time.Millisecond)
			}
		}(i)
	}

	// Suivi : un point toutes les 15 s.
	debut := time.Now()
	for {
		time.Sleep(15 * time.Second)
		ecoule := time.Since(debut).Seconds()
		fmt.Printf("[STAT] t=%4.0fs depots=%d rejets=%d livres=%d acks=%d erreurs=%d (debit %.0f depots/s)\n",
			ecoule, acceptes.Load(), rejets.Load(), livres.Load(), acks.Load(), erreurs.Load(),
			float64(acceptes.Load())/ecoule)
		if ecoule >= duree.Seconds() {
			break
		}
	}
	wg.Wait()

	total := acceptes.Load() + rejets.Load() + erreurs.Load()
	fmt.Printf("\n[RESULTAT] duree=%.0fs total_tentatives=%d depots_202=%d rejets=%d livres=%d acks_200=%d erreurs=%d\n",
		time.Since(debut).Seconds(), total, acceptes.Load(), rejets.Load(), livres.Load(), acks.Load(), erreurs.Load())
	fiab := 1.0
	if total > 0 {
		fiab = float64(acceptes.Load()+livres.Load()) / float64(total)
	}
	fmt.Printf("[RESULTAT] fiabilite (depots+livres)/tentatives = %.4f ; depots non livres = %d ; acks manquants = %d\n",
		fiab, acceptes.Load()-livres.Load(), livres.Load()-acks.Load())
	rejetPar.Range(func(k, v any) bool {
		fmt.Printf("[REJET] %s = %d\n", k, v.(*atomic.Int64).Load())
		return true
	})
	fmt.Println("[METRICS]")
	fmt.Println(bus.Compteurs().MetricsText())
}
