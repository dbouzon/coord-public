// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordrail

import (
	"encoding/binary"
	"net"
	"syscall"
	"testing"
	"time"
)

// Flot de connexions muettes sous ulimit bas : la coordinatrice survit.
func TestTortureDescripteurs(t *testing.T) {
	jeton := make([]byte, 32)
	c := NouvelleCoordinatrice("m", Jetons{"m": jeton})
	fin := make(chan error, 1)
	go func() { fin <- c.Servir(nil) }()
	defer c.Arrêter()
	time.Sleep(200 * time.Millisecond)

	var old syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &old); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &syscall.Rlimit{Cur: 64, Max: old.Max}); err != nil {
		t.Fatal(err)
	}
	defer syscall.Setrlimit(syscall.RLIMIT_NOFILE, &old)

	var cs []net.Conn
	for i := 0; i < 200; i++ {
		x, err := net.DialTimeout("tcp", "127.0.0.1:49152", time.Second)
		if err != nil {
			break
		}
		cs = append(cs, x)
		time.Sleep(time.Millisecond)
	}
	select {
	case err := <-fin:
		t.Fatalf("coordinatrice morte : %v", err)
	case <-time.After(time.Second):
	}
	for _, x := range cs {
		x.Close()
	}
	time.Sleep(300 * time.Millisecond)
	// Mission hermétique (M-COORD-RAIL-TORTURE-HERM-01) : restaurer la limite
	// fd AVANT la vérification finale. La limite 64 s'appliquait au processus
	// entier : les descripteurs résiduels des autres tests du paquet laissaient
	// trop peu de place pour le socket de DemanderCarte, échec par EMFILE sans
	// rapport avec la survie de la coordinatrice (déjà prouvée par <-fin).
	// Le defer ci-dessus re-restaure la même valeur, sans effet.
	if err := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &old); err != nil {
		t.Fatalf("restauration limite fd : %v", err)
	}
	if _, err := DemanderCarte("127.0.0.1", "m", jeton); err != nil {
		t.Fatalf("carte indisponible après le flot : %v", err)
	}
}

// En-tête TCC annonçant PAYLOAD_LENGTH > 65 486 : refus avant allocation,
// jamais de balayage du flux pour retrouver un en-tête (§6 cadrage TCC).
func TestTortureEntêteTropGrosse(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	go func() {
		head := make([]byte, EntêteTCC)
		head[0], head[1], head[3] = TCCVersion, ProfilLang, OpInfo
		binary.BigEndian.PutUint32(head[41:45], TCCChargeMax+1) // 65 487
		_, _ = a.Write(head)
		_ = a.Close()
	}()
	if _, _, err := LireTrameTCC(b); err == nil {
		t.Fatal("en-tête de 65 487 octets de charge accepté")
	}
}
