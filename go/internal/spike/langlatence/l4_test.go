package langlatence

// SPIKE M-COORD-SPIKE-LANG-LATENCE-01 (issue #192), fixture L4 : profils
// pprof (CPU, contention mutex, blocage) sur le chemin LANG complet.
//
// Methode : rejeu de cellules L2 (depot/boite/ack HTTP sur bus reel,
// http.DefaultClient) a conc=50, taille=4096, avec les trois profils
// actives PUIS le meme rejeu profils coupes. L'ecart des totaux mesure le
// COUT DE L'INSTRUMENTATION (borne documentee : SetBlockProfileRate(100)
// et SetMutexProfileFraction(10) echantillonnent, ils ne mesurent pas
// chaque evenement ; le CPU est profile en continu).
//
// L'activation des profils vit entierement dans le harnais
// (runtime.SetBlockProfileRate, runtime.SetMutexProfileFraction,
// pprof.StartCPUProfile) : aucune modification du code de production.
//
// Les fichiers de profil sont conserves dans un repertoire temporaire
// dont le chemin est consigne (pas de suppression automatique : analyse
// post-run par go tool pprof -top, puis nettoyage manuel).
//
// Attendu a confirmer : le profil mutex doit pointer sur le verrou du bus
// (coordlang.Bus, Deposer) ; le profil blocage doit montrer l'attente des
// goroutines serveur sur ce meme verrou ; le profil CPU doit montrer
// SQLite (fsync/commit WAL) en temps reel dominant devant JCS et HTTP.

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"runtime"
	"runtime/pprof"
	"testing"

	"coordengine/internal/coordlang"
)

// TestL4Profils : cellule conc=50 taille=4096 instrumentee (R1-R3) puis
// identique non instrumentee (N1-N3), sur le meme bus et le meme serveur.
func TestL4Profils(t *testing.T) {
	racine, err := os.MkdirTemp("", "l4-lang-")
	if err != nil {
		t.Fatalf("L4 : temp : %v", err)
	}
	defer os.RemoveAll(racine)
	profs, err := os.MkdirTemp("", "l4-profils-")
	if err != nil {
		t.Fatalf("L4 : temp profils : %v", err)
	}
	t.Logf("L4 repertoires de profils : %s (cpu.prof, mutex.prof, block.prof)", profs)

	bus, err := coordlang.NouveauBus(coordlang.Config{DB: racine + "/l4.db"})
	if err != nil {
		t.Fatalf("L4 : bus : %v", err)
	}
	defer bus.Fermer()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("L4 : ecoute : %v", err)
	}
	var acceptes int64
	srv := &http.Server{Handler: coordlang.NouveauServeur(bus)}
	go srv.Serve(l2Listener{ln, &acceptes})
	defer srv.Close()
	base := "http://" + ln.Addr().String()

	// Echauffement hors profils.
	l2Cellule(t, bus, base, 4, 512, "ECHAUF", &acceptes)

	// Run instrumente : block 1 evenement sur ~100, mutex 1 sur 10.
	runtime.SetBlockProfileRate(100)
	runtime.SetMutexProfileFraction(10)
	cpuF, err := os.Create(profs + "/cpu.prof")
	if err != nil {
		t.Fatalf("L4 : cpu.prof : %v", err)
	}
	if err := pprof.StartCPUProfile(cpuF); err != nil {
		t.Fatalf("L4 : start cpu : %v", err)
	}
	for rep := 1; rep <= 3; rep++ {
		l2Cellule(t, bus, base, 50, 4096, fmt.Sprintf("R%d", rep), &acceptes)
	}
	pprof.StopCPUProfile()
	cpuF.Close()
	if p := pprof.Lookup("mutex"); p != nil {
		f, err := os.Create(profs + "/mutex.prof")
		if err != nil {
			t.Fatalf("L4 : mutex.prof : %v", err)
		}
		if err := p.WriteTo(f, 0); err != nil {
			t.Fatalf("L4 : write mutex : %v", err)
		}
		f.Close()
	}
	if p := pprof.Lookup("block"); p != nil {
		f, err := os.Create(profs + "/block.prof")
		if err != nil {
			t.Fatalf("L4 : block.prof : %v", err)
		}
		if err := p.WriteTo(f, 0); err != nil {
			t.Fatalf("L4 : write block : %v", err)
		}
		f.Close()
	}
	runtime.SetBlockProfileRate(0)
	runtime.SetMutexProfileFraction(0)

	// Run double non instrumente : profils coupes, cellules identiques.
	// L'ecart TOTAL R vs N = cout de l'instrumentation, consigne dans le
	// rapport avec les medianes brutes des deux runs.
	for rep := 1; rep <= 3; rep++ {
		l2Cellule(t, bus, base, 50, 4096, fmt.Sprintf("N%d", rep), &acceptes)
	}
}
