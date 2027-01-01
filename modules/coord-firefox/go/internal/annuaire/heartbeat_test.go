// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package annuaire

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// Recette SPEC v0.7 §11 (increment 2) : heartbeat authentifie, last_seen_at
// = heure serveur (reported_at jamais utilise pour dater), TTL 90 s paresseux,
// hello fail-closed sur les champs heartbeat, horloge injectable.

func nouvelAnnuaireHorloge(t *testing.T, base time.Time) (*Annuaire, *time.Time) {
	t.Helper()
	a := Nouveau()
	if err := a.Inscrire("application", "app@atelier", "atelier"); err != nil {
		t.Fatal(err)
	}
	if err := a.Inscrire("service", "svc@atelier", "atelier"); err != nil {
		t.Fatal(err)
	}
	now := base
	a.AvecHorloge(func() time.Time { return now })
	return a, &now
}

func TestHeartbeatConnecteEtDateServeur(t *testing.T) {
	base := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	a, now := nouvelAnnuaireHorloge(t, base)
	accorderLecture(a, "app@atelier")
	// reported_at bidon dans le passe : l'heure serveur fait foi (§4.2).
	p, ok := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"heartbeat","request_id":"p1","participant_id":"app@atelier","profile_revision":1,"reported_at":"2020-01-01T00:00:00Z","upstream_status":"healthy"}`, "p1", "app@atelier")
	if !ok {
		t.Fatal("heartbeat non intercepté")
	}
	var r Reponse
	if json.Unmarshal([]byte(p), &r) != nil {
		t.Fatal(p)
	}
	if r.Code != CodeOK || r.Operation != "heartbeat.result" || r.RequestID != "p1" {
		t.Fatalf("réponse : %+v", r)
	}
	if len(r.Participants) != 1 || r.Participants[0].Presence.RailStatus != "connected" {
		t.Fatalf("participant : %+v", r.Participants)
	}
	ls := r.Participants[0].Presence.LastSeenAt
	if ls == nil || *ls != now.UTC().Format(time.RFC3339) {
		t.Fatalf("last_seen_at doit être l'heure serveur %v, eu %v", now, ls)
	}
	if r.Participants[0].Presence.StatusSource != "heartbeat" || r.Participants[0].Presence.StatusReason != "HEARTBEAT_VALID" {
		t.Fatalf("status source/reason : %+v", r.Participants[0].Presence)
	}
	if r.Participants[0].Presence.UpstreamStatus != "healthy" {
		t.Fatalf("upstream_status : %+v", r.Participants[0].Presence)
	}
	// le second participant non encore vu reste registered
	p2, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"hello","request_id":"p2","page_size":10}`, "p2", "app@atelier")
	var r2 Reponse
	if json.Unmarshal([]byte(p2), &r2) != nil {
		t.Fatal(p2)
	}
	if r2.Participants[1].Presence.RailStatus != "registered" || r2.Participants[1].Presence.StatusSource != "local_inventory" {
		t.Fatalf("svc doit rester registered/local_inventory : %+v", r2.Participants[1].Presence)
	}
}

