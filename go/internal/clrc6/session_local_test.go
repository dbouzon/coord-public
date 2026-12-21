// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

//go:build linux

package clrc6

import (
	"io"
	"net"
	"os"
	"testing"
	"time"
)

// nouveauProfilTest : profil local sur socket temporaire, autorisant
// l'UID (ou le GID) du processus de test.
func nouveauProfilTest(t *testing.T, uid, gid bool) (*ProfilLocal, *Journal, string) {
	t.Helper()
	var uids, gids []int
	if uid {
		uids = []int{os.Getuid()}
	}
	if gid {
		gids = []int{os.Getgid()}
	}
	j := NewJournal()
	chemin := t.TempDir() + "/rail.sock"
	p, err := NewProfilLocal(chemin, uids, gids, j, func(tr Trame) (Trame, error) {
		return Trame{Opcode: tr.Opcode, Corps: tr.Corps}, nil
	})
	if err != nil {
		t.Fatalf("NewProfilLocal: %v", err)
	}
	if err := p.Demarrer(); err != nil {
		t.Fatalf("Demarrer: %v", err)
	}
	t.Cleanup(p.Fermer)
	return p, j, chemin
}

// dialer : connexion cliente avec delai borne.
func dialer(t *testing.T, chemin string) net.Conn {
	t.Helper()
	conn, err := net.Dial("unix", chemin)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	return conn
}

// attendreFermeture : echec de lecture = socket fermee par le serveur.
func attendreFermeture(t *testing.T, conn net.Conn) {
	t.Helper()
	conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, err := conn.Read(make([]byte, 1)); err == nil {
		t.Fatalf("lecture attendue en erreur (socket fermee), octet recu")
	}
}

func TestSessionLocaleUIDAutorise(t *testing.T) {
	skipSiNonLinux(t)
	_, j, chemin := nouveauProfilTest(t, true, false)
	conn := dialer(t, chemin)
	defer conn.Close()
	// HB : battement, sans effet
	if _, err := conn.Write([]byte{byte(OpHB)}); err != nil {
		t.Fatalf("HB: %v", err)
	}
	// trame ordinaire avec corps, echo attendu
	if err := EcrireTrame(conn, OpPresenceObs, []byte(`{"hello":1}`)); err != nil {
		t.Fatalf("EcrireTrame: %v", err)
	}
	rep, err := LireTrame(conn)
	if err != nil {
		t.Fatalf("LireTrame reponse: %v", err)
	}
	if rep.HB || rep.Opcode != OpPresenceObs || string(rep.Corps) != `{"hello":1}` {
		t.Fatalf("reponse inattendue: %+v", rep)
	}
	// journal : ouverture + arret au moins
	if len(j.Lignes()) < 1 {
		t.Fatalf("ouverture de session non auditee")
	}
}

func TestSessionLocaleGIDAutorise(t *testing.T) {
	skipSiNonLinux(t)
	_, _, chemin := nouveauProfilTest(t, false, true)
	conn := dialer(t, chemin)
	defer conn.Close()
	if err := EcrireTrame(conn, OpMissionDec, []byte(`{}`)); err != nil {
		t.Fatalf("EcrireTrame: %v", err)
	}
	conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, err := LireTrame(conn); err != nil {
		t.Fatalf("session GID refusee: %v", err)
	}
}

func TestSessionLocaleRefusEAuth(t *testing.T) {
	// listes vides : personne n'est autorise (fail-closed)
	_, j, chemin := nouveauProfilTestVide(t)
	conn := dialer(t, chemin)
	defer conn.Close()
	attendreFermeture(t, conn)
	if len(j.Lignes()) == 0 {
		t.Fatalf("refus non audite")
	}
	trouve := false
	for _, l := range j.Lignes() {
		if contient(l, "session_locale_refus") && contient(l, "E_AUTH") {
			trouve = true
		}
	}
	if !trouve {
		t.Fatalf("entree session_locale_refus E_AUTH absente")
	}
}

func TestSessionLocaleTrameInvalide(t *testing.T) {
	skipSiNonLinux(t)
	_, j, chemin := nouveauProfilTest(t, true, false)
	conn := dialer(t, chemin)
	defer conn.Close()
	// premier octet non marqueur ni HB : E_FRAME, fermeture
	if _, err := conn.Write([]byte{0xFF}); err != nil {
		t.Fatalf("write: %v", err)
	}
	attendreFermeture(t, conn)
	trouve := false
	for _, l := range j.Lignes() {
		if contient(l, "session_locale_trame_invalide") && contient(l, "E_FRAME") {
			trouve = true
		}
	}
	if !trouve {
		t.Fatalf("entree trame_invalide E_FRAME absente")
	}
}

