// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-or-later

// Interopérabilité Go <-> Python pour la qualification CNET v2 / TCC v0.2
// (mission M-COORD-CI-NET-TCC-PY-01, issue #197). Ce test lit les vecteurs
// écrits par spikes/net-tcc-python-01/interop_vecteurs.py, les décode avec
// les codecs de production coordrail, les réencode et compare octet par
// octet ; il écrit ensuite ses propres vecteurs pour vérification Python.
// Deux sessions réseau réelles complètent la recette : un client Python
// contre un serveur minimal Go, puis un client Go contre le serveur Python.
// Aucune modification des codecs eux-mêmes : nouveaux fichiers uniquement.
package nettccpy

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"coordengine/internal/coordrail"
)

type vecteur struct {
	Nom  string `json:"nom"`
	Type string `json:"type"`
	Hex  string `json:"hex"`
}

type document struct {
	Source   string    `json:"source"`
	Vecteurs []vecteur `json:"vecteurs"`
}

const adresseDémo = "coord://connecteur/demo"

func répertoireSpike(t *testing.T) string {
	t.Helper()
	d := os.Getenv("NTT_SPIKE")
	if d == "" {
		// Déduit du dépôt, indépendamment du VPS : go test s'exécute
		// dans go/internal/spike/nettccpy.
		d = "../../../../spikes/net-tcc-python-01"
	}
	if _, err := os.Stat(d + "/interop_session.py"); err != nil {
		t.Fatalf("harnais Python introuvable dans %s : %v", d, err)
	}
	return d
}

func jetonDémo() []byte {
	j := make([]byte, 32)
	for i := range j {
		j[i] = byte(i)
	}
	return j
}

// dansLeFlux : écrit les octets dans un net.Pipe et retourne la connexion
// lisible, pour les fonctions de lecture coordrail (LireTrameTCC etc.).
func dansLeFlux(t *testing.T, brut []byte) net.Conn {
	t.Helper()
	c1, c2 := net.Pipe()
	go func() {
		io.Copy(c1, bytes.NewReader(brut))
		c1.Close()
	}()
	t.Cleanup(func() { c2.Close() })
	return c2
}

func TestInteropPythonVersGo(t *testing.T) {
	dossier := os.Getenv("NTT_VEC_PY")
	if dossier == "" {
		dossier = "/tmp/ntt-vec/py"
	}
	brut, err := os.ReadFile(dossier + "/vecteurs.json")
	if err != nil {
		// Les vecteurs sont produits par qualifier.sh ; leur absence est un
		// échec de recette, jamais un saut silencieux.
		t.Fatalf("vecteurs Python absents (exécuter qualifier.sh) : %v", err)
	}
	var doc document
	if err := json.Unmarshal(brut, &doc); err != nil {
		t.Fatalf("vecteurs JSON invalides : %v", err)
	}
	if doc.Source != "python" {
		t.Fatalf("source inattendue : %s", doc.Source)
	}
	if len(doc.Vecteurs) != 7 {
		t.Fatalf("7 vecteurs attendus, %d reçus", len(doc.Vecteurs))
	}
	for _, v := range doc.Vecteurs {
		octets, err := hex.DecodeString(v.Hex)
		if err != nil {
			t.Fatalf("%s : hex invalide : %v", v.Nom, err)
		}
		switch v.Type {
		case "tcc":
			trame, brutRecu, err := coordrail.LireTrameTCC(dansLeFlux(t, octets))
			if err != nil {
				t.Fatalf("%s : LireTrameTCC : %v", v.Nom, err)
			}
			if !bytes.Equal(brutRecu, octets) {
				t.Fatalf("%s : retransmission exacte différée", v.Nom)
			}
			re, err := coordrail.EncoderTrameTCC(trame)
			if err != nil {
				t.Fatalf("%s : EncoderTrameTCC : %v", v.Nom, err)
			}
			if !bytes.Equal(re, octets) {
				t.Fatalf("%s : réencodage Go != octets Python", v.Nom)
			}
		case "preambule":
			p, err := coordrail.LirePreambuleV2(dansLeFlux(t, octets))
			if err != nil {
				t.Fatalf("%s : LirePreambuleV2 : %v", v.Nom, err)
			}
			re, err := coordrail.EncoderPreambuleV2(p)
			if err != nil {
				t.Fatalf("%s : EncoderPreambuleV2 : %v", v.Nom, err)
			}
			if !bytes.Equal(re, octets) {
				t.Fatalf("%s : réencodage Go != octets Python", v.Nom)
			}
		case "accord_decouverte":
			corps, err := coordrail.LireAccordV2(dansLeFlux(t, octets))
			if err != nil {
				t.Fatalf("%s : LireAccordV2 : %v", v.Nom, err)
			}
			if err := coordrail.DécoderAccordDécouverte(corps); err != nil {
				t.Fatalf("%s : DécoderAccordDécouverte : %v", v.Nom, err)
			}
			re, err := coordrail.EncoderAccordDécouverte()
			if err != nil {
				t.Fatalf("%s : EncoderAccordDécouverte : %v", v.Nom, err)
			}
			if !bytes.Equal(re, octets) {
				t.Fatalf("%s : réencodage Go != octets Python", v.Nom)
			}
		case "accord_donnees":
			corps, err := coordrail.LireAccordV2(dansLeFlux(t, octets))
			if err != nil {
				t.Fatalf("%s : LireAccordV2 : %v", v.Nom, err)
			}
			session, err := coordrail.DécoderAccordDonnées(corps)
			if err != nil {
				t.Fatalf("%s : DécoderAccordDonnées : %v", v.Nom, err)
			}
			re, err := coordrail.EncoderAccordDonnées(session)
			if err != nil {
				t.Fatalf("%s : EncoderAccordDonnées : %v", v.Nom, err)
			}
			if !bytes.Equal(re, octets) {
				t.Fatalf("%s : réencodage Go != octets Python", v.Nom)
			}
		default:
			t.Fatalf("type inconnu : %s", v.Type)
		}
	}
}

