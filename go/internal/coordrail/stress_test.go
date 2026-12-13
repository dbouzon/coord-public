// Copyright 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Stress pre-publication P1 a P9 (M-COORD-STRESS-01, plan
// docs/coord-net-stress-p1-p9.md). Charge, contention, adversite et
// endurance du rail coordrail. Jamais de secret dans ces recettes.

package coordrail

import (
	"bytes"
	"coordengine/internal/coordlan"
	"errors"
	"io"
	"net"
	"runtime"
	"strconv"
	"sync"
	"testing"
	"time"
)

// P1 : 200 demandes de carte concurrentes, toutes servies, contenu identique.
func TestP1CarteSousCharge(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	démarrerCoordinatrice(t, c)
	for i := 0; i < 5; i++ {
		enregistrer(t, c, "llm-"+strconv.Itoa(i), "llm")
	}
	var wg sync.WaitGroup
	errs := make(chan error, 200)
	for i := 0; i < 200; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			carte, err := DemanderCarte("127.0.0.1", "atelier-b", jeton["atelier-b"])
			if err != nil {
				errs <- err
				return
			}
			if carte.Version != Version || len(carte.Connecteurs) != 5 {
				errs <- errors.New("carte inattendue")
			}
		}()
	}
	wg.Wait()
	close(errs)
	n := 0
	for err := range errs {
		n++
		t.Log(err)
	}
	if n > 0 {
		t.Fatalf("P1 : %d echecs sur 200 demandes de carte", n)
	}
}

// P2 : cartes demandees pendant des enregistrements successifs : chaque
// carte est coherente (liste sans doublon, du meme instant que la revision).
func TestP2CartePendantMutations(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	démarrerCoordinatrice(t, c)
	var wg sync.WaitGroup
	errs := make(chan error, 64)
	fin := time.Now().Add(600 * time.Millisecond)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for time.Now().Before(fin) {
				carte, err := DemanderCarte("127.0.0.1", "atelier-b", jeton["atelier-b"])
				if err != nil {
					errs <- err
					return
				}
				vus := map[int]bool{}
				for _, k := range carte.Connecteurs {
					if vus[k.Port] {
						errs <- errors.New("carte incoherente : connecteur duplique")
						return
					}
					vus[k.Port] = true
				}
			}
		}()
	}
	for i := 0; i < 20; i++ {
		enregistrer(t, c, "llm-"+strconv.Itoa(i), "llm")
	}
	wg.Wait()
	close(errs)
	n := 0
	for err := range errs {
		n++
		t.Log(err)
	}
	if n > 0 {
		t.Fatalf("P2 : %d echecs, cartes incoherentes pendant mutations", n)
	}
}

// P3 : 60 enregistrements concurrents : ports uniques dans la plage,
// octets 0-63 uniques, aucun bind en collision.
func TestP3PortsSousContention(t *testing.T) {
	c, _, _ := banc(t)
	var enregistrements []*Enregistrement
	t.Cleanup(func() {
		for _, e := range enregistrements {
			c.Libérer(e)
		}
	})
	var wg sync.WaitGroup
	type res struct {
		e   *Enregistrement
		err error
	}
	out := make(chan res, 60)
	for i := 0; i < 60; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			e, err := c.Enregistrer("llm-"+strconv.Itoa(i),
				"llm-"+strconv.Itoa(i)+"@atelier-a", "llm", "")
			out <- res{e, err}
		}(i)
	}
	wg.Wait()
	close(out)
	ports := map[int]bool{}
	octets := map[byte]bool{}
	n := 0
	for r := range out {
		if r.err != nil {
			t.Log(r.err)
			n++
			continue
		}
		enregistrements = append(enregistrements, r.e)
		if r.e.Port < PortConnecteurMin || r.e.Port > PortConnecteurMax {
			t.Fatalf("P3 : port %d hors plage", r.e.Port)
		}
		if ports[r.e.Port] {
			t.Fatalf("P3 : doublon port %d", r.e.Port)
		}
		if octets[r.e.Octet] {
			t.Fatalf("P3 : doublon octet %d", r.e.Octet)
		}
		ports[r.e.Port] = true
		octets[r.e.Octet] = true
	}
	if n > 0 {
		t.Fatalf("P3 : %d enregistrements en echec sur 60", n)
	}
	if len(ports) != 60 {
		t.Fatalf("P3 : %d ports uniques au lieu de 60", len(ports))
	}
}

