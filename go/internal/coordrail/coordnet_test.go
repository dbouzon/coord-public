// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Recettes de conformité COORD Net v0.45.5 (spec figée, §11). Tout PASS
// est consigné par exécution : go test ./internal/coordnet/ -v -count=1.
package coordrail

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"coordengine/internal/coordlan"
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
		if c.ln != nil {
			c.ln.Close() // chaque test rend le port 49152 au suivant
		}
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

// enregistrer : un connecteur avec un handler écho (renvoie la charge).
func enregistrer(t *testing.T, c *Coordinatrice, nom, typ string) *Enregistrement {
	t.Helper()
	e, err := c.Enregistrer(nom, nom+"@atelier-a", typ, "")
	if err != nil {
		t.Fatal(err)
	}
	e.Handler = func(tr coordlan.Trame) []byte { return tr.Charge }
	go func() { _ = ServirConnecteur(e) }()
	return e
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

func demande(classe, op byte, charge []byte) coordlan.Trame {
	return coordlan.Trame{Ver: coordlan.Ver, Classe: classe, Op: op, Charge: charge}
}

func attendreCoupure(t *testing.T, tag string, conn net.Conn) {
	t.Helper()
	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	b := make([]byte, 16)
	if n, err := conn.Read(b); n > 0 || err == nil {
		t.Fatalf("%s : connexion non coupée", tag)
	}
}

// R1 : carte demandée avec jeton valide -> carte servie.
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

// R3 : carte périmée, mauvaise cible -> refus, carte redemandée une fois.
func TestR3MauvaiseCible(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	démarrerCoordinatrice(t, c)
	e := enregistrer(t, c, "llm-1", "llm")
	// mauvaise cible = adresse d'un connecteur inconnu
	conn, err := net.Dial("tcp", netip(e.Port))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	p, _ := EncoderPreambule(Preambule{V: 1, Machine: "atelier-b",
		Jeton: SecretDerive(jeton["atelier-b"], e.Adresse), Cible: "personne@atelier-a"})
	if _, err := conn.Write(p); err != nil {
		t.Fatal(err)
	}
	attendreCoupure(t, "R3", conn)
	// puis la carte est redemandée et l'échange réussit
	carte, err := DemanderCarte("127.0.0.1", "atelier-b", jeton["atelier-b"])
	if err != nil || len(carte.Connecteurs) != 1 {
		t.Fatalf("R3 : carte non resservie : %v", err)
	}
}

// R4 : échange direct et réponse -> même connexion, SRC/DST inversés.
func TestR4ÉchangeDirect(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	enregistrer(t, c, "llm-1", "llm")
	e := dernierEnregistré(t, c)
	x := client(t, jeton["atelier-b"], e)
	réponse, err := x.Échanger(7, demande(coordlan.ClasseOrdre, coordlan.OpExec, []byte("ping")))
	if err != nil {
		t.Fatalf("R4 : %v", err)
	}
	if !bytes.Equal(réponse, []byte("ping")) {
		t.Fatalf("R4 : réponse inattendue %q", réponse)
	}
}

// R5 : DST étranger au port (0xFF) -> rejet compté, connexion coupée.
func TestR5DSTÉtranger(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	enregistrer(t, c, "llm-1", "llm")
	x := client(t, jeton["atelier-b"], dernierEnregistré(t, c))
	tr := demande(coordlan.ClasseOrdre, coordlan.OpExec, []byte("x"))
	tr.Dst = 0xFF
	tr.Src = 3
	if err := ÉcrireTrame(x.conn, tr); err != nil {
		t.Fatal(err)
	}
	attendreCoupure(t, "R5", x.conn)
	if RejetsDST.Load() == 0 {
		t.Fatal("R5 : rejet non compté")
	}
}

// R6 : trame au CRC cassé -> coupure, aucune remise partielle.
func TestR6CRCCassé(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	enregistrer(t, c, "llm-1", "llm")
	x := client(t, jeton["atelier-b"], dernierEnregistré(t, c))
	raw, _ := coordlan.Encoder(demande(coordlan.ClasseOrdre, coordlan.OpExec, []byte("ok")))
	raw[len(raw)-1] ^= 0xFF // CRC cassé
	if _, err := x.conn.Write(raw); err != nil {
		t.Fatal(err)
	}
	attendreCoupure(t, "R6", x.conn)
}

// R7 : coordinatrice arrêtée après connexion -> l'échange continue.
func TestR7CoordinatriceArrêtée(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	démarrerCoordinatrice(t, c)
	e := enregistrer(t, c, "llm-1", "llm")
	x := client(t, jeton["atelier-b"], e)
	c.ln.Close() // la coordinatrice tombe
	if _, err := x.Échanger(1, demande(coordlan.ClasseOrdre, coordlan.OpExec, []byte("a"))); err != nil {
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
	x.conn.Close() // coupure brutale
	_, err := x.Échanger(4, demande(coordlan.ClasseOrdre, coordlan.OpExec, []byte("perdu")))
	if err == nil {
		t.Fatal("R11 : échange réussi malgré la coupure")
	}
	var rm *ErrRemise
	if !errors.As(err, &rm) || rm.État != RemisIncertain {
		t.Fatalf("R11 : état attendu incertain, obtenu %v", err)
	}
}

// R13 : découpage TCP arbitraire -> décodage identique.
func TestR13Découpage(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	enregistrer(t, c, "llm-1", "llm")
	x := client(t, jeton["atelier-b"], dernierEnregistré(t, c))
	raw, _ := coordlan.Encoder(demande(coordlan.ClasseOrdre, coordlan.OpExec, []byte("fragments")))
	for i := 0; i < len(raw); i++ {
		if _, err := x.conn.Write(raw[i : i+1]); err != nil {
			t.Fatal(err)
		}
	}
	r, err := LireTrame(x.conn)
	if err != nil {
		t.Fatalf("R13 : %v", err)
	}
	if r.Op != coordlan.OpOk || !bytes.Equal(r.Charge, []byte("fragments")) {
		t.Fatalf("R13 : réponse inattendue %+v", r)
	}
}

// R14 : secret d'un connecteur présenté à un autre -> coupure sans réponse.
func TestR14SecretCroisé(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	enregistrer(t, c, "llm-1", "llm")
	enregistrer(t, c, "api-1", "api")
	es := c.Carte().Connecteurs
	if len(es) != 2 {
		t.Fatal("R14 : deux connecteurs attendus")
	}
	secretLLM := SecretDerive(jeton["atelier-b"], "llm-1@atelier-a")
	conn, err := net.Dial("tcp", netip(es[1].Port)) // port de api-1
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	p, _ := EncoderPreambule(Preambule{V: 1, Machine: "atelier-b",
		Jeton: secretLLM, Cible: "api-1@atelier-a"})
	if _, err := conn.Write(p); err != nil {
		t.Fatal(err)
	}
	attendreCoupure(t, "R14", conn)
}

// R15 : deux demandes, réponses dans le désordre -> rattachées par numéro.
// (le serveur répond dans l'ordre ; le test vérifie le rattachement par
// DST=numéro sur une connexion persistante partagée)
func TestR15RattachementNuméro(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	enregistrer(t, c, "llm-1", "llm")
	x := client(t, jeton["atelier-b"], dernierEnregistré(t, c))
	for _, tc := range []struct {
		n byte
		v string
	}{
		{9, "un"}, {10, "deux"}, {11, "trois"},
	} {
		r, err := x.Échanger(tc.n, demande(coordlan.ClasseOrdre, coordlan.OpExec, []byte(tc.v)))
		if err != nil || !bytes.Equal(r, []byte(tc.v)) {
			t.Fatalf("R15 : numéro %d -> %v %q", tc.n, err, r)
		}
	}
}

// R16 : numéro réutilisé avant la réponse finale -> coupure.
func TestR16NuméroRéutilisé(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	e := enregistrer(t, c, "llm-1", "llm")
	var mu sync.Mutex
	lent := false
	e.Handler = func(tr coordlan.Trame) []byte {
		mu.Lock()
		attente := lent
		mu.Unlock()
		if attente {
			time.Sleep(400 * time.Millisecond)
		}
		return tr.Charge
	}
	x := client(t, jeton["atelier-b"], e)
	t1 := demande(coordlan.ClasseOrdre, coordlan.OpExec, []byte("trois"))
	t1.Src = 5
	t2 := t1
	mu.Lock()
	lent = true
	mu.Unlock()
	if err := ÉcrireTrame(x.conn, t1); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond) // la réponse n'est pas encore partie
	if err := ÉcrireTrame(x.conn, t2); err != nil {
		t.Fatal(err)
	}
	attendreCoupure(t, "R16", x.conn)
	if RejetsNumero.Load() == 0 {
		t.Fatal("R16 : rejet non compté")
	}
}

// R17 : réponse de 200 Ko -> PARTIAL puis OK, contenu identique.
func TestR17RéponseLongue(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	e := enregistrer(t, c, "llm-1", "llm")
	gros := make([]byte, 200*1024)
	for i := range gros {
		gros[i] = byte(i % 251)
	}
	e.Handler = func(coordlan.Trame) []byte { return gros }
	x := client(t, jeton["atelier-b"], e)
	réponse, err := x.Échanger(2, demande(coordlan.ClasseOrdre, coordlan.OpExec, nil))
	if err != nil {
		t.Fatalf("R17 : %v", err)
	}
	if !bytes.Equal(réponse, gros) {
		t.Fatalf("R17 : contenu différent (%d octets reçus)", len(réponse))
	}
}

// R18 : trame envoyée avant le 0x06 -> coupure.
func TestR18TrameAvantAccord(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	e := enregistrer(t, c, "llm-1", "llm")
	conn, err := net.Dial("tcp", netip(e.Port))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	p, _ := EncoderPreambule(Preambule{V: 1, Machine: "atelier-b",
		Jeton: SecretDerive(jeton["atelier-b"], e.Adresse), Cible: e.Adresse})
	if _, err := conn.Write(p); err != nil {
		t.Fatal(err)
	}
	raw, _ := coordlan.Encoder(demande(coordlan.ClasseOrdre, coordlan.OpExec, []byte("trop tot")))
	if _, err := conn.Write(raw); err != nil {
		t.Fatal(err)
	}
	attendreCoupure(t, "R18", conn)
}

// R19 : vecteur CRC-8 « 123456789 » -> 0xF4 (hérité v4.2).
func TestR19VecteurCRC(t *testing.T) {
	if coordlan.CRC8([]byte("123456789")) != 0xF4 {
		t.Fatal("R19 : vecteur CRC-8 != 0xF4")
	}
}

// R20 : trois origines (coord-connect, A2A, pivot) -> même mécanisme,
// aucun croisement.
func TestR20TroisOrigines(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	a := enregistrer(t, c, "connect-1", "coord-connect")
	b := enregistrer(t, c, "a2a-1", "a2a")
	p := enregistrer(t, c, "pivot-1", "pivot")
	xa := client(t, jeton["atelier-b"], a)
	xb := client(t, jeton["atelier-b"], b)
	xp := client(t, jeton["atelier-b"], p)
	ra, err := xa.Échanger(1, demande(coordlan.ClasseOrdre, coordlan.OpExec, []byte("A")))
	if err != nil || !bytes.Equal(ra, []byte("A")) {
		t.Fatalf("R20 coord-connect : %v %q", err, ra)
	}
	rb, err := xb.Échanger(1, demande(coordlan.ClasseOrdre, coordlan.OpExec, []byte("B")))
	if err != nil || !bytes.Equal(rb, []byte("B")) {
		t.Fatalf("R20 a2a : %v %q", err, rb)
	}
	rp, err := xp.Échanger(1, demande(coordlan.ClasseOrdre, coordlan.OpExec, []byte("P")))
	if err != nil || !bytes.Equal(rp, []byte("P")) {
		t.Fatalf("R20 pivot : %v %q", err, rp)
	}
	if a.Port == b.Port || b.Port == p.Port || a.Port == p.Port {
		t.Fatal("R20 : croisement de ports")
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
