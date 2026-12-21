// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package annuaire

import (
	"encoding/json"
	"strings"
	"testing"
)

// Recette SPEC v0.7 §11 (increment 1) : decode strict, fail-closed,
// filtres, pagination deterministe, aucun effet partiel.

func TestDecodeRequeteStrict(t *testing.T) {
	// champ inconnu rejeté (§7)
	if _, err := DecodeRequete(`{"extension":"coord.directory.v1","operation":"hello","champ_inconnu":1}`); err == nil {
		t.Fatal("champ inconnu accepté")
	}
	// payload hors extension : pas-annuaire, traitement v0.6 inchangé
	if _, err := DecodeRequete(`{"operation":"hello"}`); err == nil {
		t.Fatal("extension absente détectée comme annuaire")
	}
	r, err := DecodeRequete(`{"extension":"coord.directory.v1","operation":"hello","request_id":"p1"}`)
	if err != nil || r.Operation != OperationHello {
		t.Fatalf("décode valide : %v %v", r, err)
	}
}

func TestOperationInconnueFailClosed(t *testing.T) {
	a := Nouveau()
	if err := a.Inscrire("application", "app@atelier", "atelier"); err != nil {
		t.Fatal(err)
	}
	p, ok := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"manger","request_id":"p1"}`, "p1", "app@atelier")
	if !ok {
		t.Fatal("opération annuaire non interceptée")
	}
	var e ReponseErreur
	if json.Unmarshal([]byte(p), &e) != nil || e.Code != CodeInvalidRequest {
		t.Fatalf("code attendu INVALID_REQUEST : %s", p)
	}
}

func TestHelloFiltresEtPagination(t *testing.T) {
	a := Nouveau()
	accorderLecture(a, "app@atelier")
	for i := 0; i < 5; i++ {
		if err := a.Inscrire("application", "m"+string(rune('a'+i))+"@atelier", "atelier"); err != nil {
			t.Fatal(err)
		}
	}
	// page_size 2 : 5 participants -> 3 pages
	p1, ok := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"hello","request_id":"p1","page_size":2}`, "p1", "app@atelier")
	if !ok {
		t.Fatal("hello non intercepté")
	}
	var r Reponse
	if json.Unmarshal([]byte(p1), &r) != nil {
		t.Fatal(p1)
	}
	if r.Code != CodeOK || len(r.Participants) != 2 || r.Page.Complete {
		t.Fatalf("page 1 inattendue : %+v", r.Page)
	}
	if r.RequestID != "p1" || r.Operation != "hello.result" {
		t.Fatalf("corrélation : %+v", r)
	}
	p2, _ := a.TraiterDemande(strings.Join([]string{
		`{"extension":"coord.directory.v1","operation":"hello","request_id":"p1","page_size":2,"cursor":"`,
		*r.Page.NextCursor, `"}`}, ""), "p1", "app@atelier")
	var r2 Reponse
	if json.Unmarshal([]byte(p2), &r2) != nil {
		t.Fatal(p2)
	}
	if len(r2.Participants) != 2 {
		t.Fatalf("page 2 : %d participants", len(r2.Participants))
	}
	// filtre rail_status registered : tout passe ; connected : rien
	pf, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"hello","request_id":"p1","filters":{"rail_status":["connected"]}}`, "p1", "app@atelier")
	var rf Reponse
	if json.Unmarshal([]byte(pf), &rf) != nil {
		t.Fatal(pf)
	}
	if len(rf.Participants) != 0 || !rf.Page.Complete {
		t.Fatalf("filtre connected : %+v", rf.Page)
	}
	// curseur illisible : CURSOR_EXPIRED, aucun effet
	pc, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"hello","request_id":"p1","cursor":"!!!"}`, "p1", "app@atelier")
	var rc ReponseErreur
	if json.Unmarshal([]byte(pc), &rc) != nil || rc.Code != CodeCursorExpired {
		t.Fatalf("curseur invalide : %s", pc)
	}
	// page_size hors bornes : INVALID_REQUEST
	pg, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"hello","request_id":"p1","page_size":501}`, "p1", "app@atelier")
	var rg ReponseErreur
	if json.Unmarshal([]byte(pg), &rg) != nil || rg.Code != CodeInvalidRequest {
		t.Fatalf("page_size 501 : %s", pg)
	}
}

func TestInscrireUnique(t *testing.T) {
	a := Nouveau()
	accorderLecture(a, "app@atelier", "x@atelier")
	if err := a.Inscrire("application", "app@atelier", "atelier"); err != nil {
		t.Fatal(err)
	}
	if err := a.Inscrire("application", "app@atelier", "atelier"); err == nil {
		t.Fatal("double inscription acceptée")
	}
	if err := a.Inscrire("extra_terrestre", "x@atelier", "atelier"); err == nil {
		t.Fatal("type inconnu accepté")
	}
	// la fiche inscrite est registered, jamais connected (recette §11.3)
	p, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"hello","request_id":"p1"}`, "p1", "app@atelier")
	var r Reponse
	if json.Unmarshal([]byte(p), &r) != nil {
		t.Fatal(p)
	}
	if len(r.Participants) != 1 || r.Participants[0].Presence.RailStatus != "registered" {
		t.Fatalf("fiche : %+v", r.Participants)
	}
	if r.Participants[0].AccessForRequester == nil || !r.Participants[0].AccessForRequester.CanAddress {
		t.Fatalf("accès : %+v", r.Participants[0].AccessForRequester)
	}
	if r.PresencePolicy.TTLSeconds != 90 || r.PresencePolicy.IntervalSeconds != 30 {
		t.Fatalf("politique live : %+v", r.PresencePolicy)
	}
}
