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

// Decodage type (relecture IA partenaire, point 1 du verdict sur la PR #177) :
// les message_id sont des uint64 superieurs a 2^53. Un decodage generique via
// float64 les altererait (precision limitee a 2^53) : les identifiants
// distincts s'effondreraient vers la meme valeur. Les champs ci-dessous
// decodent en entiers exacts, et bancChargerDoc verifie la distinctness.

type bancVecteurJSON struct {
	Dialogue   string `json:"dialogue"`
	Nom        string `json:"nom"`
	Acteur     string `json:"acteur"`
	Sequence   uint32 `json:"sequence"`
	MessageID  uint64 `json:"message_id"`
	EnteteRail string `json:"entete_rail"`
	ChargeHex  string `json:"charge_hex"`
}

type bancDocJSON struct {
	SessionIDHex string            `json:"session_id_hex"`
	SourceID     uint32            `json:"source_id"`
	DestID       uint32            `json:"dest_id"`
	Format       uint8             `json:"format"`
	OpcodeTrame  uint8             `json:"opcode_trame"`
	OpcodeRecu   uint8             `json:"opcode_recu"`
	OpcodeRefus  uint8             `json:"opcode_refus"`
	Vecteurs     []bancVecteurJSON `json:"vecteurs"`
}

func bancChargerDoc(t *testing.T) (bancDocJSON, []byte) {
	t.Helper()
	chemin := os.Getenv("BANC_VECTEURS_RAIL_NET")
	if chemin == "" {
		chemin = "../../../coord-rail/banc/vecteurs_rail_net.json"
	}
	data, err := os.ReadFile(chemin)
	if err != nil {
		t.Fatalf("banc : vecteurs introuvables (%s) : %v", chemin, err)
	}
	var doc bancDocJSON
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("banc : JSON invalide : %v", err)
	}
	sid, err := hex.DecodeString(doc.SessionIDHex)
	if err != nil || len(sid) != TailleSession {
		t.Fatalf("banc : session_id invalide (%d octets) : %v", len(sid), err)
	}
	if len(doc.Vecteurs) == 0 {
		t.Fatal("banc : aucun vecteur")
	}
	// Garde de fidelite 64 bits : identifiants distincts et superieurs a 2^53.
	// Un decodage via float64 les effondrerait et ferait echouer ici.
	perimetre53 := uint64(1) << 53
	vus := make(map[uint64]bool, len(doc.Vecteurs))
	for _, v := range doc.Vecteurs {
		if v.MessageID <= perimetre53 {
			t.Fatalf("banc : vecteur %s : message_id %d insuffisant pour la garde 64 bits", v.Nom, v.MessageID)
		}
		if vus[v.MessageID] {
			t.Fatalf("banc : message_id %d duplique : decodage 64 bits altere", v.MessageID)
		}
		vus[v.MessageID] = true
	}
	return doc, sid
}

func bancCharger(t *testing.T) ([]bancVecteur, []byte, byte, byte, uint32, uint32, byte) {
	t.Helper()
	doc, sid := bancChargerDoc(t)
	var out []bancVecteur
	for _, v := range doc.Vecteurs {
		charge, err := hex.DecodeString(v.ChargeHex)
		if err != nil {
			t.Fatalf("banc : charge_hex invalide (%s) : %v", v.Nom, err)
		}
		out = append(out, bancVecteur{
			nom: v.Nom, acteur: v.Acteur,
			sequence: v.Sequence, messageID: v.MessageID,
			entete: v.EnteteRail, charge: charge,
		})
	}
	return out, sid, doc.OpcodeTrame, doc.OpcodeRecu, doc.SourceID, doc.DestID, doc.Format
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
		if tr.MessageID != v.messageID {
			t.Errorf("banc : %s message_id %d != %d : identifiant 64 bits altere sur le transport", v.nom, tr.MessageID, v.messageID)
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
