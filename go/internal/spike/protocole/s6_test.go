package protocole

// SPIKE M-COORD-SPIKE-PROTOCOLE-01, fixture S6 (issue #190, spec v0.1 §3).
// Verdict borne : les trois transports a travail d'echo egal (S3 RAIL Net,
// S4 RAIL TCC, S5 HTTP/JSON) rejoues dans UN MEME processus, meme grille
// commune reduite, meme methode de mesure (les fonctions de cellule des
// fixtures S3/S4/S5, qui retournent leurs mesures brutes), afin que la
// comparaison porte sur des mesures prises a conditions identiques :
// meme SHA, meme vCPU, meme heap, meme horloge.
//
// Grille commune : concurrence 1 et 50 ; charges 64 o, 4 Kio et palier
// haut (32 Kio, remplace par la limite exacte 5 710 en RAIL TCC, palier
// 32 Kio demontre impossible en S4) ; deux repetitions brutes R1-R2 par
// cellule ; echauffement d'une cellule par transport avant mesures.
//
// Bornage explicite du verdict :
// (a) la comparaison directe ne concerne QUE les transports a travail
//     d'echo egal (S3/S4/S5) ; le LANG complet (S2) mesure l'empilement
//     applicatif (trois appels HTTP, JCS, JSON, registre, verrou de bus)
//     et reste consigne separement, sans comparaison terme a terme ;
// (b) HTTP/JSON n'offre ni sondage anti-trame-precoce (R18), ni enveloppe
//     (session, sequence, CRC-32), ni rejet fail-closed : ses grandeurs
//     ne sont comparables qu'au travail d'echo ; les garanties differentes
//     des transports sont documentees, non chiffrees ;
// (c) les resultats valent pour CE processus, CE SHA, 1 vCPU / 2 Go,
//     sans -race (le -race reste le controle d'exactitude) : aucune
//     extrapolation materielle n'est admise ;
// (d) pertes=0 et doublons=0 sont des invariants des fixtures (fidelite
//     octet a octet verifiee a chaque echange, tout ecart echoue le test),
//     pas une grandeur mesuree ; le CPU est le total du processus (client
//     et serveur cohabitent), borne documentee.

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"runtime"
	"testing"
	"time"

	"coordengine/internal/coordrail"
)

// s6Mesure : grandeurs communes d'une cellule, retournees par les
// fonctions de cellule des fixtures (sources uniques de la mesure).
type s6Mesure struct {
	conc   int
	taille int
	rep    string
	med    float64
	p95    float64
	debit  float64
	octets int64
	cpu    float64
	duree  float64
}

// s6Heap : heap et goroutines apres forçage GC (methode commune).
func s6Heap(t *testing.T, transport string) {
	t.Helper()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	t.Logf("S6 heap apres %s : heap=%.1f MiB goroutines=%d", transport, float64(m.HeapAlloc)/1048576, runtime.NumGoroutine())
}

// s6Moy : moyenne des repetitions d'une cellule (mediane, p95, debit).
func s6Moy(ms []s6Mesure) s6Mesure {
	var m s6Mesure
	if len(ms) == 0 {
		return m
	}
	m.conc, m.taille, m.rep = ms[0].conc, ms[0].taille, "R1-R2"
	for _, x := range ms {
		m.med += x.med
		m.p95 += x.p95
		m.debit += x.debit
	}
	n := float64(len(ms))
	m.med /= n
	m.p95 /= n
	m.debit /= n
	return m
}

// s6Cherche : moyenne des repetitions d'une cellule (conc, taille) donnee.
func s6Cherche(ms []s6Mesure, conc, taille int) (s6Mesure, bool) {
	var cell []s6Mesure
	for _, x := range ms {
		if x.conc == conc && x.taille == taille {
			cell = append(cell, x)
		}
	}
	if len(cell) == 0 {
		return s6Mesure{}, false
	}
	return s6Moy(cell), true
}

