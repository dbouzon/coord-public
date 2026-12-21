package langlatence

// SPIKE M-COORD-SPIKE-LANG-LATENCE-01 (issue #192), fixture L3 : le bus
// hors HTTP et les primitives isolees du depot.
//
// L3a — Depot direct : appels directs bus.Deposer / bus.Boite / bus.Ack
// sur un bus reel (meme code de production, aucun HTTP, aucun marshal
// client obligatoire). Mesure le cout SERVEUR pur de chaque operation.
// La difference avec L2 (depot HTTP ~5,5 ms a conc=1) isole le cout de
// l'enveloppe HTTP ; la difference entre tailles isole le JCS serveur
// (recalcul d'empreinte O(taille) sous verrou).
//
// L3b — Primitives isolees, conc=1 (elles sont de toute facon serialisees
// sous le verrou du bus) : empreinte sha256-jcs seule, SELECT registre
// seul, INSERT registre seul (SQLite WAL reel sur fichier), chacune
// mediee sur un echantillon brut. Aucune mediane n'est additionnee :
// chaque primitive est mesuree separement, la decomposition est
// confrontee a la mesure d'ensemble de L3a.
//
// L3c — Attente vs tenue du verrou : SANS instrumentation du code de
// production (interdit pendant le spike), la tenue est approchee par le
// depot direct a conc=1 (aucune contention : le temps de Deposer EST la
// tenue du verrou) ; l'attente a conc=50 est derivee (latence observee
// moins tenue, borne documentee : les profils mutex L4 trancheront).
//
// Bornes : la tenue mesuree inclut tout le chemin Deposer (jeton, forme,
// JCS serveur, SELECT, INSERT, livraison), pas seulement le verrou ;
// les INSERT de L3b sont separes des SELECT de L3b mais dans le bus reel
// les deux operent sous le meme verrou, en sequence. Performance sans
// -race ; le -race reste le controle d'exactitude.

import (
	"fmt"
	"os"
	"runtime"
	"sync"
	"testing"
	"time"

	"coordengine/internal/coordlang"
)

const l3EchangesParRep = 20

// l3Etapes : temps mur (ms) des operations directes d'un echange.
type l3Etapes struct {
	prep    float64
	deposer float64
	boite   float64
	ack     float64
	total   float64
}

// l3Echange : une declaration complete par appels directs au bus.
// Tout ecart au chemin attendu (rejet, fidelite, doublon) echoue la
// fixture. La preparation (ID, empreinte) est chronometree a part :
// hors bus, elle ne prend jamais le verrou.
func l3Echange(t *testing.T, errs *[]string, mu *sync.Mutex, bus *coordlang.Bus, adresse, secret, charge string, seq int, seen map[string]bool) (l3Etapes, bool) {
	fail := func(format string, args ...any) {
		mu.Lock()
		*errs = append(*errs, fmt.Sprintf("%s seq=%d : %s", adresse, seq, fmt.Sprintf(format, args...)))
		mu.Unlock()
	}
	var e l3Etapes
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
	em, err := coordlang.EmpreinteJCS(p)
	if err != nil {
		fail("empreinte : %v", err)
		return e, false
	}
	p.Empreinte = em
	e.prep = float64(time.Since(tp).Microseconds()) / 1000.0

	t0 := time.Now()
	statut, rj := bus.Deposer(p, secret, coordlang.LangVersion)
	e.deposer = float64(time.Since(t0).Microseconds()) / 1000.0
	if rj != nil {
		fail("deposer rejete : %s", rj.Code)
		return e, false
	}
	_ = statut

	t1 := time.Now()
	livre, rj2 := bus.Boite(adresse, secret)
	e.boite = float64(time.Since(t1).Microseconds()) / 1000.0
	if rj2 != nil {
		fail("boite rejetee : %s", rj2.Code)
		return e, false
	}
	if livre.Paquet.ID != p.ID || livre.Paquet.Payload != charge {
		fail("boite : paquet non conforme (id %s, fidelite %v)", livre.Paquet.ID, livre.Paquet.Payload == charge)
		return e, false
	}
	if seen[livre.Paquet.ID] {
		fail("doublon recu : id %s", livre.Paquet.ID)
		return e, false
	}
	seen[livre.Paquet.ID] = true

	t2 := time.Now()
	rj3 := bus.Ack(adresse, p.ID, secret)
	e.ack = float64(time.Since(t2).Microseconds()) / 1000.0
	if rj3 != nil {
		fail("ack rejete : %s", rj3.Code)
		return e, false
	}
	e.total = float64(time.Since(t0).Microseconds()) / 1000.0
	return e, true
}