// P4 : 8 clients (borne anti-DoS 32) x 10 echanges concurrents sur un
// meme connecteur : toutes les reponses exactes, aucun melange de flux.
func TestP4EchangesConcurrents(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	e, err := c.Enregistrer("llm-1", "llm-1@atelier-a", "llm", "")
	if err != nil {
		t.Fatal(err)
	}
	e.Handler = func(tr coordlan.Trame) []byte {
		return append([]byte("p4-"), tr.Charge...)
	}
	go func() { _ = ServirConnecteur(e) }()
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			x, err := Connecter("127.0.0.1", "atelier-b", jeton["atelier-b"],
				ConnecteurCarte{Nom: e.Nom, Adresse: e.Adresse, Type: e.Type,
					Octet: e.Octet, Port: e.Port})
			if err != nil {
				errs <- err
				return
			}
			defer x.Fermer()
			for j := 0; j < 10; j++ {
				attendu := []byte("req-" + strconv.Itoa(i) + "-" + strconv.Itoa(j))
				r, err := x.Échanger(byte(i%200)+1, demande(coordlan.ClasseOrdre, coordlan.OpExec, attendu))
				if err != nil {
					errs <- err
					return
				}
				if !bytes.Equal(r, append([]byte("p4-"), attendu...)) {
					errs <- errors.New("reponse melangee")
					return
				}
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	n := 0
	for err := range errs {
		n++
		t.Log(err)
	}
	if n > 0 {
		t.Fatalf("P4 : %d echecs sur 8 clients x 10 echanges", n)
	}
}

// P5 : coupures brutales en rafale : 30 clients coupent apres leur demande
// sans lire la reponse ; le rail reste sain, les clients propres ensuite
// reussissent tous.
func TestP5CoupuresBrutales(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	e, err := c.Enregistrer("llm-1", "llm-1@atelier-a", "llm", "")
	if err != nil {
		t.Fatal(err)
	}
	e.Handler = func(tr coordlan.Trame) []byte { return tr.Charge }
	go func() { _ = ServirConnecteur(e) }()
	var wg sync.WaitGroup
	for i := 0; i < 30; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			conn, err := net.Dial("tcp", netip(e.Port))
			if err != nil {
				return
			}
			defer conn.Close()
			p, _ := EncoderPreambule(Preambule{V: 1, Machine: "atelier-b",
				Jeton: SecretDerive(jeton["atelier-b"], e.Adresse), Cible: e.Adresse})
			if _, err := conn.Write(p); err != nil {
				return
			}
			accord := make([]byte, 1)
			_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
			if _, err := io.ReadFull(conn, accord); err != nil {
				return
			}
			_ = ÉcrireTrame(conn, demande(coordlan.ClasseOrdre, coordlan.OpExec,
				[]byte("brutal-"+strconv.Itoa(i))))
			// coupure sans lire la reponse
		}(i)
	}
	wg.Wait()
	time.Sleep(100 * time.Millisecond) // laisser le serveur vider les erreurs
	for i := 0; i < 5; i++ {
		x, err := Connecter("127.0.0.1", "atelier-b", jeton["atelier-b"],
			ConnecteurCarte{Nom: e.Nom, Adresse: e.Adresse, Type: e.Type,
				Octet: e.Octet, Port: e.Port})
		if err != nil {
			t.Fatalf("P5 : rail malade apres coupures : %v", err)
		}
		r, err := x.Échanger(byte(i)+1, demande(coordlan.ClasseOrdre, coordlan.OpExec,
			[]byte("apres-"+strconv.Itoa(i))))
		if err != nil || !bytes.Equal(r, []byte("apres-"+strconv.Itoa(i))) {
			x.Fermer()
			t.Fatalf("P5 : echec post-coupures : %v %q", err, r)
		}
		x.Fermer()
	}
}

// P6 : reponses longues sous charge : 6 clients x 4 Mio en parallele,
// concatenations PARTIAL/OK exactes octet par octet.
func TestP6ReponsesLonguesSousCharge(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	e, err := c.Enregistrer("llm-1", "llm-1@atelier-a", "llm", "")
	if err != nil {
		t.Fatal(err)
	}
	gros := make([]byte, 4<<20)
	for i := range gros {
		gros[i] = byte(i % 253)
	}
	e.Handler = func(coordlan.Trame) []byte { return gros }
	go func() { _ = ServirConnecteur(e) }()
	var wg sync.WaitGroup
	errs := make(chan error, 6)
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			x, err := Connecter("127.0.0.1", "atelier-b", jeton["atelier-b"],
				ConnecteurCarte{Nom: e.Nom, Adresse: e.Adresse, Type: e.Type,
					Octet: e.Octet, Port: e.Port})
			if err != nil {
				errs <- err
				return
			}
			defer x.Fermer()
			r, err := x.Échanger(1, demande(coordlan.ClasseOrdre, coordlan.OpExec, nil))
			if err != nil {
				errs <- err
				return
			}
			if !bytes.Equal(r, gros) {
				errs <- errors.New("contenu different de 4 Mio")
			}
		}()
	}
	wg.Wait()
	close(errs)
	n := 0
	for err := range errs {
		n++
		t.Log(err)
	}
	if n > 0 {
		t.Fatalf("P6 : %d echecs sur 6 reponses de 4 Mio", n)
	}
}

