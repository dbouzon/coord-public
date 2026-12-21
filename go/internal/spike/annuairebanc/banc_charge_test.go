// Copyright © 2026 Denis Bouzon — ORCID https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Spike de charge du banc #218 (verdict 7896569213, corrections 2 et 3) :
// vraies connexions TCP loopback uniquement, un banc à la fois. Phases
// séparées : OUVERTURE (dial + négociation CNET v2), DÉCOUVERTE (hello),
// RÉGIME ÉTABLI (connection.request/release sur session déjà négociée).
// Paliers 1/4/16/50 clients, 1 répétition d'échauffement non comptée puis
// 5 répétitions mesurées ; PÉRIMÈTRES PUBLIÉS SÉPARÉMENT : tentatives/s
// (toutes trames envoyées), réussies/s (réponses OK), latences PAR REQUÊTE
// (p50_req/p95_req) et PAR CYCLE COMPLET request+release (p50_cycle/
// p95_cycle). Les refus de quota (RATE_LIMITED, RESOURCE_EXHAUSTED) sont
// comptés par code et par PHASE, distingués des erreurs de transport.
// Invariant vérifié par phase, échauffement compris : OK + refus + erreurs
// = tentatives. CPU via getrusage (RUSAGE_SELF), mémoire en différences
// SIGNÉES + valeurs absolues (MemStats HeapAlloc, RSS /proc/self/statm).
// Brut appendé dans mesures/charge-annuaire.jsonl, erreurs d'écriture
// fatales ; les synthèses de la PR sont recalculées DEPUIS ce JSONL.
// Gated : BANC_ANNUAIRE_EXE=1. Panne injectée : BANC_ANNUAIRE_PANNE=1,
// test POSITIF — il réussit uniquement si le fail-closed est observé.

package annuairebanc

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"coordengine/internal/annuaire"
	"coordengine/internal/coordrail"
)

const (
	chargeRépétitions = 5  // mesurées ; +1 échauffement non compté
	chargeCycles      = 20 // cycles request+release par client en régime établi
)

// médiane : médiane d'une tranche.
func médiane(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	y := append([]float64(nil), xs...)
	sort.Float64s(y)
	return y[len(y)/2]
}

// centile95 : p95 empirique.
func centile95(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	y := append([]float64(nil), xs...)
	sort.Float64s(y)
	i := len(y) * 95 / 100
	if i >= len(y) {
		i = len(y) - 1
	}
	return y[i]
}

type ligneCharge struct {
	Phase           string         `json:"phase"`
	Clients         int            `json:"clients"`
	Répétition      int            `json:"repetition"`
	Tentatives      int            `json:"tentatives"`
	OK              int            `json:"ok"`
	Refus           map[string]int `json:"refus"`
	Erreurs         int            `json:"erreurs"`
	DuréeMS         float64        `json:"duree_ms"`
	TentativesParS  float64        `json:"tentatives_par_s"`
	RéussiesParS    float64        `json:"reussies_par_s"`
	P50RequêteUS    float64        `json:"p50_req_us"`
	P95RequêteUS    float64        `json:"p95_req_us"`
	P50CycleUS      float64        `json:"p50_cycle_us"`
	P95CycleUS      float64        `json:"p95_cycle_us"`
	CPUMS           float64        `json:"cpu_ms"`
	HeapAvantOctets int64          `json:"heap_avant_octets"`
	HeapAprèsOctets int64          `json:"heap_apres_octets"`
	HeapDiffOctets  int64          `json:"heap_diff_octets"`
	RSSAvantOctets  int64          `json:"rss_avant_octets"`
	RSSAprèsOctets  int64          `json:"rss_apres_octets"`
	RSSDiffOctets   int64          `json:"rss_diff_octets"`
	Préambules      int            `json:"preambules"`
	Trames          int            `json:"trames"`
}

