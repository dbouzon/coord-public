package langlatence

// SPIKE M-COORD-SPIKE-LANG-LATENCE-01 (issue #192), fixture L5 : references
// a garanties egales.
//
// L5a — Echo HTTP/JSON nu : un serveur echange qui ne fait NI bus, NI
// JCS, NI SQLite : il memorise le dernier depot par adresse (slot unique
// sous mutex, taille finie bornant la memoire) et le restitue telle quelle
// a la lecture. Le client est le meme chemin que L2 (meme paquet, meme
// marshal JSON, meme sequence depot/boite/ack, meme verification de
// fidelite octet a octet). La difference TOTAL(L2) - TOTAL(L5a) mesure le
// cout SERVEUR du bus (JCS + registre + livraison) a enveloppe HTTP
// identique : c'est la reference "garanties egales" du plan.
//
// L5b — EXPERIMENTAL, sans effet sur aucune decision de production : meme
// rejeu L2 (bus reel, http.DefaultClient remplace par un client au
// Transport regle : MaxIdleConns=MaxIdleConnsPerHost=100) pour borner le
// gain GARDABLE DE L'HYPOTHESE H2 (eviction keep-alive). Etiquete
// EXPERIMENTAL dans tous les journaux : ce reglage n'existe nulle part
// ailleurs, il ne sera pas propose en production sur la seule foi de ce
// chiffre.
//
// Bornes : l'echo L5a ne verifie ni empreinte ni registre (c'est son
// objet) ; le slot unique par adresse limite la memoire et fait de chaque
// lecture la restitution du depot precedent du meme travailleur ; les
// medianes d'etapes ne sont jamais additionnees. Performance sans -race ;
// le -race reste le controle d'exactitude.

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
	"testing"
	"time"

	"coordengine/internal/coordlang"
)

const l5EchangesParRep = 20

// l5Echo : serveur nu par adresse. Slot unique : le dernier depot remplace
// le precedent, la memoire reste bornee (charge max 32 Kio par travailleur).
type l5Echo struct {
	mu    sync.Mutex
	slots map[string][2]string // adresse -> {id, payload}
}

func (e *l5Echo) deposer(adresse, id, charge string) {
	e.mu.Lock()
	e.slots[adresse] = [2]string{id, charge}
	e.mu.Unlock()
}

func (e *l5Echo) lire(adresse string) ([2]string, bool) {
	e.mu.Lock()
	v, ok := e.slots[adresse]
	e.mu.Unlock()
	return v, ok
}

// l5Etapes : temps mur (ms) des trois requetes d'un echange.
type l5Etapes struct {
	prep    float64
	marshal float64
	depot   float64
	boite   float64
	ack     float64
	total   float64
}

