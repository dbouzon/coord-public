// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8844-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Recette du raccord durci — SPEC-COORD-A2A-RACCORD-01 v0.6 (candidate).
// Factices et boucle locale uniquement, 0 €. Chaque test cible un critère
// de la spec : §2.9 limites, §4.1 durabilité, §4.3 phases, §4.6
// auto-réception, D-1 classification, D-2 conservation.
package a2a

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// R1 : redirection 3xx = refus de l'appel (§2.9, §6.4b).
func TestRaccordRedirectionRefusee(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "/ailleurs")
		w.WriteHeader(http.StatusFound)
	}))
	defer srv.Close()
	client := clientDurci(jetonModule)
	resp, err := client.Get(srv.URL)
	if err == nil {
		resp.Body.Close()
		t.Fatalf("redirection attendue refusée, statut %d", resp.StatusCode)
	}
	if !errors.Is(err, ErrRedirectionRefusee) {
		t.Fatalf("REDIRECTION_REFUSEE attendue : %v", err)
	}
}

// R2 : réponse au-delà de 1 MiB = refus, jamais de troncature (§2.9).
func TestRaccordReponseTropGrande(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gros := make([]byte, TailleReponseMax+16)
		w.Write(gros)
	}))
	defer srv.Close()
	client := clientDurci(jetonModule)
	resp, err := client.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	tampon := make([]byte, 4096)
	for {
		if _, err := resp.Body.Read(tampon); err != nil {
			if !errors.Is(err, ErrReponseTropGrande) {
				t.Fatalf("REPONSE_TROP_GRANDE attendue : %v", err)
			}
			return
		}
	}
}

// R3 : auto-réception critère OU — même URL seule OU même agentId seul
// suffisent au refus (§4.6, §6.4j).
func TestRaccordAutoReception(t *testing.T) {
	self := Identite{URLService: "http://127.0.0.1:9999", AgentID: "coord-soi"}
	if err := VerifierAutoReception("http://127.0.0.1:9999/", "autre-agent", self); !errors.Is(err, ErrAutoReception) {
		t.Fatalf("même URL seule doit refuser : %v", err)
	}
	if err := VerifierAutoReception("http://127.0.0.1:7777/", "COORD-SOI", self); !errors.Is(err, ErrAutoReception) {
		t.Fatalf("même agentId seul doit refuser : %v", err)
	}
	if err := VerifierAutoReception("http://127.0.0.1:7777/", "agent-tiers", self); err != nil {
		t.Fatalf("destination distincte doit passer : %v", err)
	}
	if err := VerifierAutoReception("http://127.0.0.1:9999/", "", Identite{}); err != nil {
		t.Fatalf("identité vide = contrôle non applicable : %v", err)
	}
}

// raccordTestDemarre : agent factice + rail durci sur registre temporaire.
func raccordTestDemarre(t *testing.T, self Identite) (*Rail, *ServeurFactice, func()) {
	t.Helper()
	srv, err := DemarrerAgentFactice("agent-raccord", ExecEchoFactice{}, jetonModule)
	if err != nil {
		t.Fatal(err)
	}
	reg := filepath.Join(t.TempDir(), "rail-registre.json")
	rail, err := NouveauRailDurci(context.Background(), srv.URL(), jetonModule, reg, self)
	if err != nil {
		srv.Fermer()
		t.Fatal(err)
	}
	return rail, srv, srv.Fermer
}

// R4 : délégation durcie nominale — phase APPEL_EMIS persistée AU MOMENT de
// l'émission, requestId de rattachement, résultat résolu (§4.3, §4.5).
func TestRaccordDelegationNominale(t *testing.T) {
	rail, _, fermer := raccordTestDemarre(t, Identite{URLService: "http://127.0.0.1:1", AgentID: "coord-soi"})
	defer fermer()
	e, _, err := rail.DeleguerDurci(context.Background(), "executer", "ECHO:CHARGE-RACCORD", "cle-r4")
	if err != nil {
		t.Fatal(err)
	}
	if e.Phase != PhaseAppelEmis {
		t.Fatalf("phase APPEL_EMIS attendue : %s", e.Phase)
	}
	if strings.TrimSpace(e.RequestID) == "" {
		t.Fatal("requestId de rattachement exigé (§4.5)")
	}
	if e.Etat != EtatAchevee || !e.Resolu {
		t.Fatalf("tâche achevée résolue attendue : %+v", e)
	}
	raw, err := os.ReadFile(rail.Chemin())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), PhaseAppelEmis) {
		t.Fatalf("registre durable doit porter APPEL_EMIS : %s", raw)
	}
}

// R5 : crash entre réservation et émission — l'état EXACT
// RESERVATION_OUVERTE est persisté et remonté au pilote (§4.3, §6.2b).
func TestRaccordReservationPersisteeCrash(t *testing.T) {
	rail, srv, fermer := raccordTestDemarre(t, Identite{})
	defer fermer()
	if err := rail.Reserver("executer", "cle-r5"); err != nil {
		t.Fatal(err)
	}
	// Le processus s'arrête AVANT émission (aucun réseau n'a eu lieu) : le
	// registre est relu à froid par une NOUVELLE instance du rail.
	reg := rail.Chemin()
	rail2, err := NouveauRailDurci(context.Background(), srv.URL(), jetonModule, reg, Identite{})
	if err != nil {
		t.Fatal(err)
	}
	nonResolues := rail2.NonResolues()
	if len(nonResolues) != 1 || nonResolues[0].Cle != "cle-r5" {
		t.Fatalf("délégation incertaine attendue : %+v", nonResolues)
	}
	if nonResolues[0].Phase != PhaseReservationOuverte {
		t.Fatalf("diagnostic exact RESERVATION_OUVERTE attendu : %+v", nonResolues[0])
	}
	if strings.TrimSpace(nonResolues[0].RequestID) == "" {
		t.Fatal("requestId exigé dès la réservation")
	}
}