// vérifier : invariant de comptage, échauffement compris.
func (l *ligneCharge) vérifier(t *testing.T) {
	t.Helper()
	refusTotal := 0
	for _, v := range l.Refus {
		refusTotal += v
	}
	if l.OK+refusTotal+l.Erreurs != l.Tentatives {
		t.Fatalf("%s (clients %d, rép %d) : OK %d + refus %d + erreurs %d != tentatives %d",
			l.Phase, l.Clients, l.Répétition, l.OK, refusTotal, l.Erreurs, l.Tentatives)
	}
}

func (l *ligneCharge) écrire(t *testing.T) {
	t.Helper()
	if err := os.MkdirAll("mesures", 0o755); err != nil {
		t.Fatalf("mesures : %v", err)
	}
	f, err := os.OpenFile(filepath.Join("mesures", "charge-annuaire.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatalf("journal mesures : %v", err)
	}
	defer f.Close()
	b, err := json.Marshal(l)
	if err != nil {
		t.Fatalf("sérialisation ligne : %v", err)
	}
	if _, err := f.Write(append(b, '\n')); err != nil {
		t.Fatalf("écriture mesures : %v", err)
	}
}

func rssActuel() int64 {
	b, err := os.ReadFile("/proc/self/statm")
	if err != nil {
		return -1
	}
	champs := strings.Fields(string(b))
	if len(champs) < 2 {
		return -1
	}
	pages, _ := strconv.ParseInt(champs[1], 10, 64)
	return pages * 4096
}

func cpuActuel() float64 {
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		return -1
	}
	u := float64(ru.Utime.Sec)*1e3 + float64(ru.Utime.Usec)/1e3
	s := float64(ru.Stime.Sec)*1e3 + float64(ru.Stime.Usec)/1e3
	return u + s
}

func mémoireActuelle() uint64 {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}

// résultatParClient : latences et refus d'un client en régime établi.
type résultatParClient struct {
	latRequêtes []float64
	latCycles   []float64
	ok          int
	refus       map[string]int
	erreurs     int
	invalides   []string
}

