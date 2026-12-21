package protocole

// SPIKE M-COORD-SPIKE-PROTOCOLE-01, fixture S4 (issue #190, spec v0.1 §3).
// Rafale RAIL TCC : trames TCC de profil RAIL (0x02) via les codecs reels
// cnetv2_rail (EncoderTrameTCCRail / LireTrameTCCRail), sur sessions etablies
// par la negotiation d'admission reelle (preambule coord.lang.admission.v1,
// SecretDerive, sondage octetsPendents, accord donnees).
//
// LIMITE DE TRAME RENCONTREE (spec : documentee, pas contournee) : le profil
// RAIL plafonne la charge utile a 5 710 octets (RAILChargeMax, spec II.2).
// Le palier 32 Kio de la grille S2/S3 est IMPOSSIBLE en RAIL : le palier haut
// de S4 est 5 710 (limite exacte) et le rejet de 32 Kio est demontre.
//
// Rejets eprouves en sus de la rafale : charge > 5 710 (encodage), opcode
// hors espace RAIL (encodage), CRC-32 falsifie (lecture, fail-closed),
// trame profil LANG presentee au lecteur RAIL (rejet de profil).
//
// Octets : applicatifs filaires exacts dans les deux sens par net.Conn
// compteur (hors en-tetes TCP/IP). Performance sans -race ; le -race reste
// le controle d'exactitude.

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"coordengine/internal/coordrail"
)

const s4EchangesParRep = 20

// s4Session : etablissement reel (admission) d'une session RAIL sur un
// serveur echo deja en ecoute. Retourne la connexion comptee et la session.
func s4Session(t *testing.T, addr, cible string, attendu []byte, emis, recus *int64) (*s1Conn, []byte) {
	t.Helper()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("S4 : dial : %v", err)
	}
	cpt := &s1Conn{Conn: conn, emis: emis, recus: recus}
	pre, err := coordrail.EncoderPreambuleV2(coordrail.PreambuleV2{
		V:       coordrail.CNETV2,
		Machine: "banc-s4",
		Jeton:   attendu,
		Cible:   cible,
		Caps:    []string{coordrail.CapAdmission},
	})
	if err != nil {
		t.Fatalf("S4 : preambule : %v", err)
	}
	if _, err := cpt.Write(pre); err != nil {
		t.Fatalf("S4 : envoi preambule : %v", err)
	}
	accord, err := coordrail.LireAccordV2(cpt)
	if err != nil {
		t.Fatalf("S4 : accord donnees : %v", err)
	}
	session, err := coordrail.DécoderAccordDonnées(accord)
	if err != nil {
		t.Fatalf("S4 : decodage accord : %v", err)
	}
	return cpt, session
}

// s4Echange : un echange complet (encodage + envoi + lecture + validation).
func s4Echange(t *testing.T, errs *[]string, mu *sync.Mutex, cpt *s1Conn, session []byte, charge []byte, seq, msgID *uint32) (float64, int64) {
	fail := func(format string, args ...any) {
		mu.Lock()
		*errs = append(*errs, fmt.Sprintf("seq=%d : %s", *seq, fmt.Sprintf(format, args...)))
		mu.Unlock()
	}
	t0 := time.Now()
	trame := coordrail.TrameTCC{
		Sequence:  *seq,
		MessageID: uint64(*msgID),
		SessionID: session,
		SourceID:  coordrail.SourceInitiateur,
		DestID:    coordrail.DestinationPair,
		Opcode:    coordrail.OpRailTrame,
		Format:    coordrail.FormatJSON,
		Payload:   charge,
	}
	raw, err := coordrail.EncoderTrameTCCRail(trame)
	if err != nil {
		fail("encodage : %v", err)
		return 0, 0
	}
	if _, err := cpt.Write(raw); err != nil {
		fail("envoi : %v", err)
		return 0, 0
	}
	*seq++
	*msgID++
	rep, _, err := coordrail.LireTrameTCCRail(cpt)
	if err != nil {
		fail("lecture recu : %v", err)
		return 0, 0
	}
	if rep.SessionID == nil || !bytes.Equal(rep.SessionID, session) || rep.Sequence != trame.Sequence ||
		rep.MessageID != trame.MessageID || rep.SourceID != coordrail.SourceConnecteur ||
		!bytes.Equal(rep.Payload, charge) {
		fail("recu non conforme (fidelite octet a octet)")
		return 0, 0
	}
	return float64(time.Since(t0).Microseconds()) / 1000.0, int64(2 * len(charge))
}

