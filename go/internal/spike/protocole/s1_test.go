package protocole

// SPIKE M-COORD-SPIKE-PROTOCOLE-01, fixture S1 (issue #190, spec v0.1 §3).
// Etablissement mesure separement : demarrage a froid (registre), ouverture
// de session, declaration, cloture. Aucune consultation Annuaire, aucune
// transition Mission dans la boucle. Applications hors de la mesure.
//
// Corrections du verdict A_CORRIGER (28fc732 -> v2) :
//   1. RAIL : le chemin d'admission reel est mesure (preambule
//      coord.lang.admission.v1, jeton SecretDerive, accord donnees unique,
//      comme Connecter/servirEchange) ; la fonction decouverte
//      (coord.net.discovery.v1 -> accord decouverte) est mesuree separement.
//   2. Octets : comptes exacts dans les deux sens par net.Conn compteur,
//      aucune estimation.
//   3. LANG : demarrage a froid (creation bus + registre SQLite) mesure
//      separement de l'ouverture de session (inscription + jeton).
//
//
// Corrections du verdict A_CORRIGER (51855b3 -> v3) :
//   1. RAIL : sondage octetsPendents (R18, echeance 2 ms) present dans le
//      chemin reel d'admission, reproduit fidelement (non exporte).
//   2. Octets : les compteurs mesurent le flux applicatif TCP dans les deux
//      sens, hors en-tetes TCP/IP : borne documentee dans chaque mesure.
// S1 repond a l'arbitrage D4 : ouvertures et hello comptes separement.

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"sync/atomic"
	"testing"
	"time"

	"coordengine/internal/coordlang"
	"coordengine/internal/coordrail"
)

const (
	s1IterationsFroid   = 30  // demarrages a froid (bus + registre SQLite neuf)
	s1IterationsSession = 30  // ouvertures de session LANG sur un bus deja demarre
	s1IterationsRAIL    = 200 // negociations RAIL completes (admission et decouverte)
	adresseConnecteurS1 = "connecteur-s1"
)

func s1Median(l []float64) float64 {
	if len(l) == 0 {
		return 0
	}
	return l[len(l)/2]
}

func s1P95(l []float64) float64 {
	if len(l) == 0 {
		return 0
	}
	i := len(l) - 1
	if i = (i * 95) / 100; i < 0 {
		i = 0
	}
	return l[i]
}

func s1Tri(l []float64) []float64 {
	sort.Float64s(l)
	return l
}

// ---- compteur d'octets filaires exacts (les deux sens) ----

type s1Conn struct {
	net.Conn
	emis  *int64 // octets ecrits par ce cote
	recus *int64 // octets lus par ce cote
}

func (c *s1Conn) Read(b []byte) (int, error) {
	n, err := c.Conn.Read(b)
	atomic.AddInt64(c.recus, int64(n))
	return n, err
}

func (c *s1Conn) Write(b []byte) (int, error) {
	n, err := c.Conn.Write(b)
	atomic.AddInt64(c.emis, int64(n))
	return n, err
}

type s1Listener struct {
	net.Listener
	emis  *int64
	recus *int64
}

func (l s1Listener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return &s1Conn{Conn: c, emis: l.emis, recus: l.recus}, nil
}

// ---- LANG ----

// s1Paquet : paquet INFO valide, empreinte sha256-jcs calculee via le codec.
func s1Paquet(t *testing.T, adresse string) coordlang.Paquet {
	t.Helper()
	p := coordlang.Paquet{
		ID:          coordlang.NouvelID(),
		LangVersion: coordlang.LangVersion,
		Tour:        0,
		Depart:      adresse,
		Arrivee:     adresse,
		Intention:   coordlang.IntentionInfo,
		Horodatage:  time.Now().UTC().Format(time.RFC3339),
		Payload:     "s1-declaration",
	}
	e, err := coordlang.EmpreinteJCS(p)
	if err != nil {
		t.Fatalf("s1 : empreinte : %v", err)
	}
	p.Empreinte = e
	return p
}

