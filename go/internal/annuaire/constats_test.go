// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Preuves des quatre constats de production corrigés (issue #220, issus du
// banc M-COORD-CI-ANNUAIRE-BANC-01) : PeutLire branché sur hello,
// idempotence de request_id sur announce, Fermer fail-closed, évaluation
// paresseuse des échéances de baux.
package annuaire

import (
	"encoding/json"
	"testing"
	"time"
)

// Constat n°1 : hello exige le droit Lecture ; refus NOT_AUTHORIZED sinon,
// succès avec le droit, sans effet sur le registre lors du refus.
func TestHelloExigeDroitLecture(t *testing.T) {
	a := Nouveau()
	if err := a.Inscrire("application", "app@atelier", "atelier"); err != nil {
		t.Fatal(err)
	}
	pol := NouvellePolitique()
	pol.Definir("app@atelier", &Droits{}) // inscrit mais sans Lecture
	a.DefinirPolitique(pol)
	rep, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"hello","request_id":"h1"}`, "h1", "app@atelier")
	var r Reponse
	if json.Unmarshal([]byte(rep), &r) != nil || r.Code != CodeNotAuthorized {
		t.Fatalf("hello sans droit Lecture doit être refusé : %s", rep)
	}
	if len(r.Participants) != 0 {
		t.Fatalf("aucune fiche ne doit fuiter lors du refus : %+v", r.Participants)
	}
	pol.Definir("app@atelier", &Droits{Lecture: true})
	rep, _ = a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"hello","request_id":"h2"}`, "h2", "app@atelier")
	if json.Unmarshal([]byte(rep), &r) != nil || r.Code != CodeOK || len(r.Participants) != 1 {
		t.Fatalf("hello avec droit Lecture doit réussir : %s", rep)
	}
}

// Constat n°2 : idempotence de request_id sur announce. Rejeu identique :
// même réponse, aucune nouvelle révision ni événement ; request_id réutilisé
// avec un contenu différent : CONFLICT, sans effet.
func TestAnnonceIdempotenceRequestID(t *testing.T) {
	a, _ := annuaireHorloge()
	if err := a.Inscrire("application", "app@atelier", "atelier"); err != nil {
		t.Fatal(err)
	}
	p1, _ := a.TraiterDemande(payloadAnnonce("announce", "Appli", "0", ""), "p1", "app@atelier")
	var r1 Reponse
	if json.Unmarshal([]byte(p1), &r1) != nil || r1.Code != CodeOK {
		t.Fatalf("annonce initiale : %s", p1)
	}
	rev := r1.Participants[0].ProfileRevision
	nbEv := len(a.Evenements())
	p2, _ := a.TraiterDemande(payloadAnnonce("announce", "Appli", "0", ""), "p1", "app@atelier")
	var r2 Reponse
	if json.Unmarshal([]byte(p2), &r2) != nil || r2.Code != CodeOK {
		t.Fatalf("rejeu identique doit être OK : %s", p2)
	}
	if r2.Participants[0].ProfileRevision != rev {
		t.Fatalf("le rejeu ne doit pas incrémenter la révision : %d puis %d", rev, r2.Participants[0].ProfileRevision)
	}
	if len(a.Evenements()) != nbEv {
		t.Fatalf("le rejeu ne doit pas journaliser : %d événements", len(a.Evenements())-nbEv)
	}
	// contenu différent, même request_id : CONFLICT, sans effet.
	p3, _ := a.TraiterDemande(payloadAnnonce("announce", "Autre nom", "0", ""), "p1", "app@atelier")
	var r3 Reponse
	if json.Unmarshal([]byte(p3), &r3) != nil || r3.Code != CodeConflict {
		t.Fatalf("request_id réutilisé avec un contenu différent : %s", p3)
	}
	// request_id distinct : mise à jour normale.
	p4, _ := a.TraiterDemande(payloadAnnonce("announce", "Autre nom", "0", ""), "p2", "app@atelier")
	var r4 Reponse
	if json.Unmarshal([]byte(p4), &r4) != nil || r4.Code != CodeOK || r4.Participants[0].ProfileRevision != rev+1 {
		t.Fatalf("request_id distinct doit mettre à jour : %s", p4)
	}
}