// l5EchangeEcho : meme chemin client que l2Echange, mais contre l'echo nu.
func l5EchangeEcho(t *testing.T, errs *[]string, mu *sync.Mutex, client *http.Client, base, adresse, charge string, seq int, seen map[string]bool) (l5Etapes, bool) {
	fail := func(format string, args ...any) {
		mu.Lock()
		*errs = append(*errs, fmt.Sprintf("echo %s seq=%d : %s", adresse, seq, fmt.Sprintf(format, args...)))
		mu.Unlock()
	}
	var e l5Etapes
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
	em, err := coordlang.EmpreinteJCS(p)
	if err != nil {
		fail("empreinte : %v", err)
		return e, false
	}
	p.Empreinte = em
	tm := time.Now()
	corps, err := json.Marshal(p)
	if err != nil {
		fail("marshal : %v", err)
		return e, false
	}
	e.marshal = float64(time.Since(tm).Microseconds()) / 1000.0

	t0 := time.Now()
	req, _ := http.NewRequest(http.MethodPost, base+"/v1/paquets?adresse="+adresse, strings.NewReader(string(corps)))
	resp, err := client.Do(req)
	if err != nil {
		fail("depot : %v", err)
		return e, false
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		fail("depot attendu 202, recu %d", resp.StatusCode)
		return e, false
	}
	e.depot = float64(time.Since(t0).Microseconds()) / 1000.0

	t1 := time.Now()
	req2, _ := http.NewRequest(http.MethodGet, base+"/v1/boite?adresse="+adresse, nil)
	resp2, err := client.Do(req2)
	if err != nil {
		fail("boite : %v", err)
		return e, false
	}
	var liv struct {
		ID      string `json:"id"`
		Payload string `json:"payload"`
	}
	err = json.NewDecoder(resp2.Body).Decode(&liv)
	resp2.Body.Close()
	if err != nil {
		fail("boite indecodable : %v", err)
		return e, false
	}
	if resp2.StatusCode != http.StatusOK {
		fail("boite attendue 200, recue %d", resp2.StatusCode)
		return e, false
	}
	if liv.ID != p.ID || liv.Payload != charge {
		fail("boite : echo non conforme (id %v, fidelite %v)", liv.ID == p.ID, liv.Payload == charge)
		return e, false
	}
	if seen[p.ID] {
		fail("doublon : id %s", p.ID)
		return e, false
	}
	seen[p.ID] = true
	e.boite = float64(time.Since(t1).Microseconds()) / 1000.0

	t2 := time.Now()
	req3, _ := http.NewRequest(http.MethodPost, base+"/v1/paquets/"+p.ID+"/ack?adresse="+adresse, nil)
	resp3, err := client.Do(req3)
	if err != nil {
		fail("ack : %v", err)
		return e, false
	}
	io.Copy(io.Discard, resp3.Body)
	resp3.Body.Close()
	if resp3.StatusCode != http.StatusOK {
		fail("ack attendu 200, recu %d", resp3.StatusCode)
		return e, false
	}
	e.ack = float64(time.Since(t2).Microseconds()) / 1000.0
	e.total = float64(time.Since(t0).Microseconds()) / 1000.0
	return e, true
}

// l5Cellule : une repetition de la grille contre l'echo nu.
func l5CelluleEcho(t *testing.T, client *http.Client, base string, conc, taille int, rep string, acceptes *int64) {
	t.Helper()
	adresses := make([]string, conc)
	for w := 0; w < conc; w++ {
		adresses[w] = fmt.Sprintf("w%d@c%d", w, conc)
	}

	var mu sync.Mutex
	var errs []string
	var totales []float64
	etapes := map[string][]float64{"depot": {}, "boite": {}, "ack": {}}
	var reussis int
	acc0 := atomic.LoadInt64(acceptes)

	var wg sync.WaitGroup
	t0 := time.Now()
	for w := 0; w < conc; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			seen := map[string]bool{}
			for i := 0; i < l5EchangesParRep; i++ {
				charge := l2Charge(w*l5EchangesParRep+i, taille)
				e, ok := l5EchangeEcho(t, &errs, &mu, client, base, adresses[w], charge, i, seen)
				if !ok {
					continue
				}
				mu.Lock()
				totales = append(totales, e.total)
				etapes["depot"] = append(etapes["depot"], e.depot)
				etapes["boite"] = append(etapes["boite"], e.boite)
				etapes["ack"] = append(etapes["ack"], e.ack)
				reussis++
				mu.Unlock()
			}
		}(w)
	}
	wg.Wait()
	duree := time.Since(t0).Seconds()
	acc1 := atomic.LoadInt64(acceptes)

	if len(errs) > 0 {
		for _, e := range errs {
			t.Errorf("L5 %s", e)
		}
		t.Fatalf("L5 : conc=%d taille=%d rep=%s : %d echecs", conc, taille, rep, len(errs))
	}
	if reussis != conc*l5EchangesParRep {
		t.Fatalf("L5 : conc=%d taille=%d rep=%s : %d echanges reussis, %d attendus", conc, taille, rep, reussis, conc*l5EchangesParRep)
	}
	l2Tri(totales)
	for _, v := range etapes {
		l2Tri(v)
	}
	fm := func(nom string) string {
		v := etapes[nom]
		return fmt.Sprintf("%s med=%.3f p95=%.3f ms", nom, l2Median(v), l2P95(v))
	}
	t.Logf("L5a echo nu conc=%d taille=%d rep=%s BRUT : echanges=%d ; TOTAL med=%.3f p95=%.3f min=%.3f max=%.3f ms ; etapes : %s ; %s ; %s ; taux=%.1f ech/s ; duree=%.3f s ; connexions TCP acceptees=%d (attendu ~%d si keep-alive) ; pertes=0 doublons=0",
		conc, taille, rep, reussis, l2Median(totales), l2P95(totales), totales[0], totales[len(totales)-1],
		fm("depot"), fm("boite"), fm("ack"),
		float64(reussis)/duree, duree, acc1-acc0, conc)
}

