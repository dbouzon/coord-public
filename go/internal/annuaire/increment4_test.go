// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Recettes SPEC v0.7 §11 couvertes par l'incrément 4 : n°4 (annonce),
// n°16 (concurrence expected_profile_revision), n°15 (bornes et champs
// inconnus), n°24 (opérations de fiche depuis unreachable), quota d'écriture
// §7, retrait volontaire §4.5. Horloge contrôlée, aucun réseau, aucun LLM.

package annuaire

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

func annuaireHorloge() (*Annuaire, *int) {
	n := 0
	base := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	a := Nouveau().AvecHorloge(func() time.Time { n++; return base.Add(time.Duration(n) * time.Second) })
	return a, &n
}

// payloadAnnonce : payload announce/profile.update complet ; addr doit
// être vide ou égale à l'adresse authentifiée (§4.1).
func payloadAnnonce(op, nom, revision, addr string) string {
	return `{"extension":"coord.directory.v1","operation":"` + op + `","request_id":"p1","expected_profile_revision":` + revision + `,"participant":{"participant_type":"application","display_name":"` + nom + `","coord_address":"` + addr + `","software":{"name":"coord-connector","version":"1.2.0"},"compatibility":{"coord_lang":["0.7"]},"capabilities":[{"id":"text.generate","input":["text/plain"],"output":["text/plain"]}]}}`
}

func statutOK(t *testing.T, p string) Reponse {
	t.Helper()
	var r Reponse
	if json.Unmarshal([]byte(p), &r) != nil {
		t.Fatal(p)
	}
	return r
}

func statutErreur(t *testing.T, p string) ReponseErreur {
	t.Helper()
	var e ReponseErreur
	if json.Unmarshal([]byte(p), &e) != nil {
		t.Fatal(p)
	}
	return e
}

// Recette 4 : profil autorisé accepté, révision fixée par le serveur,
// événement créé ; l'annonce ne rend pas le participant connected.
func TestAnnonceProfilAutorise(t *testing.T) {
	a, _ := annuaireHorloge()
	if err := a.Inscrire("application", "app@atelier", "atelier"); err != nil {
		t.Fatal(err)
	}
	rep, ok := a.TraiterDemande(payloadAnnonce("announce", "Appli exemple", "0", "app@atelier"), "p1", "app@atelier")
	if !ok {
		t.Fatal("announce non intercepté")
	}
	r := statutOK(t, rep)
	if r.Code != CodeOK || r.Operation != "announce.result" || r.RequestID != "p1" {
		t.Fatalf("announce : %+v", r)
	}
	if len(r.Participants) != 1 || r.Participants[0].ProfileRevision != 2 {
		t.Fatalf("révision attendue 2 : %+v", r.Participants)
	}
	if r.Participants[0].DisplayName != "Appli exemple" || len(r.Participants[0].Capabilities) != 1 {
		t.Fatalf("profil non appliqué : %+v", r.Participants[0])
	}
	if r.Participants[0].Presence.RailStatus != "registered" {
		t.Fatalf("l'annonce ne connecte pas : %s", r.Participants[0].Presence.RailStatus)
	}
	// événement profile.updated avec révisions avant/après (§6, corr. n°7)
	evs := a.Evenements()
	var maj *Evenement
	for i := range evs {
		if evs[i].Type == "profile.updated" {
			maj = &evs[i]
		}
	}
	if maj == nil || maj.RevisionAvant != 1 || maj.RevisionApres != 2 {
		t.Fatalf("événement profile.updated : %+v", maj)
	}
}

