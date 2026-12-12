// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordnet

import (
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// TestStressHubPaquets : stress du hub v0.41/v0.42 (M-COORD-NET-03) :
// 500 paquets deposes, un noeud qui traite en boucle, tout TERMINE.
func TestStressHubPaquets(t *testing.T) {
	dir, err := os.MkdirTemp("", "stress-hub")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	reg, err := OuvrirRegistre(filepath.Join(dir, "hub.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Fermer()
	if err := reg.AjouterNoeud("coord-a", "jeton-a"); err != nil {
		t.Fatal(err)
	}
	if err := reg.AjouterNoeud("coord-b", "jeton-b"); err != nil {
		t.Fatal(err)
	}
	reg.Delais(30*time.Second, 5*time.Minute)
	hub := NouveauHub(reg, 50*time.Millisecond)
	srv := httptest.NewServer(hub.Handler())
	defer srv.Close()
	var appels int32
	modele := func(ctx context.Context, p Paquet) (Paquet, error) {
		atomic.AddInt32(&appels, 1)
		rep := p
		rep.ID = nouvelUUIDv7()
		rep.ReponseA = p.ID
		rep.Genre = "reponse"
		rep.Corps = "reponse stress"
		return rep, nil
	}
	noeud, err := OuvrirNoeud("coord-b", "jeton-b", srv.URL, filepath.Join(dir, "b.db"), modele)
	if err != nil {
		t.Fatal(err)
	}
	defer noeud.Fermer()
	const n = 500
	de := Adresse{NetworkID: "coord", OrganizationID: "anhydra", NodeID: "coord-a"}
	vers := Adresse{NetworkID: "coord", OrganizationID: "anhydra", NodeID: "coord-b"}
	for i := 0; i < n; i++ {
		p := Paquet{Version: Version, ID: nouvelUUIDv7(), Passage: fmt.Sprintf("tour-%d", i%7), De: de, Vers: vers, Genre: "tour1", Corps: "charge stress"}
		brut, err := Encoder(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := reg.DeposerPaquet("coord-a", p, brut); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	debut := time.Now()
	termine := 0
	for i := 0; i < n; i++ {
		fait, err := noeud.TraiterUn(ctx)
		if err != nil || !fait {
			t.Fatalf("iteration %d : fait=%v err=%v", i, fait, err)
		}
		termine++
	}
	elapse := time.Since(debut)
	if int(atomic.LoadInt32(&appels)) != n {
		t.Fatalf("modele appele %d fois, attendu %d", appels, n)
	}
	fmt.Printf("stress hub : %d paquets bout-en-bout en %s (%.1f paquets/s), modele %d appels\n", n, elapse.Round(time.Millisecond), float64(n)/elapse.Seconds(), appels)
}

// TestStressPontLangNet : stress du pivot Lang <-> Net (M-COORD-NET-03) :
// 200 allers-retours complets local -> Net -> hub -> distant -> local -> retour.
func TestStressPontLangNet(t *testing.T) {
	dir, err := os.MkdirTemp("", "stress-pont")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	reg, err := OuvrirRegistre(filepath.Join(dir, "hub.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Fermer()
	_ = reg.AjouterNoeud("coord-a", "jeton-a")
	_ = reg.AjouterNoeud("coord-b", "jeton-b")
	reg.Delais(30*time.Second, 5*time.Minute)
	hub := NouveauHub(reg, 50*time.Millisecond)
	srv := httptest.NewServer(hub.Handler())
	defer srv.Close()
	ann := NouvelAnnuaire()
	_ = ann.Enregistrer("ia_redactrice@atelier-01", Adresse{NetworkID: "coord", OrganizationID: "anhydra", NodeID: "coord-a", ServiceID: "ia_redactrice@atelier-01"})
	_ = ann.Enregistrer("ia_critique@atelier-01", Adresse{NetworkID: "coord", OrganizationID: "anhydra", NodeID: "coord-b", ServiceID: "ia_critique@atelier-01"})
	h := time.Now().UTC().Format(time.RFC3339)
	emA := Adresse{NetworkID: "coord", OrganizationID: "anhydra", NodeID: "coord-a", ServiceID: "ia_redactrice@atelier-01"}
	emB := Adresse{NetworkID: "coord", OrganizationID: "anhydra", NodeID: "coord-b", ServiceID: "ia_critique@atelier-01"}
	var appels int32
	modele := func(ctx context.Context, p Paquet) (Paquet, error) {
		atomic.AddInt32(&appels, 1)
		arrive, err := DepotLocal(p, IntentionContribution, h)
		if err != nil {
			return Paquet{}, err
		}
		repLoc, err := NouveauPaquetLocal(nouvelUUIDv7(), arrive.Tour, "ia_critique@atelier-01", "ia_redactrice@atelier-01", IntentionVerdict, "ia_critique : INTEGRE - stress", h)
		if err != nil {
			return Paquet{}, err
		}
		return SortieLocale(repLoc, ann, emB, "reponse", arrive.ID)
	}
	noeud, err := OuvrirNoeud("coord-b", "jeton-b", srv.URL, filepath.Join(dir, "b.db"), modele)
	if err != nil {
		t.Fatal(err)
	}
	defer noeud.Fermer()
	const n = 200
	ctx := context.Background()
	debut := time.Now()
	for i := 0; i < n; i++ {
		loc, err := NouveauPaquetLocal(nouvelUUIDv7(), "tour-1", "ia_redactrice@atelier-01", "ia_critique@atelier-01", IntentionContribution, "ia_redactrice : INTEGRE - stress pont", h)
		if err != nil {
			t.Fatal(err)
		}
		net, err := SortieLocale(loc, ann, emA, "tour1", "")
		if err != nil {
			t.Fatal(err)
		}
		brut, err := Encoder(net)
		if err != nil {
			t.Fatal(err)
		}
		if err := reg.DeposerPaquet("coord-a", net, brut); err != nil {
			t.Fatal(err)
		}
		fait, err := noeud.TraiterUn(ctx)
		if err != nil || !fait {
			t.Fatalf(
				"echange %d : fait=%v err=%v", i, fait, err)
		}
		etat, err := reg.EtatPaquet(net.ID)
		if err != nil || etat != EtatTermine {
			t.Fatalf("echange %d : etat=%s err=%v", i, etat, err)
		}
	}
	elapse := time.Since(debut)
	if int(atomic.LoadInt32(&appels)) != n {
		t.Fatalf("modele appele %d fois, attendu %d", appels, n)
	}
	fmt.Printf("stress pivot : %d allers-retours complets en %s (%.1f/s), modele %d appels\n", n, elapse.Round(time.Millisecond), float64(n)/elapse.Seconds(), appels)
}