// TestS6VerdictBorne : rejeu des trois transports dans un meme processus,
// puis verdict borne sur les seules grandeurs communes.
func TestS6VerdictBorne(t *testing.T) {
	concs := []int{1, 50}
	tailles := []int{64, 4096, 32768}
	taillesTCC := []int{64, 4096, coordrail.RAILChargeMax} // 32 Kio impossible (S4)

	// ---- Transport 1 : RAIL Net TCC, chemin reel coordnet (fixture S3) ----
	jeton := make([]byte, 32)
	if _, err := rand.Read(jeton); err != nil {
		t.Fatalf("S6 : jeton : %v", err)
	}
	machine := "banc-s6"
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
			t.Fatalf("S6 : coordinatrice muette sur 49152")
		}
		time.Sleep(20 * time.Millisecond)
	}
	e, err := coord.Enregistrer("echo-s6", "echo-s6@atelier-s6", "a2a", "")
	if err != nil {
		t.Fatalf("S6 : enregistrer : %v", err)
	}
	e.HandlerInfo = func(payload []byte) ([]byte, bool) { return payload, true }
	go func() { _ = coordrail.ServirConnecteur(e) }()
	carteDoc, err := coordrail.DemanderCarte("127.0.0.1", machine, jeton)
	if err != nil {
		t.Fatalf("S6 : carte : %v", err)
	}
	if len(carteDoc.Connecteurs) == 0 {
		t.Fatalf("S6 : carte vide")
	}
	carte := carteDoc.Connecteurs[0]

	s3Cellule(t, machine, jeton, carte, 4, 512, "ECHAUF")
	var mRNet []s6Mesure
	for _, c := range concs {
		for _, s := range tailles {
			for rep := 1; rep <= 2; rep++ {
				mRNet = append(mRNet, s3Cellule(t, machine, jeton, carte, c, s, fmt.Sprintf("R%d", rep)))
			}
		}
	}
	s6Heap(t, "RAIL-Net")
	coord.Arrêter()

	// ---- Transport 2 : RAIL TCC profil 0x02, admission reelle (fixture S4) ----
	const cible = "connecteur-s6"
	attendu := coordrail.SecretDerive(jeton, cible)
	var emis4, recus4 int64
	ln4, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("S6 : ecoute TCC : %v", err)
	}
	errSrv4 := make(chan error, 1)
	go func() {
		for {
			conn, err := ln4.Accept()
			if err != nil {
				errSrv4 <- err
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				p, err := coordrail.LirePreambuleV2(c)
				if err != nil || p.Cible != cible || !contientCapS1(p.Caps, coordrail.CapAdmission) || !bytes.Equal(p.Jeton, attendu) {
					return
				}
				if s1OctetsPendents(c) {
					return
				}
				session := make([]byte, coordrail.TailleSession)
				if _, err := rand.Read(session); err != nil {
					return
				}
				if bytes.Equal(session, make([]byte, coordrail.TailleSession)) {
					session[0] = 1
				}
				accord, err := coordrail.EncoderAccordDonnées(session)
				if err != nil {
					return
				}
				if _, err := c.Write(accord); err != nil {
					return
				}
				for {
					tr, _, err := coordrail.LireTrameTCCRail(c)
					if err != nil {
						return
					}
					rep := coordrail.TrameTCC{
						Sequence:  tr.Sequence,
						MessageID: tr.MessageID,
						SessionID: session,
						SourceID:  coordrail.SourceConnecteur,
						DestID:    coordrail.DestinationPair,
						Opcode:    coordrail.OpRailRecu,
						Format:    coordrail.FormatJSON,
						Payload:   tr.Payload,
					}
					raw, err := coordrail.EncoderTrameTCCRail(rep)
					if err != nil {
						return
					}
					if _, err := c.Write(raw); err != nil {
						return
					}
				}
			}(conn)
		}
	}()
	addr4 := ln4.Addr().String()

	s4Cellule(t, addr4, cible, attendu, 4, 512, "ECHAUF", &emis4, &recus4)
	var mRTCC []s6Mesure
	for _, c := range concs {
		for _, s := range taillesTCC {
			for rep := 1; rep <= 2; rep++ {
				mRTCC = append(mRTCC, s4Cellule(t, addr4, cible, attendu, c, s, fmt.Sprintf("R%d", rep), &emis4, &recus4))
			}
		}
	}
	s6Heap(t, "RAIL-TCC")
	ln4.Close()
	select {
	case <-errSrv4:
	default:
	}

	// ---- Transport 3 : HTTP/JSON, reference (fixture S5) ----
	var emis5, recus5, acceptes5 int64
	ln5, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("S6 : ecoute HTTP : %v", err)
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
	go srv.Serve(s2Listener{s1Listener{Listener: ln5, emis: &emis5, recus: &recus5}, &acceptes5})
	defer srv.Close()
	base := "http://" + ln5.Addr().String()
	client := &http.Client{Transport: &http.Transport{
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 100,
	}}

	s5Cellule(t, client, base, 4, 512, "ECHAUF", &emis5, &recus5, &acceptes5)
	var mHTTP []s6Mesure
	for _, c := range concs {
		for _, s := range tailles {
			for rep := 1; rep <= 2; rep++ {
				mHTTP = append(mHTTP, s5Cellule(t, client, base, c, s, fmt.Sprintf("R%d", rep), &emis5, &recus5, &acceptes5))
			}
		}
	}
	s6Heap(t, "HTTP-JSON")

	// ---- Verdict borne : grandeurs communes, conditions identiques ----
	for _, c := range concs {
		for _, s := range tailles {
			net, okNet := s6Cherche(mRNet, c, s)
			httpM, okHTTP := s6Cherche(mHTTP, c, s)
			if !okNet || !okHTTP {
				t.Fatalf("S6 : cellule manquante conc=%d taille=%d", c, s)
			}
			tcc, okTCC := s6Cherche(mRTCC, c, s)
			if s == 32768 {
				if okTCC {
					t.Fatalf("S6 : palier 32768 mesure en RAIL TCC, impossible attendu")
				}
				t.Logf("S6 VERDIT conc=%d taille=%d : mediane HTTP=%.3f ms RAILNet=%.3f ms (RAILTCC impossible, limite 5710, S4) ; ratio med HTTP/RAILNet=%.2f ; debit utile HTTP=%.0f Mo/s RAILNet=%.0f Mo/s ratio RAILNet/HTTP=%.2f ; p95 HTTP=%.3f ms RAILNet=%.3f ms",
					c, s, httpM.med, net.med, httpM.med/net.med, httpM.debit/1048576, net.debit/1048576, net.debit/httpM.debit, httpM.p95, net.p95)
				continue
			}
			if !okTCC {
				t.Fatalf("S6 : cellule TCC manquante conc=%d taille=%d", c, s)
			}
			t.Logf("S6 VERDIT conc=%d taille=%d : mediane HTTP=%.3f ms RAILNet=%.3f ms RAILTCC=%.3f ms ; ratios med HTTP/RAILNet=%.2f HTTP/RAILTCC=%.2f ; debit utile HTTP=%.0f Mo/s RAILNet=%.0f Mo/s RAILTCC=%.0f Mo/s ratio RAILNet/HTTP=%.2f ; p95 HTTP=%.3f ms RAILNet=%.3f ms RAILTCC=%.3f ms",
				c, s, httpM.med, net.med, tcc.med, httpM.med/net.med, httpM.med/tcc.med,
				httpM.debit/1048576, net.debit/1048576, tcc.debit/1048576, net.debit/httpM.debit,
				httpM.p95, net.p95, tcc.p95)
		}
	}

	// Bornage (a)-(d), consigne avec le verdict, pas apres coup.
	t.Logf("S6 BORNAGE (a) : comparaison directe limitee aux transports a travail d'echo egal (S3/S4/S5) ; le LANG complet (S2) mesure l'empilement applicatif (trois appels HTTP, JCS, JSON, registre, verrou de bus), consigne separement, hors comparaison terme a terme")
	t.Logf("S6 BORNAGE (b) : HTTP/JSON sans sondage anti-trame-precoce, sans enveloppe (session, sequence, CRC-32), sans rejet fail-closed : grandeurs comparees au travail d'echo seulement, garanties non chiffrees")
	t.Logf("S6 BORNAGE (c) : resultats valides pour ce processus, ce SHA, 1 vCPU / 2 Go, sans -race ; aucune extrapolation materielle")
	t.Logf("S6 BORNAGE (d) : pertes=0 doublons=0 invariants des fixtures (fidelite octet a octet a chaque echange, tout ecart echoue le test) ; CPU = total du processus (client et serveur cohabitent)")
}
