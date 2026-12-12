// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package clrc6

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"math/big"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// autoriteTest : CA ephemere generee dans le banc, jamais dans le depot.
type autoriteTest struct {
	cert   tls.Certificate
	priv   *ecdsa.PrivateKey
	pool   *x509.CertPool
	modele x509.Certificate
}

// nouvelleAutorite : CA de test.
func nouvelleAutorite(t *testing.T) *autoriteTest {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("cle CA: %v", err)
	}
	modele := x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "ca-test-clrc6"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, &modele, &modele, &priv.PublicKey, priv)
	if err != nil {
		t.Fatalf("cert CA: %v", err)
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("parse CA: %v", err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	return &autoriteTest{cert: tls.Certificate{Certificate: [][]byte{der}, PrivateKey: priv}, priv: priv, pool: pool, modele: modele}
}

// certificatTest : certificat ephemere signe par la CA, CN donne,
// serveur (SAN 127.0.0.1) ou client.
func (a *autoriteTest) certificatTest(t *testing.T, cn string, serveur bool) tls.Certificate {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("cle: %v", err)
	}
	modele := x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: cn},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	if serveur {
		modele.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
		modele.IPAddresses = []net.IP{net.ParseIP("127.0.0.1")}
	}
	caLeaf, _ := x509.ParseCertificate(a.cert.Certificate[0])
	der, err := x509.CreateCertificate(rand.Reader, &modele, caLeaf, &priv.PublicKey, a.priv)
	if err != nil {
		t.Fatalf("cert: %v", err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: priv}
}

// bancDistant : profil distant demarre sur 127.0.0.1:0 avec un
// participant autorise, handler a compteur, journal.
type bancDistant struct {
	p      *ProfilDistant
	j      *Journal
	addr   string
	appels atomic.Int64
	cert   tls.Certificate
	secret []byte
}

// nouveauBancDistant : demarre le serveur TLS mutuel de test.
func nouveauBancDistant(t *testing.T, reponse string) *bancDistant {
	t.Helper()
	ca := nouvelleAutorite(t)
	certServeur := ca.certificatTest(t, "hub-test", true)
	certClient := ca.certificatTest(t, "participant-1", false)
	j := NewJournal()
	b := &bancDistant{j: j, cert: certClient, secret: []byte("secret-hmac-participant-1")}
	p, err := NewProfilDistant("127.0.0.1:0", map[string][]byte{"participant-1": b.secret}, certServeur, ca.pool, func(op Opcode, e *Enveloppe) ([]byte, error) {
		b.appels.Add(1)
		if reponse == "" {
			return nil, nil
		}
		return []byte(reponse), nil
	}, j, func() time.Time { return time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC) })
	if err != nil {
		t.Fatalf("NewProfilDistant: %v", err)
	}
	if err := p.Demarrer(); err != nil {
		t.Fatalf("Demarrer: %v", err)
	}
	b.p = p
	b.addr = p.AddrLocale()
	if b.addr == "" {
		t.Fatalf("adresse locale indisponible")
	}
	t.Cleanup(p.Fermer)
	return b
}

// dialClient : connexion TLS 1.3 mutuelle du participant autorise.
func (b *bancDistant) dialClient(t *testing.T) *tls.Conn {
	t.Helper()
	conn, err := tls.Dial("tcp", b.addr, &tls.Config{
		MinVersion:         tls.VersionTLS13,
		Certificates:       []tls.Certificate{b.cert},
		RootCAs:            nil,
		ServerName:         "127.0.0.1",
		InsecureSkipVerify: true, // banc : certificat ephemere auto-signe
	})
	if err != nil {
		t.Fatalf("dial TLS: %v", err)
	}
	return conn
}