// l3Cellule : une repetition de la grille en appels directs.
func l3Cellule(t *testing.T, bus *coordlang.Bus, conc, taille int, rep string) {
	t.Helper()
	adresses := make([]string, conc)
	secrets := make([]string, conc)
	for w := 0; w < conc; w++ {
		adresses[w] = fmt.Sprintf("w%d@c%d", w, conc)
		secrets[w] = fmt.Sprintf("secret-l3-%d-%d", conc, w)
	}
	bus.InscrireProcess(fmt.Sprintf("c%d", conc), adresses)
	for w := 0; w < conc; w++ {
		bus.EmettreJeton(secrets[w], []string{adresses[w]}, time.Now().Add(time.Hour))
	}

	var mu sync.Mutex
	var errs []string
	var totales []float64
	etapes := map[string][]float64{"deposer": {}, "boite": {}, "ack": {}, "prep": {}}
	var reussis int

	var wg sync.WaitGroup
	t0 := time.Now()
	for w := 0; w < conc; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			seen := map[string]bool{}
			for i := 0; i < l3EchangesParRep; i++ {
				charge := l2Charge(w*l3EchangesParRep+i, taille)
				e, ok := l3Echange(t, &errs, &mu, bus, adresses[w], secrets[w], charge, i, seen)
				if !ok {
					continue
				}
				mu.Lock()
				totales = append(totales, e.total)
				etapes["deposer"] = append(etapes["deposer"], e.deposer)
				etapes["boite"] = append(etapes["boite"], e.boite)
				etapes["ack"] = append(etapes["ack"], e.ack)
				etapes["prep"] = append(etapes["prep"], e.prep)
				reussis++
				mu.Unlock()
			}
		}(w)
	}
	wg.Wait()
	duree := time.Since(t0).Seconds()

	if len(errs) > 0 {
		for _, e := range errs {
			t.Errorf("L3 %s", e)
		}
		t.Fatalf("L3 : conc=%d taille=%d rep=%s : %d echecs", conc, taille, rep, len(errs))
	}
	if reussis != conc*l3EchangesParRep {
		t.Fatalf("L3 : conc=%d taille=%d rep=%s : %d echanges reussis, %d attendus", conc, taille, rep, reussis, conc*l3EchangesParRep)
	}
	l2Tri(totales)
	for _, v := range etapes {
		l2Tri(v)
	}
	fm := func(nom string) string {
		v := etapes[nom]
		return fmt.Sprintf("%s med=%.3f p95=%.3f ms", nom, l2Median(v), l2P95(v))
	}
	// Taux serialise : echanges completes par seconde (le bus ne traite
	// qu'un Deposer a la fois ; confronte a la tenue conc=1).
	t.Logf("L3a depot direct conc=%d taille=%d rep=%s BRUT : echanges=%d ; TOTAL med=%.3f p95=%.3f min=%.3f max=%.3f ms ; etapes : %s ; %s ; %s ; %s ; taux=%.1f depots/s ; duree=%.3f s ; pertes=0 doublons=0",
		conc, taille, rep, reussis, l2Median(totales), l2P95(totales), totales[0], totales[len(totales)-1],
		fm("prep"), fm("deposer"), fm("boite"), fm("ack"),
		float64(reussis)/duree, duree)
}

