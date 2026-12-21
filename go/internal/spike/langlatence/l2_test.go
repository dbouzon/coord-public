package langlatence

// SPIKE M-COORD-SPIKE-LANG-LATENCE-01 (issue #192), fixture L2 : ventilation
// client par etape du chemin LANG complet.
//
// Un echange LANG = preparation du paquet (ID, horodatage), empreinte
// sha256-jcs, marshal JSON, depot HTTP (202), lecture de boite HTTP (200,
// paquet verifie octet a octet), acquittement HTTP (200). La fixture
// mesure le temps mur de CHAQUE etape cote client, sans toucher au code
// de production : l'instrumentation vit entierement dans le harnais.
//
// Conditions identiques a la base figee L1 (rejeu S2) : meme bus, meme
// serveur, http.DefaultClient non regle (mesure l'eviction keep-alive
// reelle du chemin de production du banc), meme grille 1/4/16/50 x
// 64/512/4096/32768, echauffement d'une cellule, R1-R3 brutes.
//
// Bornes documentees :
// - les medianes d'etapes ne sont JAMAIS additionnees : la latence totale
//   est mesuree separatement (les etapes se chevauchent avec le reseau et
//   les attentes serveur) ;
// - le temps d'une etape client inclut le service serveur correspondant
//   (cote HTTP, client et serveur ne se separent pas) ;
// - L1 (rejeu S2 non instrumente, meme SHA, meme grille) sert de run de
//   reference : tout ecart total L2 vs L1 mesure le cout de l'instrumentation.
//
// Performance sans -race ; le -race reste le controle d'exactitude.

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"coordengine/internal/coordlang"
)

const l2EchangesParRep = 20

// l2Listener : compteur de connexions TCP acceptees (eviction keep-alive).
type l2Listener struct {
	net.Listener
	acceptes *int64
}

func (l l2Listener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err == nil {
		atomic.AddInt64(l.acceptes, 1)
	}
	return c, err
}

// l2Charge : charge utile de taille exacte, distincte par index.
func l2Charge(idx, taille int) string {
	b := []byte(strings.Repeat("a", taille))
	copy(b, []byte(fmt.Sprintf("%08d", idx)))
	return string(b)
}

// l2CPU : temps CPU user+sys du processus en ms.
func l2CPU() float64 {
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		return 0
	}
	u := float64(ru.Utime.Sec)*1000 + float64(ru.Utime.Usec)/1000
	s := float64(ru.Stime.Sec)*1000 + float64(ru.Stime.Usec)/1000
	return u + s
}

func l2Tri(x []float64) { sort.Float64s(x) }

func l2Median(x []float64) float64 {
	if len(x) == 0 {
		return 0
	}
	return x[len(x)/2]
}

func l2P95(x []float64) float64 {
	if len(x) == 0 {
		return 0
	}
	return x[(len(x)*95)/100]
}

// l2Etapes : temps mur (ms) de chaque etape d'un echange reussi.
// prep = construction paquet + ID + horodatage ; emp = sha256-jcs ;
// marshal = json.Marshal ; depot/boite/ack = requetes HTTP completes
// (emission + service serveur + reponse verifiee) ; total = echange entier.
type l2Etapes struct {
	prep    float64
	emp     float64
	marshal float64
	depot   float64
	boite   float64
	ack     float64
	total   float64
}