// messageDistant : enveloppe distante signee (k calcule comme le sidecar).
func messageDistant(op Opcode, m *string, p string, q uint64) (*Enveloppe, []byte, error) {
	e := &Enveloppe{
		M:       m,
		P:       []byte(p),
		V:       VersionEnveloppe,
		S:       "01ARZ3NDEKTSV4RRFFQ69G5FAV",
		I:       "participant-1",
		Q:       q,
		Distant: true,
	}
	e.K = base64URLEncode(hmacDistant([]byte("secret-hmac-participant-1"), DirectionEntrante, op, e))
	corps, err := encoderEnveloppeDistante(e)
	return e, corps, err
}

// envoyer : ecrit un message distant sur la session.
func envoyer(conn net.Conn, op Opcode, m *string, p string, q uint64) error {
	_, corps, err := messageDistant(op, m, p, q)
	if err != nil {
		return err
	}
	return EcrireTrame(conn, op, corps)
}

// lireReponse : lit et verifie (HMAC sortant temps constant) une reponse.
func lireReponse(t *testing.T, conn net.Conn, secret []byte) (*Enveloppe, Opcode) {
	t.Helper()
	conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	tr, err := LireTrame(conn)
	if err != nil {
		t.Fatalf("LireTrame reponse: %v", err)
	}
	e, err := DecodeEnveloppe(tr.Corps, true)
	if err != nil {
		t.Fatalf("DecodeEnveloppe reponse: %v", err)
	}
	mac, err := base64URL(e.K)
	if err != nil {
		t.Fatalf("k illisible: %v", err)
	}
	if !hmac.Equal(mac, hmacDistant(secret, DirectionSortante, tr.Opcode, e)) {
		t.Fatalf("HMAC sortant invalide")
	}
	return e, tr.Opcode
}

func TestHMACDistant(t *testing.T) {
	secret := []byte("secret-participant")
	e, _, _ := messageDistant(OpPresenceObs, nil, `{"t":"hello"}`, 1)
	mac := hmacDistant(secret, DirectionEntrante, OpPresenceObs, e)
	if len(mac) != 32 {
		t.Fatalf(" HMAC-SHA-256 attendu 32 octets, %d", len(mac))
	}
	enc := base64URLEncode(mac)
	if strings.Contains(enc, "=") || strings.Contains(enc, "+") || strings.Contains(enc, "/") {
		t.Fatalf("base64url sans padding attendu: %s", enc)
	}
	// direction change → mac change
	if hmac.Equal(mac, hmacDistant(secret, DirectionSortante, OpPresenceObs, e)) {
		t.Fatalf("direction non prise en compte")
	}
	// k n'entre jamais dans le mac : changer k ne change rien
	kAvant := e.K
	e.K = "AAAA"
	if !hmac.Equal(mac, hmacDistant(secret, DirectionEntrante, OpPresenceObs, e)) {
		t.Fatalf("k ne doit pas entrer dans le HMAC")
	}
	e.K = kAvant
	// secret different → mac different
	if hmac.Equal(mac, hmacDistant([]byte("autre"), DirectionEntrante, OpPresenceObs, e)) {
		t.Fatalf("secret non pris en compte")
	}
}

func TestSessionDistanteEchange(t *testing.T) {
	b := nouveauBancDistant(t, `{"t":"snapshot","event_id":1}`)
	conn := b.dialClient(t)
	defer conn.Close()
	m := "M-1"
	if err := envoyer(conn, OpPresenceObs, &m, `{"t":"hello"}`, 1); err != nil {
		t.Fatalf("envoi q=1: %v", err)
	}
	e, _ := lireReponse(t, conn, b.secret)
	if e.Q != 1 || !strings.Contains(string(e.P), "snapshot") {
		t.Fatalf("reponse inattendue: %+v", e)
	}
	// HB n'avance pas q
	if _, err := conn.Write([]byte{byte(OpHB)}); err != nil {
		t.Fatalf("HB: %v", err)
	}
	if err := envoyer(conn, OpPresenceObs, &m, `{"t":"announce","participant":"p"}`, 2); err != nil {
		t.Fatalf("envoi q=2: %v", err)
	}
	e2, _ := lireReponse(t, conn, b.secret)
	if e2.Q != 2 {
		t.Fatalf("q=2 attendu: %d", e2.Q)
	}
	if b.appels.Load() != 2 {
		t.Fatalf("handler appele %d fois, attendu 2", b.appels.Load())
	}
}

