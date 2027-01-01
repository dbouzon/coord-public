// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Recettes de conformité COORD Net v0.46 / TCC v0.2 (patch
// SPEC-PATCH-COORD-NET-TCC-01) : les recettes historiques R1, R4, R11, R13,
// R16, R18 sont réécrites en v2, et la matrice N01-N05 du §8 couvre
// découverte, échange v2, incompatibilités, fragmentation/bornes, coupure
// avant reçu et reconnexion (vecteur NET-LANG-V01, §9.3).
// Tout PASS est consigné par exécution : go test ./internal/coordrail/ -v -count=1.
package coordrail

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"coordengine/internal/coordlan"
	"coordengine/internal/coordlang"
)

// banc : une coordinatrice loopback + des machines déclarées (fichier 0600).
func banc(t *testing.T, machines ...string) (*Coordinatrice, map[string][]byte, string) {
	t.Helper()
	dir := t.TempDir()
	jetons := Jetons{}
	fic := map[string]string{}
	for _, m := range machines {
		j := NouveauJeton()
		jetons[m] = decodeB64(t, j)
		fic[m] = j
	}
	raw, _ := json.Marshal(fic)
	chemin := filepath.Join(dir, "jetons.json")
	if err := os.WriteFile(chemin, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	chargées, err := ChargerJetons(chemin)
	if err != nil {
		t.Fatal(err)
	}
	return NouvelleCoordinatrice("atelier-a", chargées), jetons, dir
}

func decodeB64(t *testing.T, s string) []byte {
	t.Helper()
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// démarrerCoordinatrice : sert la carte en arrière-plan sur 49152.
func démarrerCoordinatrice(t *testing.T, c *Coordinatrice) {
	t.Helper()
	go func() { _ = c.Servir(nil) }()
	t.Cleanup(func() {
		c.Arrêter() // chaque test rend le port 49152 au suivant
	})
	for début := time.Now(); ; {
		conn, err := net.Dial("tcp", "127.0.0.1:49152")
		if err == nil {
			conn.Close()
			return
		}
		if time.Since(début) > 3*time.Second {
			t.Fatal("coordinatrice muette sur 49152")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// enregistrer : un connecteur avec un hook écho INFO (renvoie la charge du reçu).
func enregistrer(t *testing.T, c *Coordinatrice, nom, typ string) *Enregistrement {
	t.Helper()
	e, err := c.Enregistrer(nom, nom+"@atelier-a", typ, "")
	if err != nil {
		t.Fatal(err)
	}
	e.HandlerInfo = func(payload []byte) ([]byte, bool) { return payload, true }
	go func() { _ = ServirConnecteur(e) }()
	return e
}

// enregistrerAvecBus : un connecteur branché sur un vrai Bus Lang (adaptateur TCC).
func enregistrerAvecBus(t *testing.T, c *Coordinatrice, nom, typ string, bus *coordlang.Bus, secret string) *Enregistrement {
	t.Helper()
	e, err := c.Enregistrer(nom, nom+"@atelier-a", typ, "")
	if err != nil {
		t.Fatal(err)
	}
	e.Adaptateur = NouveauAdaptateurLang(bus, secret)
	go func() { _ = ServirConnecteur(e) }()
	return e
}

// busTest : un Bus loopback avec un destinataire routable et un jeton émetteur.
func busTest(t *testing.T, secret string) *coordlang.Bus {
	t.Helper()
	b, err := coordlang.NouveauBus(coordlang.Config{DB: filepath.Join(t.TempDir(), "reg.sqlite")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.Fermer() })
	b.InscrireProcess("coord", []string{"pilote@coord", "dest@coord"})
	b.EmettreJeton(secret, []string{"emetteur@test"}, time.Time{})
	return b
}

// paquetInfo : un paquet Lang INFO valide, empreinte canonique calculée.
func paquetInfo(t *testing.T, id, payload string) coordlang.Paquet {
	t.Helper()
	p := coordlang.Paquet{
		ID: id, LangVersion: coordlang.LangVersion, Tour: 0,
		Depart: "emetteur@test", Arrivee: "dest@coord",
		Intention:  coordlang.IntentionInfo,
		Horodatage: time.Now().UTC().Format(time.RFC3339),
		Payload:    payload,
	}
	emp, err := coordlang.EmpreinteJCS(p)
	if err != nil {
		t.Fatal(err)
	}
	p.Empreinte = emp
	return p
}

func client(t *testing.T, jeton []byte, e *Enregistrement) *Connexion {
	t.Helper()
	cc, err := Connecter("127.0.0.1", "atelier-b", jeton, ConnecteurCarte{
		Nom: e.Nom, Adresse: e.Adresse, Type: e.Type, Octet: e.Octet, Port: e.Port})
	if err != nil {
		t.Fatalf("connecter : %v", err)
	}
	t.Cleanup(cc.Fermer)
	return cc
}

func attendreCoupure(t *testing.T, tag string, conn net.Conn) {
	t.Helper()
	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	b := make([]byte, 16)
	if n, err := conn.Read(b); n > 0 || err == nil {
		t.Fatalf("%s : connexion non coupée", tag)
	}
}

// connecterBrut : négociation v2 manuelle, rend la connexion et la session.
func connecterBrut(t *testing.T, jeton []byte, e *Enregistrement) (net.Conn, []byte) {
	t.Helper()
	conn, err := net.Dial("tcp", netip(e.Port))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	p, err := EncoderPreambuleV2(PreambuleV2{V: CNETV2, Machine: "atelier-b",
		Jeton: SecretDerive(jeton, e.Adresse), Cible: e.Adresse,
		Caps: []string{CapAdmission}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Write(p); err != nil {
		t.Fatal(err)
	}
	accord, err := LireAccordV2(conn)
	if err != nil {
		t.Fatalf("accord : %v", err)
	}
	session, err := DécoderAccordDonnées(accord)
	if err != nil {
		t.Fatalf("accord : %v", err)
	}
	return conn, session
}

// trameInfoBrute : octets filaires d'une demande INFO.
func trameInfoBrute(t *testing.T, session []byte, seq uint32, msgID uint64, payload []byte) []byte {
	t.Helper()
	raw, err := EncoderTrameTCC(TrameTCC{Sequence: seq, MessageID: msgID, SessionID: session,
		SourceID: SourceInitiateur, DestID: DestinationPair, Opcode: OpInfo, Format: FormatJSON, Payload: payload})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// lireReçu : lit une trame de reçu et décode le reçu d'admission.
func lireReçu(t *testing.T, conn net.Conn) (TrameTCC, ReçuAdmission, []byte) {
	t.Helper()
	tr, raw, err := LireTrameTCC(conn)
	if err != nil {
		t.Fatalf("reçu : %v", err)
	}
	var r ReçuAdmission
	_ = json.Unmarshal(tr.Payload, &r) // hook écho : la charge n'est pas un reçu JSON
	return tr, r, raw
}

// R1 : carte demandée en v2 avec jeton valide -> accord v2 puis carte servie.
func TestR1CarteServie(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	démarrerCoordinatrice(t, c)
	enregistrer(t, c, "llm-1", "llm")
	carte, err := DemanderCarte("127.0.0.1", "atelier-b", jeton["atelier-b"])
	if err != nil {
		t.Fatalf("R1 : %v", err)
	}
	if carte.Version != Version || carte.Machine != "atelier-a" || len(carte.Connecteurs) != 1 {
		t.Fatalf("R1 : carte inattendue %+v", carte)
	}
	if carte.Connecteurs[0].Port < PortConnecteurMin || carte.Connecteurs[0].Port > PortConnecteurMax {
		t.Fatalf("R1 : port hors plage %d", carte.Connecteurs[0].Port)
	}
}

// R2 : jeton absent ou faux -> coupure sans réponse (aucune carte servie).
func TestR2JetonFaux(t *testing.T) {
	c, _, _ := banc(t, "atelier-b")
	démarrerCoordinatrice(t, c)
	faux := make([]byte, 32)
	avant := RefusHello.Load()
	if _, err := DemanderCarte("127.0.0.1", "atelier-b", faux); err == nil {
		t.Fatal("R2 : carte servie avec un jeton invalide")
	}
	if RefusHello.Load() == avant {
		t.Fatal("R2 : refus non compté")
	}
}

// R3 : mauvaise cible -> refus, carte redemandée une fois et servie.
func TestR3MauvaiseCible(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	démarrerCoordinatrice(t, c)
	e := enregistrer(t, c, "llm-1", "llm")
	conn, err := net.Dial("tcp", netip(e.Port))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	p, _ := EncoderPreambuleV2(PreambuleV2{V: CNETV2, Machine: "atelier-b",
		Jeton: SecretDerive(jeton["atelier-b"], e.Adresse), Cible: "personne@atelier-a",
		Caps: []string{CapAdmission}})
	if _, err := conn.Write(p); err != nil {
		t.Fatal(err)
	}
	attendreCoupure(t, "R3", conn)
	carte, err := DemanderCarte("127.0.0.1", "atelier-b", jeton["atelier-b"])
	if err != nil || len(carte.Connecteurs) != 1 {
		t.Fatalf("R3 : carte non resservie : %v", err)
	}
}

// R4 : échange direct v2 : demande INFO -> reçu INFO sur la même connexion,
// même session des deux côtés.
func TestR4ÉchangeDirect(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	e := enregistrer(t, c, "llm-1", "llm")
	x := client(t, jeton["atelier-b"], e)
	reçu, err := x.EnvoyerBrut([]byte(`{"ping":true}`))
	if err != nil {
		t.Fatalf("R4 : %v", err)
	}
	if !bytes.Equal(reçu, []byte(`{"ping":true}`)) {
		t.Fatalf("R4 : reçu inattendu %q", reçu)
	}
	// le reçu circule sur la même connexion avec la même session
	conn, session := connecterBrut(t, jeton["atelier-b"], e)
	raw := trameInfoBrute(t, session, 1, 1, []byte("ping"))
	if _, err := conn.Write(raw); err != nil {
		t.Fatal(err)
	}
	tr, _, _ := lireReçu(t, conn)
	if !bytes.Equal(tr.SessionID, session) || tr.SourceID != SourceConnecteur || tr.DestID != DestinationPair {
		t.Fatalf("R4 : en-tête du reçu inattendu %+v", tr)
	}
}

// R5 : DESTINATION_ID étranger (non 0) -> rejet compté, connexion coupée.
func TestR5DestÉtranger(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	e := enregistrer(t, c, "llm-1", "llm")
	x := client(t, jeton["atelier-b"], e)
	raw, err := EncoderTrameTCC(TrameTCC{Sequence: 1, MessageID: 1, SessionID: x.Session(),
		SourceID: SourceInitiateur, DestID: 5, Opcode: OpInfo, Format: FormatJSON, Payload: []byte("x")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := x.conn.Write(raw); err != nil {
		t.Fatal(err)
	}
	attendreCoupure(t, "R5", x.conn)
	if RejetsDST.Load() == 0 && TramesInvalides.Load() == 0 {
		t.Fatal("R5 : rejet non compté")
	}
}

// R6 : trame au CRC-32 cassé -> coupure, aucune remise.
func TestR6CRCCassé(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	e := enregistrer(t, c, "llm-1", "llm")
	x := client(t, jeton["atelier-b"], e)
	raw := trameInfoBrute(t, x.Session(), 1, 1, []byte("ok"))
	raw[len(raw)-1] ^= 0xFF
	if _, err := x.conn.Write(raw); err != nil {
		t.Fatal(err)
	}
	attendreCoupure(t, "R6", x.conn)
}

// R7 : coordinatrice arrêtée après connexion -> l'échange TCC continue.
func TestR7CoordinatriceArrêtée(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	démarrerCoordinatrice(t, c)
	e := enregistrer(t, c, "llm-1", "llm")
	x := client(t, jeton["atelier-b"], e)
	c.Arrêter()
	if _, err := x.EnvoyerBrut([]byte("a")); err != nil {
		t.Fatalf("R7 : échange interrompu : %v", err)
	}
}

// R8 : port proposé déjà pris -> nouveau tirage, seul le port lié publié.
func TestR8PortOccupé(t *testing.T) {
	c, _, _ := banc(t)
	occupés := map[int]bool{}
	var lns []net.Listener
	for p := PortConnecteurMin; p <= PortConnecteurMin+99 && len(lns) < 40; p++ {
		ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p))
		if err == nil {
			occupés[p] = true
			lns = append(lns, ln)
		}
	}
	defer func() {
		for _, ln := range lns {
			ln.Close()
		}
	}()
	e, err := c.Enregistrer("a", "a@atelier-a", "api", "")
	if err != nil {
		t.Fatalf("R8 : %v", err)
	}
	if occupés[e.Port] {
		t.Fatalf("R8 : port %d occupé pourtant publié", e.Port)
	}
	if e.Port < PortConnecteurMin || e.Port > PortConnecteurMax {
		t.Fatalf("R8 : port %d hors plage", e.Port)
	}
}

// R11 : coupure après écriture -> état incertain, aucun renvoi.
func TestR11CoupureAprèsÉcriture(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	e := enregistrer(t, c, "llm-1", "llm")
	x := client(t, jeton["atelier-b"], e)
	x.conn.Close()
	_, err := x.EnvoyerBrut([]byte("perdu"))
	if err == nil {
		t.Fatal("R11 : échange réussi malgré la coupure")
	}
	var rm *ErrRemise
	if !errors.As(err, &rm) || rm.État != RemisIncertain {
		t.Fatalf("R11 : état attendu incertain, obtenu %v", err)
	}
}

// R13 : découpage TCP arbitraire (octet par octet) -> décodage identique.
func TestR13Découpage(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	e := enregistrer(t, c, "llm-1", "llm")
	x := client(t, jeton["atelier-b"], e)
	raw := trameInfoBrute(t, x.Session(), 1, 1, []byte("fragments"))
	for i := 0; i < len(raw); i++ {
		if _, err := x.conn.Write(raw[i : i+1]); err != nil {
			t.Fatal(err)
		}
	}
	tr, _, _ := lireReçu(t, x.conn)
	if tr.Opcode != OpInfo || !bytes.Equal(tr.Payload, []byte("fragments")) {
		t.Fatalf("R13 : reçu inattendu %+v", tr)
	}
}

// R16 : réutilisation de séquence. Retransmission exacte -> mêmes octets du
// reçu, aucune séquence consommée ; octet modifié avec l'ancienne séquence ->
// coupure sans nouveau reçu.
func TestR16SéquenceRéutilisée(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	e := enregistrer(t, c, "llm-1", "llm")
	client(t, jeton["atelier-b"], e) // connexion de référence, non utilisée ici
	conn, session := connecterBrut(t, jeton["atelier-b"], e)
	raw := trameInfoBrute(t, session, 1, 1, []byte("demande"))
	if _, err := conn.Write(raw); err != nil {
		t.Fatal(err)
	}
	_, _, rawReçu1 := lireReçu(t, conn)
	// retransmission exacte : mêmes octets du reçu
	if _, err := conn.Write(raw); err != nil {
		t.Fatal(err)
	}
	_, _, rawReçu2 := lireReçu(t, conn)
	if !bytes.Equal(rawReçu1, rawReçu2) {
		t.Fatal("R16 : la retransmission exacte n'a pas réémis le même reçu")
	}
	// un octet de charge modifié, longueur et CRC recalculés, séquence ancienne
	modifiée := trameInfoBrute(t, session, 1, 2, []byte("demandX"))
	avant := RejetsNumero.Load()
	if _, err := conn.Write(modifiée); err != nil {
		t.Fatal(err)
	}
	attendreCoupure(t, "R16", conn)
	if RejetsNumero.Load() <= avant {
		t.Fatal("R16 : rejet de séquence non compté")
	}
}

// R18 : trame envoyée avant l'accord v2 -> coupure.
func TestR18TrameAvantAccord(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	e := enregistrer(t, c, "llm-1", "llm")
	conn, err := net.Dial("tcp", netip(e.Port))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	p, _ := EncoderPreambuleV2(PreambuleV2{V: CNETV2, Machine: "atelier-b",
		Jeton: SecretDerive(jeton["atelier-b"], e.Adresse), Cible: e.Adresse,
		Caps: []string{CapAdmission}})
	if _, err := conn.Write(p); err != nil {
		t.Fatal(err)
	}
	raw := trameInfoBrute(t, make([]byte, TailleSession), 1, 1, []byte("trop tot"))
	if _, err := conn.Write(raw); err != nil {
		t.Fatal(err)
	}
	attendreCoupure(t, "R18", conn)
}

// R19 : vecteur CRC-8 « 123456789 » -> 0xF4 (hérité v4.2, inchangé).
func TestR19VecteurCRC(t *testing.T) {
	if coordlan.CRC8([]byte("123456789")) != 0xF4 {
		t.Fatal("R19 : vecteur CRC-8 != 0xF4")
	}
}

// R20 : trois origines (coord-connect, A2A, pivot) -> même mécanisme v2.
func TestR20TroisOrigines(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	a := enregistrer(t, c, "connect-1", "coord-connect")
	b := enregistrer(t, c, "a2a-1", "a2a")
	p := enregistrer(t, c, "pivot-1", "pivot")
	for i, e := range []*Enregistrement{a, b, p} {
		x := client(t, jeton["atelier-b"], e)
		mot := []byte{'A' + byte(i)}
		r, err := x.EnvoyerBrut(mot)
		if err != nil || !bytes.Equal(r, mot) {
			t.Fatalf("R20 origine %d : %v %q", i, err, r)
		}
	}
	if a.Port == b.Port || b.Port == p.Port || a.Port == p.Port {
		t.Fatal("R20 : croisement de ports")
	}
}

// N01 : découverte v2. HELLO brut sur 49152 -> accord v2 {v=2, cap} puis
// carte bornée ; le client ouvre ensuite la connexion de données au port
// annoncé.
func TestN01DécouverteV2(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	démarrerCoordinatrice(t, c)
	e := enregistrer(t, c, "llm-1", "llm")
	conn, err := net.Dial("tcp", "127.0.0.1:49152")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	p, _ := EncoderPreambuleV2(PreambuleV2{V: CNETV2, Machine: "atelier-b",
		Jeton: jeton["atelier-b"], Cible: CibleCoordonneur, Caps: []string{CapDécouverte}})
	if _, err := conn.Write(p); err != nil {
		t.Fatal(err)
	}
	accord, err := LireAccordV2(conn)
	if err != nil {
		t.Fatalf("N01 : %v", err)
	}
	if err := DécoderAccordDécouverte(accord); err != nil {
		t.Fatalf("N01 : accord invalide : %v", err)
	}
	carte, err := lireCarte(conn)
	if err != nil || len(carte.Connecteurs) != 1 || carte.Connecteurs[0].Port != e.Port {
		t.Fatalf("N01 : carte inattendue %v %+v", err, carte)
	}
	// connexion de données au port annoncé
	x := client(t, jeton["atelier-b"], e)
	if _, err := x.EnvoyerBrut([]byte("n01")); err != nil {
		t.Fatalf("N01 : échange de données : %v", err)
	}
}

// N03 : incompatibilités -> fermeture avant toute remise. (a) ancien client
// v1 face au serveur v2 ; (b) client v2 face à un ancien serveur (0x06 seul) ;
// (c) capacité requise absente.
func TestN03Incompatibilités(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	e := enregistrer(t, c, "llm-1", "llm")
	// (a) ancien client v1
	avant := RefusHello.Load()
	conn, err := net.Dial("tcp", netip(e.Port))
	if err != nil {
		t.Fatal(err)
	}
	p1, _ := EncoderPreambule(Preambule{V: 1, Machine: "atelier-b",
		Jeton: SecretDerive(jeton["atelier-b"], e.Adresse), Cible: e.Adresse})
	if _, err := conn.Write(p1); err != nil {
		t.Fatal(err)
	}
	attendreCoupure(t, "N03a", conn)
	conn.Close()
	if RefusHello.Load() == avant {
		t.Fatal("N03a : refus v1 non compté")
	}
	// (b) ancien serveur : 0x06 seul puis fermeture
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		cn, err := ln.Accept()
		if err != nil {
			return
		}
		_, _ = io.ReadFull(cn, make([]byte, 256))
		_, _ = cn.Write([]byte{Accord})
		_ = cn.Close()
	}()
	port := ln.Addr().(*net.TCPAddr).Port
	if _, err := Connecter("127.0.0.1", "atelier-b", jeton["atelier-b"], ConnecteurCarte{
		Nom: e.Nom, Adresse: e.Adresse, Type: e.Type, Octet: e.Octet, Port: port}); err == nil {
		t.Fatal("N03b : connexion acceptée par un ancien serveur")
	}
	// (c) capacité requise absente
	conn2, err := net.Dial("tcp", netip(e.Port))
	if err != nil {
		t.Fatal(err)
	}
	defer conn2.Close()
	pc, _ := EncoderPreambuleV2(PreambuleV2{V: CNETV2, Machine: "atelier-b",
		Jeton: SecretDerive(jeton["atelier-b"], e.Adresse), Cible: e.Adresse,
		Caps: []string{"cap.inconnue.v9"}})
	if _, err := conn2.Write(pc); err != nil {
		t.Fatal(err)
	}
	attendreCoupure(t, "N03c", conn2)
}

// N03bis : rejets CBOR stricts du préambule v2 (clé dupliquée, champ
// inconnu, octet supplémentaire, v=1, caps vide, jeton de 31 octets).
func TestN03bisPréambuleStrict(t *testing.T) {
	corpsValide, err := encModeV2.Marshal(PreambuleV2{V: CNETV2, Machine: "m",
		Jeton: make([]byte, 32), Cible: "c", Caps: []string{CapAdmission}})
	if err != nil {
		t.Fatal(err)
	}
	cas := map[string][]byte{
		"octet supplémentaire": append(append([]byte{}, corpsValide...), 0x00),
		"v=1": func() []byte {
			b, _ := encModeV2.Marshal(PreambuleV2{V: 1, Machine: "m",
				Jeton: make([]byte, 32), Cible: "c", Caps: []string{CapAdmission}})
			return b
		}(),
		"caps vide": func() []byte {
			b, _ := encModeV2.Marshal(PreambuleV2{V: CNETV2, Machine: "m",
				Jeton: make([]byte, 32), Cible: "c", Caps: []string{}})
			return b
		}(),
		"jeton 31 octets": func() []byte {
			b, _ := encModeV2.Marshal(PreambuleV2{V: CNETV2, Machine: "m",
				Jeton: make([]byte, 31), Cible: "c", Caps: []string{CapAdmission}})
			return b
		}(),
		"clé dupliquée": {0xa2, 0x61, 'v', 0x02, 0x61, 'v', 0x02},
		"champ inconnu": append(append([]byte{}, corpsValide[:len(corpsValide)-1]...),
			0x65, 'e', 'x', 't', 'r', 'a', 0x01),
	}
	for nom, corps := range cas {
		a, b := net.Pipe()
		go func() {
			head := append([]byte(Magie), binary.BigEndian.AppendUint16(nil, uint16(len(corps)))...)
			_, _ = a.Write(append(head, corps...))
			_ = a.Close()
		}()
		if _, err := LirePreambuleV2(b); err == nil {
			t.Fatalf("N03bis : %s accepté", nom)
		}
		_ = b.Close()
	}
}

// N04 : fragmentation, CRC altéré, session/SOURCE_ID erronés, bords
// 65 535 / 65 536 -> seule la trame valide est admise.
func TestN04BordsEtErreurs(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	e := enregistrer(t, c, "llm-1", "llm")
	x := client(t, jeton["atelier-b"], e)
	// bord 65 535 : charge de 65 486 octets -> trame de 65 535 acceptée
	grosse := make([]byte, TCCChargeMax)
	for i := range grosse {
		grosse[i] = byte(i % 251)
	}
	reçu, err := x.EnvoyerBrut(grosse)
	if err != nil {
		t.Fatalf("N04 : trame de 65 535 refusée : %v", err)
	}
	if !bytes.Equal(reçu, grosse) {
		t.Fatal("N04 : contenu de la trame de 65 535 altéré")
	}
	// bord 65 536 : PAYLOAD_LENGTH 65 487 -> refus avant allocation, coupure
	conn, session := connecterBrut(t, jeton["atelier-b"], e)
	head := make([]byte, EntêteTCC)
	head[0], head[1], head[3] = TCCVersion, ProfilLang, OpInfo
	binary.BigEndian.PutUint32(head[4:8], 1)
	binary.BigEndian.PutUint64(head[8:16], 1)
	copy(head[16:32], session)
	binary.BigEndian.PutUint32(head[32:36], SourceInitiateur)
	binary.BigEndian.PutUint32(head[36:40], DestinationPair)
	head[40] = FormatJSON
	binary.BigEndian.PutUint32(head[41:45], TCCChargeMax+1)
	if _, err := conn.Write(head); err != nil {
		t.Fatal(err)
	}
	attendreCoupure(t, "N04 65536", conn)
	// session erronée
	conn2, _ := connecterBrut(t, jeton["atelier-b"], e)
	fausse := make([]byte, TailleSession)
	fausse[0] = 0xFF
	raw := trameInfoBrute(t, fausse, 1, 1, []byte("x"))
	if _, err := conn2.Write(raw); err != nil {
		t.Fatal(err)
	}
	attendreCoupure(t, "N04 session", conn2)
	// SOURCE_ID erroné
	conn3, session3 := connecterBrut(t, jeton["atelier-b"], e)
	raw3, _ := EncoderTrameTCC(TrameTCC{Sequence: 1, MessageID: 1, SessionID: session3,
		SourceID: 7, DestID: DestinationPair, Opcode: OpInfo, Format: FormatJSON, Payload: []byte("x")})
	if _, err := conn3.Write(raw3); err != nil {
		t.Fatal(err)
	}
	attendreCoupure(t, "N04 source", conn3)
}

// N05 + vecteur NET-LANG-V01 (§9.3) : acceptation, coupure avant le reçu,
// reconnexion sur une nouvelle session avec le même paquet Lang ->
// ALREADY_ADMITTED, remise unique.
func TestN05VecteurNetLangV01(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	secret := "secret-test"
	bus := busTest(t, secret)
	e := enregistrerAvecBus(t, c, "llm-1", "llm", bus, secret)
	p := paquetInfo(t, coordlang.NouvelID(), "vecteur NET-LANG-V01")
	payload, _ := json.Marshal(p)

	// S1 : demande INFO, le banc coupe avant la livraison du reçu au client
	conn1, s1 := connecterBrut(t, jeton["atelier-b"], e)
	raw1 := trameInfoBrute(t, s1, 1, 1, payload)
	if _, err := conn1.Write(raw1); err != nil {
		t.Fatal(err)
	}
	time.Sleep(150 * time.Millisecond) // le serveur a admis et écrit le reçu
	conn1.Close()                      // le client n'a rien lu : issue indéterminée

	// S2 : reprise explicite, même charge Lang, mêmes id et empreinte
	conn2, s2 := connecterBrut(t, jeton["atelier-b"], e)
	if bytes.Equal(s1, s2) {
		t.Fatal("N05 : la reconnexion doit négocier une nouvelle session")
	}
	raw2 := trameInfoBrute(t, s2, 1, 2, payload)
	if _, err := conn2.Write(raw2); err != nil {
		t.Fatal(err)
	}
	tr, r, _ := lireReçu(t, conn2)
	if r.Status != StatutDéjàAdmis || r.Code != CodeOK || r.PacketID != p.ID || r.PacketFingerprint != p.Empreinte {
		t.Fatalf("N05 : reçu attendu ALREADY_ADMITTED/OK, obtenu %+v", r)
	}
	if tr.MessageID != 2 || tr.SourceID != SourceConnecteur || tr.DestID != DestinationPair {
		t.Fatalf("N05 : en-tête du reçu inattendu %+v", tr)
	}
	// le registre ne contient qu'une ligne pour cet id
	if emp, connu, _ := bus.EmpreinteEnregistrée(p.ID); !connu || emp != p.Empreinte {
		t.Fatal("N05 : empreinte du registre incohérente")
	}
}

// Variante remise indéterminée (§9.3) : seule l'inscription SQLite subsiste
// (nouveau processus, livrés vide) -> reçu UNKNOWN, aucune remise automatique.
func TestN05VarianteInconnue(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	secret := "secret-test"
	bus := busTest(t, secret)
	e := enregistrerAvecBus(t, c, "llm-1", "llm", bus, secret)
	p := paquetInfo(t, coordlang.NouvelID(), "inscription seule")
	payload, _ := json.Marshal(p)
	// dépot direct au bus : écriture du registre sans remise tracée par l'adaptateur
	if _, rejet := bus.Deposer(p, secret, p.LangVersion); rejet != nil {
		t.Fatalf("dépôt initial : %v", rejet)
	}
	// l'adaptateur du connecteur est neuf : aucune preuve de remise achevée
	e.Adaptateur = NouveauAdaptateurLang(bus, secret)
	x := client(t, jeton["atelier-b"], e)
	if _, err := x.EnvoyerBrut(payload); err != nil {
		t.Fatal(err)
	}
	conn, session := connecterBrut(t, jeton["atelier-b"], e)
	raw := trameInfoBrute(t, session, 1, 1, payload)
	if _, err := conn.Write(raw); err != nil {
		t.Fatal(err)
	}
	_, r, _ := lireReçu(t, conn)
	if r.Status != StatutInconnu {
		t.Fatalf("variante UNKNOWN : reçu %+v", r)
	}
}

// Variante refus (§9.3) : paquet identifiable refusé par l'admission Lang ->
// REJECTED avec son code stable ; CRC altéré ensuite -> fermeture sans reçu.
func TestN05VarianteRefus(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	secret := "secret-test"
	bus := busTest(t, secret)
	e := enregistrerAvecBus(t, c, "llm-1", "llm", bus, secret)
	p := paquetInfo(t, coordlang.NouvelID(), "refus")
	p.Empreinte = "sha256-jcs:0000" // empreinte invalide mais id identifiable
	payload, _ := json.Marshal(p)
	conn, session := connecterBrut(t, jeton["atelier-b"], e)
	raw := trameInfoBrute(t, session, 1, 1, payload)
	if _, err := conn.Write(raw); err != nil {
		t.Fatal(err)
	}
	_, r, _ := lireReçu(t, conn)
	if r.Status != StatutRejeté || r.Code != coordlang.CodeEmpreinteInvalide {
		t.Fatalf("variante refus : reçu %+v", r)
	}
	// CRC altéré sur une nouvelle trame : fermeture sans reçu
	raw2 := trameInfoBrute(t, session, 2, 2, payload)
	raw2[len(raw2)-1] ^= 0xFF
	if _, err := conn.Write(raw2); err != nil {
		t.Fatal(err)
	}
	attendreCoupure(t, "variante refus CRC", conn)
}

// N02 : v2 <-> v2, vecteurs conformes, même session des deux côtés, aucun
// octet TCC avant confirmation, puis paquet INFO remis et reçu sur le même
// socket (couvert par R4 + N01 ; ici avec le Bus réel et statut ACCEPTED).
func TestN02AdmissionAcceptée(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	secret := "secret-test"
	bus := busTest(t, secret)
	e := enregistrerAvecBus(t, c, "llm-1", "llm", bus, secret)
	x := client(t, jeton["atelier-b"], e)
	p := paquetInfo(t, coordlang.NouvelID(), "n02")
	payload, _ := json.Marshal(p)
	// aucun octet TCC avant la confirmation : Connecter a validé l'accord
	conn, session := connecterBrut(t, jeton["atelier-b"], e)
	if bytes.Equal(session, x.Session()) {
		t.Fatal("N02 : deux connexions, deux sessions attendues")
	}
	raw := trameInfoBrute(t, session, 1, 1, payload)
	if _, err := conn.Write(raw); err != nil {
		t.Fatal(err)
	}
	_, r, _ := lireReçu(t, conn)
	if r.Status != StatutAccepté || r.Code != CodeOK || r.PacketID != p.ID {
		t.Fatalf("N02 : reçu attendu ACCEPTED/OK, obtenu %+v", r)
	}
}

// Schéma figé du reçu sur le fil : {type, packet_id, packet_fingerprint,
// status, code} — vérifié sur les octets JSON émis, pas via le type Go.
func TestReçuSchémaFilaire(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	secret := "secret-test"
	bus := busTest(t, secret)
	e := enregistrerAvecBus(t, c, "llm-1", "llm", bus, secret)
	conn, session := connecterBrut(t, jeton["atelier-b"], e)
	p := paquetInfo(t, coordlang.NouvelID(), "schema filaire")
	payload, _ := json.Marshal(p)
	if _, err := conn.Write(trameInfoBrute(t, session, 1, 1, payload)); err != nil {
		t.Fatal(err)
	}
	tr, r, _ := lireReçu(t, conn)
	var m map[string]any
	if err := json.Unmarshal(tr.Payload, &m); err != nil {
		t.Fatalf("reçu non JSON : %v", err)
	}
	if len(m) != 5 {
		t.Fatalf("reçu : %d clés au lieu de 5 figées : %v", len(m), m)
	}
	for _, k := range []string{`"type"`, `"packet_id"`, `"packet_fingerprint"`, `"status"`, `"code"`} {
		if !bytes.Contains(tr.Payload, []byte(k)) {
			t.Fatalf("clé figée %s absente du fil : %s", k, tr.Payload)
		}
	}
	if r.Type != TypeAdmission || m["type"] != TypeAdmission {
		t.Fatalf("type du reçu : %q / %v", r.Type, m["type"])
	}
	if r.PacketID != p.ID || r.PacketFingerprint != p.Empreinte || r.Status != StatutAccepté || r.Code != CodeOK {
		t.Fatalf("reçu inattendu : %+v", r)
	}
}

// Concordance opcode/intention : une trame INFO portant un paquet d'une autre
// intention est fermée sans reçu, sans appel au bus.
func TestIntentionNonInfoRefusée(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	secret := "secret-test"
	bus := busTest(t, secret)
	e := enregistrerAvecBus(t, c, "llm-1", "llm", bus, secret)
	p := paquetInfo(t, coordlang.NouvelID(), "mauvaise intention")
	p.Intention = coordlang.IntentionDemande
	emp, err := coordlang.EmpreinteJCS(p)
	if err != nil {
		t.Fatal(err)
	}
	p.Empreinte = emp
	payload, _ := json.Marshal(p)
	conn, session := connecterBrut(t, jeton["atelier-b"], e)
	if _, err := conn.Write(trameInfoBrute(t, session, 1, 1, payload)); err != nil {
		t.Fatal(err)
	}
	attendreCoupure(t, "intention DEMANDE dans trame INFO", conn)
	if _, connu, _ := bus.EmpreinteEnregistrée(p.ID); connu {
		t.Fatal("paquet d'une autre intention déposé au bus")
	}
}

// Clé JSON dupliquée dans le paquet -> fermeture sans reçu (décodage strict).
func TestCléJSONDupliquéeRefusée(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	secret := "secret-test"
	bus := busTest(t, secret)
	e := enregistrerAvecBus(t, c, "llm-1", "llm", bus, secret)
	p := paquetInfo(t, coordlang.NouvelID(), "clé dupliquée")
	payload, _ := json.Marshal(p)
	dup := bytes.Replace(payload, []byte(`"id":"`), []byte(`"id":"x","id":"`), 1)
	if bytes.Equal(dup, payload) {
		t.Fatal("injection de la clé dupliquée manquée")
	}
	conn, session := connecterBrut(t, jeton["atelier-b"], e)
	if _, err := conn.Write(trameInfoBrute(t, session, 1, 1, dup)); err != nil {
		t.Fatal(err)
	}
	attendreCoupure(t, "clé JSON dupliquée", conn)
}

// Cas négatifs client : un reçu dont la séquence est erronée est refusé.
func TestClientReçuSéquenceErronee(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	session := make([]byte, TailleSession)
	go func() {
		defer b.Close()
		if _, _, err := LireTrameTCC(b); err != nil { // la demande
			return
		}
		raw, _ := EncoderTrameTCC(TrameTCC{Sequence: 5, MessageID: 1, SessionID: session,
			SourceID: SourceConnecteur, DestID: DestinationPair, Opcode: OpInfo, Format: FormatJSON,
			Payload: []byte("{}")})
		_, _ = b.Write(raw)
	}()
	x := &Connexion{conn: a, session: session, seq: 1, seqReçu: 1, msgID: 1}
	if _, err := x.EnvoyerBrut([]byte("{}")); err == nil {
		t.Fatal("reçu de séquence 5 (attendue 1) accepté")
	}
}

// Cas négatifs client : un reçu dont le format n'est pas JSON est refusé.
func TestClientReçuFormatErroné(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	session := make([]byte, TailleSession)
	go func() {
		defer b.Close()
		if _, _, err := LireTrameTCC(b); err != nil {
			return
		}
		raw, _ := EncoderTrameTCC(TrameTCC{Sequence: 1, MessageID: 1, SessionID: session,
			SourceID: SourceConnecteur, DestID: DestinationPair, Opcode: OpInfo, Format: 0x04,
			Payload: []byte("{}")})
		_, _ = b.Write(raw)
	}()
	x := &Connexion{conn: a, session: session, seq: 1, seqReçu: 1, msgID: 1}
	if _, err := x.EnvoyerBrut([]byte("{}")); err == nil {
		t.Fatal("reçu de format 0x04 (JSON attendu) accepté")
	}
}

// Corrélation côté client, cas positif : le reçu d'admission renvoyé pour un
// paquet INFO porte le même packet_id et la même empreinte que le paquet émis.
func TestClientCorrélationReçu(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	secret := "secret-test"
	bus := busTest(t, secret)
	e := enregistrerAvecBus(t, c, "llm-1", "llm", bus, secret)
	x := client(t, jeton["atelier-b"], e)
	p := paquetInfo(t, coordlang.NouvelID(), "corrélation client")
	r, err := x.EnvoyerInfo(p)
	if err != nil {
		t.Fatalf("EnvoyerInfo : %v", err)
	}
	if r.Type != TypeAdmission || r.PacketID != p.ID || r.PacketFingerprint != p.Empreinte ||
		r.Status != StatutAccepté || r.Code != CodeOK {
		t.Fatalf("reçu inattendu : %+v", r)
	}
}

// Cas négatif : enveloppe TCC correcte (bonne session, bon MESSAGE_ID, bonne
// séquence) mais empreinte Lang du reçu différente de celle du paquet émis
// -> le reçu n'est pas une réponse valide.
func TestClientReçuEmpreinteDifférente(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	session := make([]byte, TailleSession)
	go func() {
		defer b.Close()
		if _, _, err := LireTrameTCC(b); err != nil { // la demande
			return
		}
		reçu, _ := json.Marshal(ReçuAdmission{
			Type: TypeAdmission, PacketID: "id-attendu",
			PacketFingerprint: "sha256-jcs:autre", Status: StatutAccepté, Code: CodeOK,
		})
		raw, _ := EncoderTrameTCC(TrameTCC{Sequence: 1, MessageID: 1, SessionID: session,
			SourceID: SourceConnecteur, DestID: DestinationPair, Opcode: OpInfo, Format: FormatJSON,
			Payload: reçu})
		_, _ = b.Write(raw)
	}()
	x := &Connexion{conn: a, session: session, seq: 1, seqReçu: 1, msgID: 1}
	p := paquetInfo(t, "id-attendu", "paquet émis")
	p.Empreinte = "sha256-jcs:celle-ci"
	if _, err := x.EnvoyerInfo(p); err == nil {
		t.Fatal("reçu à l'empreinte Lang différente accepté")
	}
}

// Cas négatif : la charge du reçu n'est pas un reçu coord.lang.admission.v1.
func TestClientReçuTypeInconnu(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	session := make([]byte, TailleSession)
	go func() {
		defer b.Close()
		if _, _, err := LireTrameTCC(b); err != nil {
			return
		}
		raw, _ := EncoderTrameTCC(TrameTCC{Sequence: 1, MessageID: 1, SessionID: session,
			SourceID: SourceConnecteur, DestID: DestinationPair, Opcode: OpInfo, Format: FormatJSON,
			Payload: []byte(`{"type":"autre","packet_id":"x","packet_fingerprint":"y","status":"ACCEPTED","code":"OK"}`)})
		_, _ = b.Write(raw)
	}()
	x := &Connexion{conn: a, session: session, seq: 1, seqReçu: 1, msgID: 1}
	p := paquetInfo(t, coordlang.NouvelID(), "type du reçu")
	if _, err := x.EnvoyerInfo(p); err == nil {
		t.Fatal("reçu de type inconnu accepté")
	}
}

// dernierEnregistré : entrée de carte du dernier connecteur inscrit.
func dernierEnregistré(t *testing.T, c *Coordinatrice) *Enregistrement {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.connecteurs) == 0 {
		t.Fatal("aucun connecteur enregistré")
	}
	return c.connecteurs[len(c.connecteurs)-1]
}

func netip(port int) string { return net.JoinHostPort("127.0.0.1", fmt.Sprint(port)) }