// l2Echange : une declaration complete instrumentee. Tout ecart au chemin
// attendu (statut, fidelite, doublon) echoue la fixture.
func l2Echange(t *testing.T, errs *[]string, mu *sync.Mutex, base, adresse, secret, charge string, seq int, seen map[string]bool) (l2Etapes, int64) {
	fail := func(format string, args ...any) {
		mu.Lock()
		*errs = append(*errs, fmt.Sprintf("%s seq=%d : %s", adresse, seq, fmt.Sprintf(format, args...)))
		mu.Unlock()
	}
	var e l2Etapes
	t0 := time.Now()

	// Etape 1 : preparation (ID, champs, horodatage).
	tp := time.Now()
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
	e.prep = float64(time.Since(tp).Microseconds()) / 1000.0

	// Etape 2 : empreinte sha256-jcs.
	te := time.Now()
	em, err := coordlang.EmpreinteJCS(p)
	if err != nil {
		fail("empreinte : %v", err)
		return e, 0
	}
	p.Empreinte = em
	e.emp = float64(time.Since(te).Microseconds()) / 1000.0

	// Etape 3 : marshal JSON.
	tm := time.Now()
	corps, err := json.Marshal(p)
	if err != nil {
		fail("marshal : %v", err)
		return e, 0
	}
	e.marshal = float64(time.Since(tm).Microseconds()) / 1000.0

	// Etape 4 : depot (202 attendu).
	td := time.Now()
	req, _ := http.NewRequest(http.MethodPost, base+"/v1/paquets", strings.NewReader(string(corps)))
	req.Header.Set("Authorization", "Bearer "+secret)
	req.Header.Set("X-Coord-Lang-Version", coordlang.LangVersion)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fail("depot : %v", err)
		return e, 0
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		fail("depot attendu 202, recu %d", resp.StatusCode)
		return e, 0
	}
	e.depot = float64(time.Since(td).Microseconds()) / 1000.0

	// Etape 5 : boite (200, paquet verifie octet a octet, pas de doublon).
	tb := time.Now()
	req2, _ := http.NewRequest(http.MethodGet, base+"/v1/boite?adresse="+adresse, nil)
	req2.Header.Set("Authorization", "Bearer "+secret)
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		fail("boite : %v", err)
		return e, 0
	}
	var livre coordlang.Livre
	if err := json.NewDecoder(resp2.Body).Decode(&livre); err != nil {
		resp2.Body.Close()
		fail("boite indecodable : %v", err)
		return e, 0
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		fail("boite attendue 200, recue %d", resp2.StatusCode)
		return e, 0
	}
	if livre.Paquet.ID != p.ID || livre.Paquet.Payload != charge {
		fail("boite : paquet non conforme (id %s, fidelite %v)", livre.Paquet.ID, livre.Paquet.Payload == charge)
		return e, 0
	}
	if seen[livre.Paquet.ID] {
		fail("doublon recu : id %s", livre.Paquet.ID)
		return e, 0
	}
	seen[livre.Paquet.ID] = true
	e.boite = float64(time.Since(tb).Microseconds()) / 1000.0

	// Etape 6 : acquittement (200 attendu).
	ta := time.Now()
	req3, _ := http.NewRequest(http.MethodPost, base+"/v1/paquets/"+p.ID+"/ack?adresse="+adresse, nil)
	req3.Header.Set("Authorization", "Bearer "+secret)
	resp3, err := http.DefaultClient.Do(req3)
	if err != nil {
		fail("ack : %v", err)
		return e, 0
	}
	io.Copy(io.Discard, resp3.Body)
	resp3.Body.Close()
	if resp3.StatusCode != http.StatusOK {
		fail("ack attendu 200, recu %d", resp3.StatusCode)
		return e, 0
	}
	e.ack = float64(time.Since(ta).Microseconds()) / 1000.0

	e.total = float64(time.Since(t0).Microseconds()) / 1000.0
	return e, int64(2 * len(charge))
}

