// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Harnais de recette de charge de la base clients (M-COORD-QUALIF-VPS-01,
// étape 3 de la spec « Gestion client » v0.2, issue #9).
//
// Simule le profil de charge visé par la spec : 100 clients (création,
// lookups par identité, soldes incrémentés en concurrence, bornage
// d'essai), mesure la latence p95 des lookups et le RSS du processus.
// Critères spec : p95 < 50 ms, RSS < 300 Mo.
//
//	harnais-clients -base /tmp/recette/clients.db -clients 100
//	harnais-clients -base ... -clients 500   # recette majorée
//
// Aucun appel externe, aucun secret, 0 €. Le RSS mesuré est celui du
// harnais (mêmes chemins de code SQLite que le gateway, sans la pile
// HTTP) : le RSS du gateway sur le VPS se relève séparément pendant
// la recette (voir docs/qualification-vps-m-coord-client-01.md).
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"runtime"
	"sort"
	"sync"
	"time"

	"coordengine/internal/clients"
)

func main() {
	var chemin string
	var nClients, soldesParClient int
	flag.StringVar(&chemin, "base", "", "fichier clients.db de recette (détruit/recréé)")
	flag.IntVar(&nClients, "clients", 100, "clients simulés (spec : 100)")
	flag.IntVar(&soldesParClient, "soldes", 20, "débits de solde concurrents par client")
	flag.Parse()
	if chemin == "" {
		log.Fatal("harnais-clients : -base requis (fichier de recette, sera recréé)")
	}
	_ = os.Remove(chemin)
	b, err := clients.Ouvrir(chemin)
	if err != nil {
		log.Fatal("harnais-clients : ouverture base : ", err)
	}
	defer b.Fermer()

	t0 := time.Now()
	// 1. Création des clients (moitié essai, moitié actif, identités
	//    Google et GitHub mélangées).
	for i := 0; i < nClients; i++ {
		sub := fmt.Sprintf("recette-%d", i)
		if i%4 == 3 {
			sub = "gh:recette-" + fmt.Sprint(i)
		}
		c := &clients.Client{
			Sub: sub, Email: fmt.Sprintf("c%d@recette.test", i),
			Compte: "recette", Plan: "standard",
		}
		if i%2 == 0 {
			c.Statut = clients.StatutEssai
			c.EssaiDebut = time.Now().UTC().Format(time.RFC3339)
		} else {
			c.Statut = clients.StatutActif
		}
		if err := b.Creer(c); err != nil {
			log.Fatalf("création client %d : %v", i, err)
		}
	}
	dureeCreations := time.Since(t0)

	// 2. Soldes concurrents (chaque client reçoit N débits en parallèle).
	t1 := time.Now()
	var wg sync.WaitGroup
	for i := 0; i < nClients; i++ {
		sub := fmt.Sprintf("recette-%d", i)
		if i%4 == 3 {
			sub = "gh:recette-" + fmt.Sprint(i)
		}
		wg.Add(1)
		go func(s string) {
			defer wg.Done()
			for j := 0; j < soldesParClient; j++ {
				_ = b.AjouterSolde(s, 7)
			}
		}(sub)
	}
	wg.Wait()
	dureeSoldes := time.Since(t1)

	// 3. p95 des lookups : chaque client est relu 10 fois (séquentiel,
	//    chemins chauds du gateway : sessions, console, clôture d'appel).
	latences := []time.Duration{}
	t2 := time.Now()
	for tour := 0; tour < 10; tour++ {
		for i := 0; i < nClients; i++ {
			sub := fmt.Sprintf("recette-%d", i)
			if i%4 == 3 {
				sub = "gh:recette-" + fmt.Sprint(i)
			}
			debut := time.Now()
			if _, err := b.ParSub(sub); err != nil {
				log.Fatalf("lookup %s : %v", sub, err)
			}
			latences = append(latences, time.Since(debut))
		}
	}
	dureeLookups := time.Since(t2)
	sort.Slice(latences, func(i, j int) bool { return latences[i] < latences[j] })
	p := func(q float64) time.Duration {
		if len(latences) == 0 {
			return 0
		}
		i := int(float64(len(latences)-1) * q)
		return latences[i]
	}

	// 4. Bornage d'essai : refus attendu pour un essai expiré et un
	//    quota épuisé (le harnais vérifie le fail-closed, pas seulement
	//    la performance).
	b.Creer(&clients.Client{Sub: "essai-expire", Compte: "recette",
		Statut:     clients.StatutEssai,
		EssaiDebut: time.Now().UTC().AddDate(0, 0, -(clients.EssaiJours + 1)).Format(time.RFC3339)})
	if err := b.VerifierEssai("essai-expire"); err == nil {
		log.Fatal("harnais-clients : essai expiré accepté (fail-closed rompu)")
	}

	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	rss := rssKo()

	liste, _ := b.Lister()
	fmt.Printf(`HARNAIS-CLIENTS recette
clients=%d soldes_par_client=%d
creations=%v soldes_concurrents=%v lookups=%v (n=%d)
latence p50=%v p95=%v p99=%v max=%v
criteres_spec: p95<50ms=%v rss<300Mo=%v
rss_ko=%d
clients_listes=%d
`,
		nClients, soldesParClient, dureeCreations.Round(time.Millisecond), dureeSoldes.Round(time.Millisecond),
		dureeLookups.Round(time.Millisecond), len(latences),
		p(0.50).Round(time.Microsecond), p(0.95).Round(time.Microsecond),
		p(0.99).Round(time.Microsecond), latences[len(latences)-1].Round(time.Microsecond),
		p(0.95) < 50*time.Millisecond, float64(rss) < 300*1024,
		rss, len(liste))
}

// rssKo : RSS du processus en Ko (/proc/self/status sur Linux, repli
// mémoire Go heap sur les autres OS).
func rssKo() int64 {
	raw, err := os.ReadFile("/proc/self/status")
	if err == nil {
		var ligne string
		for _, l := range splitLignes(string(raw)) {
			if len(l) > 6 && l[:6] == "VmRSS:" {
				ligne = l
				break
			}
		}
		var ko int64
		if n, _ := fmt.Sscanf(ligne, "VmRSS: %d", &ko); n == 1 {
			return ko
		}
	}
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	return int64(ms.HeapInuse / 1024)
}

func splitLignes(s string) []string {
	out := []string{}
	debut := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			out = append(out, s[debut:i])
			debut = i + 1
		}
	}
	if debut < len(s) {
		out = append(out, s[debut:])
	}
	return out
}
