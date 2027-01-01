package coordrail

// Banc de la pile rail x net x lang (M-COORD-BANC-PILE-01, spec v0.3 figee).
// DEUX raccordements reels du connecteur Net v2, chacun par son chemin
// reellement supporte :
//   - Raccordement A (profil LANG 0x01, session negociee) : accord v2 ->
//     paquet Lang CONTRIBUTION admis sur la session negociee, recu
//     d'admission correle id/empreinte (P1, P4, P6, P5b, P5c, P7) ;
//   - Raccordement B (profil RAIL 0x02, TCP direct) : dialogue mission
//     REQ VIA -> PATCH x2 -> ANS, byte-exact (P2, P5a) ;
//   - isolation fail-closed entre profils, mission #170 (P3).
//
// LIMITES DE COUVERTURE (spec v0.3, section 5) : le connecteur est un
// double de test qui applique les contrats reels (admission Lang-TCC,
// reprise v0.47) avec les primitives des codecs reels ; le serveur de
// production coordnet (admission multi-connexions, resolution distribuee,
// recettes R1-R20, stress P1-P9) n'est PAS duplique ici. Le profil RAIL
// n'a pas de negociation v2 dans le code (spec section 6bis, arbitrage
// protocolaire separe pour le pilote) : le raccordement B passe par TCP
// direct, chemin eprouve du banc rail-net (PR #68/#177).
//
// Determinisme : vecteurs produits par banc_rail_pile.py (moteur de
// reference v1.2.2 pour les charges rail), empreintes JCS calculees par
// le code reel coordlang.EmpreinteJCS. Decodage type uint64 : garde
// anti-float64 (lecon PR #177).

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"hash/crc32"
	"io"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"coordengine/internal/coordlang"
)

// Secret de test du banc (fixture de test, aucun secret reel).
const pileSecret = "banc-pile-secret-v1"

type pilePaquetJSON struct {
	Nom         string `json:"nom"`
	ID          string `json:"id"`
	Tour        int64  `json:"tour"`
	Depart      string `json:"depart"`
	Arrivee     string `json:"arrivee"`
	Intention   string `json:"intention"`
	LangVersion string `json:"lang_version"`
	Horodatage  string `json:"horodatage"`
	Payload     string `json:"payload"`
	Attendu     struct {
		Status string `json:"status"`
		Code   string `json:"code"`
	} `json:"attendu"`
}

type pileTrameJSON struct {
	Nom        string `json:"nom"`
	Acteur     string `json:"acteur"`
	Sequence   uint32 `json:"sequence"`
	MessageID  uint64 `json:"message_id"`
	EnteteRail string `json:"entete_rail"`
	ChargeHex  string `json:"charge_hex"`
}

type pileNomJSON struct {
	Nom string `json:"nom"`
}

type pilePayloadJSON struct {
	Nom        string `json:"nom"`
	PayloadHex string `json:"payload_hex"`
}

type pileBorneJSON struct {
	Nom     string `json:"nom"`
	Borne   string `json:"borne"`
	Taille  uint64 `json:"taille"`
	Attendu string `json:"attendu"`
}

type pileDocJSON struct {
	Mission        string            `json:"mission"`
	SessionIDHex   string            `json:"session_id_hex"`
	SourceID       uint32            `json:"source_id"`
	DestID         uint32            `json:"dest_id"`
	OpContribution uint8             `json:"opcode_contribution"`
	OpInfo         uint8             `json:"opcode_info"`
	OpRailTrame    uint8             `json:"opcode_trame_rail"`
	OpRailRecu     uint8             `json:"opcode_recu_rail"`
	Paquets        []pilePaquetJSON  `json:"paquets"`
	TramesMission  []pileTrameJSON   `json:"trames_mission"`
	Isolation      []pileNomJSON     `json:"isolation"`
	LangInvalides  []pilePayloadJSON `json:"lang_invalides"`
	Bornes         []pileBorneJSON   `json:"bornes"`
	AccordsInvalid []pileNomJSON     `json:"accords_invalides"`
}