func TestInteropGoVersPythonVecteurs(t *testing.T) {
	dossier := os.Getenv("NTT_VEC_GO")
	if dossier == "" {
		dossier = "/tmp/ntt-vec/go"
	}
	if err := os.MkdirAll(dossier, 0o755); err != nil {
		t.Fatal(err)
	}
	var doc document
	doc.Source = "go"
	session := make([]byte, 16)
	for i := range session {
		session[i] = byte(i + 1)
	}
	trames := []coordrail.TrameTCC{
		{Sequence: 1, MessageID: 1, SessionID: session, SourceID: 1, DestID: 0,
			Opcode: coordrail.OpInfo, Format: coordrail.FormatJSON},
		{Sequence: 2, MessageID: 2, SessionID: session, SourceID: 1, DestID: 0,
			Opcode: coordrail.OpDemande, Format: coordrail.FormatJSON,
			Payload: []byte("charge-utf8-éà")},
	}
	for i, tr := range trames {
		brut, err := coordrail.EncoderTrameTCC(tr)
		if err != nil {
			t.Fatal(err)
		}
		doc.Vecteurs = append(doc.Vecteurs, vecteur{
			Nom: "tcc-" + string(rune('0'+i)), Type: "tcc",
			Hex: hex.EncodeToString(brut)})
	}
	pre, err := coordrail.EncoderPreambuleV2(coordrail.PreambuleV2{
		V: 2, Machine: "machine-a", Jeton: bytes.Repeat([]byte("J"), 32),
		Cible: "coordinatrice", Caps: []string{coordrail.CapDécouverte},
	})
	if err != nil {
		t.Fatal(err)
	}
	doc.Vecteurs = append(doc.Vecteurs,
		vecteur{Nom: "preambule-0", Type: "preambule", Hex: hex.EncodeToString(pre)})
	acc, err := coordrail.EncoderAccordDécouverte()
	if err != nil {
		t.Fatal(err)
	}
	doc.Vecteurs = append(doc.Vecteurs,
		vecteur{Nom: "accord-decouverte", Type: "accord_decouverte", Hex: hex.EncodeToString(acc)})
	accD, err := coordrail.EncoderAccordDonnées(session)
	if err != nil {
		t.Fatal(err)
	}
	doc.Vecteurs = append(doc.Vecteurs,
		vecteur{Nom: "accord-donnees", Type: "accord_donnees", Hex: hex.EncodeToString(accD)})
	brut, err := json.MarshalIndent(doc, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dossier+"/vecteurs.json", brut, 0o644); err != nil {
		t.Fatal(err)
	}
}