// s4Cellule : une repetition. Sessions etablies AVANT la rafale.
func s4Cellule(t *testing.T, addr, cible string, attendu []byte, conc, taille int, rep string, emis, recus *int64) s6Mesure {
	t.Helper()
	type s4Sess struct {
		cpt     *s1Conn
		session []byte
	}
	sessions := make([]s4Sess, conc)
	for w := 0; w < conc; w++ {
		cpt, session := s4Session(t, addr, cible, attendu, emis, recus)
		sessions[w] = s4Sess{cpt: cpt, session: session}
	}

	var mu sync.Mutex
	var errs []string
	latences := make([]float64, 0, conc*s4EchangesParRep)
	var utile int64
	cpu0 := s2CPU()
	oct0 := atomic.LoadInt64(emis) + atomic.LoadInt64(recus)
	t0 := time.Now()

	var wg sync.WaitGroup
	for w := 0; w < conc; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			var seq, msgID uint32 = 1, 1
			for i := 0; i < s4EchangesParRep; i++ {
				charge := []byte(s2Charge(w*s4EchangesParRep+i, taille))
				ms, oct := s4Echange(t, &errs, &mu, sessions[w].cpt, sessions[w].session, charge, &seq, &msgID)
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
	for _, s := range sessions {
		s.cpt.Close()
	}

	if len(errs) > 0 {
		for _, e := range errs {
			t.Errorf("S4 %s", e)
		}
		t.Fatalf("S4 : conc=%d taille=%d rep=%s : %d echecs", conc, taille, rep, len(errs))
	}
	s1Tri(latences)
	t.Logf("S4 cellule conc=%d taille=%d rep=%s BRUT : echanges=%d mediane=%.3f ms p95=%.3f ms min=%.3f ms max=%.3f ms ; debit utile=%.0f octets/s ; octets applicatifs=%d dans les deux sens (hors en-tetes TCP/IP) ; duree=%.3f s ; cpu=%.0f ms ; pertes=0 doublons=0",
		conc, taille, rep, len(latences), s1Median(latences), s1P95(latences), latences[0], latences[len(latences)-1],
		float64(utile)/duree, oct1-oct0, duree, cpu1-cpu0)
	return s6Mesure{conc: conc, taille: taille, rep: rep, med: s1Median(latences), p95: s1P95(latences), debit: float64(utile) / duree, octets: oct1 - oct0, cpu: cpu1 - cpu0, duree: duree}
}

// TestS4RafaleRAILTCC : rafale profil RAIL, limite 5 710 documentee,
// rejets CRC/profil/opcode/charge, grille adaptee.
func TestS4RafaleRAILTCC(t *testing.T) {
	jeton := make([]byte, 32)
	if _, err := rand.Read(jeton); err != nil {
		t.Fatalf("S4 : jeton : %v", err)
	}
	const cible = "connecteur-s4"
	attendu := coordrail.SecretDerive(jeton, cible)

	var emisTot, recusTot int64
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("S4 : ecoute : %v", err)
	}
	errSrv := make(chan error, 1)
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				errSrv <- err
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
				// Boucle d'echo RAIL : toute trame invalide ferme (fail-closed).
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
	addr := ln.Addr().String()

	// Echauffement : une cellule complete.
	s4Cellule(t, addr, cible, attendu, 4, 512, "ECHAUF", &emisTot, &recusTot)

	concurrences := []int{1, 4, 16, 50}
	tailles := []int{64, 512, 4096, coordrail.RAILChargeMax} // limite haute = 5 710
	for _, c := range concurrences {
		for _, s := range tailles {
			for rep := 1; rep <= 3; rep++ {
				s4Cellule(t, addr, cible, attendu, c, s, fmt.Sprintf("R%d", rep), &emisTot, &recusTot)
			}
			runtime.GC()
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			t.Logf("S4 fin de cellule conc=%d : heap=%.1f MiB goroutines=%d", c, float64(m.HeapAlloc)/1048576, runtime.NumGoroutine())
		}
	}

	// ---- Rejets bornes (spec : limites de trame et rejets CRC/profil) ----
	// 1. Charge 5 711 : rejet a l'encodage (fail-closed).
	trop := []byte(s2Charge(0, coordrail.RAILChargeMax+1))
	if _, err := coordrail.EncoderTrameTCCRail(coordrail.TrameTCC{SessionID: make([]byte, 16), Opcode: coordrail.OpRailTrame, Payload: trop}); err == nil {
		t.Errorf("S4 : charge 5711 admise a l'encodage, rejet attendu")
	} else {
		t.Logf("S4 rejet 1 : charge 5711 > RAILChargeMax refusee a l'encodage : %v", err)
	}
	// 2. Charge 32 768 : le palier haut des grilles S2/S3 est impossible en RAIL.
	k32 := []byte(s2Charge(0, 32768))
	if _, err := coordrail.EncoderTrameTCCRail(coordrail.TrameTCC{SessionID: make([]byte, 16), Opcode: coordrail.OpRailTrame, Payload: k32}); err == nil {
		t.Errorf("S4 : charge 32768 admise a l'encodage en RAIL, rejet attendu")
	} else {
		t.Logf("S4 rejet 2 : charge 32768 impossible en profil RAIL (limite 5710, documentee) : %v", err)
	}
	// 3. Opcode hors espace RAIL : rejet a l'encodage.
	if _, err := coordrail.EncoderTrameTCCRail(coordrail.TrameTCC{SessionID: make([]byte, 16), Opcode: 0x07, Payload: []byte("x")}); err == nil {
		t.Errorf("S4 : opcode 0x07 admis a l'encodage, rejet attendu")
	} else {
		t.Logf("S4 rejet 3 : opcode 0x07 hors espace RAIL refuse a l'encodage : %v", err)
	}
	// 4. CRC-32 falsifie : preuve en trois temps — (a) une trame valide sur
	// la meme session obtient son echo (session saine), (b) la trame
	// falsifiee n'obtient aucun echo, (c) la lecture echoue par EOF :
	// fermeture immediate par le serveur, un delai expire echoue la preuve.
	cptCRC, sessionCRC := s4Session(t, addr, cible, attendu, &emisTot, &recusTot)
	trameTemoins := coordrail.TrameTCC{Sequence: 1, MessageID: 1, SessionID: sessionCRC, SourceID: coordrail.SourceInitiateur, DestID: coordrail.DestinationPair, Opcode: coordrail.OpRailTrame, Format: coordrail.FormatJSON, Payload: []byte(s2Charge(0, 64))}
	rawTemoins, err := coordrail.EncoderTrameTCCRail(trameTemoins)
	if err != nil {
		t.Fatalf("S4 : encodage temoin : %v", err)
	}
	if _, err := cptCRC.Write(rawTemoins); err != nil {
		t.Fatalf("S4 : envoi temoin : %v", err)
	}
	if _, _, err := coordrail.LireTrameTCCRail(cptCRC); err != nil {
		t.Fatalf("S4 : temoin sain refuse (%v) : la preuve du rejet est inoperante", err)
	}
	trameFausse := trameTemoins
	trameFausse.Sequence = 2
	trameFausse.MessageID = 2
	raw, err := coordrail.EncoderTrameTCCRail(trameFausse)
	if err != nil {
		t.Fatalf("S4 : encodage trame falsifiee : %v", err)
	}
	raw[len(raw)-1] ^= 0xFF // falsification du dernier octet du CRC
	if _, err := cptCRC.Write(raw); err != nil {
		t.Fatalf("S4 : envoi trame falsifiee : %v", err)
	}
	_ = cptCRC.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, _, err := coordrail.LireTrameTCCRail(cptCRC); err == nil {
		t.Fatalf("S4 : echo recu pour une trame au CRC falsifie")
	} else if ne, ok := err.(net.Error); ok && ne.Timeout() {
		t.Fatalf("S4 : delai expire, pas un rejet : la connexion n'a pas ete fermee (%v)", err)
	} else if !errors.Is(err, io.EOF) {
		t.Fatalf("S4 : erreur de lecture inattendue, EOF attendu (%v)", err)
	} else {
		t.Logf("S4 rejet 4 : CRC-32 falsifie PROUVE — temoin sain echoe, trame falsifiee sans echo, fermeture immediate par le serveur (EOF, aucun delai expire)")
	}
	cptCRC.Close()
	// 5. Trame profil LANG presentee au lecteur RAIL : meme preuve en trois
	// temps (temoin RAIL sain echoe, trame LANG sans echo, fermeture EOF).
	cptLang, sessionLang := s4Session(t, addr, cible, attendu, &emisTot, &recusTot)
	temoinsRAIL := coordrail.TrameTCC{Sequence: 1, MessageID: 1, SessionID: sessionLang, SourceID: coordrail.SourceInitiateur, DestID: coordrail.DestinationPair, Opcode: coordrail.OpRailTrame, Format: coordrail.FormatJSON, Payload: []byte(s2Charge(1, 64))}
	rawTemoinsRAIL, err := coordrail.EncoderTrameTCCRail(temoinsRAIL)
	if err != nil {
		t.Fatalf("S4 : encodage temoin RAIL : %v", err)
	}
	if _, err := cptLang.Write(rawTemoinsRAIL); err != nil {
		t.Fatalf("S4 : envoi temoin RAIL : %v", err)
	}
	if _, _, err := coordrail.LireTrameTCCRail(cptLang); err != nil {
		t.Fatalf("S4 : temoin RAIL sain refuse (%v) : la preuve du rejet est inoperante", err)
	}
	trameLang := coordrail.TrameTCC{Sequence: 2, MessageID: 2, SessionID: sessionLang, SourceID: coordrail.SourceInitiateur, DestID: coordrail.DestinationPair, Opcode: coordrail.OpInfo, Format: coordrail.FormatJSON, Payload: []byte(s2Charge(1, 64))}
	rawL, err := coordrail.EncoderTrameTCC(trameLang)
	if err != nil {
		t.Fatalf("S4 : encodage trame LANG : %v", err)
	}
	if _, err := cptLang.Write(rawL); err != nil {
		t.Fatalf("S4 : envoi trame LANG : %v", err)
	}
	_ = cptLang.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, _, err := coordrail.LireTrameTCCRail(cptLang); err == nil {
		t.Fatalf("S4 : echo recu pour une trame profil LANG sur le lecteur RAIL")
	} else if ne, ok := err.(net.Error); ok && ne.Timeout() {
		t.Fatalf("S4 : delai expire, pas un rejet : la connexion n'a pas ete fermee (%v)", err)
	} else if !errors.Is(err, io.EOF) {
		t.Fatalf("S4 : erreur de lecture inattendue, EOF attendu (%v)", err)
	} else {
		t.Logf("S4 rejet 5 : profil LANG (0x01) refuse par le lecteur RAIL, PROUVE — temoin RAIL echoe, trame LANG sans echo, fermeture immediate (EOF)")
	}
	cptLang.Close()

	ln.Close()
	select {
	case <-errSrv:
	default:
	}
	t.Logf("S4 total : %d octets applicatifs emis par le client, %d recus, hors en-tetes TCP/IP",
		atomic.LoadInt64(&emisTot), atomic.LoadInt64(&recusTot))
}