// pileCharger : charge les vecteurs, decodage type exact + gardes.
func pileCharger(t *testing.T) (pileDocJSON, []byte) {
	t.Helper()
	chemin := os.Getenv("BANC_VECTEURS_RAIL_PILE")
	if chemin == "" {
		chemin = "../../../coord-rail/banc/vecteurs_rail_pile.json"
	}
	data, err := os.ReadFile(chemin)
	if err != nil {
		t.Fatalf("banc pile : vecteurs introuvables (%s) : %v", chemin, err)
	}
	var doc pileDocJSON
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("banc pile : JSON invalide : %v", err)
	}
	if doc.Mission != "M-COORD-BANC-PILE-01" {
		t.Fatalf("banc pile : mission inattendue %s", doc.Mission)
	}
	sid, err := hex.DecodeString(doc.SessionIDHex)
	if err != nil || len(sid) != TailleSession {
		t.Fatalf("banc pile : session_id invalide (%d octets) : %v", len(sid), err)
	}
	// Garde de fidelite 64 bits (lecon PR #177) : message_id distincts > 2^53.
	perimetre53 := uint64(1) << 53
	vus := map[uint64]bool{}
	for _, tr := range doc.TramesMission {
		if tr.MessageID <= perimetre53 {
			t.Fatalf("banc pile : %s message_id %d insuffisant", tr.Nom, tr.MessageID)
		}
		if vus[tr.MessageID] {
			t.Fatalf("banc pile : message_id %d duplique : decodage altere", tr.MessageID)
		}
		vus[tr.MessageID] = true
	}
	// Decompte spec v0.3 : 7 scenarios, 17 vecteurs (P2 = 1 dialogue).
	total := len(doc.Paquets) + 1 + len(doc.Isolation) + len(doc.LangInvalides) +
		len(doc.Bornes) + len(doc.AccordsInvalid)
	if total != 17 || len(doc.TramesMission) != 4 {
		t.Fatalf("banc pile : decompte %d vecteurs / %d trames, 17 / 4 attendus", total, len(doc.TramesMission))
	}
	return doc, sid
}

// pilePaquet : paquet Lang du vecteur, empreinte calculee par le code reel.
func pilePaquet(t *testing.T, v pilePaquetJSON) coordlang.Paquet {
	t.Helper()
	p := coordlang.Paquet{
		ID: v.ID, LangVersion: v.LangVersion, Tour: v.Tour,
		Depart: v.Depart, Arrivee: v.Arrivee, Intention: v.Intention,
		Horodatage: v.Horodatage, Payload: v.Payload,
	}
	emp, err := coordlang.EmpreinteJCS(p)
	if err != nil {
		t.Fatalf("banc pile : empreinte %s : %v", v.Nom, err)
	}
	p.Empreinte = emp
	return p
}

// pileBus : bus Lang reel sur SQLite temporaire, process et jeton de test.
func pileBus(t *testing.T) *coordlang.Bus {
	t.Helper()
	bus, err := coordlang.NouveauBus(coordlang.Config{DB: filepath.Join(t.TempDir(), "reg.sqlite")})
	if err != nil {
		t.Fatal(err)
	}
	bus.InscrireProcess("banc", []string{"llm-1@banc", "coordinatrice@banc"})
	bus.EmettreJeton(pileSecret, []string{"llm-1@banc"}, time.Time{})
	return bus
}

// pileDoubleA : connecteur double du raccordement A : envoye l'accord
// donnees (codec reel), lit les trames LANG, applique l'AdaptateurLang
// reel et renvoye le recu d'admission en trame INFO. perdrePremier = true
// simule la perte du premier recu (P6). Chaque depot effectif (statut
// ACCEPTED) compte pour 1 dans depots.
func pileDoubleA(t *testing.T, ln net.Listener, adapt *AdaptateurLang, sid []byte, perdrePremier bool, depots chan int) {
	t.Helper()
	for { // une session independante par connexion acceptee
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		pileServirConnexionA(t, conn, adapt, sid, perdrePremier, depots)
	}
}

