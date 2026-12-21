package protocole

// SPIKE M-COORD-SPIKE-PROTOCOLE-01, fixture S3 (issue #190, spec v0.1 §3).
// Rafale RAIL Net : chemin REEL coordnet (Coordinatrice, carte, HELLO CNET
// v2 avec SecretDerive, accord donnees, trames TCC profil LANG) sur
// sessions deja etablies. Grille concurrence 1/4/16/50 x charge utile
// 64 o / 512 o / 4 Kio / 32 Kio, echauffement d'une cellule, R1-R3 brutes.
//
// Aucune consultation Annuaire, aucune transition Mission dans la boucle.
// Echange complet : EnvoyerBrut (encodage TCC + envoi + lecture du recu +
// validation d'enveloppe inclus dans la latence) et echo verifie octet a
// octet. Octets filaires : exacts par construction TCC (en-tete 45 + CRC 4
// par trame, deux trames par echange), hors en-tetes TCP/IP.
// Performance mesuree sans -race ; le -race reste le controle d'exactitude.

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"net"
	"runtime"
	"sync"
	"testing"
	"time"

	"coordengine/internal/coordrail"
)

const s3EchangesParRep = 20

// s3Echange : un echange complet sur une session etablie. Retourne la
// latence ms et les octets utiles verifies (charge emise + recue).
func s3Echange(t *testing.T, errs *[]string, mu *sync.Mutex, conn *coordrail.Connexion, charge []byte, seq int) (float64, int64) {
	fail := func(format string, args ...any) {
		mu.Lock()
		*errs = append(*errs, fmt.Sprintf("seq=%d : %s", seq, fmt.Sprintf(format, args...)))
		mu.Unlock()
	}
	t0 := time.Now()
	retour, err := conn.EnvoyerBrut(charge)
	if err != nil {
		fail("envoi : %v", err)
		return 0, 0
	}
	latence := float64(time.Since(t0).Microseconds()) / 1000.0
	if !bytes.Equal(retour, charge) {
		fail("echo non conforme (fidelite octet a octet)")
		return 0, 0
	}
	return latence, int64(2 * len(charge))
}

// s3Cellule : une repetition de la grille. Sessions etablies AVANT la
// rafale (Connecter), hors chronometrage, fermees apres.
func s3Cellule(t *testing.T, machine string, jeton []byte, carte coordrail.ConnecteurCarte, conc, taille int, rep string) s6Mesure {
	t.Helper()
	conns := make([]*coordrail.Connexion, conc)
	for w := 0; w < conc; w++ {
		c, err := coordrail.Connecter("127.0.0.1", machine, jeton, carte)
		if err != nil {
			t.Fatalf("S3 : connecter : %v", err)
		}
		conns[w] = c
	}

	var mu sync.Mutex
	var errs []string
	latences := make([]float64, 0, conc*s3EchangesParRep)
	var utile int64
	cpu0 := s2CPU()
	t0 := time.Now()

	var wg sync.WaitGroup
	for w := 0; w < conc; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := 0; i < s3EchangesParRep; i++ {
				charge := []byte(s2Charge(w*s3EchangesParRep+i, taille))
				ms, oct := s3Echange(t, &errs, &mu, conns[w], charge, i)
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
	for _, c := range conns {
		c.Fermer()
	}

	if len(errs) > 0 {
		for _, e := range errs {
			t.Errorf("S3 %s", e)
		}
		t.Fatalf("S3 : conc=%d taille=%d rep=%s : %d echecs", conc, taille, rep, len(errs))
	}
	s1Tri(latences)
	// Octets filaires TCC exacts par construction : 2 trames par echange,
	// en-tete 45 + charge + CRC 4 chacune (codec deterministe).
	octetsFilaire := int64(len(latences)) * 2 * (45 + 4 + int64(taille))
	t.Logf("S3 cellule conc=%d taille=%d rep=%s BRUT : echanges=%d mediane=%.3f ms p95=%.3f ms min=%.3f ms max=%.3f ms ; debit utile=%.0f octets/s ; octets filaires TCC=%d (2x(45+4+%d) par echange, hors en-tetes TCP/IP) ; duree=%.3f s ; cpu=%.0f ms ; pertes=0 doublons=0",
		conc, taille, rep, len(latences), s1Median(latences), s1P95(latences), latences[0], latences[len(latences)-1],
		float64(utile)/duree, octetsFilaire, taille, duree, cpu1-cpu0)
	return s6Mesure{conc: conc, taille: taille, rep: rep, med: s1Median(latences), p95: s1P95(latences), debit: float64(utile) / duree, octets: octetsFilaire, cpu: cpu1 - cpu0, duree: duree}
}

// TestS3RafaleRAILNet : chemin reel coordnet complet, grille complete.
func TestS3RafaleRAILNet(t *testing.T) {
	jeton := make([]byte, 32)
	if _, err := rand.Read(jeton); err != nil {
		t.Fatalf("S3 : jeton : %v", err)
	}
	machine := "banc-s3"
	coord := coordrail.NouvelleCoordinatrice(machine, coordrail.Jetons{machine: jeton})
	go func() { _ = coord.Servir(nil) }()
	début := time.Now()
	for {
		c, err := net.Dial("tcp", "127.0.0.1:49152")
		if err == nil {
			c.Close()
			break
		}
		if time.Since(début) > 5*time.Second {
			t.Fatalf("S3 : coordinatrice muette sur 49152")
		}
		time.Sleep(20 * time.Millisecond)
	}
	defer coord.Arrêter()

	e, err := coord.Enregistrer("echo-s3", "echo-s3@atelier-s3", "a2a", "")
	if err != nil {
		t.Fatalf("S3 : enregistrer : %v", err)
	}
	e.HandlerInfo = func(payload []byte) ([]byte, bool) { return payload, true }
	go func() { _ = coordrail.ServirConnecteur(e) }()

	carteDoc, err := coordrail.DemanderCarte("127.0.0.1", machine, jeton)
	if err != nil {
		t.Fatalf("S3 : carte : %v", err)
	}
	if len(carteDoc.Connecteurs) == 0 {
		t.Fatalf("S3 : carte vide")
	}
	carte := carteDoc.Connecteurs[0]

	// Echauffement : une cellule complete avant les mesures.
	s3Cellule(t, machine, jeton, carte, 4, 512, "ECHAUF")

	concurrences := []int{1, 4, 16, 50}
	tailles := []int{64, 512, 4096, 32768}
	for _, c := range concurrences {
		for _, s := range tailles {
			for rep := 1; rep <= 3; rep++ {
				s3Cellule(t, machine, jeton, carte, c, s, fmt.Sprintf("R%d", rep))
			}
			runtime.GC()
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			t.Logf("S3 fin de cellule conc=%d : heap=%.1f MiB goroutines=%d", c, float64(m.HeapAlloc)/1048576, runtime.NumGoroutine())
		}
	}
}
