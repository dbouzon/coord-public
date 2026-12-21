// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Recettes SPEC v0.7 §11 couvertes par l'incrément 5 : n°9 (hello),
// n°10 (pagination snapshot), n°11 (historique), n°14 (persistance,
// redémarrage), n°21 (sémantique de snapshot, correction n°5). Horloge
// contrôlée, stockage temporaire, aucun réseau, aucun LLM.

package annuaire

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

// Recettes 9, 10 et 21 : snapshot stable, présence fraîche par page,
// révocation prioritaire, curseurs liés à l'émetteur et expirés refusés.
func TestInstantaneHello(t *testing.T) {
	a, tic := annuaireHorloge()
	accorderLecture(a, "autre@atelier", "m0@atelier", "m2@atelier", "m3@atelier", "nouveau@atelier")
	for i := 0; i < 5; i++ {
		if err := a.Inscrire("application", fmt.Sprintf("m%d@atelier", i), "atelier"); err != nil {
			t.Fatal(err)
		}
	}
	p1, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"hello","request_id":"p1","page_size":2}`, "p1", "m0@atelier")
	r1 := statutOK(t, p1)
	if r1.Code != CodeOK || len(r1.Participants) != 2 || r1.Page.Complete || r1.Page.NextCursor == nil {
		t.Fatalf("page 1 : %+v", r1.Page)
	}
	snap := r1.SnapshotID
	vus := map[string]bool{}
	for _, p := range r1.Participants {
		vus[p.ParticipantID] = true
	}
	// présence lue à l'heure de la page : heartbeat m2 entre les pages
	hb, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"heartbeat","request_id":"hb"}`, "hb", "m2@atelier")
	if statutOK(t, hb).Code != CodeOK {
		t.Fatal(hb)
	}
	req2 := `{"extension":"coord.directory.v1","operation":"hello","request_id":"p2","page_size":2,"cursor":"` + *r1.Page.NextCursor + `"}`
	p2, _ := a.TraiterDemande(req2, "p2", "m0@atelier")
	r2 := statutOK(t, p2)
	if r2.SnapshotID != snap {
		t.Fatalf("snapshot_id changé entre pages : %s puis %s", snap, r2.SnapshotID)
	}
	if len(r2.Participants) != 2 || r2.Page.Complete || r2.Page.NextCursor == nil {
		t.Fatalf("page 2 : %+v", r2.Page)
	}
	for _, p := range r2.Participants {
		if vus[p.ParticipantID] {
			t.Fatal("doublon entre pages")
		}
		vus[p.ParticipantID] = true
		if p.CoordAddress == "m2@atelier" && p.Presence.RailStatus != "connected" {
			t.Fatalf("présence attendue connected à l'heure de la page : %s", p.Presence.RailStatus)
		}
	}
	// participant ajouté après la première page : absent du snapshot en cours
	if err := a.Inscrire("application", "nouveau@atelier", "n"); err != nil {
		t.Fatal(err)
	}
	// participant révoqué entre deux pages : omis des pages restantes
	a.mu.Lock()
	a.part["m3@atelier"].railStatus = "revoked"
	a.mu.Unlock()
	p3, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"hello","request_id":"p3","page_size":2,"cursor":"`+*r2.Page.NextCursor+`"}`, "p3", "m0@atelier")
	r3 := statutOK(t, p3)
	if r3.SnapshotID != snap || len(r3.Participants) != 1 || !r3.Page.Complete {
		t.Fatalf("page 3 : %+v", r3)
	}
	for _, p := range r3.Participants {
		if vus[p.ParticipantID] {
			t.Fatal("doublon page 3")
		}
		vus[p.ParticipantID] = true
		if p.CoordAddress == "m3@atelier" || p.CoordAddress == "nouveau@atelier" {
			t.Fatalf("participant %s servi à tort", p.CoordAddress)
		}
	}
	if len(vus) != 5 {
		t.Fatalf("ni doublon ni omission attendu (5) : %d", len(vus))
	}
	// curseur présenté par un autre émetteur : refusé
	px, _ := a.TraiterDemande(req2, "p2", "autre@atelier")
	if e := statutErreur(t, px); e.Code != CodeCursorExpired {
		t.Fatalf("curseur d'un autre émetteur : %s", px)
	}
	// instantané expiré (défaut 5 minutes) : CURSOR_EXPIRED
	*tic = 400
	py, _ := a.TraiterDemande(req2, "p2", "m0@atelier")
	if e := statutErreur(t, py); e.Code != CodeCursorExpired {
		t.Fatalf("instantané expiré : %s", py)
	}
	// nouvelle première page : snapshot frais, révoqué omis, nouveau présent
	pn, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"hello","request_id":"pn"}`, "pn", "m0@atelier")
	rn := statutOK(t, pn)
	if rn.SnapshotID == snap {
		t.Fatal("snapshot recyclé à tort")
	}
	trouve := map[string]bool{}
	for _, p := range rn.Participants {
		trouve[p.CoordAddress] = true
	}
	if !trouve["nouveau@atelier"] || trouve["m3@atelier"] {
		t.Fatalf("page fraîche : %+v", trouve)
	}
}