// P7 : rafale de HELLO invalides : 100 vers la coordinatrice, 50 vers le
// connecteur ; tous refus sans reponse, aucun service degrade ensuite.
func TestP7RafaleJetonsInvalides(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	démarrerCoordinatrice(t, c)
	e, err := c.Enregistrer("llm-1", "llm-1@atelier-a", "llm", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Libérer(e) })
	e.Handler = func(tr coordlan.Trame) []byte { return tr.Charge }
	go func() { _ = ServirConnecteur(e) }()
	faux := make([]byte, 32)
	avant := RefusHello.Load()
	avantBacklog := RejetsBacklog.Load()
	var wg sync.WaitGroup
	defer wg.Wait() // ne pas laisser les requêtes de carte vivre après un échec du test
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := DemanderCarte("127.0.0.1", "atelier-b", faux); err == nil {
				t.Error("P7 : carte servie avec un jeton faux")
			}
		}()
	}
	// Remplir les 32 emplacements avec des connexions muettes, puis garder
	// ces sockets ouvertes pendant la rafale de HELLO invalides. Sans cette
	// barrière, les clients peuvent fermer avant que le backlog ne sature.
	saturants := make([]net.Conn, 0, MaxConnNonAuth)
	for i := 0; i < MaxConnNonAuth; i++ {
		conn, err := net.DialTimeout("tcp", netip(e.Port), time.Second)
		if err != nil {
			for _, c := range saturants {
				_ = c.Close()
			}
			t.Fatalf("P7 : connexion muette %d : %v", i, err)
		}
		saturants = append(saturants, conn)
	}
	t.Cleanup(func() {
		for _, conn := range saturants {
			_ = conn.Close()
		}
	})
	deadline := time.Now().Add(time.Second)
	for {
		e.mu.Lock()
		actives := e.nonAuth
		e.mu.Unlock()
		if actives == MaxConnNonAuth {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("P7 : %d/%d connexions muettes comptées", actives, MaxConnNonAuth)
		}
		time.Sleep(5 * time.Millisecond)
	}
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			conn, err := net.DialTimeout("tcp", netip(e.Port), time.Second)
			if err != nil {
				return
			}
			defer conn.Close()
			p, _ := EncoderPreambule(Preambule{V: 1, Machine: "atelier-b",
				Jeton: faux, Cible: e.Adresse})
			_, _ = conn.Write(p)
			// aucune reponse attendue : refus sans accord
		}()
	}
	wg.Wait()
	deadline = time.Now().Add(time.Second)
	for RejetsBacklog.Load() <= avantBacklog {
		if time.Now().After(deadline) {
			t.Fatal("P7 : la saturation contrôlée n'a produit aucun rejet backlog")
		}
		time.Sleep(5 * time.Millisecond)
	}
	for _, conn := range saturants {
		_ = conn.Close()
	}
	deadline = time.Now().Add(time.Second)
	for {
		e.mu.Lock()
		actives := e.nonAuth
		e.mu.Unlock()
		if actives == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("P7 : %d connexions muettes encore actives après fermeture", actives)
		}
		time.Sleep(5 * time.Millisecond)
	}
	refus := RefusHello.Load() - avant
	if refus < 100 {
		t.Fatalf("P7 : %d refus comptes, la coordinatrice en refuse 100", refus)
	}
	if RejetsBacklog.Load() <= avantBacklog {
		t.Fatal("P7 : la rafale n'a produit aucun rejet backlog")
	}
	carte, err := DemanderCarte("127.0.0.1", "atelier-b", jeton["atelier-b"])
	if err != nil || len(carte.Connecteurs) != 1 {
		t.Fatalf("P7 : service degrade apres la rafale : %v", err)
	}
	x, err := Connecter("127.0.0.1", "atelier-b", jeton["atelier-b"],
		ConnecteurCarte{Nom: e.Nom, Adresse: e.Adresse, Type: e.Type,
			Octet: e.Octet, Port: e.Port})
	if err != nil {
		t.Fatalf("P7 : connecteur malade : %v", err)
	}
	r, err := x.Échanger(1, demande(coordlan.ClasseOrdre, coordlan.OpExec, []byte("sain")))
	x.Fermer()
	if err != nil || !bytes.Equal(r, []byte("sain")) {
		t.Fatalf("P7 : echec apres la rafale : %v", err)
	}
}

