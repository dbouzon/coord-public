package protocole

// SPIKE M-COORD-SPIKE-PROTOCOLE-01, fixture S2 (issue #190, spec v0.1 §3).
// Rafale LANG sur sessions deja etablies : grille concurrence 1/4/16/50 x
// charge utile 64 o / 512 o / 4 Kio / 32 Kio. Echauffement d'une cellule
// complete avant les mesures, puis 3 repetitions (R1-R3) dont les resultats
// bruts sont tous conserves. Aucune consultation Annuaire, aucune
// transition Mission dans la boucle.
//
// Octets : applicatifs filaires dans les deux sens, hors en-tetes TCP/IP
// (borne documentee, compteurs net.Conn de S1 reutilises).
// Debit utile : octets de charge verifies (depot + boite) par seconde.
// Pertes et doublons : tout echange dont le depot, la lecture de boite ou
// l'acquittement s'ecarte du chemin attendu fait echouer la fixture.

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"coordengine/internal/coordlang"
)

const (
	s2EchangesParRep = 20 // echanges completes par travailleur et par repetition
)

// s2Listener : compteur de connexions TCP acceptees. Verification de la
// reutilisation des connexions : attendu environ 1 connexion par
// travailleur et par cellule (keep-alive), pas 3 par echange.
type s2Listener struct {
	s1Listener
	acceptes *int64
}

func (l s2Listener) Accept() (net.Conn, error) {
	c, err := l.s1Listener.Accept()
	if err == nil {
		atomic.AddInt64(l.acceptes, 1)
	}
	return c, err
}

// s2Charge : charge utile de taille exacte, distincte par index (fidelite
// octet a octet verifiee a la lecture de boite).
func s2Charge(idx, taille int) string {
	b := []byte(strings.Repeat("a", taille))
	copy(b, []byte(fmt.Sprintf("%08d", idx)))
	return string(b)
}

// s2Echange : une declaration complete (depot 202 + boite 200 verifiee +
// ack 200) sur une session etablie. Retourne la latence ms et les octets
// utiles verifies (charge emise + charge recue).
func s2Echange(t *testing.T, errs *[]string, mu *sync.Mutex, base, adresse, secret, charge string, seq int, seen map[string]bool) (float64, int64) {
	fail := func(format string, args ...any) {
		mu.Lock()
		*errs = append(*errs, fmt.Sprintf("%s seq=%d : %s", adresse, seq, fmt.Sprintf(format, args...)))
		mu.Unlock()
	}
	p := coordlang.Paquet{
		ID:          coordlang.NouvelID(),
		LangVersion: coordlang.LangVersion,
		Tour:        0,
		Depart:      adresse,
		Arrivee:     adresse,
		Intention:   coordlang.IntentionInfo,
		Horodatage:  time.Now().UTC().Format(time.RFC3339),
		Payload:     charge,
	}
	t0 := time.Now()
	e, err := coordlang.EmpreinteJCS(p)
	if err != nil {
		fail("empreinte : %v", err)
		return 0, 0
	}
	p.Empreinte = e
	corps, err := json.Marshal(p)
	if err != nil {
		fail("marshal : %v", err)
		return 0, 0
	}

	req, _ := http.NewRequest(http.MethodPost, base+"/v1/paquets", strings.NewReader(string(corps)))
	req.Header.Set("Authorization", "Bearer "+secret)
	req.Header.Set("X-Coord-Lang-Version", coordlang.LangVersion)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fail("depot : %v", err)
		return 0, 0
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		fail("depot attendu 202, recu %d", resp.StatusCode)
		return 0, 0
	}

	req2, _ := http.NewRequest(http.MethodGet, base+"/v1/boite?adresse="+adresse, nil)
	req2.Header.Set("Authorization", "Bearer "+secret)
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		fail("boite : %v", err)
		return 0, 0
	}
	var livre coordlang.Livre
	if err := json.NewDecoder(resp2.Body).Decode(&livre); err != nil {
		resp2.Body.Close()
		fail("boite indecodable : %v", err)
		return 0, 0
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		fail("boite attendue 200, recue %d", resp2.StatusCode)
		return 0, 0
	}
	if livre.Paquet.ID != p.ID || livre.Paquet.Payload != charge {
		fail("boite : paquet non conforme (id %s, fidelite %v)", livre.Paquet.ID, livre.Paquet.Payload == charge)
		return 0, 0
	}

	// Doublon explicite : le meme ID livre deux fois dans la session.
	if seen[livre.Paquet.ID] {
		fail("doublon recu : id %s", livre.Paquet.ID)
		return 0, 0
	}
	seen[livre.Paquet.ID] = true

	req3, _ := http.NewRequest(http.MethodPost, base+"/v1/paquets/"+p.ID+"/ack?adresse="+adresse, nil)
	req3.Header.Set("Authorization", "Bearer "+secret)
	resp3, err := http.DefaultClient.Do(req3)
	if err != nil {
		fail("ack : %v", err)
		return 0, 0
	}
	io.Copy(io.Discard, resp3.Body)
	resp3.Body.Close()
	if resp3.StatusCode != http.StatusOK {
		fail("ack attendu 200, recu %d", resp3.StatusCode)
		return 0, 0
	}
	return float64(time.Since(t0).Microseconds()) / 1000.0, int64(2 * len(charge))
}