// Recette 11 : chaque transition et changement de profil produit un
// événement ; history filtre par période, participant et type, pagine.
func TestHistory(t *testing.T) {
	a, _ := annuaireHorloge()
	accorderLecture(a, "m0@atelier", "m1@atelier")
	a.Inscrire("application", "m0@atelier", "atelier")
	a.Inscrire("application", "m1@atelier", "atelier")
	hb, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"heartbeat","request_id":"hb"}`, "hb", "m0@atelier")
	if statutOK(t, hb).Code != CodeOK {
		t.Fatal(hb)
	}
	an, _ := a.TraiterDemande(payloadAnnonce("announce", "Appli", "0", ""), "an", "m0@atelier")
	if statutOK(t, an).Code != CodeOK {
		t.Fatal(an)
	}
	wd, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"withdraw","request_id":"wd"}`, "wd", "m1@atelier")
	if statutOK(t, wd).Code != CodeOK {
		t.Fatal(wd)
	}
	// id de m0
	h, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"hello","request_id":"h"}`, "h", "m0@atelier")
	var idM0 string
	for _, p := range statutOK(t, h).Participants {
		if p.CoordAddress == "m0@atelier" {
			idM0 = p.ParticipantID
		}
	}
	if idM0 == "" {
		t.Fatal("m0 introuvable")
	}
	// history sans filtre : tous les événements (5)
	histAll, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"history","request_id":"q"}`, "q", "m0@atelier")
	rh := statutOK(t, histAll)
	if rh.Operation != "history.result" || len(rh.Evenements) != 5 || !rh.Page.Complete {
		t.Fatalf("history : %+v", rh)
	}
	// filtre par type
	histMaj, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"history","request_id":"q","event_types":["profile.updated"]}`, "q", "m0@atelier")
	rm := statutOK(t, histMaj)
	if len(rm.Evenements) != 1 || rm.Evenements[0].Type != "profile.updated" || rm.Evenements[0].RevisionApres != 2 {
		t.Fatalf("filtre type : %+v", rm.Evenements)
	}
	// filtre par participant
	histP, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"history","request_id":"q","participant_ids":["`+idM0+`"]}`, "q", "m0@atelier")
	rp := statutOK(t, histP)
	if len(rp.Evenements) != 3 {
		t.Fatalf("filtre participant : %+v", rp.Evenements)
	}
	// type inconnu : INVALID_REQUEST ; participant inconnu : NOT_FOUND
	histX, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"history","request_id":"q","event_types":["mystere"]}`, "q", "m0@atelier")
	if e := statutErreur(t, histX); e.Code != CodeInvalidRequest {
		t.Fatalf("event_type inconnu : %s", histX)
	}
	histN, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"history","request_id":"q","participant_ids":["inconnu"]}`, "q", "m0@atelier")
	if e := statutErreur(t, histN); e.Code != CodeNotFound {
		t.Fatalf("participant inconnu : %s", histN)
	}
	// période incomplète : INVALID_REQUEST
	histPer, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"history","request_id":"q","since":"2026-12-11T11:00:00Z"}`, "q", "m0@atelier")
	if e := statutErreur(t, histPer); e.Code != CodeInvalidRequest {
		t.Fatalf("période incomplète : %s", histPer)
	}
	// période postérieure : aucun événement
	histVide, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"history","request_id":"q","since":"2026-12-11T13:00:00Z","until":"2026-12-11T14:00:00Z"}`, "q", "m0@atelier")
	rv := statutOK(t, histVide)
	if len(rv.Evenements) != 0 || !rv.Page.Complete {
		t.Fatalf("période vide : %+v", rv)
	}
	// pagination : 5 événements en pages de 2
	c1, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"history","request_id":"q","page_size":2}`, "q", "m0@atelier")
	rc1 := statutOK(t, c1)
	if len(rc1.Evenements) != 2 || rc1.Page.Complete {
		t.Fatalf("history page 1 : %+v", rc1.Page)
	}
	c2, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"history","request_id":"q","page_size":2,"cursor":"`+*rc1.Page.NextCursor+`"}`, "q", "m0@atelier")
	rc2 := statutOK(t, c2)
	if len(rc2.Evenements) != 2 || rc2.Page.Complete {
		t.Fatalf("history page 2 : %+v", rc2.Page)
	}
	c3, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"history","request_id":"q","page_size":2,"cursor":"`+*rc2.Page.NextCursor+`"}`, "q", "m0@atelier")
	rc3 := statutOK(t, c3)
	if len(rc3.Evenements) != 1 || !rc3.Page.Complete {
		t.Fatalf("history page 3 : %+v", rc3.Page)
	}
}

// Recette 14 : redémarrage du coordinateur conserve fiches, états
// calculables, révisions et historique ; TTL expiré non réannoncé connecté.
func TestPersistanceRedemarrage(t *testing.T) {
	chemin := filepath.Join(t.TempDir(), "annuaire.db")
	a, err := Ouvrir(chemin)
	accorderLecture(a, "m0@atelier", "m1@atelier", "x@atelier")
	if err != nil {
		t.Fatal(err)
	}
	tic := 0
	base := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	a.AvecHorloge(func() time.Time { tic++; return base.Add(time.Duration(tic) * time.Second) })
	if err := a.Inscrire("application", "m0@atelier", "atelier"); err != nil {
		t.Fatal(err)
	}
	if err := a.Inscrire("application", "m1@atelier", "atelier"); err != nil {
		t.Fatal(err)
	}
	hb, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"heartbeat","request_id":"hb"}`, "hb", "m0@atelier")
	if statutOK(t, hb).Code != CodeOK {
		t.Fatal(hb)
	}
	an, _ := a.TraiterDemande(payloadAnnonce("announce", "Appli", "0", ""), "an", "m0@atelier")
	if statutOK(t, an).Code != CodeOK {
		t.Fatal(an)
	}
	nbEvenements := len(a.Evenements())
	if nbEvenements != 4 {
		t.Fatalf("événements avant fermeture : %d", nbEvenements)
	}
	if err := a.Fermer(); err != nil {
		t.Fatal(err)
	}
	// redémarrage : fiches, états, révisions et historique conservés
	b, err := Ouvrir(chemin)
	accorderLecture(b, "m0@atelier", "m1@atelier", "x@atelier")
	if err != nil {
		t.Fatal(err)
	}
	defer b.Fermer()
	tic2 := 0
	b.AvecHorloge(func() time.Time { tic2++; return base.Add(time.Duration(tic2) * time.Second) })
	h, _ := b.TraiterDemande(`{"extension":"coord.directory.v1","operation":"hello","request_id":"h"}`, "h", "m0@atelier")
	r := statutOK(t, h)
	if len(r.Participants) != 2 {
		t.Fatalf("fiches après redémarrage : %d", len(r.Participants))
	}
	for _, p := range r.Participants {
		if p.CoordAddress == "m0@atelier" {
			if p.ProfileRevision != 2 || p.DisplayName != "Appli" || p.Presence.RailStatus != "connected" {
				t.Fatalf("m0 après redémarrage : %+v", p)
			}
		}
		if p.CoordAddress == "m1@atelier" && p.Presence.RailStatus != "registered" {
			t.Fatalf("m1 après redémarrage : %+v", p.Presence)
		}
	}
	hist, _ := b.TraiterDemande(`{"extension":"coord.directory.v1","operation":"history","request_id":"q"}`, "q", "m0@atelier")
	if rh := statutOK(t, hist); len(rh.Evenements) != nbEvenements {
		t.Fatalf("historique après redémarrage : %d", len(rh.Evenements))
	}
	// TTL expiré : pas réannoncé connecté par défaut
	tic2 = 400
	b.DefisEnAttente()
	hs, _ := b.TraiterDemande(`{"extension":"coord.directory.v1","operation":"hello","request_id":"h","filters":{"rail_status":["stale"]}}`, "h", "m0@atelier")
	rs := statutOK(t, hs)
	if len(rs.Participants) != 1 || rs.Participants[0].CoordAddress != "m0@atelier" {
		t.Fatalf("TTL expiré attendu stale : %+v", rs.Participants)
	}
	// mode mémoire (Nouveau) toujours opérationnel
	c := Nouveau()
	accorderLecture(c, "x@atelier")
	if err := c.Inscrire("application", "x@atelier", "x"); err != nil {
		t.Fatal(err)
	}
	hm, _ := c.TraiterDemande(`{"extension":"coord.directory.v1","operation":"hello","request_id":"h"}`, "h", "x@atelier")
	if statutOK(t, hm).Code != CodeOK {
		t.Fatal("mode mémoire cassé")
	}
}