func pileServirConnexionA(t *testing.T, conn net.Conn, adapt *AdaptateurLang, sid []byte, perdrePremier bool, depots chan int) {
	t.Helper()
	defer conn.Close()
	// chemin reel de negociation : HELLO v2 prealable, lu avec le codec
	// reel ; preambule invalide = fermeture sans accord (fail-closed).
	if _, err := LirePreambuleV2(conn); err != nil {
		return
	}
	accord, err := EncoderAccordDonnées(sid)
	if err != nil {
		t.Errorf("banc pile : accord : %v", err)
		return
	}
	if _, err := conn.Write(accord); err != nil {
		return
	}
	for i := 0; ; i++ {
		tr, _, err := LireTrameTCC(conn)
		if err != nil {
			return
		}
		recu, ok := adapt.Traiter(tr.Payload)
		if !ok {
			return // fail-closed : fermeture sans recu (spec 9.2)
		}
		var recue ReçuAdmission
		if err := json.Unmarshal(recu, &recue); err != nil {
			t.Errorf("banc pile : recu illisible : %v", err)
			return
		}
		if recue.Status == StatutAccepté {
			depots <- 1
		}
		if perdrePremier && i == 0 {
			continue // recu perdu : aucune reponse
		}
		rep := tr
		rep.Opcode = OpInfo
		rep.SourceID, rep.DestID = 2, 1
		rep.Payload = recu
		brut, err := EncoderTrameTCC(rep)
		if err != nil {
			t.Errorf("banc pile : encodage recu : %v", err)
			return
		}
		if _, err := conn.Write(brut); err != nil {
			return
		}
	}
}

// pileSessionNegociee : client du raccordement A : lit et valide l'accord
// donnees avec les codecs reels, AVANT toute premiere trame.
// pileHELLO : preambule HELLO v2 du banc (jeton de fixture, 32 octets).
func pileHELLO(t *testing.T, conn net.Conn) {
	t.Helper()
	jeton := []byte("banc-pile-jeton-de-test-00000000") // 32 octets exactement
	if len(jeton) != 32 {
		t.Fatal("banc pile : jeton de fixture != 32 octets")
	}
	p, err := EncoderPreambuleV2(PreambuleV2{
		V: CNETV2, Machine: "banc-pile", Jeton: jeton,
		Cible: "coordinatrice@banc", Caps: []string{CapAdmission},
	})
	if err != nil {
		t.Fatalf("banc pile : HELLO : %v", err)
	}
	if _, err := conn.Write(p); err != nil {
		t.Fatalf("banc pile : HELLO : %v", err)
	}
}

func pileSessionNegociee(t *testing.T, conn net.Conn, sid []byte) {
	t.Helper()
	pileHELLO(t, conn)
	accord, err := LireAccordV2(conn)
	if err != nil {
		t.Fatalf("banc pile : accord illisible : %v", err)
	}
	sess, err := DécoderAccordDonnées(accord)
	if err != nil {
		t.Fatalf("banc pile : accord invalide : %v", err)
	}
	if string(sess) != string(sid) {
		t.Fatalf("banc pile : session negociee divergente")
	}
}

func pileSomme(depots chan int) int {
	n := 0
	for {
		select {
		case v := <-depots:
			if v > 0 {
				n += v
			}
		default:
			return n
		}
	}
}

