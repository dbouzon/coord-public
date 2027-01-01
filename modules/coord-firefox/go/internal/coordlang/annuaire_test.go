// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordlang

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"coordengine/internal/annuaire"
)

// Recette SPEC v0.7 §11 (increment 1) : hello via DEMANDE/INFO corrélé,
// version v0.7 draft atelier uniquement, non-régression v0.6 des paquets
// non annuaire vers la tour.

const helloID = "0183f2a1-7c21-7abc-8f3d-2e9a1b4c5d71"

func busAnnuaire(t *testing.T, production bool) *Bus {
	t.Helper()
	b, err := NouveauBus(Config{
		DB:         filepath.Join(t.TempDir(), "reg.db"),
		Production: production,
		Versions:   map[string]string{"0.6": "frozen", "0.7": "draft"},
	})
	if err != nil {
		t.Fatalf("NouveauBus : %v", err)
	}
	b.InscrireProcess("atelier-01", []string{"ia_critique@atelier-01", "ia_verif@atelier-01"})
	b.InscrireProcess("systeme", []string{AdresseTour})
	b.EmettreJeton("secret-critique", []string{"ia_critique@atelier-01"}, time.Time{})
	b.EmettreJeton("secret-tour", []string{AdresseTour}, time.Time{})
	return b
}

func paquetHello() Paquet {
	return Paquet{
		ID:          helloID,
		LangVersion: LangVersion07,
		Tour:        0,
		Depart:      "ia_critique@atelier-01",
		Arrivee:     AdresseTour,
		Intention:   IntentionDemande,
		Horodatage:  "2026-12-11T12:00:00Z",
		Payload:     `{"extension":"coord.directory.v1","operation":"hello","request_id":"` + helloID + `"}`,
	}
}

// TestHelloReponseInfoCorrelee : la tour répond INFO corrélé par request_id
// dans la boîte de l'émetteur authentifié (SPEC v0.7 §2, §4.6).
func TestHelloReponseInfoCorrelee(t *testing.T) {
	b := busAnnuaire(t, false)
	defer b.Fermer()
	dir := annuaire.Nouveau()
	if err := dir.Inscrire("application", "ia_critique@atelier-01", "atelier-01"); err != nil {
		t.Fatal(err)
	}
	if err := dir.Inscrire("ai_connector", "ia_verif@atelier-01", "atelier-01"); err != nil {
		t.Fatal(err)
	}
	polL := annuaire.NouvellePolitique()
	polL.Definir("ia_critique@atelier-01", &annuaire.Droits{Lecture: true})
	polL.Definir("ia_verif@atelier-01", &annuaire.Droits{Lecture: true})
	dir.DefinirPolitique(polL)
	b.AttacherAnnuaire(dir)

	p := signer(t, paquetHello())
	statut, rj := b.Deposer(p, "secret-critique", LangVersion07)
	if rj != nil {
		t.Fatalf("rejet inattendu : %+v", rj)
	}
	if statut != StatutNormal {
		t.Fatalf("statut : %s", statut)
	}
	l, rj := b.Boite("ia_critique@atelier-01", "secret-critique")
	if rj != nil || l.Paquet.ID == "" {
		t.Fatalf("boîte vide ou rejet : %+v %+v", l, rj)
	}
	if l.Paquet.Intention != IntentionInfo || l.Paquet.Depart != AdresseTour {
		t.Fatalf("réponse attendue INFO de la tour : %+v", l.Paquet)
	}
	if l.Paquet.Arrivee != "ia_critique@atelier-01" || l.Paquet.Tour != p.Tour {
		t.Fatalf("adressage/tour : %+v", l.Paquet)
	}
	var rep struct {
		Extension    string `json:"extension"`
		Operation    string `json:"operation"`
		RequestID    string `json:"request_id"`
		Code         string `json:"code"`
		Participants []struct {
			CoordAddress string `json:"coord_address"`
			Presence     struct {
				RailStatus string `json:"rail_status"`
			} `json:"presence"`
		} `json:"participants"`
	}
	if err := json.Unmarshal([]byte(l.Paquet.Payload), &rep); err != nil {
		t.Fatal(l.Paquet.Payload)
	}
	if rep.Operation != "hello.result" || rep.Code != annuaire.CodeOK {
		t.Fatalf("hello.result : %+v", rep)
	}
	if rep.RequestID != helloID {
		t.Fatalf("corrélation request_id : %s", rep.RequestID)
	}
	if len(rep.Participants) != 2 {
		t.Fatalf("carte : %d participants", len(rep.Participants))
	}
	for _, pp := range rep.Participants {
		if pp.Presence.RailStatus != "registered" {
			t.Fatalf("inventaire local = registered, pas connected : %+v", pp)
		}
	}
}

// TestHelloRefuseEnProduction : v0.7 draft rejetée en production (§0, §11.2).
func TestHelloRefuseEnProduction(t *testing.T) {
	b := busAnnuaire(t, true)
	defer b.Fermer()
	b.AttacherAnnuaire(annuaire.Nouveau())
	p := signer(t, paquetHello())
	if _, rj := b.Deposer(p, "secret-critique", LangVersion07); rj == nil {
		t.Fatal("v0.7 acceptée en production")
	}
}

// TestHelloSansDraftDeclare : sans inscription 0.7 au registre des versions,
// le paquet v0.7 est rejeté, même hors production.
func TestHelloSansDraftDeclare(t *testing.T) {
	b, err := NouveauBus(Config{DB: filepath.Join(t.TempDir(), "reg.db")})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Fermer()
	b.AttacherAnnuaire(annuaire.Nouveau())
	p := signer(t, paquetHello())
	if _, rj := b.Deposer(p, "secret-critique", LangVersion07); rj == nil {
		t.Fatal("v0.7 acceptée sans inscription draft")
	}
}

// TestDemandeTourNonAnnuaireInchangee : un DEMANDE hors profil annuaire
// vers la tour suit la livraison v0.6 (boîte systeme), pas de réponse INFO.
func TestDemandeTourNonAnnuaireInchangee(t *testing.T) {
	b := busAnnuaire(t, false)
	defer b.Fermer()
	b.AttacherAnnuaire(annuaire.Nouveau())
	p := signer(t, Paquet{
		ID:          "0183f2a1-7c21-7abc-8f3d-2e9a1b4c5d72",
		LangVersion: LangVersion,
		Tour:        0,
		Depart:      "ia_critique@atelier-01",
		Arrivee:     AdresseTour,
		Intention:   IntentionDemande,
		Horodatage:  "2026-12-11T12:00:00Z",
		Payload:     "question hors annuaire",
	})
	if statut, rj := b.Deposer(p, "secret-critique", LangVersion); rj != nil {
		t.Fatalf("rejet inattendu : %+v", rj)
	} else if statut != StatutNormal {
		t.Fatalf("statut : %s", statut)
	}
	// livré à la boîte de la tour, pas de INFO dans celle de l'émetteur
	l, _ := b.Boite(AdresseTour, "secret-tour")
	if l.Paquet.ID != p.ID {
		t.Fatalf("la DEMANDE non annuaire doit rester en boîte tour : %+v", l)
	}
	l2, _ := b.Boite("ia_critique@atelier-01", "secret-critique")
	if l2.Paquet.ID != "" {
		t.Fatalf("aucune INFO attendue : %+v", l2.Paquet)
	}
}
