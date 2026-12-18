// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package annuaire

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// E2E atelier (plan v2 D8, correction C2) : qualification factice loopback,
// 0 EUR. Le vrai bus cmd/bus-v06 (module moteur, ../go) est compile puis
// lance avec une config d'atelier (v0.6 frozen, v0.7 draft) ; le client
// annuaire parle au rail reel, empreinte JCS comprise : l'acceptation des
// paquets par le bus est LA preuve de parite. RATE_LIMITED est obtenu sans
// horloge patchee en saturant le quota d'ecriture (10/min, SPEC §7).
// Saute si la toolchain go ou le module moteur ne sont pas disponibles
// (tests -short ou checkout partiel).

func demarrerBus(t *testing.T) (string, func()) {
	t.Helper()
	if testing.Short() {
		t.Skip("E2E atelier saute en mode court")
	}
	_, ici, _, _ := runtime.Caller(0)
	racine := filepath.Join(filepath.Dir(ici), "..", "..")
	dirMoteur := filepath.Join(racine, "go")
	if _, err := os.Stat(filepath.Join(dirMoteur, "cmd", "bus-v06", "main.go")); err != nil {
		t.Skip("module moteur absent du checkout :", dirMoteur)
	}
	bin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("toolchain go absente")
	}
	dir := t.TempDir()
	busBin := filepath.Join(dir, "bus-v06")
	build := exec.Command(bin, "build", "-o", busBin, "./cmd/bus-v06")
	build.Dir = dirMoteur
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build bus-v06 : %v : %s", err, out)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	portAPI := l.Addr().(*net.TCPAddr).Port
	l.Close()
	lm, _ := net.Listen("tcp", "127.0.0.1:0")
	portMet := lm.Addr().(*net.TCPAddr).Port
	lm.Close()
	cfg := map[string]any{
		"db":           filepath.Join(dir, "bus.db"),
		"addr":         fmt.Sprintf("127.0.0.1:%d", portAPI),
		"metrics_addr": fmt.Sprintf("127.0.0.1:%d", portMet),
		"requeue_sec":  30,
		"production":   false,
		"versions":     map[string]string{"0.6": "frozen", "0.7": "draft"},
		"processes": []map[string]any{{
			"nom":      "atelier",
			"adresses": []string{"agent@atelier", "saturation@atelier", "coordinatrice@systeme"},
		}},
		"jetons": []map[string]any{{
			"secret":  "jeton-e2e-atelier",
			"departs": []string{"agent@atelier", "saturation@atelier"},
		}},
	}
	raw, _ := json.Marshal(cfg)
	cheminCfg := filepath.Join(dir, "bus.json")
	if err := os.WriteFile(cheminCfg, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	journal, _ := os.Create(filepath.Join(dir, "bus.log"))
	proc := exec.Command(busBin, "-config", cheminCfg)
	proc.Stdout = journal
	proc.Stderr = journal
	if err := proc.Start(); err != nil {
		t.Fatal(err)
	}
	url := fmt.Sprintf("http://127.0.0.1:%d", portAPI)
	deadline := time.Now().Add(10 * time.Second)
	pret := false
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", portAPI), 200*time.Millisecond)
		if err == nil {
			conn.Close()
			pret = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !pret {
		proc.Process.Kill()
		t.Fatal("bus-v06 pas pret apres 10 s")
	}
	return url, func() {
		proc.Process.Kill()
		proc.Wait()
		journal.Close()
	}
}

func clientE2E(t *testing.T, url, adresse string) *Client {
	t.Helper()
	cl, err := Nouveau(Config{
		BusURL: url, Jeton: "jeton-e2e-atelier", Adresse: adresse,
		DisplayName:  "Agent A2A atelier",
		Software:     &Logiciel{Name: "coord-agent", Version: "0.7"},
		Capabilities: []Capacite{{ID: "coord.agent.text", Description: "texte brut", Input: []string{"text/plain"}, Output: []string{"text/plain"}}},
		Journal:      func(CategorieErreur, string, string) {},
	})
	if err != nil {
		t.Fatal(err)
	}
	return cl
}

func TestE2EAtelier(t *testing.T) {
	url, arreter := demarrerBus(t)
	defer arreter()
	ctx := context.Background()
	cl := clientE2E(t, url, "agent@atelier")

	t.Run("announce_puis_heartbeat_connecte", func(t *testing.T) {
		rep, ea := cl.Announce(ctx)
		if ea != nil {
			t.Fatalf("announce : %v", ea)
		}
		if rep.Code != "OK" || len(rep.Participants) != 1 || rep.Participants[0].CoordAddress != "agent@atelier" {
			t.Fatalf("announce.result inattendu : %+v", rep)
		}
		if rep.PresencePolicy.IntervalSeconds != 30 || rep.PresencePolicy.TTLSeconds != 90 {
			t.Fatalf("presence_policy attendue 30/90 : %+v", rep.PresencePolicy)
		}
		rep, ea = cl.Heartbeat(ctx, "healthy")
		if ea != nil {
			t.Fatalf("heartbeat : %v", ea)
		}
		if len(rep.Participants) == 0 || rep.Participants[0].Presence.RailStatus != "connected" {
			t.Fatalf("connected attendu : %+v", rep.Participants)
		}
	})

	t.Run("hello_vois_connecte", func(t *testing.T) {
		rep, ea := cl.Hello(ctx, &Filtres{RailStatus: []string{"connected"}}, nil)
		if ea != nil {
			t.Fatalf("hello : %v", ea)
		}
		trouve := false
		for _, p := range rep.Participants {
			if p.CoordAddress == "agent@atelier" && p.Presence.RailStatus == "connected" {
				trouve = true
			}
		}
		if !trouve || !rep.Page.Complete {
			t.Fatalf("agent non trouve connected : %+v", rep.Participants)
		}
	})

	t.Run("rate_limited_reel_sans_horloge_patchee", func(t *testing.T) {
		sat := clientE2E(t, url, "saturation@atelier")
		if _, ea := sat.Announce(ctx); ea != nil {
			t.Fatalf("announce initial : %v", ea)
		}
		vu := false
		for i := 0; i < 11 && !vu; i++ {
			_, ea := sat.Announce(ctx)
			if ea != nil {
				if ea.Categorie != ErrLogique || ea.Code != "RATE_LIMITED" {
					t.Fatalf("RATE_LIMITED attendu, recu : %+v", ea)
				}
				vu = true
			}
		}
		if !vu {
			t.Fatal("saturation 11 announce sans RATE_LIMITED")
		}
		// l'agent reste sain : le heartbeat (quota distinct) passe toujours
		if _, ea := sat.Heartbeat(ctx, "healthy"); ea != nil {
			t.Fatalf("agent degrade apres RATE_LIMITED : %v", ea)
		}
		if n := sat.Compteurs().Snapshot()["E4_conflit_logique"]; n == 0 {
			t.Fatal("compteur E4 non incremente")
		}
	})

	t.Run("withdraw_desactive", func(t *testing.T) {
		if _, ea := cl.Withdraw(ctx); ea != nil {
			t.Fatalf("withdraw : %v", ea)
		}
		rep, ea := cl.Hello(ctx, &Filtres{RailStatus: []string{"disabled"}}, nil)
		if ea != nil {
			t.Fatalf("hello apres retrait : %v", ea)
		}
		trouve := false
		for _, p := range rep.Participants {
			if p.CoordAddress == "agent@atelier" {
				trouve = true
				if p.Presence.RailStatus != "disabled" {
					t.Fatalf("disabled attendu : %+v", p.Presence)
				}
			}
		}
		if !trouve {
			t.Fatal("agent retire introuvable en disabled")
		}
		// SEC-01 : un participant desactive ne peut pas se reactiver seul
		if _, ea := cl.Announce(ctx); ea == nil || ea.Categorie != ErrLogique || ea.Code != "NOT_AUTHORIZED" {
			t.Fatalf("reactivation solo refusee attendue : %+v", ea)
		}
	})

	t.Run("ttl_documente", func(t *testing.T) {
		// La transition connected -> stale exige TTL 90 s reelles : hors
		// qualification loopback ; couverte par les recettes moteur
		// (recettes_release_test.go). Ici on fige la politique constatee.
		rep, ea := cl.Hello(ctx, nil, nil)
		if ea != nil {
			t.Fatalf("hello : %v", ea)
		}
		if rep.PresencePolicy.TTLSeconds != 90 {
			t.Fatalf("TTL 90 attendu : %+v", rep.PresencePolicy)
		}
	})
}