// phaseRégimeÉtabli : chaque client, sur SA session déjà négociée, enchaîne
// chargeCycles cycles connection.request + connection.release. Latences
// publiées pour les deux périmètres : requête individuelle, cycle complet.
func phaseRégimeÉtabli(t *testing.T, cs []*clientRail, préfixe string) ligneCharge {
	t.Helper()
	début := time.Now()
	avantCPU, avantHeap, avantRSS := cpuActuel(), mémoireActuelle(), rssActuel()
	résultats := make([]résultatParClient, len(cs))
	var wg sync.WaitGroup
	for i, c := range cs {
		wg.Add(1)
		go func(i int, c *clientRail) {
			defer wg.Done()
			r := &résultats[i]
			r.refus = map[string]int{}
			r.latRequêtes = make([]float64, 0, 2*chargeCycles)
			r.latCycles = make([]float64, 0, chargeCycles)
			for cy := 0; cy < chargeCycles; cy++ {
				dem := fmt.Sprintf(`{"extension":"coord.directory.rail.v1","request_id":"%s-%d-%d","operation":"connection.request","target":"%s","profile":"rail","usage":"shared","requested_ttl_seconds":90}`, préfixe, i, cy, adrService)
				t0 := time.Now()
				ans, err := c.demander(dem)
				r.latRequêtes = append(r.latRequêtes, float64(time.Since(t0).Microseconds()))
				if err != nil {
					r.erreurs++
					continue
				}
				code, verr := vérifierRéponse(ans, fmt.Sprintf("%s-%d-%d", préfixe, i, cy), "connection.request", coordrail.ExtensionRail)
				if verr != nil {
					r.erreurs++
					r.invalides = append(r.invalides, verr.Error()+" : "+ans)
					continue
				}
				if code == annuaire.CodeOK {
					if allocIDDe(ans) == "" {
						r.erreurs++
						r.invalides = append(r.invalides, "allocation_id absent : succès de connection.request non exploitable avant le release : "+ans)
						continue
					}
					r.ok++
				} else if refusAutorisés[code] {
					r.refus[code]++
				} else {
					r.erreurs++
					r.invalides = append(r.invalides, "code inconnu "+code+" : "+ans)
					continue
				}
				rel := fmt.Sprintf(`{"extension":"coord.directory.rail.v1","request_id":"%s-r-%d-%d","operation":"connection.release","allocation_id":"%s"}`, préfixe, i, cy, allocIDDe(ans))
				t1 := time.Now()
				ans, err = c.demander(rel)
				r.latRequêtes = append(r.latRequêtes, float64(time.Since(t1).Microseconds()))
				if err != nil {
					r.erreurs++
				} else if rcode, rverr := vérifierRéponse(ans, fmt.Sprintf("%s-r-%d-%d", préfixe, i, cy), "connection.release", coordrail.ExtensionRail); rverr != nil {
					r.erreurs++
					r.invalides = append(r.invalides, rverr.Error()+" : "+ans)
				} else if rcode == annuaire.CodeOK {
					r.ok++
				} else if refusAutorisés[rcode] {
					r.refus[rcode]++
				} else {
					r.erreurs++
					r.invalides = append(r.invalides, "code inconnu "+rcode+" : "+ans)
				}
				r.latCycles = append(r.latCycles, float64(time.Since(t0).Microseconds()))
			}
		}(i, c)
	}
	wg.Wait()
	durée := time.Since(début)

	requêtes, cycles := []float64{}, []float64{}
	refus := map[string]int{}
	var ok, erreurs int
	var invalides []string
	for _, r := range résultats {
		requêtes = append(requêtes, r.latRequêtes...)
		cycles = append(cycles, r.latCycles...)
		ok += r.ok
		erreurs += r.erreurs
		invalides = append(invalides, r.invalides...)
		for k, v := range r.refus {
			refus[k] += v
		}
	}
	// Verdict 7897140039 : une réponse métier invalide (enveloppe ou code
	// hors contrat) est une erreur de protocole : le banc ÉCHOUE, elle n'est
	// jamais comptée comme un succès ni comme un refus de quota.
	if len(invalides) > 0 {
		t.Fatalf("régime établi : %d réponse(s) invalide(s) ; première : %s", len(invalides), invalides[0])
	}
	tentatives := len(cs) * 2 * chargeCycles
	l := ligneCharge{
		Phase:           "regime_etabli",
		Clients:         len(cs),
		Tentatives:      tentatives,
		OK:              ok,
		Refus:           refus,
		Erreurs:         erreurs,
		DuréeMS:         float64(durée.Microseconds()) / 1e3,
		TentativesParS:  float64(tentatives) / durée.Seconds(),
		RéussiesParS:    float64(ok) / durée.Seconds(),
		P50RequêteUS:    médiane(requêtes),
		P95RequêteUS:    centile95(requêtes),
		P50CycleUS:      médiane(cycles),
		P95CycleUS:      centile95(cycles),
		CPUMS:           cpuActuel() - avantCPU,
		HeapAvantOctets: int64(avantHeap),
		HeapAprèsOctets: int64(mémoireActuelle()),
		RSSAvantOctets:  avantRSS,
		RSSAprèsOctets:  rssActuel(),
	}
	l.HeapDiffOctets = l.HeapAprèsOctets - l.HeapAvantOctets
	l.RSSDiffOctets = l.RSSAprèsOctets - l.RSSAvantOctets
	return l
}

// allocIDDe : allocation_id d'une réponse JSON.
func allocIDDe(ans string) string {
	var rep struct {
		AllocationID string `json:"allocation_id"`
	}
	_ = json.Unmarshal([]byte(ans), &rep)
	return rep.AllocationID
}