func TestSessionLocaleErreurTraiteur(t *testing.T) {
	skipSiNonLinux(t)
	j := NewJournal()
	chemin := t.TempDir() + "/rail.sock"
	p, err := NewProfilLocal(chemin, []int{os.Getuid()}, nil, j, func(tr Trame) (Trame, error) {
		return Trame{}, ErrPayload
	})
	if err != nil {
		t.Fatalf("NewProfilLocal: %v", err)
	}
	if err := p.Demarrer(); err != nil {
		t.Fatalf("Demarrer: %v", err)
	}
	defer p.Fermer()
	conn := dialer(t, chemin)
	defer conn.Close()
	if err := EcrireTrame(conn, OpPresenceObs, []byte(`{}`)); err != nil {
		t.Fatalf("EcrireTrame: %v", err)
	}
	attendreFermeture(t, conn)
	trouve := false
	for _, l := range j.Lignes() {
		if contient(l, "session_locale_erreur") && contient(l, "E_PAYLOAD") {
			trouve = true
		}
	}
	if !trouve {
		t.Fatalf("entree session_locale_erreur E_PAYLOAD absente")
	}
}

func TestSessionLocaleFermer(t *testing.T) {
	skipSiNonLinux(t)
	p, _, chemin := nouveauProfilTest(t, true, false)
	p.Fermer()
	if _, err := net.Dial("unix", chemin); err == nil {
		t.Fatalf("connexion acceptee apres Fermer")
	}
	p.Fermer() // idempotent
}

func TestProfilLocalConfigInvalide(t *testing.T) {
	if _, err := NewProfilLocal("", nil, nil, nil, func(tr Trame) (Trame, error) { return Trame{}, nil }); err != ErrProfile {
		t.Fatalf("chemin vide: %v attendu E_PROFILE", err)
	}
	if _, err := NewProfilLocal("/tmp/x.sock", nil, nil, nil, nil); err != ErrProfile {
		t.Fatalf("traiteur nil: %v attendu E_PROFILE", err)
	}
	p, _ := NewProfilLocal("/tmp/x.sock", []int{1}, nil, nil, func(tr Trame) (Trame, error) { return Trame{}, nil })
	if err := p.Demarrer(); err != nil {
		t.Fatalf("Demarrer: %v", err)
	}
	defer p.Fermer()
	if err := p.Demarrer(); err != ErrState {
		t.Fatalf("double Demarrer: %v attendu E_STATE", err)
	}
}

func TestSessionLocaleHBSeul(t *testing.T) {
	skipSiNonLinux(t)
	_, _, chemin := nouveauProfilTest(t, true, false)
	conn := dialer(t, chemin)
	defer conn.Close()
	for i := 0; i < 5; i++ {
		if _, err := conn.Write([]byte{byte(OpHB)}); err != nil {
			t.Fatalf("HB %d: %v", i, err)
		}
	}
	// la session reste ouverte : une trame ordinaire repond encore
	if err := EcrireTrame(conn, OpCritObs, []byte(`{}`)); err != nil {
		t.Fatalf("EcrireTrame: %v", err)
	}
	conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, err := LireTrame(conn); err != nil {
		t.Fatalf("session fermee par des HB: %v", err)
	}
	_, _ = io.Copy(io.Discard, conn)
}

// nouveauProfilTestVide : profil dont aucune liste n'autorise le pair.
func nouveauProfilTestVide(t *testing.T) (*ProfilLocal, *Journal, string) {
	t.Helper()
	j := NewJournal()
	chemin := t.TempDir() + "/rail.sock"
	p, err := NewProfilLocal(chemin, []int{-1}, []int{-1}, j, func(tr Trame) (Trame, error) {
		return Trame{}, nil
	})
	if err != nil {
		t.Fatalf("NewProfilLocal: %v", err)
	}
	if err := p.Demarrer(); err != nil {
		t.Fatalf("Demarrer: %v", err)
	}
	t.Cleanup(p.Fermer)
	return p, j, chemin
}

// contient : sous-chaine simple.
func contient(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