// TestL5EchoNu : reference HTTP/JSON nue, grille reduite, DefaultClient
// non regle (meme envelope client que L2).
func TestL5EchoNu(t *testing.T) {
	echo := &l5Echo{slots: map[string][2]string{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/paquets", func(w http.ResponseWriter, r *http.Request) {
		corps, err := io.ReadAll(r.Body)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var p struct {
			ID      string `json:"id"`
			Depart  string `json:"depart"`
			Payload string `json:"payload"`
		}
		if err := json.Unmarshal(corps, &p); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		echo.deposer(p.Depart, p.ID, p.Payload)
		w.WriteHeader(http.StatusAccepted)
	})
	mux.HandleFunc("/v1/boite", func(w http.ResponseWriter, r *http.Request) {
		v, ok := echo.lire(r.URL.Query().Get("adresse"))
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"id": v[0], "payload": v[1]})
	})
	mux.HandleFunc("/v1/paquets/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("L5 : ecoute : %v", err)
	}
	var acceptes int64
	srv := &http.Server{Handler: mux}
	go srv.Serve(l2Listener{ln, &acceptes})
	defer srv.Close()
	base := "http://" + ln.Addr().String()

	l5CelluleEcho(t, http.DefaultClient, base, 4, 512, "ECHAUF", &acceptes)
	for _, c := range []int{1, 50} {
		for _, s := range []int{64, 4096, 32768} {
			for rep := 1; rep <= 3; rep++ {
				l5CelluleEcho(t, http.DefaultClient, base, c, s, fmt.Sprintf("R%d", rep), &acceptes)
			}
			runtime.GC()
		}
	}
}

// l5EchangeBus : meme chemin que l2Echange, client en parametre.
func l5EchangeBus(t *testing.T, errs *[]string, mu *sync.Mutex, client *http.Client, base, adresse, secret, charge string, seq int, seen map[string]bool) bool {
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
	em, err := coordlang.EmpreinteJCS(p)
	if err != nil {
		fail("empreinte : %v", err)
		return false
	}
	p.Empreinte = em
	corps, err := json.Marshal(p)
	if err != nil {
		fail("marshal : %v", err)
		return false
	}

	req, _ := http.NewRequest(http.MethodPost, base+"/v1/paquets", strings.NewReader(string(corps)))
	req.Header.Set("Authorization", "Bearer "+secret)
	req.Header.Set("X-Coord-Lang-Version", coordlang.LangVersion)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		fail("depot : %v", err)
		return false
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		fail("depot attendu 202, recu %d", resp.StatusCode)
		return false
	}

	req2, _ := http.NewRequest(http.MethodGet, base+"/v1/boite?adresse="+adresse, nil)
	req2.Header.Set("Authorization", "Bearer "+secret)
	resp2, err := client.Do(req2)
	if err != nil {
		fail("boite : %v", err)
		return false
	}
	var livre coordlang.Livre
	err = json.NewDecoder(resp2.Body).Decode(&livre)
	resp2.Body.Close()
	if err != nil {
		fail("boite indecodable : %v", err)
		return false
	}
	if resp2.StatusCode != http.StatusOK {
		fail("boite attendue 200, recue %d", resp2.StatusCode)
		return false
	}
	if livre.Paquet.ID != p.ID || livre.Paquet.Payload != charge {
		fail("boite : paquet non conforme (id %s, fidelite %v)", livre.Paquet.ID, livre.Paquet.Payload == charge)
		return false
	}
	if seen[livre.Paquet.ID] {
		fail("doublon : id %s", livre.Paquet.ID)
		return false
	}
	seen[livre.Paquet.ID] = true

	req3, _ := http.NewRequest(http.MethodPost, base+"/v1/paquets/"+p.ID+"/ack?adresse="+adresse, nil)
	req3.Header.Set("Authorization", "Bearer "+secret)
	resp3, err := client.Do(req3)
	if err != nil {
		fail("ack : %v", err)
		return false
	}
	io.Copy(io.Discard, resp3.Body)
	resp3.Body.Close()
	if resp3.StatusCode != http.StatusOK {
		fail("ack attendu 200, recu %d", resp3.StatusCode)
		return false
	}
	return true
}