// s1EchangeLANG : declaration complete sur le fil : depot 202, lecture de
// boite 200 verifiee, ack 200. Retourne la duree ms.
func s1EchangeLANG(t *testing.T, base, adresse, secret string) float64 {
	t.Helper()
	p := s1Paquet(t, adresse)
	corps, err := json.Marshal(p)
	if err != nil {
		t.Fatalf("s1 : marshal : %v", err)
	}
	req, _ := http.NewRequest(http.MethodPost, base+"/v1/paquets", bytes.NewReader(corps))
	req.Header.Set("Authorization", "Bearer "+secret)
	req.Header.Set("X-Coord-Lang-Version", coordlang.LangVersion)
	req.Header.Set("Content-Type", "application/json")
	t0 := time.Now()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("s1 : depot : %v", err)
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("s1 : depot attendu 202, recu %d", resp.StatusCode)
	}

	req2, _ := http.NewRequest(http.MethodGet, base+"/v1/boite?adresse="+adresse, nil)
	req2.Header.Set("Authorization", "Bearer "+secret)
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatalf("s1 : boite : %v", err)
	}
	var livre coordlang.Livre
	if err := json.NewDecoder(resp2.Body).Decode(&livre); err != nil {
		resp2.Body.Close()
		t.Fatalf("s1 : boite indecodable : %v", err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("s1 : boite attendue 200, recue %d", resp2.StatusCode)
	}
	if livre.Paquet.ID != p.ID || livre.Paquet.Payload != p.Payload {
		t.Fatalf("s1 : boite : paquet non conforme (id %s)", livre.Paquet.ID)
	}

	req3, _ := http.NewRequest(http.MethodPost, base+"/v1/paquets/"+p.ID+"/ack?adresse="+adresse, nil)
	req3.Header.Set("Authorization", "Bearer "+secret)
	resp3, err := http.DefaultClient.Do(req3)
	if err != nil {
		t.Fatalf("s1 : ack : %v", err)
	}
	io.Copy(io.Discard, resp3.Body)
	resp3.Body.Close()
	if resp3.StatusCode != http.StatusOK {
		t.Fatalf("s1 : ack attendu 200, recu %d", resp3.StatusCode)
	}
	return float64(time.Since(t0).Microseconds()) / 1000.0
}