// s2CPU : temps CPU user+sys du processus en ms.
func s2CPU() float64 {
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		return 0
	}
	u := float64(ru.Utime.Sec)*1000 + float64(ru.Utime.Usec)/1000
	s := float64(ru.Stime.Sec)*1000 + float64(ru.Stime.Usec)/1000
	return u + s
}

// s2Cellule : une repetition complete de la grille. Sessions etablies avant
// la rafale, hors chronometrage. Resultats bruts consignes (pas seulement
// la mediane).
func s2Cellule(t *testing.T, bus *coordlang.Bus, base string, conc, taille int, rep string, emisSrv, recusSrv, acceptes *int64) {
	t.Helper()
	adresses := make([]string, conc)
	secrets := make([]string, conc)
	for w := 0; w < conc; w++ {
		adresses[w] = fmt.Sprintf("w%d@c%d", w, conc)
		secrets[w] = fmt.Sprintf("secret-s2-%d-%d", conc, w)
	}
	bus.InscrireProcess(fmt.Sprintf("c%d", conc), adresses)
	for w := 0; w < conc; w++ {
		bus.EmettreJeton(secrets[w], []string{adresses[w]}, time.Now().Add(time.Hour))
	}

	var mu sync.Mutex
	var errs []string
	latences := make([]float64, 0, conc*s2EchangesParRep)
	var utile int64
	cpu0 := s2CPU()
	oct0 := atomic.LoadInt64(emisSrv) + atomic.LoadInt64(recusSrv)
	acc0 := atomic.LoadInt64(acceptes)
	t0 := time.Now()

	var wg sync.WaitGroup
	for w := 0; w < conc; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			seen := map[string]bool{}
			for i := 0; i < s2EchangesParRep; i++ {
				charge := s2Charge(w*s2EchangesParRep+i, taille)
				ms, oct := s2Echange(t, &errs, &mu, base, adresses[w], secrets[w], charge, i, seen)
				mu.Lock()
				latences = append(latences, ms)
				utile += oct
				mu.Unlock()
			}
		}(w)
	}
	wg.Wait()
	duree := time.Since(t0).Seconds()
	cpu1 := s2CPU()
	oct1 := atomic.LoadInt64(emisSrv) + atomic.LoadInt64(recusSrv)
	acc1 := atomic.LoadInt64(acceptes)

	if len(errs) > 0 {
		for _, e := range errs {
			t.Errorf("S2 %s", e)
		}
		t.Fatalf("S2 : conc=%d taille=%d rep=%s : %d echecs (pertes ou doublons)", conc, taille, rep, len(errs))
	}
	s1Tri(latences)
	mediane := s1Median(latences)
	p95 := s1P95(latences)
	debit := float64(utile) / duree
	octetsCellule := oct1 - oct0
	t.Logf("S2 cellule conc=%d taille=%d rep=%s BRUT : echanges=%d mediane=%.3f ms p95=%.3f ms min=%.3f ms max=%.3f ms ; debit utile=%.0f octets/s ; octets applicatifs=%d dans les deux sens ; duree=%.3f s ; cpu=%.0f ms ; connexions TCP acceptees=%d (attendu ~%d si keep-alive) ; pertes=0 doublons=0",
		conc, taille, rep, len(latences), mediane, p95, latences[0], latences[len(latences)-1], debit, octetsCellule, duree, cpu1-cpu0, acc1-acc0, conc)
}

// TestS2RafaleLANG : rafale LANG etablie, grille complete, echauffement
// d'une cellule, R1-R3 bruts.
func TestS2RafaleLANG(t *testing.T) {
	racine, err := os.MkdirTemp("", "s2-lang-")
	if err != nil {
		t.Fatalf("S2 : temp : %v", err)
	}
	defer os.RemoveAll(racine)
	bus, err := coordlang.NouveauBus(coordlang.Config{DB: racine + "/s2.db"})
	if err != nil {
		t.Fatalf("S2 : bus : %v", err)
	}
	defer bus.Fermer()

	var emisSrv, recusSrv int64
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("S2 : ecoute : %v", err)
	}
	srv := &http.Server{Handler: coordlang.NouveauServeur(bus)}
	var acceptes int64
	go srv.Serve(s2Listener{s1Listener{Listener: ln, emis: &emisSrv, recus: &recusSrv}, &acceptes})
	defer srv.Close()
	base := "http://" + ln.Addr().String()

	// Echauffement : une cellule complete avant les mesures.
	s2Cellule(t, bus, base, 4, 512, "ECHAUF", &emisSrv, &recusSrv, &acceptes)

	concurrences := []int{1, 4, 16, 50}
	tailles := []int{64, 512, 4096, 32768}
	for _, c := range concurrences {
		for _, s := range tailles {
			for rep := 1; rep <= 3; rep++ {
				s2Cellule(t, bus, base, c, s, fmt.Sprintf("R%d", rep), &emisSrv, &recusSrv, &acceptes)
			}
			runtime.GC()
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			t.Logf("S2 fin de cellule conc=%d : heap=%.1f MiB goroutines=%d", c, float64(m.HeapAlloc)/1048576, runtime.NumGoroutine())
		}
	}

	// Octets applicatifs totaux du banc (hors en-tetes TCP/IP, borne documentee).
	t.Logf("S2 total : %d octets applicatifs emis par le client, %d par le serveur, hors en-tetes TCP/IP",
		atomic.LoadInt64(&recusSrv), atomic.LoadInt64(&emisSrv))
}