// phaseOuverture : dial + négociation CNET v2 de n clients (une négociation
// chacun, mesurée globalement). Tentatives = dials ; OK = négociations
// complètes ; toute erreur de dial ou d'accord est fatale (t.Fatalf).
func phaseOuverture(t *testing.T, sr *serveurRail, n int) ([]*clientRail, ligneCharge) {
	t.Helper()
	avantCPU, avantHeap, avantRSS := cpuActuel(), mémoireActuelle(), rssActuel()
	début := time.Now()
	cs := make([]*clientRail, n)
	for i := range cs {
		cs[i] = sr.connecter(t)
	}
	durée := time.Since(début)
	l := ligneCharge{
		Phase:           "ouverture",
		Clients:         n,
		Tentatives:      n,
		OK:              n,
		DuréeMS:         float64(durée.Microseconds()) / 1e3,
		TentativesParS:  float64(n) / durée.Seconds(),
		RéussiesParS:    float64(n) / durée.Seconds(),
		CPUMS:           cpuActuel() - avantCPU,
		HeapAvantOctets: int64(avantHeap),
		HeapAprèsOctets: int64(mémoireActuelle()),
		RSSAvantOctets:  avantRSS,
		RSSAprèsOctets:  rssActuel(),
	}
	l.HeapDiffOctets = l.HeapAprèsOctets - l.HeapAvantOctets
	l.RSSDiffOctets = l.RSSAprèsOctets - l.RSSAvantOctets
	return cs, l
}

// phaseDécouverte : un hello par client sur sa session, latences
// individuelles. Les refus de quota hello sont comptés dans CETTE phase.
func phaseDécouverte(t *testing.T, cs []*clientRail, préfixe string) ligneCharge {
	t.Helper()
	avantCPU, avantHeap, avantRSS := cpuActuel(), mémoireActuelle(), rssActuel()
	lat := make([]float64, len(cs))
	refus := map[string]int{}
	var ok, erreurs int
	début := time.Now()
	for i, c := range cs {
		t0 := time.Now()
		ans, err := c.demander(corpsDirectory(fmt.Sprintf("%s-%d", préfixe, i), "hello"))
		lat[i] = float64(time.Since(t0).Microseconds())
		if err != nil {
			erreurs++
			continue
		}
		code, verr := vérifierRéponse(ans, fmt.Sprintf("%s-%d", préfixe, i), "hello", coordrail.ExtensionRail)
		if verr != nil {
			t.Fatalf("découverte : réponse invalide (erreur de protocole) : %v : %s", verr, ans)
		}
		if code == annuaire.CodeOK {
			ok++
		} else if refusAutorisés[code] {
			refus[code]++
		} else {
			t.Fatalf("découverte : code hors contrat %q : %s", code, ans)
		}
	}
	durée := time.Since(début)
	l := ligneCharge{
		Phase:           "decouverte",
		Clients:         len(cs),
		Tentatives:      len(cs),
		OK:              ok,
		Refus:           refus,
		Erreurs:         erreurs,
		DuréeMS:         float64(durée.Microseconds()) / 1e3,
		TentativesParS:  float64(len(cs)) / durée.Seconds(),
		RéussiesParS:    float64(ok) / durée.Seconds(),
		P50RequêteUS:    médiane(lat),
		P95RequêteUS:    centile95(lat),
		CPUMS:           cpuActuel() - avantCPU,
		HeapAvantOctets: int64(avantHeap),
		HeapAprèsOctets: int64(mémoireActuelle()),
		RSSAvantOctets:  avantRSS,
		RSSAprèsOctets:  rssActuel(),
	}
	l.HeapDiffOctets = l.HeapAprèsOctets - l.HeapAvantOctets
	l.RSSDiffOctets = l.RSSAprèsOctets - l.RSSAvantOctets
	return l
}