// TestS1Etablissement : demarrage a froid, ouverture de session, declaration
// et cloture LANG mesures separement ; chemins d'admission et de decouverte
// RAIL mesures sur leurs fils reels. Octets comptes exactement dans les deux
// sens par net.Conn compteur.
func TestS1Etablissement(t *testing.T) {
	// ---------------- LANG : demarrage a froid ----------------
	var froids, cloturesFroid []float64
	racine, err := os.MkdirTemp("", "s1-froid-")
	if err != nil {
		t.Fatalf("s1 : temp : %v", err)
	}
	defer os.RemoveAll(racine)
	for i := 0; i < s1IterationsFroid; i++ {
		db := filepath.Join(racine, fmt.Sprintf("froid-%d.db", i))
		t0 := time.Now()
		bus, err := coordlang.NouveauBus(coordlang.Config{DB: db})
		if err != nil {
			t.Fatalf("s1 : bus : %v", err)
		}
		t1 := time.Now()
		if err := bus.Fermer(); err != nil {
			t.Fatalf("s1 : fermeture : %v", err)
		}
		t2 := time.Now()
		froids = append(froids, float64(t1.Sub(t0).Microseconds())/1000.0)
		cloturesFroid = append(cloturesFroid, float64(t2.Sub(t1).Microseconds())/1000.0)
	}
	t.Logf("S1 LANG demarrage a froid (%d) : creation bus+registre mediane %.3f ms p95 %.3f ms ; fermeture registre mediane %.3f ms",
		s1IterationsFroid,
		s1Median(s1Tri(froids)), s1P95(froids),
		s1Median(s1Tri(cloturesFroid)))

	// ---------------- LANG : ouvertures de session + declarations ----------------
	dbLang := filepath.Join(racine, "sessions.db")
	bus, err := coordlang.NouveauBus(coordlang.Config{DB: dbLang})
	if err != nil {
		t.Fatalf("s1 : bus sessions : %v", err)
	}
	defer bus.Fermer()

	var emisSrv, recusSrv int64
	lnSrv, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("s1 : ecoute : %v", err)
	}
	srv := &http.Server{Handler: coordlang.NouveauServeur(bus)}
	go srv.Serve(s1Listener{Listener: lnSrv, emis: &emisSrv, recus: &recusSrv})
	base := "http://" + lnSrv.Addr().String()

	var ouvertures, declarations []float64
	for i := 0; i < s1IterationsSession; i++ {
		adresse := fmt.Sprintf("role@p%d", i)
		secret := fmt.Sprintf("secret-s1-%d", i)
		t0 := time.Now()
		bus.InscrireProcess(fmt.Sprintf("p%d", i), []string{adresse})
		bus.EmettreJeton(secret, []string{adresse}, time.Now().Add(time.Hour))
		t1 := time.Now()
		ms := s1EchangeLANG(t, base, adresse, secret)
		ouvertures = append(ouvertures, float64(t1.Sub(t0).Microseconds())/1000.0)
		declarations = append(declarations, ms)
	}
	srv.Close()
	t.Logf("S1 LANG sessions etablies (%d) : ouverture (inscription + jeton, bus deja demarre) mediane %.6f ms p95 %.6f ms ; declaration complete (depot 202 + boite 200 + ack 200) mediane %.3f ms p95 %.3f ms ; octets applicatifs filaires (hors en-tetes TCP/IP) : %d emis par le client, %d emis par le serveur, soit %.0f octets applicatifs par declaration dans les deux sens (hors en-tetes TCP/IP)",
		s1IterationsSession,
		s1Median(s1Tri(ouvertures)), s1P95(ouvertures),
		s1Median(s1Tri(declarations)), s1P95(declarations),
		atomic.LoadInt64(&recusSrv)/s1IterationsSession, // lus cote serveur = emis client
		atomic.LoadInt64(&emisSrv)/s1IterationsSession,  // ecrits cote serveur
		float64(atomic.LoadInt64(&recusSrv)+atomic.LoadInt64(&emisSrv))/float64(s1IterationsSession))

	// ---------------- RAIL : chemins reels ----------------
	jeton32 := make([]byte, 32)
	if _, err := rand.Read(jeton32); err != nil {
		t.Fatalf("s1 : jeton : %v", err)
	}
	attendu := coordrail.SecretDerive(jeton32, adresseConnecteurS1)
	lnRail, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("s1 : ecoute rail : %v", err)
	}
	errSrv := make(chan error, 1)
	go func() {
		for {
			conn, err := lnRail.Accept()
			if err != nil {
				errSrv <- err
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				p, err := coordrail.LirePreambuleV2(c)
				if err != nil || p.Cible != adresseConnecteurS1 {
					return
				}
				session := make([]byte, coordrail.TailleSession)
				if _, err := rand.Read(session); err != nil {
					return
				}
				if bytes.Equal(session, make([]byte, coordrail.TailleSession)) {
					session[0] = 1
				}
				switch {
				case contientCapS1(p.Caps, coordrail.CapAdmission):
					// Chemin d'admission reel (Connecter/servirEchange) :
					// secret derive verifie, puis accord donnees unique.
					if !bytes.Equal(p.Jeton, attendu) {
						return // fail-closed, sans reponse
					}
					if s1OctetsPendents(c) {
						return // trame avant l'accord : coupure (R18)
					}
					accord, err := coordrail.EncoderAccordDonnées(session)
					if err != nil {
						return
					}
					if _, err := c.Write(accord); err != nil {
						return
					}
				case contientCapS1(p.Caps, coordrail.CapDécouverte):
					// Fonction decouverte reelle : accord decouverte
					// (la carte qui suit dans lireCarte est hors S1, borne documentee).
					accord, err := coordrail.EncoderAccordDécouverte()
					if err != nil {
						return
					}
					if _, err := c.Write(accord); err != nil {
						return
					}
				}
				io.Copy(io.Discard, c) // cloture client observee par EOF
			}(conn)
		}
	}()

	// Admission : dial + preambule CapAdmission (jeton derive) + accord donnees.
	var admissions, cloturesR []float64
	var emisAdm, recusAdm int64
	for i := 0; i < s1IterationsRAIL; i++ {
		t0 := time.Now()
		conn, err := net.Dial("tcp", lnRail.Addr().String())
		if err != nil {
			t.Fatalf("s1 : dial : %v", err)
		}
		cpt := &s1Conn{Conn: conn, emis: &emisAdm, recus: &recusAdm}
		pre, err := coordrail.EncoderPreambuleV2(coordrail.PreambuleV2{
			V:       coordrail.CNETV2,
			Machine: "banc-s1",
			Jeton:   attendu,
			Cible:   adresseConnecteurS1,
			Caps:    []string{coordrail.CapAdmission},
		})
		if err != nil {
			t.Fatalf("s1 : preambule : %v", err)
		}
		if _, err := cpt.Write(pre); err != nil {
			t.Fatalf("s1 : envoi preambule : %v", err)
		}
		accord, err := coordrail.LireAccordV2(cpt)
		if err != nil {
			t.Fatalf("s1 : accord donnees : %v", err)
		}
		if _, err := coordrail.DécoderAccordDonnées(accord); err != nil {
			t.Fatalf("s1 : decodage accord donnees : %v", err)
		}
		t1 := time.Now()
		cpt.Close() // cloture : FIN, EOF cote serveur
		t2 := time.Now()
		admissions = append(admissions, float64(t1.Sub(t0).Microseconds())/1000.0)
		cloturesR = append(cloturesR, float64(t2.Sub(t1).Microseconds())/1000.0)
	}
	t.Logf("S1 RAIL admission reelle (%d) : dial + preambule coord.lang.admission.v1 (SecretDerive) + accord donnees mediane %.3f ms p95 %.3f ms ; cloture (FIN) mediane %.3f ms ; octets applicatifs filaires (hors en-tetes TCP/IP) : %d preambule emis, %d accords recus, %d octets applicatifs par admission dans les deux sens (hors en-tetes TCP/IP)",
		s1IterationsRAIL,
		s1Median(s1Tri(admissions)), s1P95(admissions),
		s1Median(s1Tri(cloturesR)),
		atomic.LoadInt64(&emisAdm)/s1IterationsRAIL,
		atomic.LoadInt64(&recusAdm)/s1IterationsRAIL,
		(atomic.LoadInt64(&emisAdm)+atomic.LoadInt64(&recusAdm))/s1IterationsRAIL)

	// Decouverte : dial + preambule CapDécouverte + accord decouverte.
	var decouvertes []float64
	for i := 0; i < s1IterationsRAIL; i++ {
		t0 := time.Now()
		conn, err := net.Dial("tcp", lnRail.Addr().String())
		if err != nil {
			t.Fatalf("s1 : dial : %v", err)
		}
		pre, err := coordrail.EncoderPreambuleV2(coordrail.PreambuleV2{
			V:       coordrail.CNETV2,
			Machine: "banc-s1",
			Jeton:   attendu,
			Cible:   adresseConnecteurS1,
			Caps:    []string{coordrail.CapDécouverte},
		})
		if err != nil {
			t.Fatalf("s1 : preambule : %v", err)
		}
		if _, err := conn.Write(pre); err != nil {
			t.Fatalf("s1 : envoi preambule : %v", err)
		}
		accord, err := coordrail.LireAccordV2(conn)
		if err != nil {
			t.Fatalf("s1 : accord decouverte : %v", err)
		}
		if err := coordrail.DécoderAccordDécouverte(accord); err != nil {
			t.Fatalf("s1 : decodage accord decouverte : %v", err)
		}
		conn.Close()
		decouvertes = append(decouvertes, float64(time.Since(t0).Microseconds())/1000.0)
	}
	lnRail.Close()
	select {
	case <-errSrv:
	default:
	}
	t.Logf("S1 RAIL decouverte reelle (%d) : dial + preambule coord.net.discovery.v1 + accord decouverte mediane %.3f ms p95 %.3f ms (carte suivante hors S1, borne documentee)",
		s1IterationsRAIL,
		s1Median(s1Tri(decouvertes)), s1P95(decouvertes))

	// Gardes : l'etablissement reste un acte borne.
	if s1Median(s1Tri(declarations)) > 100 {
		t.Fatalf("s1 : declaration LANG mediane %.3f ms hors borne", s1Median(declarations))
	}
	if s1Median(s1Tri(admissions)) > 50 {
		t.Fatalf("s1 : admission RAIL mediane %.3f ms hors borne", s1Median(admissions))
	}
}

// s1OctetsPendents : copie fidele du sondage R18 de coordrail (non exporte) :
// echeance de lecture de 2 ms ; tout octet deja present avant l'accord est
// une violation (trame emise avant la reponse), la connexion est fermee.
func s1OctetsPendents(conn net.Conn) bool {
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Millisecond))
	b := make([]byte, 1)
	n, err := conn.Read(b)
	_ = conn.SetReadDeadline(time.Time{})
	if ne, ok := err.(net.Error); ok && ne.Timeout() {
		return false
	}
	return n > 0 || err != nil
}

func contientCapS1(caps []string, cap string) bool {
	for _, c := range caps {
		if c == cap {
			return true
		}
	}
	return false
}