// Recette 4 : adresse usurpée, participant non préprovisionné, champ
// système dans le profil : refusés sans effet. Recette 15 : profil
// invalide = PROFILE_REJECTED, pas d'écriture partielle.
func TestAnnonceRefusFailClosed(t *testing.T) {
	a, _ := annuaireHorloge()
	accorderLecture(a, "app@atelier", "autre@atelier", "inconnu@atelier")
	a.Inscrire("application", "app@atelier", "atelier")
	a.Inscrire("application", "autre@atelier", "atelier")
	// participant non préprovisionné
	rep, ok := a.TraiterDemande(payloadAnnonce("announce", "X", "0", ""), "p1", "inconnu@atelier")
	if !ok || statutErreur(t, rep).Code != CodeNotAuthorized {
		t.Fatalf("non préprovisionné : %s", rep)
	}
	// usurpation d'une autre adresse
	rep, _ = a.TraiterDemande(payloadAnnonce("announce", "X", "0", "autre@atelier"), "p1", "app@atelier")
	if statutErreur(t, rep).Code != CodeNotAuthorized {
		t.Fatalf("usurpation acceptée : %s", rep)
	}
	// champ système dans le profil : INVALID_REQUEST (décodage strict)
	rep, _ = a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"announce","request_id":"p1","participant":{"participant_type":"application","participant_id":"choisi-par-moi"}}`, "p1", "app@atelier")
	if statutErreur(t, rep).Code != CodeInvalidRequest {
		t.Fatalf("champ système accepté : %s", rep)
	}
	// profil invalide : PROFILE_REJECTED, aucun effet
	rep, _ = a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"announce","request_id":"p1","participant":{"participant_type":"extra_terrestre"}}`, "p1", "app@atelier")
	if statutErreur(t, rep).Code != CodeProfileRejected {
		t.Fatalf("type inconnu : %s", rep)
	}
	for _, ev := range a.Evenements() {
		if ev.Type == "profile.updated" {
			t.Fatal("écriture partielle journalisée sur refus")
		}
	}
	h, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"hello","request_id":"p1"}`, "p1", "app@atelier")
	if hr := statutOK(t, h); hr.Participants[0].ProfileRevision != 1 {
		t.Fatalf("révision modifiée sur refus : %d", hr.Participants[0].ProfileRevision)
	}
}

// Recette 16 : deux mises à jour à même expected_profile_revision : une
// seule réussit, l'autre reçoit STALE_PROFILE_REVISION sans écriture partielle.
func TestProfileUpdateConcurrence(t *testing.T) {
	a, _ := annuaireHorloge()
	a.Inscrire("application", "app@atelier", "atelier")
	p1, _ := a.TraiterDemande(payloadAnnonce("profile.update", "Nom A", "1", ""), "p1", "app@atelier")
	if r := statutOK(t, p1); r.Code != CodeOK {
		t.Fatalf("première mise à jour : %s", p1)
	}
	// même révision attendue que la première : périmée
	p2, _ := a.TraiterDemande(payloadAnnonce("profile.update", "Nom B", "1", ""), "p2", "app@atelier")
	if e := statutErreur(t, p2); e.Code != CodeStaleProfileRevision {
		t.Fatalf("concurrence : %s", p2)
	}
	// aucun effet partiel : Nom A écrasé seulement par la mise à jour valide
	p3, _ := a.TraiterDemande(payloadAnnonce("profile.update", "Nom C", "2", ""), "p3", "app@atelier")
	if r := statutOK(t, p3); r.Code != CodeOK || r.Participants[0].DisplayName != "Nom C" || r.Participants[0].ProfileRevision != 3 {
		t.Fatalf("après concurrence : %+v", r.Participants[0])
	}
	// expected_profile_revision absent : INVALID_REQUEST
	p4, _ := a.TraiterDemande(payloadAnnonce("profile.update", "Nom D", "0", ""), "p4", "app@atelier")
	if e := statutErreur(t, p4); e.Code != CodeInvalidRequest {
		t.Fatalf("révision absente : %s", p4)
	}
}

// Recette 24 : les opérations de fiche restent autorisées en unreachable.
func TestOpsFicheDepuisUnreachable(t *testing.T) {
	a, tic := annuaireHorloge()
	accorderLecture(a, "app@atelier")
	a.Inscrire("application", "app@atelier", "atelier")
	hb := `{"extension":"coord.directory.v1","operation":"heartbeat","request_id":"h"}`
	p, _ := a.TraiterDemande(hb, "h", "app@atelier")
	if statutOK(t, p).Code != CodeOK {
		t.Fatal(p)
	}
	*tic = 90 // 91 s : stale + défi 1
	a.DefisEnAttente()
	for i := 0; i < 4; i++ {
		*tic += 40 // expiration, relance, expiration, unreachable
		a.DefisEnAttente()
	}
	h, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"hello","request_id":"h","filters":{"rail_status":["unreachable"]}}`, "h", "app@atelier")
	if r := statutOK(t, h); len(r.Participants) != 1 || r.Participants[0].Presence.RailStatus != "unreachable" {
		t.Fatalf("état attendu unreachable : %+v", r.Participants)
	}
	// profile.update autorisé depuis unreachable (§3.5)
	pu, _ := a.TraiterDemande(payloadAnnonce("profile.update", "Toujours là", "1", ""), "pu", "app@atelier")
	if r := statutOK(t, pu); r.Code != CodeOK {
		t.Fatalf("profile.update en unreachable : %s", pu)
	}
	// withdraw autorisé depuis unreachable (§3.5)
	w, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"withdraw","request_id":"w"}`, "w", "app@atelier")
	if r := statutOK(t, w); r.Code != CodeOK || r.Operation != "withdraw.result" {
		t.Fatalf("withdraw en unreachable : %s", w)
	}
}

// §4.5 : retrait volontaire -> disabled, défis cessés, heartbeat refusé,
// historique conservé ; withdraw avec champs parasites : INVALID_REQUEST.
func TestRetraitVolontaire(t *testing.T) {
	a, _ := annuaireHorloge()
	accorderLecture(a, "app@atelier")
	a.Inscrire("application", "app@atelier", "atelier")
	w, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"withdraw","request_id":"w"}`, "w", "app@atelier")
	if r := statutOK(t, w); r.Code != CodeOK {
		t.Fatalf("withdraw : %s", w)
	}
	h, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"hello","request_id":"h"}`, "h", "app@atelier")
	if r := statutOK(t, h); len(r.Participants) != 1 || r.Participants[0].Presence.RailStatus != "disabled" {
		t.Fatalf("fiche attendue disabled : %+v", r.Participants)
	}
	hb, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"heartbeat","request_id":"hb"}`, "hb", "app@atelier")
	if e := statutErreur(t, hb); e.Code != CodeNotAuthorized {
		t.Fatalf("heartbeat après retrait : %s", hb)
	}
	// réactivation impossible par l'annonceur (§4.5)
	an, _ := a.TraiterDemande(payloadAnnonce("announce", "Reviens", "0", ""), "an", "app@atelier")
	if e := statutErreur(t, an); e.Code != CodeNotAuthorized {
		t.Fatalf("annonce après retrait : %s", an)
	}
	// historique conservé
	trouve := false
	for _, ev := range a.Evenements() {
		if ev.Type == "participant.disabled" && ev.Raison == "RETRAIT_VOLONTAIRE" {
			trouve = true
		}
	}
	if !trouve {
		t.Fatal("événement participant.disabled absent")
	}
	// champs parasites sur withdraw : INVALID_REQUEST
	a2, _ := annuaireHorloge()
	a2.Inscrire("application", "app@atelier", "atelier")
	wp, _ := a2.TraiterDemande(`{"extension":"coord.directory.v1","operation":"withdraw","request_id":"w","page_size":10}`, "w", "app@atelier")
	if e := statutErreur(t, wp); e.Code != CodeInvalidRequest {
		t.Fatalf("withdraw avec page_size : %s", wp)
	}
}