// réponseTCC : trame de réponse du serveur minimal (source 2, destination 0).
func réponseTCC(session []byte, sequence uint32, messageID uint64, opcode byte, charge []byte) []byte {
	brut, err := coordrail.EncoderTrameTCC(coordrail.TrameTCC{
		Sequence: sequence, MessageID: messageID, SessionID: session,
		SourceID: 2, DestID: 0, Opcode: opcode, Format: coordrail.FormatJSON,
		Payload: charge})
	if err != nil {
		panic(err)
	}
	return brut
}

// attendre : attend la fin du processus avec un délai borné ; au
// dépassement, le processus est tué et le test échoue (aucune CI suspendue).
func attendre(t *testing.T, cmd *exec.Cmd, d time.Duration, sortie *bytes.Buffer) {
	t.Helper()
	fini := make(chan error, 1)
	go func() { fini <- cmd.Wait() }()
	select {
	case err := <-fini:
		if err != nil {
			t.Fatalf("processus Python : %v, sortie : %s", err, sortie.String())
		}
	case <-time.After(d):
		_ = cmd.Process.Kill()
		t.Fatalf("processus Python sans fin en %v, sortie : %s", d, sortie.String())
	}
}

// TestSessionRéseauPythonClient : session TCP réelle, client Python
// (coord_net.connecter/echanger/appeler) contre un serveur minimal Go
// bâti sur les codecs coordrail de production.
func TestSessionRéseauPythonClient(t *testing.T) {
	jeton := jetonDémo()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	cmd := exec.Command("python3", "interop_session.py", "client",
		strconv.Itoa(port), hex.EncodeToString(jeton), adresseDémo)
	cmd.Dir = répertoireSpike(t)
	sortie := &bytes.Buffer{}
	cmd.Stdout, cmd.Stderr = sortie, sortie
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	siÉchec := func() {
		_ = cmd.Process.Kill()
		t.Fatalf("session client Python : %s", sortie.String())
	}
	connCh := make(chan net.Conn, 1)
	errCh := make(chan error, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			errCh <- err
			return
		}
		connCh <- c
	}()
	var conn net.Conn
	select {
	case c := <-connCh:
		conn = c
	case err := <-errCh:
		_ = cmd.Process.Kill()
		t.Fatalf("acceptation : %v", err)
	case <-time.After(10 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatalf("acceptation sans client en 10 s, sortie : %s", sortie.String())
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(30 * time.Second))

	p, err := coordrail.LirePreambuleV2(conn)
	if err != nil {
		siÉchec()
	}
	attendu := coordrail.SecretDerive(jeton, adresseDémo)
	if p.Machine != "machine-a" || p.Cible != adresseDémo ||
		!bytes.Equal(p.Jeton, attendu) {
		siÉchec()
	}
	session := make([]byte, 16)
	for i := range session {
		session[i] = byte(i + 1)
	}
	acc, err := coordrail.EncoderAccordDonnées(session)
	if err != nil {
		siÉchec()
	}
	if _, err := conn.Write(acc); err != nil {
		siÉchec()
	}

	// Premier échange : INFO.
	tr1, _, err := coordrail.LireTrameTCC(conn)
	if err != nil || tr1.Opcode != coordrail.OpInfo || tr1.Sequence != 1 {
		siÉchec()
	}
	if _, err := conn.Write(
		réponseTCC(session, 1, tr1.MessageID, coordrail.OpInfo,
			[]byte("recu-go"))); err != nil {
		siÉchec()
	}

	// Appel : DEMANDE, reçu ACCEPTED, retour corrélé request_id.
	tr2, _, err := coordrail.LireTrameTCC(conn)
	if err != nil || tr2.Opcode != coordrail.OpDemande || tr2.Sequence != 2 {
		siÉchec()
	}
	if _, err := conn.Write(
		réponseTCC(session, 2, tr2.MessageID, coordrail.OpInfo,
			[]byte(`{"status":"ACCEPTED"}`))); err != nil {
		siÉchec()
	}
	if _, err := conn.Write(
		réponseTCC(session, 3, tr2.MessageID, coordrail.OpContribution,
			[]byte(`{"request_id":"r1","ok":true}`))); err != nil {
		siÉchec()
	}

	attendre(t, cmd, 30*time.Second, sortie)
	if !strings.Contains(sortie.String(), "OK") {
		t.Fatalf("client Python sans acquittement : %s", sortie.String())
	}
}