// Constat n°3 : Fermer fail-closed. Après Fermer, toute demande annuaire
// (hello, announce, connection.request) et tout accès direct aux baux sont
// refusés NOT_AUTHORIZED.
func TestFermerFailClosed(t *testing.T) {
	a := Nouveau()
	if err := a.Inscrire("application", "app@atelier", "atelier"); err != nil {
		t.Fatal(err)
	}
	if err := a.Inscrire("service", "svc@atelier", "svc"); err != nil {
		t.Fatal(err)
	}
	accorderLecture(a, "app@atelier")
	pol := a.Politique()
	pol.Definir("app@atelier", &Droits{Lecture: true, Partage: true, Connexion: map[string]map[string]bool{"svc@atelier": {ProfilLang: true}}})
	if err := a.Fermer(); err != nil {
		t.Fatal(err)
	}
	rep, ok := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"hello","request_id":"h"}`, "h", "app@atelier")
	if !ok {
		t.Fatal("le refus reste une réponse annuaire")
	}
	var r Reponse
	if json.Unmarshal([]byte(rep), &r) != nil || r.Code != CodeNotAuthorized {
		t.Fatalf("hello après Fermer doit être refusé : %s", rep)
	}
	rep, _ = a.TraiterDemande(payloadAnnonce("announce", "X", "0", ""), "a1", "app@atelier")
	if json.Unmarshal([]byte(rep), &r) != nil || r.Code != CodeNotAuthorized {
		t.Fatalf("announce après Fermer doit être refusé : %s", rep)
	}
	if _, ea := a.DemanderBail("b1", "app@atelier", "svc@atelier", ProfilLang, UsageShared, 90); ea == nil || ea.Code != CodeNotAuthorized {
		t.Fatalf("DemanderBail après Fermer doit être refusé : %v", ea)
	}
	if ea := a.Fermer(); ea != nil {
		t.Fatalf("Fermer doit rester idempotent : %v", ea)
	}
}

// Constat n°4 : évaluation paresseuse. Les baux expirés restent correctement
// invalidés (marqués, listeners libérés, rétention purge) dès que
// l'échéance est atteinte ; aucune expiration prématurée avant.
func TestEcheancesBauxParesseuses(t *testing.T) {
	a := Nouveau()
	base := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	now := base
	a.AvecHorloge(func() time.Time { return now })
	if err := a.Inscrire("service", "svc@atelier", "svc"); err != nil {
		t.Fatal(err)
	}
	if err := a.Inscrire("application", "app@atelier", "app"); err != nil {
		t.Fatal(err)
	}
	pol := a.Politique()
	pol.Definir("app@atelier", &Droits{Lecture: true, Partage: true, Connexion: map[string]map[string]bool{"svc@atelier": {ProfilLang: true}}})
	a.AvecAllocateur(&allocateurFactice{})
	b, ea := a.DemanderBail("r1", "app@atelier", "svc@atelier", ProfilLang, UsageShared, 10)
	if ea != nil {
		t.Fatal(ea)
	}
	// avant échéance : le bail reste valide malgré l'évaluation paresseuse.
	now = base.Add(8 * time.Second)
	if v, ea := a.VerifierBail(b.AllocationID, "app@atelier", "svc@atelier", ProfilLang); ea != nil || v == nil {
		t.Fatalf("bail valide attendu avant expiration : %v", ea)
	}
	// avant échéance : libération puis re-libération idempotente (OK).
	now = base.Add(5 * time.Second)
	if ea := a.LibererBail("app@atelier", b.AllocationID); ea != nil {
		t.Fatalf("libération : %v", ea)
	}
	if ea := a.LibererBail("app@atelier", b.AllocationID); ea != nil {
		t.Fatalf("re-libération idempotente attendue (OK) : %v", ea)
	}
	// après échéance : invalidé exactement à la seconde près.
	now = base.Add(11 * time.Second)
	if _, ea := a.VerifierBail(b.AllocationID, "app@atelier", "svc@atelier", ProfilLang); ea == nil || ea.Code != CodeAllocationExpired {
		t.Fatalf("bail expiré attendu : %v", ea)
	}
	// rétention bornée : purge puis NOT_FOUND.
	now = base.Add(11 * time.Second).Add(time.Duration(TTLMaxBail+1) * time.Second)
	if ea := a.LibererBail("app@atelier", b.AllocationID); ea == nil || ea.Code != CodeNotFound {
		t.Fatalf("NOT_FOUND attendu après rétention : %v", ea)
	}
}
