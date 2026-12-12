// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Test d'intégration M-COORD-AUTH-EMAIL-01 : envoyerSMTP contre un
// serveur SMTP factice en LOOPBACK avec STARTTLS (certificat
// auto-signé de test) et AUTH PLAIN. Aucun SMTP réel contacté.
package main

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// serveurSMTPFactice : dialogue SMTP minimal (EHLO/STARTTLS/AUTH/MAIL/
// RCPT/DATA/QUIT). Enregistre l'expéditeur, la preuve STARTTLS et le
// corps du message.
type serveurSMTPFactice struct {
	mu         sync.Mutex
	starttlsVu bool
	authVu     bool
	de         string
	corps      string
}

func certificatTest(t *testing.T) tls.Certificate {
	t.Helper()
	cle, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	modele := x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "localhost"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		DNSNames:     []string{"localhost"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, &modele, &modele, &cle.PublicKey, cle)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: cle}
}

func (s *serveurSMTPFactice) servir(l net.Listener, cert tls.Certificate) {
	conn, err := l.Accept()
	if err != nil {
		return
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	r := bufio.NewReader(conn)
	ecrire := func(ligne string) { _, _ = conn.Write([]byte(ligne + "\r\n")) }
	ecrire("220 localhost SMTP factice")
	for {
		ligne, err := r.ReadString('\n')
		if err != nil {
			return
		}
		ligne = strings.TrimRight(ligne, "\r\n")
		majuscule := strings.ToUpper(ligne)
		switch {
		case strings.HasPrefix(majuscule, "EHLO"), strings.HasPrefix(majuscule, "HELO"):
			ecrire("250-localhost")
			ecrire("250-STARTTLS")
			ecrire("250 AUTH PLAIN")
		case strings.HasPrefix(majuscule, "STARTTLS"):
			s.mu.Lock()
			s.starttlsVu = true
			s.mu.Unlock()
			ecrire("220 pret pour TLS")
			tlsConn := tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{cert}})
			if err := tlsConn.Handshake(); err != nil {
				return
			}
			boucleTLS(tlsConn, bufio.NewReader(tlsConn), s)
			return
		default:
			ecrire("502 commande inconnue (factice)")
		}
	}
}

// boucleTLS : dialogue post-STARTTLS (AUTH, MAIL, RCPT, DATA, QUIT).
func boucleTLS(conn net.Conn, r *bufio.Reader, s *serveurSMTPFactice) {
	ecrire := func(ligne string) { _, _ = conn.Write([]byte(ligne + "\r\n")) }
	enveloppe := ""
	var corps strings.Builder
	for {
		ligne, err := r.ReadString('\n')
		if err != nil {
			return
		}
		ligne = strings.TrimRight(ligne, "\r\n")
		majuscule := strings.ToUpper(ligne)
		switch {
		case strings.HasPrefix(majuscule, "AUTH"):
			s.mu.Lock()
			s.authVu = true
			s.mu.Unlock()
			ecrire("235 authentifie")
		case strings.HasPrefix(majuscule, "MAIL FROM:"):
			enveloppe = ligne
			ecrire("250 ok")
		case strings.HasPrefix(majuscule, "RCPT TO:"):
			ecrire("250 ok")
		case majuscule == "DATA":
			ecrire("354 fin par .")
			for {
				l, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if strings.TrimRight(l, "\r\n") == "." {
					break
				}
				corps.WriteString(l)
			}
			s.mu.Lock()
			s.de = enveloppe
			s.corps = corps.String()
			s.mu.Unlock()
			ecrire("250 recu")
		case strings.HasPrefix(majuscule, "QUIT"):
			ecrire("221 fermeture")
			return
		default:
			ecrire("250 ok")
		}
	}
}

// TestEnvoyerSMTPFactice : le courriel part en STARTTLS + AUTH PLAIN,
// le lien et la durée de validité sont dans le corps.
func TestEnvoyerSMTPFactice(t *testing.T) {
	// Harnais uniquement : certificat auto-signé du serveur factice.
	auparavant := configTLSStartTLS
	configTLSStartTLS = func(string) *tls.Config { return &tls.Config{InsecureSkipVerify: true} }
	defer func() { configTLSStartTLS = auparavant }()
	t.Setenv("COORD_SMTP_CLE", "mot-de-passe-factice")
	srv := &serveurSMTPFactice{}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	cert := certificatTest(t)
	go srv.servir(l, cert)

	_, port, _ := net.SplitHostPort(l.Addr().String())
	portNum, _ := strconv.Atoi(port)
	cfg := emailConf{
		Activer:         true,
		SMTPHote:        "127.0.0.1",
		SMTPPort:        portNum,
		SMTPUtilisateur: "expediteur@anhydra.fr",
		Expediteur:      "COORD <expediteur@anhydra.fr>",
		URLBase:         "https://coord.anhydra.fr",
		DureeJetonMin:   15,
	}
	err = envoyerSMTP(cfg, courrielLien{adresse: "dest@example.fr", jeton: "JETON123"})
	if err != nil {
		t.Fatalf("envoi SMTP factice échoué : %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		srv.mu.Lock()
		fini := srv.corps != ""
		srv.mu.Unlock()
		if fini {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	srv.mu.Lock()
	defer srv.mu.Unlock()
	if !srv.starttlsVu {
		t.Fatal("STARTTLS non négocié")
	}
	if !srv.authVu {
		t.Fatal("AUTH PLAIN absent")
	}
	if !strings.Contains(srv.corps, "https://coord.anhydra.fr/api/auth/email/valider?j=JETON123") {
		t.Fatalf("lien absent du message : %q", srv.corps)
	}
	if !strings.Contains(srv.corps, "15 minutes") {
		t.Fatal("durée de validité absente du message")
	}
	if srv.de != "MAIL FROM:<expediteur@anhydra.fr>" {
		t.Fatalf("l'enveloppe doit contenir l'adresse NUE sans libellé : %q", srv.de)
	}
	if !strings.Contains(srv.corps, "From: COORD <expediteur@anhydra.fr>") {
		t.Fatalf("le libellé doit rester dans l'en-tête From : %q", srv.corps)
	}
}

// TestEnvoyerSMTPSansCle : fail-closed — sans COORD_SMTP_CLE, aucun
// envoi, aucune tentative réseau.
func TestEnvoyerSMTPSansCle(t *testing.T) {
	os.Unsetenv("COORD_SMTP_CLE")
	defer os.Setenv("COORD_SMTP_CLE", "cle-smtp-de-test")
	cfg := emailConf{SMTPHote: "127.0.0.1", SMTPPort: 1,
		SMTPUtilisateur: "u@example.fr", Expediteur: "u@example.fr"}
	if err := envoyerSMTP(cfg, courrielLien{adresse: "d@example.fr", jeton: "J"}); err == nil {
		t.Fatal("envoi accepté sans COORD_SMTP_CLE")
	}
}