// TestSessionRéseauServeurPython : session TCP réelle, client Go minimal
// bâti sur coordrail contre le serveur Python (servir_echange).
func TestSessionRéseauServeurPython(t *testing.T) {
	jeton := jetonDémo()
	cmd := exec.Command("python3", "interop_session.py", "serveur",
		"0", hex.EncodeToString(jeton), adresseDémo)
	cmd.Dir = répertoireSpike(t)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill() }()

	lecteur := bufio.NewReader(stdout)
	ligneCh := make(chan string, 1)
	errPort := make(chan error, 1)
	go func() {
		l, err := lecteur.ReadString('\n')
		if err != nil {
			errPort <- err
			return
		}
		ligneCh <- l
	}()
	var ligne string
	select {
	case l := <-ligneCh:
		ligne = l
	case err := <-errPort:
		t.Fatalf("le serveur Python n'a pas annoncé son port : %v", err)
	case <-time.After(10 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("le serveur Python n'a pas annoncé son port en 10 s")
	}
	port, err := strconv.Atoi(strings.TrimSpace(ligne))
	if err != nil {
		t.Fatalf("port illisible : %q", ligne)
	}

	var conn net.Conn
	for i := 0; i < 30; i++ {
		conn, err = net.Dial("tcp", "127.0.0.1:"+strconv.Itoa(port))
		if err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		_ = cmd.Process.Kill()
		t.Fatalf("connexion au serveur Python : %v", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(30 * time.Second))

	// Négociation : HELLO avec secret dérivé, accord données.
	pre, err := coordrail.EncoderPreambuleV2(coordrail.PreambuleV2{
		V: 2, Machine: "machine-a", Jeton: coordrail.SecretDerive(jeton, adresseDémo),
		Cible: adresseDémo, Caps: []string{coordrail.CapAdmission},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Write(pre); err != nil {
		t.Fatal(err)
	}
	corps, err := coordrail.LireAccordV2(conn)
	if err != nil {
		t.Fatal(err)
	}
	session, err := coordrail.DécoderAccordDonnées(corps)
	if err != nil {
		t.Fatal(err)
	}

	// Échange INFO (séquence 1) puis appel DEMANDE (séquence 2) : côté
	// client, la source est 1 et la séquence est strictement croissante.
	info, err := coordrail.EncoderTrameTCC(coordrail.TrameTCC{
		Sequence: 1, MessageID: 1, SessionID: session, SourceID: 1, DestID: 0,
		Opcode: coordrail.OpInfo, Format: coordrail.FormatJSON,
		Payload: []byte(`{"info":1}`)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Write(info); err != nil {
		t.Fatal(err)
	}
	recuInfo, _, err := coordrail.LireTrameTCC(conn)
	if err != nil {
		t.Fatal(err)
	}
	if recuInfo.Opcode != coordrail.OpInfo || recuInfo.Sequence != 1 ||
		!bytes.Equal(recuInfo.SessionID, session) {
		t.Fatalf("reçu INFO inattendu : %+v", recuInfo)
	}
	demande, err := coordrail.EncoderTrameTCC(coordrail.TrameTCC{
		Sequence: 2, MessageID: 2, SessionID: session, SourceID: 1, DestID: 0,
		Opcode: coordrail.OpDemande, Format: coordrail.FormatJSON,
		Payload: []byte(`{"request_id":"r1"}`)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Write(demande); err != nil {
		t.Fatal(err)
	}
	recu, _, err := coordrail.LireTrameTCC(conn)
	if err != nil {
		t.Fatal(err)
	}
	if recu.Opcode != coordrail.OpInfo || recu.Sequence != 2 ||
		recu.MessageID != 2 || !bytes.Equal(recu.SessionID, session) {
		t.Fatalf("reçu inattendu : %+v", recu)
	}
	retour, _, err := coordrail.LireTrameTCC(conn)
	if err != nil {
		t.Fatal(err)
	}
	if retour.Opcode != coordrail.OpContribution || retour.Sequence != 3 ||
		retour.MessageID != 2 {
		t.Fatalf("retour inattendu : %+v", retour)
	}
	var m map[string]any
	if err := json.Unmarshal(retour.Payload, &m); err != nil || m["request_id"] != "r1" {
		t.Fatalf("retour non corrélé : %s", retour.Payload)
	}

	// Fermer la connexion avant d'attendre le serveur : servir_echange
	// reste en lecture tant que le client ne ferme pas.
	_ = conn.Close()
	attendre(t, cmd, 30*time.Second, &bytes.Buffer{})
}
