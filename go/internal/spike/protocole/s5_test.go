package protocole

// SPIKE M-COORD-SPIKE-PROTOCOLE-01, fixture S5 (issue #190, spec v0.1 §3).
// Reference HTTP/JSON : meme charge utile, meme nombre de connexions
// etablies, meme travail d'echo qu'en S3/S4 (un aller-retour, la charge
// emise est renvoyee telle quelle), grille identique, connexions
// reutilisees avec Transport regle (MaxIdleConnsPerHost eleve, verifie
// par compteur d'acceptations TCP).
//
// Encodage JSON inclus dans la latence (marshal requete + unmarshal echo),
// comme l'encodage TCC l'est en S3/S4 : travail d'echo comparable.
// Les resultats LANG complets (S2, trois appels + JCS + bus) restent
// consignes separement : ils mesurent l'empilement applicatif, pas le
// transport seul.
//
// Octets : applicatifs filaires dans les deux sens par net.Conn compteur,
// hors en-tetes TCP/IP (borne documentee). Performance sans -race ; le
// -race reste le controle d'exactitude.

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const s5EchangesParRep = 20

// s5Charge : corps JSON de la requete, charge utile de taille exacte.
type s5Corps struct {
	Charge string `json:"charge"`
}

// s5Echange : un echange complet — marshal, POST, unmarshal, verification.
// Retourne la latence ms et les octets utiles verifies (emis + recus).
func s5Echange(t *testing.T, errs *[]string, mu *sync.Mutex, client *http.Client, base, charge string, seq int) (float64, int64) {
	fail := func(format string, args ...any) {
		mu.Lock()
		*errs = append(*errs, fmt.Sprintf("seq=%d : %s", seq, fmt.Sprintf(format, args...)))
		mu.Unlock()
	}
	t0 := time.Now()
	corps, err := json.Marshal(s5Corps{Charge: charge})
	if err != nil {
		fail("marshal : %v", err)
		return 0, 0
	}
	req, _ := http.NewRequest(http.MethodPost, base+"/echo", strings.NewReader(string(corps)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		fail("post : %v", err)
		return 0, 0
	}
	defer resp.Body.Close()
	brut, err := io.ReadAll(resp.Body)
	if err != nil {
		fail("lecture reponse : %v", err)
		return 0, 0
	}
	if resp.StatusCode != http.StatusOK {
		fail("attendu 200, recu %d", resp.StatusCode)
		return 0, 0
	}
	var rep s5Corps
	if err := json.Unmarshal(brut, &rep); err != nil {
		fail("unmarshal : %v", err)
		return 0, 0
	}
	if rep.Charge != charge {
		fail("echo non conforme (fidelite octet a octet)")
		return 0, 0
	}
	return float64(time.Since(t0).Microseconds()) / 1000.0, int64(2 * len(charge))
}

// s5Cellule : une repetition. Connexions etablies avant la rafale (chaque
// travailleur rechauffe sa connexion keep-alive par un echange temoin,
// hors chronometrage).
func s5Cellule(t *testing.T, client *http.Client, base string, conc, taille int, rep string, emis, recus, acceptes *int64) s6Mesure {
	t.Helper()
	// Connexions etablies : un echange temoin par travailleur ouvre et
	// garde sa connexion keep-alive (hors chronometrage).
	{
		var muT sync.Mutex
		var errsT []string
		var wgT sync.WaitGroup
		for w := 0; w < conc; w++ {
			wgT.Add(1)
			go func(w int) {
				defer wgT.Done()
				s5Echange(t, &errsT, &muT, client, base, s2Charge(900000+w, 16), -1)
			}(w)
		}
		wgT.Wait()
		if len(errsT) > 0 {
			t.Fatalf("S5 : temoins d'etablissement : %d echecs", len(errsT))
		}
	}

	var mu sync.Mutex
	var errs []string
	latences := make([]float64, 0, conc*s5EchangesParRep)
	var utile int64
	cpu0 := s2CPU()
	oct0 := atomic.LoadInt64(emis) + atomic.LoadInt64(recus)
	acc0 := atomic.LoadInt64(acceptes)
	t0 := time.Now()

	var wg sync.WaitGroup
	for w := 0; w < conc; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := 0; i < s5EchangesParRep; i++ {
				charge := s2Charge(w*s5EchangesParRep+i, taille)
				ms, oct := s5Echange(t, &errs, &mu, client, base, charge, i)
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
	oct1 := atomic.LoadInt64(emis) + atomic.LoadInt64(recus)
	acc1 := atomic.LoadInt64(acceptes)

	if len(errs) > 0 {
		for _, e := range errs {
			t.Errorf("S5 %s", e)
		}
		t.Fatalf("S5 : conc=%d taille=%d rep=%s : %d echecs", conc, taille, rep, len(errs))
	}
	s1Tri(latences)
	t.Logf("S5 cellule conc=%d taille=%d rep=%s BRUT : echanges=%d mediane=%.3f ms p95=%.3f ms min=%.3f ms max=%.3f ms ; debit utile=%.0f octets/s ; octets applicatifs=%d dans les deux sens (hors en-tetes TCP/IP) ; connexions TCP acceptees=%d (rafale, attendu 0 si keep-alive) ; duree=%.3f s ; cpu=%.0f ms ; pertes=0 doublons=0",
		conc, taille, rep, len(latences), s1Median(latences), s1P95(latences), latences[0], latences[len(latences)-1],
		float64(utile)/duree, oct1-oct0, acc1-acc0, duree, cpu1-cpu0)
	return s6Mesure{conc: conc, taille: taille, rep: rep, med: s1Median(latences), p95: s1P95(latences), debit: float64(utile) / duree, octets: oct1 - oct0, cpu: cpu1 - cpu0, duree: duree}
}

// TestS5RafaleHTTPJSON : reference HTTP/JSON a travail d'echo egal,
// grille complete.
func TestS5RafaleHTTPJSON(t *testing.T) {
	var emis, recus, acceptes int64
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("S5 : ecoute : %v", err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/echo", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "methode non admise", http.StatusMethodNotAllowed)
			return
		}
		brut, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "lecture", http.StatusBadRequest)
			return
		}
		var c s5Corps
		if err := json.Unmarshal(brut, &c); err != nil {
			http.Error(w, "json", http.StatusBadRequest)
			return
		}
		rep, err := json.Marshal(s5Corps{Charge: c.Charge})
		if err != nil {
			http.Error(w, "json", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(rep)
	})
	srv := &http.Server{Handler: mux}
	go srv.Serve(s2Listener{s1Listener{Listener: ln, emis: &emis, recus: &recus}, &acceptes})
	defer srv.Close()
	base := "http://" + ln.Addr().String()

	// Transport regle : keep-alive effectif a la concurrence demandee.
	client := &http.Client{Transport: &http.Transport{
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 100,
	}}

	// Echauffement : une cellule complete avant les mesures.
	s5Cellule(t, client, base, 4, 512, "ECHAUF", &emis, &recus, &acceptes)

	concurrences := []int{1, 4, 16, 50}
	tailles := []int{64, 512, 4096, 32768}
	for _, c := range concurrences {
		for _, s := range tailles {
			for rep := 1; rep <= 3; rep++ {
				s5Cellule(t, client, base, c, s, fmt.Sprintf("R%d", rep), &emis, &recus, &acceptes)
			}
			runtime.GC()
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			t.Logf("S5 fin de cellule conc=%d : heap=%.1f MiB goroutines=%d", c, float64(m.HeapAlloc)/1048576, runtime.NumGoroutine())
		}
	}

	t.Logf("S5 total : %d octets applicatifs emis par le client, %d par le serveur, hors en-tetes TCP/IP",
		atomic.LoadInt64(&recus), atomic.LoadInt64(&emis))
}