func TestSessionDistanteRejeuIdentique(t *testing.T) {
	b := nouveauBancDistant(t, `{"t":"ok"}`)
	conn := b.dialClient(t)
	defer conn.Close()
	if err := envoyer(conn, OpPresenceObs, nil, `{"t":"hello"}`, 1); err != nil {
		t.Fatalf("envoi: %v", err)
	}
	lireReponse(t, conn, b.secret)
	// doublon (i, q) a contenu identique : reponse deja enregistree, effet non rejoue
	if err := envoyer(conn, OpPresenceObs, nil, `{"t":"hello"}`, 1); err != nil {
		t.Fatalf("renvoi: %v", err)
	}
	e, _ := lireReponse(t, conn, b.secret)
	if !strings.Contains(string(e.P), "ok") {
		t.Fatalf("reponse enregistree attendue: %s", e.P)
	}
	if b.appels.Load() != 1 {
		t.Fatalf("effet rejoue: %d appels", b.appels.Load())
	}
	// la sequence continue normalement
	if err := envoyer(conn, OpPresenceObs, nil, `{"t":"announce","participant":"p"}`, 2); err != nil {
		t.Fatalf("envoi q=2: %v", err)
	}
	lireReponse(t, conn, b.secret)
	if b.appels.Load() != 2 {
		t.Fatalf("q=2 non traite: %d appels", b.appels.Load())
	}
}

func TestSessionDistanteRejeuDifferent(t *testing.T) {
	b := nouveauBancDistant(t, `{"t":"ok"}`)
	conn := b.dialClient(t)
	defer conn.Close()
	if err := envoyer(conn, OpPresenceObs, nil, `{"t":"hello"}`, 1); err != nil {
		t.Fatalf("envoi: %v", err)
	}
	lireReponse(t, conn, b.secret)
	// doublon a contenu different : rejeu, fermeture
	if err := envoyer(conn, OpPresenceObs, nil, `{"t":"announce","participant":"p"}`, 1); err != nil {
		t.Fatalf("renvoi: %v", err)
	}
	conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, err := LireTrame(conn); err == nil {
		t.Fatalf("session fermee attendue (rejeu)")
	}
	trouve := false
	for _, l := range b.j.Lignes() {
		if strings.Contains(l, "session_distante_rejet") && strings.Contains(l, "E_REPLAY") {
			trouve = true
		}
	}
	if !trouve {
		t.Fatalf("rejeu non audite")
	}
}

func TestSessionDistanteEcartSequence(t *testing.T) {
	b := nouveauBancDistant(t, `{"t":"ok"}`)
	conn := b.dialClient(t)
	defer conn.Close()
	// ecart : q=3 sans q=1 ni q=2 → rejet puis fermeture
	if err := envoyer(conn, OpPresenceObs, nil, `{"t":"hello"}`, 3); err != nil {
		t.Fatalf("envoi: %v", err)
	}
	conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, err := LireTrame(conn); err == nil {
		t.Fatalf("session fermee attendue (ecart)")
	}
	trouve := false
	for _, l := range b.j.Lignes() {
		if strings.Contains(l, "session_distante_rejet") && strings.Contains(l, "E_SEQ_GAP") {
			trouve = true
		}
	}
	if !trouve {
		t.Fatalf("ecart non audite")
	}
}