// P8 : saturation du backlog : 36 connexions muettes au-dela de la borne
// anti-DoS de 32 par port ; les suivantes sont rejetees et comptees ; apres
// liberation, le service reprend normalement.
func TestP8SaturationBacklog(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	e, err := c.Enregistrer("llm-1", "llm-1@atelier-a", "llm", "")
	if err != nil {
		t.Fatal(err)
	}
	e.Handler = func(tr coordlan.Trame) []byte { return tr.Charge }
	go func() { _ = ServirConnecteur(e) }()
	var muettes []net.Conn
	for i := 0; i < 36; i++ {
		conn, err := net.Dial("tcp", netip(e.Port))
		if err != nil {
			break // backlog plein cote noyau : attendre
		}
		muettes = append(muettes, conn)
		time.Sleep(20 * time.Millisecond)
	}
	avant := RejetsBacklog.Load()
	// une connexion de plus doit etre rejetee : 32 muettes tiennent le
	// backlog, les suivantes tombent
	extra, err := net.Dial("tcp", netip(e.Port))
	if err == nil {
		muettes = append(muettes, extra)
		time.Sleep(100 * time.Millisecond)
	}
	extra2, err := net.Dial("tcp", netip(e.Port))
	if err == nil {
		muettes = append(muettes, extra2)
		time.Sleep(100 * time.Millisecond)
	}
	rejets := RejetsBacklog.Load() - avant
	if rejets == 0 {
		t.Fatal("P8 : aucun rejet backlog malgre la saturation")
	}
	for _, conn := range muettes {
		conn.Close()
	}
	time.Sleep(200 * time.Millisecond)
	x, err := Connecter("127.0.0.1", "atelier-b", jeton["atelier-b"],
		ConnecteurCarte{Nom: e.Nom, Adresse: e.Adresse, Type: e.Type,
			Octet: e.Octet, Port: e.Port})
	if err != nil {
		t.Fatalf("P8 : connecteur bloque apres liberation : %v", err)
	}
	r, err := x.Échanger(1, demande(coordlan.ClasseOrdre, coordlan.OpExec, []byte("libere")))
	x.Fermer()
	if err != nil || !bytes.Equal(r, []byte("libere")) {
		t.Fatalf("P8 : service non repare apres liberation : %v", err)
	}
}

// P9 : endurance : 30 iterations du melange carte + echanges + coupures
// brutales ; zero erreur ; pas de fuite de goroutines.
func TestP9Endurance(t *testing.T) {
	c, jeton, _ := banc(t, "atelier-b")
	démarrerCoordinatrice(t, c)
	e, err := c.Enregistrer("llm-1", "llm-1@atelier-a", "llm", "")
	if err != nil {
		t.Fatal(err)
	}
	e.Handler = func(tr coordlan.Trame) []byte { return tr.Charge }
	go func() { _ = ServirConnecteur(e) }()
	x, err := Connecter("127.0.0.1", "atelier-b", jeton["atelier-b"],
		ConnecteurCarte{Nom: e.Nom, Adresse: e.Adresse, Type: e.Type,
			Octet: e.Octet, Port: e.Port})
	if err != nil {
		t.Fatal(err)
	}
	defer x.Fermer()
	time.Sleep(200 * time.Millisecond)
	base := runtime.NumGoroutine()
	for it := 0; it < 30; it++ {
		carte, err := DemanderCarte("127.0.0.1", "atelier-b", jeton["atelier-b"])
		if err != nil || len(carte.Connecteurs) != 1 {
			t.Fatalf("P9 it %d : carte %v", it, err)
		}
		for j := 0; j < 4; j++ {
			mot := "endurance-" + strconv.Itoa(it) + "-" + strconv.Itoa(j)
			r, err := x.Échanger(byte(j)+1, demande(coordlan.ClasseOrdre, coordlan.OpExec, []byte(mot)))
			if err != nil || !bytes.Equal(r, []byte(mot)) {
				t.Fatalf("P9 it %d : echange %v", it, err)
			}
		}
		for j := 0; j < 2; j++ {
			conn, err := net.Dial("tcp", netip(e.Port))
			if err != nil {
				continue
			}
			p, _ := EncoderPreambule(Preambule{V: 1, Machine: "atelier-b",
				Jeton: SecretDerive(jeton["atelier-b"], e.Adresse), Cible: e.Adresse})
			_, _ = conn.Write(p)
			_ = ÉcrireTrame(conn, demande(coordlan.ClasseOrdre, coordlan.OpExec,
				[]byte("coupure")))
			conn.Close()
		}
	}
	time.Sleep(300 * time.Millisecond)
	restantes := runtime.NumGoroutine()
	if restantes > base+5 {
		t.Fatalf("P9 : fuite de goroutines : %d au lieu de ~%d", restantes, base)
	}
}