func TestHeartbeatAdresseNonInscriteRefusee(t *testing.T) {
	base := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	a, _ := nouvelAnnuaireHorloge(t, base)
	accorderLecture(a, "app@atelier", "intrus@atelier", "svc@atelier")
	p, ok := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"heartbeat","request_id":"p1","participant_id":"intrus@atelier"}`, "p1", "intrus@atelier")
	if !ok {
		t.Fatal("heartbeat non intercepté")
	}
	var e ReponseErreur
	if json.Unmarshal([]byte(p), &e) != nil || e.Code != CodeNotAuthorized {
		t.Fatalf("code attendu NOT_AUTHORIZED : %s", p)
	}
	// identite fait foi : un participant inscrit qui cite un autre participant_id
	// ne bat que pour lui-meme ; la fiche de l'autre reste intouchée.
	p2, ok2 := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"heartbeat","request_id":"p1","participant_id":"svc@atelier"}`, "p1", "app@atelier")
	if !ok2 {
		t.Fatal("heartbeat non intercepté")
	}
	var r2 Reponse
	if json.Unmarshal([]byte(p2), &r2) != nil || r2.Code != CodeOK {
		t.Fatalf("heartbeat de app@atelier : %s", p2)
	}
	if r2.Participants[0].CoordAddress != "app@atelier" {
		t.Fatalf("le heartbeat doit porter sur le demandeur, pas sur participant_id : %+v", r2.Participants[0])
	}
	p3, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"hello","request_id":"p3","page_size":10}`, "p3", "app@atelier")
	var r3 Reponse
	if json.Unmarshal([]byte(p3), &r3) != nil {
		t.Fatal(p3)
	}
	if r3.Participants[1].CoordAddress != "svc@atelier" || r3.Participants[1].Presence.RailStatus != "registered" {
		t.Fatalf("svc ne doit pas avoir été touché : %+v", r3.Participants[1].Presence)
	}
}

func TestTTLParesseuxStalePuisRevalidation(t *testing.T) {
	base := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	a, now := nouvelAnnuaireHorloge(t, base)
	accorderLecture(a, "app@atelier", "svc@atelier")
	// heartbeat initial des deux participants
	if _, ok := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"heartbeat","request_id":"p1","participant_id":"app@atelier"}`, "p1", "app@atelier"); !ok {
		t.Fatal("heartbeat app non intercepté")
	}
	// horloge avance de 91 s : app ne bat plus, svc si
	*now = base.Add(91 * time.Second)
	if _, ok := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"heartbeat","request_id":"p2","participant_id":"svc@atelier"}`, "p2", "svc@atelier"); !ok {
		t.Fatal("heartbeat svc non intercepté")
	}
	// hello : evaluation paresseuse du TTL, app passe stale
	p, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"hello","request_id":"p3","page_size":10}`, "p3", "app@atelier")
	var r Reponse
	if json.Unmarshal([]byte(p), &r) != nil {
		t.Fatal(p)
	}
	if r.Participants[0].Presence.RailStatus != "stale" || r.Participants[0].Presence.StatusReason != "TTL_EXPIRE" || r.Participants[0].Presence.StatusSource != "ttl" {
		t.Fatalf("app doit être stale/TTL_EXPIRE : %+v", r.Participants[0].Presence)
	}
	if r.Participants[1].Presence.RailStatus != "connected" {
		t.Fatalf("svc doit rester connected : %+v", r.Participants[1].Presence)
	}
	// un heartbeat de app revalide la presence (stale -> connected)
	*now = base.Add(95 * time.Second)
	p2, ok := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"heartbeat","request_id":"p4","participant_id":"app@atelier"}`, "p4", "app@atelier")
	if !ok {
		t.Fatal("heartbeat revalidation non intercepté")
	}
	var r2 Reponse
	if json.Unmarshal([]byte(p2), &r2) != nil {
		t.Fatal(p2)
	}
	if r2.Code != CodeOK || r2.Participants[0].Presence.RailStatus != "connected" || r2.Participants[0].Presence.StatusReason != "HEARTBEAT_VALID" {
		t.Fatalf("revalidation : %+v", r2.Participants[0].Presence)
	}
	ls := r2.Participants[0].Presence.LastSeenAt
	if ls == nil || *ls != base.Add(95*time.Second).UTC().Format(time.RFC3339) {
		t.Fatalf("last_seen_at apres revalidation : %v", ls)
	}
}

func TestHelloRefuseChampsHeartbeat(t *testing.T) {
	base := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	a, _ := nouvelAnnuaireHorloge(t, base)
	accorderLecture(a, "app@atelier")
	p, ok := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"hello","request_id":"p1","upstream_status":"healthy"}`, "p1", "app@atelier")
	if !ok {
		t.Fatal("hello non intercepté")
	}
	var e ReponseErreur
	if json.Unmarshal([]byte(p), &e) != nil || e.Code != CodeInvalidRequest {
		t.Fatalf("code attendu INVALID_REQUEST : %s", p)
	}
	if !strings.Contains(p, "champs heartbeat") {
		t.Fatalf("motif attendu : %s", p)
	}
}

func TestHeartbeatUpstreamStatusInvalide(t *testing.T) {
	base := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	a, _ := nouvelAnnuaireHorloge(t, base)
	p, ok := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"heartbeat","request_id":"p1","participant_id":"app@atelier","upstream_status":"vert"}`, "p1", "app@atelier")
	if !ok {
		t.Fatal("heartbeat non intercepté")
	}
	var e ReponseErreur
	if json.Unmarshal([]byte(p), &e) != nil || e.Code != CodeInvalidRequest {
		t.Fatalf("code attendu INVALID_REQUEST : %s", p)
	}
	// reported_at hors RFC 3339 : refuse aussi
	p2, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"heartbeat","request_id":"p1","participant_id":"app@atelier","reported_at":"il y a 5 minutes"}`, "p1", "app@atelier")
	var e2 ReponseErreur
	if json.Unmarshal([]byte(p2), &e2) != nil || e2.Code != CodeInvalidRequest {
		t.Fatalf("reported_at invalide : %s", p2)
	}
}