// l2Cellule : une repetition de la grille. Adresses et jetons etablis hors
// chronometrage. Resultats bruts consignes pour chaque etape.
func l2Cellule(t *testing.T, bus *coordlang.Bus, base string, conc, taille int, rep string, acceptes *int64) {
	t.Helper()
	adresses := make([]string, conc)
	secrets := make([]string, conc)
	for w := 0; w < conc; w++ {
		adresses[w] = fmt.Sprintf("w%d@c%d", w, conc)
		secrets[w] = fmt.Sprintf("secret-l2-%d-%d", conc, w)
	}
	bus.InscrireProcess(fmt.Sprintf("c%d", conc), adresses)
	for w := 0; w < conc; w++ {
		bus.EmettreJeton(secrets[w], []string{adresses[w]}, time.Now().Add(time.Hour))
	}

	var mu sync.Mutex
	var errs []string
	var totales []float64
	etapes := map[string][]float64{
		"prep": {}, "emp": {}, "marshal": {}, "depot": {}, "boite": {}, "ack": {},
	}
	var utile int64
	cpu0 := l2CPU()
	acc0 := atomic.LoadInt64(acceptes)
	t0 := time.Now()

	var wg sync.WaitGroup
	for w := 0; w < conc; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			seen := map[string]bool{}
			for i := 0; i < l2EchangesParRep; i++ {
				charge := l2Charge(w*l2EchangesParRep+i, taille)
				e, oct := l2Echange(t, &errs, &mu, base, adresses[w], secrets[w], charge, i, seen)
				mu.Lock()
				totales = append(totales, e.total)
				etapes["prep"] = append(etapes["prep"], e.prep)
				etapes["emp"] = append(etapes["emp"], e.emp)
				etapes["marshal"] = append(etapes["marshal"], e.marshal)
				etapes["depot"] = append(etapes["depot"], e.depot)
				etapes["boite"] = append(etapes["boite"], e.boite)
				etapes["ack"] = append(etapes["ack"], e.ack)
				utile += oct
				mu.Unlock()
			}
		}(w)
	}
	wg.Wait()
	duree := time.Since(t0).Seconds()
	cpu1 := l2CPU()
	acc1 := atomic.LoadInt64(acceptes)

	if len(errs) > 0 {
		for _, e := range errs {
			t.Errorf("L2 %s", e)
		}
		t.Fatalf("L2 : conc=%d taille=%d rep=%s : %d echecs (pertes ou doublons)", conc, taille, rep, len(errs))
	}
	if len(totales) == 0 {
		t.Fatalf("L2 : aucun echange reussi conc=%d taille=%d rep=%s", conc, taille, rep)
	}
	l2Tri(totales)
	for _, v := range etapes {
		l2Tri(v)
	}
	fmtEtape := func(nom string) string {
		v := etapes[nom]
		return fmt.Sprintf("%s med=%.3f p95=%.3f ms", nom, l2Median(v), l2P95(v))
	}
	t.Logf("L2 cellule conc=%d taille=%d rep=%s BRUT : echanges=%d ; TOTAL med=%.3f p95=%.3f min=%.3f max=%.3f ms ; etapes : %s ; %s ; %s ; %s ; %s ; %s ; debit utile=%.0f octets/s ; duree=%.3f s ; cpu=%.0f ms ; connexions TCP acceptees=%d (attendu ~%d si keep-alive) ; pertes=0 doublons=0",
		conc, taille, rep, len(totales), l2Median(totales), l2P95(totales), totales[0], totales[len(totales)-1],
		fmtEtape("prep"), fmtEtape("emp"), fmtEtape("marshal"), fmtEtape("depot"), fmtEtape("boite"), fmtEtape("ack"),
		float64(utile)/duree, duree, cpu1-cpu0, acc1-acc0, conc)
}

// TestL2VentilationClient : grille complete, ventilation par etape.
func TestL2VentilationClient(t *testing.T) {
	racine, err := os.MkdirTemp("", "l2-lang-")
	if err != nil {
		t.Fatalf("L2 : temp : %v", err)
	}
	defer os.RemoveAll(racine)
	bus, err := coordlang.NouveauBus(coordlang.Config{DB: racine + "/l2.db"})
	if err != nil {
		t.Fatalf("L2 : bus : %v", err)
	}
	defer bus.Fermer()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("L2 : ecoute : %v", err)
	}
	var acceptes int64
	srv := &http.Server{Handler: coordlang.NouveauServeur(bus)}
	go srv.Serve(l2Listener{ln, &acceptes})
	defer srv.Close()
	base := "http://" + ln.Addr().String()

	// Echauffement : une cellule complete avant les mesures.
	l2Cellule(t, bus, base, 4, 512, "ECHAUF", &acceptes)

	concurrences := []int{1, 4, 16, 50}
	tailles := []int{64, 512, 4096, 32768}
	for _, c := range concurrences {
		for _, s := range tailles {
			for rep := 1; rep <= 3; rep++ {
				l2Cellule(t, bus, base, c, s, fmt.Sprintf("R%d", rep), &acceptes)
			}
			runtime.GC()
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			t.Logf("L2 fin de cellule conc=%d : heap=%.1f MiB goroutines=%d", c, float64(m.HeapAlloc)/1048576, runtime.NumGoroutine())
		}
	}
}