// TestBancPileP1 : raccordement A nominal. Accord v2 -> paquet Lang
// CONTRIBUTION admis sur la session negociee, recu d'admission correle.
func TestBancPileP1(t *testing.T) {
	doc, sid := pileCharger(t)
	v := doc.Paquets[0]
	if v.Nom != "a_nominal" {
		t.Fatalf("banc pile : vecteur inattendu %s", v.Nom)
	}
	bus := pileBus(t)
	adapt := NouveauAdaptateurLang(bus, pileSecret)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	depots := make(chan int, 4)
	go pileDoubleA(t, ln, adapt, sid, false, depots)
	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	pileSessionNegociee(t, conn, sid)
	p := pilePaquet(t, v)
	brut, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	trame, err := EncoderTrameTCC(TrameTCC{
		Sequence: 1, MessageID: 0xE1B2C3D4E5F60001, SessionID: sid,
		SourceID: doc.SourceID, DestID: doc.DestID, Opcode: OpContribution,
		Format: FormatJSON, Payload: brut,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Write(trame); err != nil {
		t.Fatal(err)
	}
	recu, _, err := LireTrameTCC(conn)
	if err != nil {
		t.Fatalf("banc pile : recu d'admission perdu : %v", err)
	}
	if recu.Opcode != OpInfo {
		t.Fatalf("banc pile : opcode recu %d != INFO", recu.Opcode)
	}
	if recu.MessageID != 0xE1B2C3D4E5F60001 {
		t.Fatalf("banc pile : message_id 64 bits altere : %d", recu.MessageID)
	}
	var recue ReçuAdmission
	if err := json.Unmarshal(recu.Payload, &recue); err != nil {
		t.Fatalf("banc pile : recu illisible : %v", err)
	}
	if recue.Status != v.Attendu.Status || recue.Code != v.Attendu.Code {
		t.Fatalf("banc pile : recu %s/%s, attendu %s/%s",
			recue.Status, recue.Code, v.Attendu.Status, v.Attendu.Code)
	}
	if recue.PacketID != p.ID || recue.PacketFingerprint != p.Empreinte {
		t.Fatalf("banc pile : recu non correle (%s vs %s)", recue.PacketID, p.ID)
	}
	if n := pileSomme(depots); n != 1 {
		t.Fatalf("banc pile : %d depots effectifs, 1 attendu", n)
	}
	t.Logf("banc pile : P1 ok : admission %s correlee id=%s", recue.Status, recue.PacketID)
}

// TestBancPileP6 : retransmission de l'admission. Recu perdu -> rejeu au
// meme id/empreinte : ALREADY_ADMITTED, un seul depot effectif.
func TestBancPileP6(t *testing.T) {
	doc, sid := pileCharger(t)
	v := doc.Paquets[1]
	if v.Nom != "a_retransmission" {
		t.Fatalf("banc pile : vecteur inattendu %s", v.Nom)
	}
	bus := pileBus(t)
	adapt := NouveauAdaptateurLang(bus, pileSecret)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	depots := make(chan int, 4)
	go pileDoubleA(t, ln, adapt, sid, true, depots)
	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	pileSessionNegociee(t, conn, sid)
	p := pilePaquet(t, v)
	brut, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	trame, err := EncoderTrameTCC(TrameTCC{
		Sequence: 1, MessageID: 0xE1B2C3D4E5F60006, SessionID: sid,
		SourceID: doc.SourceID, DestID: doc.DestID, Opcode: OpContribution,
		Format: FormatJSON, Payload: brut,
	})
	if err != nil {
		t.Fatal(err)
	}
	// envoi initial : recu perdu volontairement, aucune reponse attendue.
	if _, err := conn.Write(trame); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	// retransmission identique : recu rejoue, statut ALREADY_ADMITTED.
	if _, err := conn.Write(trame); err != nil {
		t.Fatal(err)
	}
	recu, _, err := LireTrameTCC(conn)
	if err != nil {
		t.Fatalf("banc pile : reprise : %v", err)
	}
	var recue ReçuAdmission
	if err := json.Unmarshal(recu.Payload, &recue); err != nil {
		t.Fatal(err)
	}
	if recue.Status != StatutDéjàAdmis || recue.Code != CodeOK {
		t.Fatalf("banc pile : reprise : %s/%s, attendu %s/%s",
			recue.Status, recue.Code, StatutDéjàAdmis, CodeOK)
	}
	if recue.PacketID != p.ID || recue.PacketFingerprint != p.Empreinte {
		t.Fatal("banc pile : reprise : recu non correle")
	}
	if n := pileSomme(depots); n != 1 {
		t.Fatalf("banc pile : reprise : %d depots effectifs, 1 attendu", n)
	}
	if _, connu, err := bus.EmpreinteEnregistrée(p.ID); err != nil || !connu {
		t.Fatal("banc pile : reprise : id non enregistre au bus")
	}
	t.Log("banc pile : P6 ok : 1 depot, recu rejoue ALREADY_ADMITTED correle")
}

// TestBancPileP2 : raccordement B, dialogue mission en profil RAIL sur TCP
// direct, charges byte-exact, VIA preserve.
func TestBancPileP2(t *testing.T) {
	doc, sid := pileCharger(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	type vect struct {
		charge []byte
		mid    uint64
	}
	var vects []vect
	for _, tr := range doc.TramesMission {
		charge, err := hex.DecodeString(tr.ChargeHex)
		if err != nil {
			t.Fatalf("banc pile : charge_hex invalide (%s) : %v", tr.Nom, err)
		}
		vects = append(vects, vect{charge: charge, mid: tr.MessageID})
	}
	recus := make(chan []byte, len(vects))
	go func() { // connecteur double RAIL : lit la trame, renvoye le recu
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		for range vects {
			tr, _, err := LireTrameTCCRail(conn)
			if err != nil {
				t.Errorf("banc pile : lecture connecteur RAIL : %v", err)
				return
			}
			recus <- tr.Payload
			recu := tr
			recu.Opcode = doc.OpRailRecu
			recu.SourceID, recu.DestID = doc.DestID, doc.SourceID
			brut, err := EncoderTrameTCCRail(recu)
			if err != nil {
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
	via := false
	for i, v := range vects {
		brut, err := EncoderTrameTCCRail(TrameTCC{
			Sequence: uint32(i + 1), MessageID: v.mid, SessionID: sid,
			SourceID: doc.SourceID, DestID: doc.DestID,
			Opcode: doc.OpRailTrame, Format: 1, Payload: v.charge,
		})
		if err != nil {
			t.Fatalf("banc pile : encodage %d : %v", i, err)
		}
		if _, err := conn.Write(brut); err != nil {
			t.Fatal(err)
		}
		tr, _, err := LireTrameTCCRail(conn)
		if err != nil {
			t.Fatalf("banc pile : lecture recu %d : %v", i, err)
		}
		if tr.MessageID != v.mid {
			t.Fatalf("banc pile : %d message_id %d != %d : 64 bits altere", i, tr.MessageID, v.mid)
		}
		if string(tr.Payload) != string(v.charge) {
			t.Errorf("banc pile : %s diverge byte-exact", doc.TramesMission[i].Nom)
		}
		if doc.TramesMission[i].Nom == "req_via" && pileContient(v.charge, "VIA PLAN") {
			via = true
		}
		echo := <-recus
		if string(echo) != string(v.charge) {
			t.Errorf("banc pile : %s charge recue divergente", doc.TramesMission[i].Nom)
		}
	}
	if !via {
		t.Fatal("banc pile : VIA perdu sur le transport RAIL")
	}
	t.Log("banc pile : P2 ok : dialogue mission byte-exact, VIA preserve")
}

func pileContient(b []byte, sub string) bool {
	s := string(b)
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// pileLireDoitRefuser : la lecture d'octets donnes doit echouer.
func pileLireDoitRefuser(lecteur func(net.Conn) (TrameTCC, []byte, error), brut []byte) error {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()
	go func() {
		_, _ = c1.Write(brut)
		_ = c1.Close()
	}()
	_, _, err := lecteur(c2)
	if err == nil {
		return errors.New("lecture acceptee, refus attendu")
	}
	return nil
}

// TestBancPileP3 : isolation fail-closed entre profils (mission #170).
func TestBancPileP3(t *testing.T) {
	doc, sid := pileCharger(t)
	// (a) trame RAIL 0x02 presentee au lecteur LANG.
	railBrut, err := EncoderTrameTCCRail(TrameTCC{
		Sequence: 1, MessageID: 1, SessionID: sid,
		SourceID: doc.SourceID, DestID: doc.DestID,
		Opcode: doc.OpRailTrame, Format: 1, Payload: []byte("x"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := pileLireDoitRefuser(LireTrameTCC, railBrut); err != nil {
		t.Fatalf("banc pile : P3a : %v", err)
	}
	// (b) trame LANG 0x01 presentee au lecteur RAIL.
	langBrut, err := EncoderTrameTCC(TrameTCC{
		Sequence: 1, MessageID: 1, SessionID: sid,
		SourceID: doc.SourceID, DestID: doc.DestID,
		Opcode: OpContribution, Format: FormatJSON, Payload: []byte("{}"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := pileLireDoitRefuser(LireTrameTCCRail, langBrut); err != nil {
		t.Fatalf("banc pile : P3b : %v", err)
	}
	// (c) opcode 0x07 hors espace RAIL : refus a l'encodage...
	_, err = EncoderTrameTCCRail(TrameTCC{
		Sequence: 1, MessageID: 1, SessionID: sid,
		SourceID: doc.SourceID, DestID: doc.DestID,
		Opcode: 0x07, Format: 1, Payload: []byte("x"),
	})
	if err == nil {
		t.Fatal("banc pile : P3c : opcode hors espace accepte a l'encodage")
	}
	// ...et a la lecture (octet 3 modifie, CRC recalcule).
	falsifie := append([]byte{}, railBrut...)
	falsifie[3] = 0x07
	fauxCRC := crc32.ChecksumIEEE(falsifie[:len(falsifie)-4])
	binary.BigEndian.PutUint32(falsifie[len(falsifie)-4:], fauxCRC)
	if err := pileLireDoitRefuser(LireTrameTCCRail, falsifie); err != nil {
		t.Fatalf("banc pile : P3c : %v", err)
	}
	t.Log("banc pile : P3 ok : isolation des profils fail-closed")
}

// TestBancPileP4 : paquets Lang JSON invalides : fail-closed, fermeture sans
// recu (spec 9.2), jamais de decodage au mieux.
func TestBancPileP4(t *testing.T) {
	doc, sid := pileCharger(t)
	bus := pileBus(t)
	adapt := NouveauAdaptateurLang(bus, pileSecret)
	for _, v := range doc.LangInvalides {
		payload, err := hex.DecodeString(v.PayloadHex)
		if err != nil {
			t.Fatalf("banc pile : P4 %s : hex : %v", v.Nom, err)
		}
		recu, ok := adapt.Traiter(payload)
		if ok || recu != nil {
			t.Fatalf("banc pile : P4 %s accepte (fail-closed attendu)", v.Nom)
		}
	}
	// par le fil : trame valide porteuse d'un payload invalide -> fermeture
	// sans recu.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	depots := make(chan int, 4)
	go pileDoubleA(t, ln, adapt, sid, false, depots)
	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	pileSessionNegociee(t, conn, sid)
	_ = conn.Close() // la premiere connexion sert a present uniquement
	// au double : les trois payloads passent chacun par le fil complet.
	for _, v := range doc.LangInvalides {
		c2, err := net.Dial("tcp", ln.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		_ = c2.SetDeadline(time.Now().Add(3 * time.Second))
		pileSessionNegociee(t, c2, sid)
		payload, err := hex.DecodeString(v.PayloadHex)
		if err != nil {
			t.Fatalf("banc pile : P4 %s : hex : %v", v.Nom, err)
		}
		trame, err := EncoderTrameTCC(TrameTCC{
			Sequence: 1, MessageID: 0xE1B2C3D4E5F60004, SessionID: sid,
			SourceID: doc.SourceID, DestID: doc.DestID, Opcode: OpContribution,
			Format: FormatJSON, Payload: payload,
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c2.Write(trame); err != nil {
			t.Fatal(err)
		}
		// fermeture EFFECTIVE exigee et PROUVEE : seul EOF (fermeture propre)
		// ou ECONNRESET (reset) compte ; un delai depasse, un CRC invalide ou
		// toute autre erreur de lecture n est PAS une preuve de rejet
		// (2e precision du relecteur sur la PR #179).
		_ = c2.SetReadDeadline(time.Now().Add(2 * time.Second))
		if _, _, err := LireTrameTCC(c2); err == nil {
			t.Fatalf("banc pile : P4 %s : recu renvoye malgre payload invalide", v.Nom)
		} else if !errors.Is(err, io.EOF) && !errors.Is(err, syscall.ECONNRESET) {
			t.Fatalf("banc pile : P4 %s : fermeture non prouvee (EOF/reset attendu) : %v", v.Nom, err)
		}
		c2.Close()
	}
	if n := pileSomme(depots); n != 0 {
		t.Fatalf("banc pile : P4 : %d depots, 0 attendu", n)
	}
	t.Log("banc pile : P4 ok : payloads invalides rejetes sans recu")
}

// TestBancPileP5 : bornes reelles, limite exacte acceptee / limite+1 refusee.
func TestBancPileP5(t *testing.T) {
	doc, sid := pileCharger(t)
	for _, b := range doc.Bornes {
		switch {
		case b.Nom == "rail_charge_5710" || b.Nom == "rail_charge_5711":
			_, err := EncoderTrameTCCRail(TrameTCC{
				Sequence: 1, MessageID: 1, SessionID: sid,
				SourceID: doc.SourceID, DestID: doc.DestID,
				Opcode: doc.OpRailTrame, Format: 1,
				Payload: make([]byte, int(b.Taille)),
			})
			pileBorneVerdict(t, b, err)
		case b.Nom == "tcc_lang_charge_65486" || b.Nom == "tcc_lang_charge_65487":
			_, err := EncoderTrameTCC(TrameTCC{
				Sequence: 1, MessageID: 1, SessionID: sid,
				SourceID: doc.SourceID, DestID: doc.DestID,
				Opcode: OpContribution, Format: FormatJSON,
				Payload: make([]byte, int(b.Taille)),
			})
			pileBorneVerdict(t, b, err)
		case b.Nom == "accord_corps_1024":
			// borne de LONGUEUR : l'accord est lu (1024 <= MaxPreambule) puis
			// refuse SEMANTIQUEMENT par DécoderAccordDonnées (precision du
			// relecteur : longueurs et validite semantique sont distinctes).
			corps := make([]byte, int(b.Taille))
			brut := append([]byte{Accord}, binary.BigEndian.AppendUint16(nil, uint16(b.Taille))...)
			brut = append(brut, corps...)
			lu, err := pileLireAccord(brut)
			if err != nil {
				t.Fatalf("banc pile : P5c : lecture refusee a %d octets", b.Taille)
			}
			if len(lu) != int(b.Taille) {
				t.Fatalf("banc pile : P5c : corps de %d octets", len(lu))
			}
			if _, err := DécoderAccordDonnées(lu); err == nil {
				t.Fatal("banc pile : P5c : accord non-CBOR accepte semantiquement")
			}
		case b.Nom == "accord_corps_1025":
			// hors MaxPreambule : refus a la LECTURE, borne de longueur.
			corps := make([]byte, int(b.Taille))
			brut := append([]byte{Accord}, binary.BigEndian.AppendUint16(nil, uint16(b.Taille))...)
			brut = append(brut, corps...)
			if _, err := pileLireAccord(brut); err == nil {
				t.Fatal("banc pile : P5c : corps de 1025 octets lu, refus attendu")
			}
		default:
			t.Fatalf("banc pile : borne inconnue %s", b.Nom)
		}
	}
	t.Log("banc pile : P5 ok : bornes 5710 / 65486 / 1024 exactes, +1 refusees")
}

func pileBorneVerdict(t *testing.T, b pileBorneJSON, err error) {
	t.Helper()
	if b.Attendu == "accepte" && err != nil {
		t.Fatalf("banc pile : %s refusee a la limite exacte : %v", b.Nom, err)
	}
	if b.Attendu == "refuse" && err == nil {
		t.Fatalf("banc pile : %s acceptee au-dela de la limite", b.Nom)
	}
}

func pileLireAccord(brut []byte) ([]byte, error) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()
	go func() {
		_, _ = c1.Write(brut)
		_ = c1.Close()
	}()
	_ = c2.SetReadDeadline(time.Now().Add(2 * time.Second))
	return LireAccordV2(c2)
}

// TestBancPileP7 : accords malformes rejetes au DECODAGE (au-dela du refus
// de l'encodeur) : session de mauvaise taille, session tous nuls.
func TestBancPileP7(t *testing.T) {
	_, sid := pileCharger(t)
	cas := []struct {
		nom     string
		session []byte
	}{
		{"session_taille_15", sid[:15]},
		{"session_tous_nuls", make([]byte, TailleSession)},
	}
	for _, c := range cas {
		// l'encodeur reel refuse ces sessions : verifie, puis contourne par
		// un encodage CBOR direct des memes champs (v, wire, profile, cap).
		if _, err := EncoderAccordDonnées(c.session); err == nil {
			t.Fatalf("banc pile : P7 %s : l'encodeur a accepte, refus attendu", c.nom)
		}
		corps, err := encModeV2.Marshal(AccordDonnées{
			V: CNETV2, Wire: WireTCC, Profile: ProfilLang, Cap: CapAdmission,
			SessionID: c.session,
		})
		if err != nil {
			t.Fatalf("banc pile : P7 %s : encodage : %v", c.nom, err)
		}
		brut := append([]byte{Accord}, binary.BigEndian.AppendUint16(nil, uint16(len(corps)))...)
		brut = append(brut, corps...)
		c1, c2 := net.Pipe()
		defer c1.Close()
		defer c2.Close()
		go func() {
			_, _ = c1.Write(brut)
			_ = c1.Close()
		}()
		_ = c2.SetReadDeadline(time.Now().Add(2 * time.Second))
		corpsLu, err := LireAccordV2(c2)
		if err != nil {
			t.Fatalf("banc pile : P7 %s : lecture : %v", c.nom, err)
		}
		if _, err := DécoderAccordDonnées(corpsLu); err == nil {
			t.Fatalf("banc pile : P7 %s : accord invalide accepte au decodage", c.nom)
		}
	}
	t.Log("banc pile : P7 ok : accords malformes rejetes au decodage")
}