// TestL3BusHorsHTTP : depots directs, grille reduite {1,50} x {64,4096,32768}.
func TestL3BusHorsHTTP(t *testing.T) {
	racine, err := os.MkdirTemp("", "l3-lang-")
	if err != nil {
		t.Fatalf("L3 : temp : %v", err)
	}
	defer os.RemoveAll(racine)
	bus, err := coordlang.NouveauBus(coordlang.Config{DB: racine + "/l3.db"})
	if err != nil {
		t.Fatalf("L3 : bus : %v", err)
	}
	defer bus.Fermer()

	// Echauffement.
	l3Cellule(t, bus, 4, 512, "ECHAUF")
	for _, c := range []int{1, 50} {
		for _, s := range []int{64, 4096, 32768} {
			for rep := 1; rep <= 3; rep++ {
				l3Cellule(t, bus, c, s, fmt.Sprintf("R%d", rep))
			}
			runtime.GC()
		}
	}
}

// TestL3Primitives : JCS seul, SELECT seul, INSERT seul, conc=1,
// echantillons bruts medies. Registre SQLite WAL reel sur fichier.
func TestL3Primitives(t *testing.T) {
	racine, err := os.MkdirTemp("", "l3p-")
	if err != nil {
		t.Fatalf("L3 : temp : %v", err)
	}
	defer os.RemoveAll(racine)
	reg, err := coordlang.OuvrirRegistre(racine + "/p.db")
	if err != nil {
		t.Fatalf("L3 : registre : %v", err)
	}
	defer reg.Fermer()

	ech := func(nom string, n int, f func(i int) error) {
		lat := make([]float64, 0, n)
		for i := 0; i < n; i++ {
			t0 := time.Now()
			if err := f(i); err != nil {
				t.Fatalf("L3 primitive %s : %v", nom, err)
			}
			lat = append(lat, float64(time.Since(t0).Microseconds())/1000.0)
		}
		l2Tri(lat)
		t.Logf("L3b primitive %s n=%d BRUT : med=%.3f p95=%.3f min=%.3f max=%.3f ms", nom, n, l2Median(lat), l2P95(lat), lat[0], lat[len(lat)-1])
	}

	// Echauffement registre.
	for i := 0; i < 50; i++ {
		if _, err := reg.Ajouter(fmt.Sprintf("echauf-%d", i), "e", "sha256-jcs", "t"); err != nil {
			t.Fatalf("L3 : echauffement : %v", err)
		}
	}

	// 1. Empreinte sha256-jcs seule, par taille de charge.
	for _, taille := range []int{64, 512, 4096, 32768} {
		charge := l2Charge(0, taille)
		ech(fmt.Sprintf("jcs-sha256-%do", taille), 200, func(i int) error {
			p := coordlang.Paquet{ID: coordlang.NouvelID(), LangVersion: coordlang.LangVersion, Depart: "a", Arrivee: "a", Intention: coordlang.IntentionInfo, Horodatage: "2026-01-01T00:00:00Z", Payload: charge}
			_, err := coordlang.EmpreinteJCS(p)
			return err
		})
	}

	// 2. SELECT seul (id absent : chemin le plus long, lecture WAL).
	ech("sqlite-select-absent", 200, func(i int) error {
		_, _, err := reg.EmpreinteDe(fmt.Sprintf("absent-%d", i))
		return err
	})
	// 3. SELECT seul (id present).
	for i := 0; i < 200; i++ {
		if _, err := reg.Ajouter(fmt.Sprintf("present-%d", i), "e", "sha256-jcs", "t"); err != nil {
			t.Fatalf("L3 : prefill : %v", err)
		}
	}
	ech("sqlite-select-present", 200, func(i int) error {
		_, _, err := reg.EmpreinteDe(fmt.Sprintf("present-%d", i))
		return err
	})
	// 4. INSERT seul (INSERT OR IGNORE, id nouveau, commit WAL).
	ech("sqlite-insert", 200, func(i int) error {
		_, err := reg.Ajouter(fmt.Sprintf("insert-%d", i), "e", "sha256-jcs", "t")
		return err
	})
}