// §7 : quota announce/profile.update à 10 par minute et par adresse,
// RATE_LIMITED sans effet ; les autres adresses ne sont pas pénalisées.
func TestQuotaEcriture(t *testing.T) {
	a, _ := annuaireHorloge()
	accorderLecture(a, "app@atelier", "autre@atelier")
	a.Inscrire("application", "app@atelier", "atelier")
	a.Inscrire("application", "autre@atelier", "atelier")
	var dernier string
	for i := 0; i < 11; i++ {
		// request_id distinct à chaque annonce : l'idempotence de announce
		// (constat n°2) ne consomme pas le quota sur un rejeu identique.
		dernier, _ = a.TraiterDemande(payloadAnnonce("announce", "X", "0", ""), fmt.Sprintf("p%d", i), "app@atelier")
	}
	if e := statutErreur(t, dernier); e.Code != CodeRateLimited {
		t.Fatalf("11e annonce : %s", dernier)
	}
	// aucune écriture lors du refus : révision = 1 + 10 annonces acceptées
	h, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"hello","request_id":"h"}`, "h", "app@atelier")
	if r := statutOK(t, h); r.Participants[0].ProfileRevision != 11 {
		t.Fatalf("révision attendue 11 : %d", r.Participants[0].ProfileRevision)
	}
	// l'autre adresse n'est pas affectée
	o, _ := a.TraiterDemande(payloadAnnonce("announce", "Y", "0", "autre@atelier"), "o", "autre@atelier")
	if statutOK(t, o).Code != CodeOK {
		t.Fatalf("quota global au lieu de par adresse : %s", o)
	}
}

// Fail-closed : hello/heartbeat refusent les champs de fiche ; payload
// annuaire invalide = INVALID_REQUEST, pas de repli v0.6 (recette 15).
func TestChampsFicheFailClosed(t *testing.T) {
	a, _ := annuaireHorloge()
	accorderLecture(a, "app@atelier")
	a.Inscrire("application", "app@atelier", "atelier")
	h, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"hello","request_id":"h","participant":{"participant_type":"application"}}`, "h", "app@atelier")
	if e := statutErreur(t, h); e.Code != CodeInvalidRequest {
		t.Fatalf("hello avec participant : %s", h)
	}
	hb, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"heartbeat","request_id":"h","expected_profile_revision":3}`, "h", "app@atelier")
	if e := statutErreur(t, hb); e.Code != CodeInvalidRequest {
		t.Fatalf("heartbeat avec révision : %s", hb)
	}
	// payload annuaire avec champ inconnu : refus fonctionnel, intercepté
	x, ok := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"hello","request_id":"h","champ_inconnu":1}`, "h", "app@atelier")
	if !ok || statutErreur(t, x).Code != CodeInvalidRequest {
		t.Fatalf("champ inconnu : ok=%v %s", ok, x)
	}
	// payload hors extension : pas-annuaire, traitement v0.6 inchangé
	if _, ok := a.TraiterDemande(`{"operation":"hello"}`, "p", "app@atelier"); ok {
		t.Fatal("payload hors extension intercepté à tort")
	}
}