// TestBancChargeAnnuaire : spike de charge filaire, gated BANC_ANNUAIRE_EXE=1.
// Un seul banc à la fois ; invariant de comptage vérifié par phase (échauffement
// compris) ; brut dans mesures/charge-annuaire.jsonl, seule source des
// synthèses publiées.
func TestBancChargeAnnuaire(t *testing.T) {
	if os.Getenv("BANC_ANNUAIRE_EXE") != "1" {
		t.Skip("spike de charge : activer avec BANC_ANNUAIRE_EXE=1 (un banc à la fois)")
	}
	a, _ := registreTémoin(t, nil)
	sr := démarrerRail(t, a)

	for _, palier := range []int{1, 4, 16, 50} {
		sr.mu.Lock()
		pré0, tr0 := sr.préambules, sr.trames
		sr.mu.Unlock()
		refusPalier := map[string]int{}
		for rep := 0; rep < chargeRépétitions+1; rep++ {
			cs, lOuv := phaseOuverture(t, sr, palier)
			lDéc := phaseDécouverte(t, cs, fmt.Sprintf("d%d-%d", palier, rep))
			lÉtab := phaseRégimeÉtabli(t, cs, fmt.Sprintf("e%d-%d", palier, rep))
			lOuv.Répétition = rep
			lDéc.Répétition = rep
			lÉtab.Répétition = rep
			lOuv.vérifier(t)
			lDéc.vérifier(t)
			lÉtab.vérifier(t)
			lOuv.écrire(t)
			lDéc.écrire(t)
			lÉtab.écrire(t)
			if rep > 0 { // échauffement non compté
				for k, v := range lDéc.Refus {
					refusPalier["decouverte/"+k] += v
				}
				for k, v := range lÉtab.Refus {
					refusPalier["regime_etabli/"+k] += v
				}
				if lDéc.Erreurs+lÉtab.Erreurs > 0 {
					t.Fatalf("palier %d rép %d : erreurs de transport (distinctes des refus de quota)", palier, rep)
				}
			}
		}
		// Compteurs transport : une négociation par client, pas par message.
		sr.mu.Lock()
		pré, tr := sr.préambules, sr.trames
		sr.mu.Unlock()
		préDelta, trDelta := pré-pré0, tr-tr0
		if préDelta != palier*(chargeRépétitions+1) {
			t.Fatalf("palier %d : %d négociations attendues, %d observées", palier, palier*(chargeRépétitions+1), préDelta)
		}
		tramesAttendues := palier * (1 + 2*chargeCycles) * (chargeRépétitions + 1)
		if trDelta < tramesAttendues {
			t.Fatalf("palier %d : trames attendues >= %d, observées %d", palier, tramesAttendues, trDelta)
		}
		t.Logf("palier %d : refus de quota par phase et code : %v", palier, refusPalier)
	}
}

// TestBancPanneInjectée : gated BANC_ANNUAIRE_PANNE=1. Test POSITIF : il
// réussit uniquement si le fail-closed est observé. Témoin sain (hello OK),
// puis panne injectée au transport (fermeture du listener par couper) :
// toute NOUVELLE admission doit échouer. Si une connexion s'établit malgré
// la panne, le test ÉCHOUE (c'est la branche qui fait échouer le selftest du
// script). Les sessions déjà établies ne sont pas concernées par cette
// panne (fermeture du listener ≠ coupure des sessions), périmètre documenté.
func TestBancPanneInjectée(t *testing.T) {
	if os.Getenv("BANC_ANNUAIRE_PANNE") != "1" {
		t.Skip("panne injectée : activer avec BANC_ANNUAIRE_PANNE=1 (selftest du script)")
	}
	a, _ := registreTémoin(t, nil)
	sr := démarrerRail(t, a)
	c := sr.connecter(t)
	// Témoin sain : le fil répond avant l'injection.
	ans, err := c.demander(corpsDirectory("p-1", "hello"))
	code, verr := vérifierRéponse(ans, "p-1", "hello", coordrail.ExtensionRail)
	if err != nil || verr != nil || code != annuaire.CodeOK {
		t.Fatalf("témoin sain : hello attendu OK (%v, %v, %s)", err, verr, ans)
	}
	// Injection prouvée : fermeture du listener, suivie d'une nouvelle
	// admission qui DOIT échouer (fail-closed).
	sr.couper()
	if conn, err := net.DialTimeout("tcp", sr.addr, 2*time.Second); err == nil {
		conn.Close()
		t.Fatalf("PANNE NON DÉTECTÉE : connexion admise après fermeture du listener (%s)", sr.addr)
	}
	// Fail-closed observé : le selftest réussit.
}