// R6 : durabilité §4.1 — GetTask immédiat exigé ; agent injoignable après
// émission = TACHE_NON_DURABLE (l'émission a pu s'exécuter à distance).
func TestRaccordDureteRefusee(t *testing.T) {
	rail, _, fermer := raccordTestDemarre(t, Identite{})
	e, _, err := rail.DeleguerDurci(context.Background(), "executer", "ECHO:CHARGE", "cle-r6a")
	if err != nil {
		fermer()
		t.Fatal(err)
	}
	if err := rail.VerifierDurete(context.Background(), e.Tache); err != nil {
		fermer()
		t.Fatalf("durabilité nominale attendue : %v", err)
	}
	fermer()
	if err := rail.VerifierDurete(context.Background(), e.Tache); !errors.Is(err, ErrTacheNonDurable) {
		t.Fatalf("TACHE_NON_DURABLE attendue après arrêt de l'agent : %v", err)
	}
}

// R7 : D-1 — FACTURABLE sans voûte = refus de la BASCULE ; champ vide =
// implicite signalé ; voûte armée puis classification acceptée.
func TestRaccordClassification(t *testing.T) {
	d := t.TempDir()
	rp, err := NouveauRegistreParticipants(filepath.Join(d, "participants.json"),
		filepath.Join(d, "journal-bascules.jsonl"), filepath.Join(d, "corps"))
	if err != nil {
		t.Fatal(err)
	}
	if err := rp.Classer("gemini-local", ClassificationFacturable, "essai"); !errors.Is(err, ErrBasculeSansVoute) {
		t.Fatalf("BASCULE_REFUSEE attendue sans voûte : %v", err)
	}
	if v, implicite := rp.ClassificationDe("gemini-local"); !implicite || v != "" {
		t.Fatalf("champ vide attendu après refus : %q %v", v, implicite)
	}
	if _, implicite := rp.ClassificationDe("inconnu"); !implicite {
		t.Fatal("participant inconnu = CLASSIFICATION_IMPLICITE")
	}
	if err := rp.ArmerVoute("gemini-local", "budget délégué au connecteur Gemini"); err != nil {
		t.Fatal(err)
	}
	if err := rp.Classer("gemini-local", ClassificationFacturable, "appels Gemini facturables"); err != nil {
		t.Fatal(err)
	}
	if v, implicite := rp.ClassificationDe("gemini-local"); implicite || v != ClassificationFacturable {
		t.Fatalf("FACTURABLE attendu : %q %v", v, implicite)
	}
	journal, err := os.ReadFile(filepath.Join(d, "journal-bascules.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(journal), "classification") || !strings.Contains(string(journal), "voute") {
		t.Fatalf("journal des bascules pilote exigé : %s", journal)
	}
}

// R8 : D-2 — activation sans justification refusée ; conservation chiffrée
// au repos, relue à l'identique ; désactivation journalisée ; corps refusé
// tant que le paramètre est inactif.
func TestRaccordConservation(t *testing.T) {
	d := t.TempDir()
	rp, err := NouveauRegistreParticipants(filepath.Join(d, "participants.json"),
		filepath.Join(d, "journal-bascules.jsonl"), filepath.Join(d, "corps"))
	if err != nil {
		t.Fatal(err)
	}
	corps := []byte("corps A2A reçu — données de test, aucun secret")
	if _, err := rp.ConserverCorps("gemini-local", corps); !errors.Is(err, ErrConservationInactive) {
		t.Fatalf("CONSERVATION_INACTIVE attendue : %v", err)
	}
	if err := rp.ActiverConservation("gemini-local", "   "); !errors.Is(err, ErrJustificationRequise) {
		t.Fatalf("JUSTIFICATION_REQUISE attendue : %v", err)
	}
	if err := rp.ActiverConservation("gemini-local", "qualification M-COORD-A2A-RACCORD-01"); err != nil {
		t.Fatal(err)
	}
	emp, err := rp.ConserverCorps("gemini-local", corps)
	if err != nil {
		t.Fatal(err)
	}
	lu, err := rp.LireCorps(emp)
	if err != nil {
		t.Fatal(err)
	}
	if string(lu) != string(corps) {
		t.Fatalf("corps relu doit être identique : %q", lu)
	}
	chiffre, err := os.ReadFile(filepath.Join(d, "corps", emp+".bin"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(chiffre), "corps A2A") {
		t.Fatal("corps conservé doit être chiffré au repos")
	}
	if err := rp.DesactiverConservation("gemini-local", "fin de qualification"); err != nil {
		t.Fatal(err)
	}
	if _, err := rp.ConserverCorps("gemini-local", corps); !errors.Is(err, ErrConservationInactive) {
		t.Fatalf("CONSERVATION_INACTIVE attendue après désactivation : %v", err)
	}
}

// R9 : délai d'appel §2.9 — le client durci borne l'appel (ici 100 ms via
// un serveur lent ; la constante nominale est DelaiAppel = 30 s).
func TestRaccordDelaiBorne(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2 * time.Second)
		w.Write([]byte("trop tard"))
	}))
	defer srv.Close()
	client := clientDurci(jetonModule)
	client.Timeout = 100 * time.Millisecond // borne de test uniquement
	debut := time.Now()
	_, err := client.Get(srv.URL)
	if err == nil {
		t.Fatal("appel lent attendu borné")
	}
	if time.Since(debut) > time.Second {
		t.Fatalf("l'appel devait être borné rapidement : %v", time.Since(debut))
	}
}