// TestL5TransportRegle : EXPERIMENTAL. Rejeu L2 (bus reel) avec un client
// au Transport regle (keep-alive maintenu), pour borner le gain gardable
// de l'hypothese H2. Aucun code de production n'est modifie.
func TestL5TransportRegle(t *testing.T) {
	racine, err := os.MkdirTemp("", "l5-lang-")
	if err != nil {
		t.Fatalf("L5 : temp : %v", err)
	}
	defer os.RemoveAll(racine)
	bus, err := coordlang.NouveauBus(coordlang.Config{DB: racine + "/l5.db"})
	if err != nil {
		t.Fatalf("L5 : bus : %v", err)
	}
	defer bus.Fermer()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("L5 : ecoute : %v", err)
	}
	var acceptes int64
	srv := &http.Server{Handler: coordlang.NouveauServeur(bus)}
	go srv.Serve(l2Listener{ln, &acceptes})
	defer srv.Close()
	base := "http://" + ln.Addr().String()

	// EXPERIMENTAL : Transport regle, keep-alive maintenu par hote.
	client := &http.Client{
		Transport: &http.Transport{
			MaxIdleConns:        100,
			MaxIdleConnsPerHost: 100,
			IdleConnTimeout:     90 * time.Second,
		},
	}

	cellule := func(conc, taille int, rep string) {
		t.Helper()
		adresses := make([]string, conc)
		secrets := make([]string, conc)
		for w := 0; w < conc; w++ {
			adresses[w] = fmt.Sprintf("w%d@c%d", w, conc)
			secrets[w] = fmt.Sprintf("secret-l5-%d-%d", conc, w)
		}
		bus.InscrireProcess(fmt.Sprintf("c%d", conc), adresses)
		for w := 0; w < conc; w++ {
			bus.EmettreJeton(secrets[w], []string{adresses[w]}, time.Now().Add(time.Hour))
		}

		var mu sync.Mutex
		var errs []string
		var reussis int
		acc0 := atomic.LoadInt64(&acceptes)
		var wg sync.WaitGroup
		t0 := time.Now()
		for w := 0; w < conc; w++ {
			wg.Add(1)
			go func(w int) {
				defer wg.Done()
				seen := map[string]bool{}
				for i := 0; i < l5EchangesParRep; i++ {
					charge := l2Charge(w*l5EchangesParRep+i, taille)
					if l5EchangeBus(t, &errs, &mu, client, base, adresses[w], secrets[w], charge, i, seen) {
						mu.Lock()
						reussis++
						mu.Unlock()
					}
				}
			}(w)
		}
		wg.Wait()
		duree := time.Since(t0).Seconds()
		acc1 := atomic.LoadInt64(&acceptes)

		if len(errs) > 0 {
			for _, e := range errs {
				t.Errorf("L5b %s", e)
			}
			t.Fatalf("L5b : conc=%d taille=%d rep=%s : %d echecs", conc, taille, rep, len(errs))
		}
		if reussis != conc*l5EchangesParRep {
			t.Fatalf("L5b : conc=%d taille=%d rep=%s : %d reussis, %d attendus", conc, taille, rep, reussis, conc*l5EchangesParRep)
		}
		t.Logf("L5b EXPERIMENTAL transport regle conc=%d taille=%d rep=%s BRUT : echanges=%d ; taux=%.1f ech/s ; duree=%.3f s ; connexions TCP acceptees=%d (attendu ~%d) ; pertes=0 doublons=0",
			conc, taille, rep, reussis, float64(reussis)/duree, duree, acc1-acc0, conc)
	}

	cellule(4, 512, "ECHAUF")
	for _, c := range []int{1, 50} {
		for _, s := range []int{64, 4096, 32768} {
			for rep := 1; rep <= 3; rep++ {
				cellule(c, s, fmt.Sprintf("R%d", rep))
			}
			runtime.GC()
		}
	}
}
