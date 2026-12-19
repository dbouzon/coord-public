package coordrail

// Banc coord-rail x coord-net, campagne resilience (M-COORD-RAIL-NET-BANC-01,
// issue #67, relecture IA partenaire) : retransmission apres perte du recu,
// meme identifiant avec contenu different rejete, VIA preserve sur le
// transport, plafond metier 5710 exact.
//
// Le connecteur du banc est un double de test : il applique le contrat de
// reprise v0.47 (meme identifiant + meme empreinte = recu rejoue sans
// retraitement ; meme identifiant + empreinte differente = refus) en se
// servant des primitives du codec. Le serveur de production reste la
// reference go/internal/coordnet.

import (
	"encoding/hex"
	"encoding/json"
	"hash/crc32"
	"net"
	"os"
	"testing"
	"time"
)

type bancMission struct {
	charge    []byte
	messageID uint64
}

func bancChargerMission(t *testing.T, dialogue, nom string) bancMission {
	t.Helper()
	chemin := os.Getenv("BANC_VECTEURS_RAIL_NET")
	if chemin == "" {
		chemin = "../../../coord-rail/banc/vecteurs_rail_net.json"
	}
	data, err := os.ReadFile(chemin)
	if err != nil {
		t.Fatalf("banc : vecteurs introuvables : %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("banc : JSON invalide : %v", err)
	}
	for _, v := range doc["vecteurs"].([]any) {
		m := v.(map[string]any)
		if m["dialogue"] != dialogue || m["nom"] != nom {
			continue
		}
		charge, err := hex.DecodeString(m["charge_hex"].(string))
		if err != nil {
			t.Fatalf("banc : charge_hex invalide : %v", err)
		}
		mid, _ := m["message_id"].(float64)
		return bancMission{charge: charge, messageID: uint64(mid)}
	}
	t.Fatalf("banc : vecteur %s/%s absent", dialogue, nom)
	return bancMission{}
}

// TestBancRailRetransmission (T3 + T4 + T5) : REQ -> PATCH x2 -> ANS ; le
// recu de l'ANS est perdu ; retransmission au meme identifiant et meme
// empreinte = recu rejoue sans double traitement ; meme identifiant,
// contenu different = refus.
func TestBancRailRetransmission(t *testing.T) {
	mission := bancChargerMission(t, "mission", "ans")
	_, sid, _, opRecu, srcID, dstID, format := bancCharger(t)
	const opRefus = 6
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	traites := make(chan int, 8)
	go func() { // connecteur : contrat de reprise v0.47
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		vus := map[uint64]uint32{}
		for i := 0; ; i++ {
			tr, _, err := LireTrameTCCRail(conn)
			if err != nil {
				return
			}
			emp := crc32.ChecksumIEEE(tr.Payload)
			if precedent, ok := vus[tr.MessageID]; ok {
				r := tr
				r.SourceID, r.DestID = dstID, srcID
				if precedent == emp {
					r.Opcode = opRecu // reprise : recu rejoue, pas de retraitement
				} else {
					r.Opcode = opRefus // meme ID, contenu different
				}
				brut, _ := EncoderTrameTCCRail(r)
				_, _ = conn.Write(brut)
				continue
			}
			vus[tr.MessageID] = emp
			traites <- 1
			if i == 0 {
				continue // recu perdu : aucune reponse
			}
			recu := tr
			recu.Opcode = opRecu
			recu.SourceID, recu.DestID = dstID, srcID
			brut, _ := EncoderTrameTCCRail(recu)
			_, _ = conn.Write(brut)
		}
	}()
	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	envoyer := func(charge []byte, mid uint64) {
		t.Helper()
		brut, err := EncoderTrameTCCRail(TrameTCC{
			Sequence: 4, MessageID: mid, SessionID: sid,
			SourceID: srcID, DestID: dstID, Opcode: OpRailTrame, Format: format,
			Payload: charge,
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := conn.Write(brut); err != nil {
			t.Fatal(err)
		}
	}
	// envoi initial : recu perdu volontairement, aucune reponse
	envoyer(mission.charge, mission.messageID)
	// retransmission identique : recu rejoue, charge byte-exact
	envoyer(mission.charge, mission.messageID)
	tr, _, err := LireTrameTCCRail(conn)
	if err != nil {
		t.Fatal(err)
	}
	if tr.Opcode != opRecu {
		t.Fatalf("banc : reprise : opcode %d != recu", tr.Opcode)
	}
	if string(tr.Payload) != string(mission.charge) {
		t.Error("banc : reprise : charge divergente")
	}
	// meme identifiant, contenu different : refus
	falsifiee := append([]byte{}, mission.charge...)
	falsifiee[0] = 'X'
	envoyer(falsifiee, mission.messageID)
	tr2, _, err := LireTrameTCCRail(conn)
	if err != nil {
		t.Fatal(err)
	}
	if tr2.Opcode != opRefus {
		t.Fatalf("banc : identifiant reutilise : opcode %d != refus", tr2.Opcode)
	}
	// exactement UN traitement reel
	total := 0
	for {
		select {
		case <-traites:
			total++
		default:
			if total != 1 {
				t.Fatalf("banc : %d traitements reels, 1 attendu", total)
			}
			t.Log("banc : retransmission ok : 1 seul traitement, recu rejoue, falsification refusee")
			return
		}
	}
}

// TestBancRailVia (T7) : VIA traverse le rail reseau et revient byte-exact.
func TestBancRailVia(t *testing.T) {
	mission := bancChargerMission(t, "mission", "req_via")
	_, sid, opTrame, opRecu, srcID, dstID, format := bancCharger(t)
	if !contient(mission.charge, "VIA PLAN") {
		t.Fatal("banc : vecteur VIA absent de la charge")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		tr, _, err := LireTrameTCCRail(conn)
		if err != nil {
			return
		}
		tr.Opcode = opRecu
		tr.SourceID, tr.DestID = dstID, srcID
		brut, _ := EncoderTrameTCCRail(tr)
		_, _ = conn.Write(brut)
	}()
	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	brut, err := EncoderTrameTCCRail(TrameTCC{
		Sequence: 1, MessageID: 1, SessionID: sid,
		SourceID: srcID, DestID: dstID, Opcode: opTrame, Format: format,
		Payload: mission.charge,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Write(brut); err != nil {
		t.Fatal(err)
	}
	tr, _, err := LireTrameTCCRail(conn)
	if err != nil {
		t.Fatal(err)
	}
	if string(tr.Payload) != string(mission.charge) || !contient(tr.Payload, "VIA PLAN") {
		t.Error("banc : VIA perdu sur le transport")
	} else {
		t.Log("banc : VIA preserve sur l'aller-retour")
	}
}

func contient(b []byte, sub string) bool {
	for i := 0; i+len(sub) <= len(b); i++ {
		ok := true
		for j := 0; j < len(sub); j++ {
			if b[i+j] != sub[j] {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

// TestBancRailPlafond (T11) : 5710 accepte, 5711 rejete, fail-closed exact.
func TestBancRailPlafond(t *testing.T) {
	_, sid, _, _, srcID, dstID, format := bancCharger(t)
	base := TrameTCC{Sequence: 1, MessageID: 1, SessionID: sid,
		SourceID: srcID, DestID: dstID, Opcode: OpRailTrame, Format: format}
	ok, err := EncoderTrameTCCRail(withPayload(base, make([]byte, RAILChargeMax)))
	if err != nil || len(ok) == 0 {
		t.Fatalf("banc : charge 5710 refusee : %v", err)
	}
	if _, err := EncoderTrameTCCRail(withPayload(base, make([]byte, RAILChargeMax+1))); err == nil {
		t.Fatal("banc : charge 5711 acceptee")
	}
}

func withPayload(t TrameTCC, p []byte) TrameTCC {
	t.Payload = p
	return t
}