func TestSessionDistanteMauvaisHMAC(t *testing.T) {
	b := nouveauBancDistant(t, `{"t":"ok"}`)
	conn := b.dialClient(t)
	defer conn.Close()
	e := &Enveloppe{P: []byte(`{"t":"hello"}`), V: 6, S: "01ARZ3NDEKTSV4RRFFQ69G5FAV", I: "participant-1", Q: 1, Distant: true}
	e.K = base64URLEncode(hmacDistant([]byte("mauvais-secret"), DirectionEntrante, OpPresenceObs, e))
	corps, err := encoderEnveloppeDistante(e)
	if err != nil {
		t.Fatalf("encoder: %v", err)
	}
	if err := EcrireTrame(conn, OpPresenceObs, corps); err != nil {
		t.Fatalf("EcrireTrame: %v", err)
	}
	conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, err := LireTrame(conn); err == nil {
		t.Fatalf("session fermee attendue (HMAC invalide)")
	}
	trouve := false
	for _, l := range b.j.Lignes() {
		if strings.Contains(l, "session_distante_rejet") && strings.Contains(l, "E_AUTH") {
			trouve = true
		}
	}
	if !trouve {
		t.Fatalf("HMAC invalide non audite")
	}
}

func TestSessionDistanteIdentiteChangee(t *testing.T) {
	b := nouveauBancDistant(t, `{"t":"ok"}`)
	conn := b.dialClient(t)
	defer conn.Close()
	if err := envoyer(conn, OpPresenceObs, nil, `{"t":"hello"}`, 1); err != nil {
		t.Fatalf("envoi: %v", err)
	}
	lireReponse(t, conn, b.secret)
	// meme session, i different : refuse
	e := &Enveloppe{P: []byte(`{"t":"hello"}`), V: 6, S: "01ARZ3NDEKTSV4RRFFQ69G5FAV", I: "participant-2", Q: 2, Distant: true}
	e.K = base64URLEncode(hmacDistant(b.secret, DirectionEntrante, OpPresenceObs, e))
	corps, _ := encoderEnveloppeDistante(e)
	if err := EcrireTrame(conn, OpPresenceObs, corps); err != nil {
		t.Fatalf("EcrireTrame: %v", err)
	}
	conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, err := LireTrame(conn); err == nil {
		t.Fatalf("session fermee attendue (identite changee)")
	}
}

func TestSessionDistanteSansCertificat(t *testing.T) {
	b := nouveauBancDistant(t, `{"t":"ok"}`)
	conn, err := tls.Dial("tcp", b.addr, &tls.Config{
		MinVersion:         tls.VersionTLS13,
		InsecureSkipVerify: true,
	})
	if err != nil {
		return // rejet des la poignee de main : comportement attendu
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := conn.Write([]byte{byte(OpHB)}); err == nil {
		if _, err2 := conn.Read(make([]byte, 1)); err2 == nil {
			t.Fatalf("connexion sans certificat client ne doit pas aboutir")
		}
	}
}

func TestProfilDistantConfigInvalide(t *testing.T) {
	ca := nouvelleAutorite(t)
	cert := ca.certificatTest(t, "hub", true)
	if _, err := NewProfilDistant("", nil, cert, ca.pool, func(op Opcode, e *Enveloppe) ([]byte, error) { return nil, nil }, nil, nil); !errors.Is(err, ErrProfile) {
		t.Fatalf("adresse vide: %v", err)
	}
	if _, err := NewProfilDistant("127.0.0.1:0", nil, cert, ca.pool, nil, nil, nil); !errors.Is(err, ErrProfile) {
		t.Fatalf("traiteur nil: %v", err)
	}
	if _, err := NewProfilDistant("127.0.0.1:0", map[string][]byte{}, cert, ca.pool, func(op Opcode, e *Enveloppe) ([]byte, error) { return nil, nil }, nil, nil); !errors.Is(err, ErrProfile) {
		t.Fatalf("secrets vides: %v", err)
	}
}

func TestULIDDistant(t *testing.T) {
	u := ulidDistant(time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC))
	if len(u) != 26 {
		t.Fatalf("ULID 26 caracteres attendu: %d", len(u))
	}
	u2 := ulidDistant(time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC))
	if u == u2 {
		t.Fatalf("alea ULID absent")
	}
}
