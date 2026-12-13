// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordrail

import (
	"net"
	"syscall"
	"testing"
	"time"

	"coordengine/internal/coordlan"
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
	if _, err := DemanderCarte("127.0.0.1", "m", jeton); err != nil {
		t.Fatalf("carte indisponible après le flot : %v", err)
	}
}

// PARTIAL sans fin : le client coupe au-delà de MaxReponse.
func TestTorturePartialSansFin(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	go func() {
		if _, err := LireTrame(b); err != nil {
			return
		}
		bloc := make([]byte, 0xFFFF)
		for i := 0; i < 600; i++ {
			if ÉcrireTrame(b, trameRésultat(0, 1, coordlan.OpPartial, bloc)) != nil {
				return
			}
		}
		_ = ÉcrireTrame(b, trameOK(0, 1, nil))
	}()
	x := &Connexion{conn: a, ouverts: map[byte]bool{}}
	r, err := x.Échanger(1, coordlan.Trame{Ver: coordlan.Ver, Classe: coordlan.ClasseResultat, Op: coordlan.OpOk})
	if err == nil {
		t.Fatalf("%d octets acceptés (max %d)", len(r), MaxReponse)
	}
}
