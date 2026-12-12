// M-COORD-LIMIT-01 : recettes 1 a 5 de la spec v0.3 (plafond, non-fuite,
// panic, config, sante hors semaphore).
package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func gLimit(n int) *gateway {
	return &gateway{jets: make(chan struct{}, n), plafond: n}
}

// Recette 1 : la 101e requete recoit 503 + Retry-After, la liberation
// rend le jeton.
func TestLimiteurRejet101(t *testing.T) {
	g := gLimit(2)
	tenir := make(chan struct{})
	h := g.limitateur(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-tenir // tient le jeton jusqu'a liberation par le test
	}))
	termine := make(chan struct{}, 2)
	for i := 0; i < 2; i++ {
		go func() {
			h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/api/moi", nil))
			termine <- struct{}{}
		}()
	}
	// Attendre que les 2 jetons soient pris (avec garde-fou temps).
	for i := 0; i < 200 && g.occupePlafond() != 2; i++ {
		time.Sleep(2 * time.Millisecond)
	}
	if g.occupePlafond() != 2 {
		t.Fatalf("occupe = %d, attendu 2", g.occupePlafond())
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/moi", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("code = %d, attendu 503", rec.Code)
	}
	if rec.Header().Get("Retry-After") != "5" {
		t.Fatalf("Retry-After = %q", rec.Header().Get("Retry-After"))
	}
	corps, _ := io.ReadAll(rec.Body)
	if string(corps) != "{\"erreur\":\"CAPACITE_ATTEINTE\"}" {
		t.Fatalf("corps = %q", corps)
	}
	if g.capaciteAtteinte() != 1 {
		t.Fatal("jauge capacite_atteinte attendue a 1")
	}
	close(tenir)
	<-termine
	<-termine
	if g.occupePlafond() != 0 {
		t.Fatalf("jetons non rendus : occupe = %d", g.occupePlafond())
	}
}

// Recette 2 : cycle complet 1000x, occupe revient a 0 a chaque fois.
func TestLimiteurNonFuite1000(t *testing.T) {
	g := gLimit(4)
	h := g.limitateur(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	for i := 0; i < 1000; i++ {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/api/moi", nil))
		if g.occupePlafond() != 0 {
			t.Fatalf("iteration %d : fuite, occupe = %d", i, g.occupePlafond())
		}
	}
}

// Recette 3 : un handler qui panique rend son jeton (le defer court
// pendant le deroulement, le serveur net/http intercepte ensuite).
func TestLimiteurPanicRendJeton(t *testing.T) {
	g := gLimit(2)
	h := g.limitateur(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("boom")
	}))
	srv := httptest.NewServer(h)
	defer srv.Close()
	_, err := http.Get(srv.URL)
	if err == nil {
		t.Fatal("la requete paniquee doit echouer cote client")
	}
	// Le defer du limiteur a rendu le jeton pendant le deroulement.
	if g.occupePlafond() != 0 {
		t.Fatalf("jeton non rendu apres panic : occupe = %d", g.occupePlafond())
	}
	// Le service reste sain : une requete normale passe.
	h2 := g.limitateur(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
	rec := httptest.NewRecorder()
	h2.ServeHTTP(rec, httptest.NewRequest("GET", "/api/moi", nil))
	if rec.Code != 200 {
		t.Fatalf("service degrade apres panic : %d", rec.Code)
	}
}

// Recette 4 : absent -> 100 (fail-closed), invalide (0, -1) -> refus.
func TestPlafondResolu(t *testing.T) {
	var cfg config
	n, err := plafondResolu(cfg)
	if err != nil || n != 100 {
		t.Fatalf("absent : n=%d err=%v, attendu 100 sans erreur", n, err)
	}
	for _, invalide := range []int{0, -1} {
		cfg := config{PlafondConnexions: &invalide}
		if _, err := plafondResolu(cfg); err == nil {
			t.Fatalf("plafond %d doit etre refuse", invalide)
		}
	}
	cinq := 5
	cfg = config{PlafondConnexions: &cinq}
	if n, _ := plafondResolu(cfg); n != 5 {
		t.Fatalf("plafond 5 non respecte : %d", n)
	}
}

// Recette 5 : /api/sante repond a capacite pleine (hors semaphore).
func TestSanteHorsSemaphore(t *testing.T) {
	g := gLimit(1)
	h := g.limitateur(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	// Capacite pleine.
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/api/moi", nil))
	g.jets <- struct{}{} // s'assurer que le slot reste occupe
	if g.occupePlafond() != 1 {
		t.Fatal("capacite pas pleine en entree de test")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/sante", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/api/sante a capacite pleine : %d, attendu 200", rec.Code)
	}
}

// Concurrence : saturation avec rotation, occupe revient a 0 (mini
// recette 6 : le schema complet 10 min tourne en stress VPS).
func TestLimiteurSatureRotation(t *testing.T) {
	g := gLimit(8)
	h := g.limitateur(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2 * time.Millisecond)
	}))
	var wg sync.WaitGroup
	rejets := 0
	var mu sync.Mutex
	for i := 0; i < 200; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/moi", nil))
			if rec.Code == http.StatusServiceUnavailable {
				mu.Lock()
				rejets++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if g.occupePlafond() != 0 {
		t.Fatalf("fuite sous rotation : occupe = %d", g.occupePlafond())
	}
	if rejets == 0 {
		t.Log("aucun rejet observe (plafond 8, 200 requetes : informatif)")
	}
}
