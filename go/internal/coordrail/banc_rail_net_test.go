package coordrail

// Banc d'integration coord-rail x coord-net (M-COORD-RAIL-NET-BANC-01, issue #67).
// Charge utile : trames rail canoniques produites par le moteur Python de
// reference (coord-rail/banc/banc_rail_net.py), transportees sur TCP
// loopback via l'enveloppe TCC profil RAIL (0x02). Le banc demontre le
// raccordement operationnel absent du codec seul : chaque trame emise par
// le moteur Python doit traverser le rail reseau et revenir byte-exact,
// avec un recu correle a la charge.

import (
	"encoding/hex"
	"encoding/json"
	"net"
	"os"
	"testing"
	"time"
)

type bancVecteur struct {
	nom       string
	acteur    string
	sequence  uint32
	messageID uint64
	entete    string
	charge    []byte
}

func bancCharger(t *testing.T) ([]bancVecteur, []byte, byte, byte, uint32, uint32, byte) {
	t.Helper()
	chemin := os.Getenv("BANC_VECTEURS_RAIL_NET")
	if chemin == "" {
		chemin = "../../../coord-rail/banc/vecteurs_rail_net.json"
	}
	data, err := os.ReadFile(chemin)
	if err != nil {
		t.Fatalf("banc : vecteurs introuvables (%s) : %v", chemin, err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("banc : JSON invalide : %v", err)
	}
	sid, _ := hex.DecodeString(doc["session_id_hex"].(string))
	srcID, _ := doc["source_id"].(float64)
	dstID, _ := doc["dest_id"].(float64)
	format, _ := doc["format"].(float64)
	opTrame, _ := doc["opcode_trame"].(float64)
	opRecu, _ := doc["opcode_recu"].(float64)
	if len(sid) != TailleSession {
		t.Fatalf("banc : session_id de %d octets", len(sid))
	}
	var out []bancVecteur
	for _, v := range doc["vecteurs"].([]any) {
		m := v.(map[string]any)
		seq, _ := m["sequence"].(float64)
		mid, _ := m["message_id"].(float64)
		charge, err := hex.DecodeString(m["charge_hex"].(string))
		if err != nil {
			t.Fatalf("banc : charge_hex invalide : %v", err)
		}
		out = append(out, bancVecteur{
			nom: m["nom"].(string), acteur: m["acteur"].(string),
			sequence: uint32(seq), messageID: uint64(mid),
			entete: m["entete_rail"].(string), charge: charge,
		})
	}
	if len(out) == 0 {
		t.Fatal("banc : aucun vecteur")
	}
	return out, sid, byte(opTrame), byte(opRecu), uint32(srcID), uint32(dstID), byte(format)
}

// TestBancRailNet : dialogue complet rail sur le rail reseau, TCP reel.
func TestBancRailNet(t *testing.T) {
	vecteurs, sid, opTrame, opRecu, srcID, dstID, format := bancCharger(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	recus := make(chan []byte, len(vecteurs))
	go func() { // connecteur : lit la trame, renvoie le recu
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		for range vecteurs {
			tr, _, err := LireTrameTCCRail(conn)
			if err != nil {
				t.Errorf("banc : lecture connecteur : %v", err)
				return
			}
			recus <- tr.Payload
			recu := tr
			recu.Opcode = opRecu
			recu.SourceID, recu.DestID = dstID, srcID
			brut, err := EncoderTrameTCCRail(recu)
			if err != nil {
				t.Errorf("banc : encodage recu : %v", err)
				return
			}
			if _, err := conn.Write(brut); err != nil {
				return
			}
		}
	}()
	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	for _, v := range vecteurs {
		brut, err := EncoderTrameTCCRail(TrameTCC{
			Sequence: v.sequence, MessageID: v.messageID, SessionID: sid,
			SourceID: srcID, DestID: dstID, Opcode: opTrame, Format: format,
			Payload: v.charge,
		})
		if err != nil {
			t.Fatalf("banc : encodage vecteur %s : %v", v.nom, err)
		}
		if _, err := conn.Write(brut); err != nil {
			t.Fatalf("banc : envoi vecteur %s : %v", v.nom, err)
		}
		tr, _, err := LireTrameTCCRail(conn)
		if err != nil {
			t.Fatalf("banc : lecture recu %s : %v", v.nom, err)
		}
		if tr.Opcode != opRecu {
			t.Errorf("banc : recu %s opcode %d != %d", v.nom, tr.Opcode, opRecu)
		}
		if string(tr.Payload) != string(v.charge) {
			t.Errorf("banc : %s diverge byte-exact\n eu   %x\n want %x", v.nom, tr.Payload, v.charge)
		}
		echo := <-recus
		if string(echo) != string(v.charge) {
			t.Errorf("banc : %s charge recue divergente", v.nom)
		}
		t.Logf("banc : %s ok (%d octets, entete rail %s)", v.nom, len(v.charge), v.entete)
	}
}

// TestBancRailNetFailClosed : plafond metier 5710 respecte au transport.
func TestBancRailNetFailClosed(t *testing.T) {
	_, sid, _, _, srcID, dstID, format := bancCharger(t)
	charge := make([]byte, RAILChargeMax+1)
	_, err := EncoderTrameTCCRail(TrameTCC{
		Sequence: 99, MessageID: 99, SessionID: sid,
		SourceID: srcID, DestID: dstID, Opcode: OpRailTrame, Format: format,
		Payload: charge,
	})
	if err == nil {
		t.Fatal("banc : charge 5711 acceptee, fail-closed attendu")
	}
}
