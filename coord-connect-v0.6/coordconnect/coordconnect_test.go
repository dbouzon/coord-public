// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Recettes T2 du module Coord-Connect v0.6 : banc réel in-process
// (coordinatrice loopback + connecteur LANG avec adaptateur d'appel),
// client via la façade publique. Aucun PASS sans exécution :
// go test ./coordconnect/ -v -count=1
package coordconnect

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	lang "github.com/dbouzon/coord-public/coord-connect-v0.6/internal/coordlang"
	rail "github.com/dbouzon/coord-public/coord-connect-v0.6/internal/coordrail"

	_ "modernc.org/sqlite" // driver du registre d'appels (contrat v0.1)
)

const secretService = "jeton-lang-service-banc"

// banc : coordinatrice loopback + connecteur coord@atelier-a branché sur un
// Bus Lang avec contrat d'appel (service factice en écho).
func banc(t *testing.T) (Config, Carte) {
	t.Helper()
	dir := t.TempDir()

	// Jetons machine : la machine locale atelier-b est déclarée côté coordinatrice.
	jetonBrut := []byte("jeton-machine-atelier-b-0123456789abcdef")
	jetons := rail.Jetons{"atelier-b": jetonBrut}
	coord := rail.NouvelleCoordinatrice("atelier-a", jetons)

	// Bus Lang : processus coord, adresse du connecteur, départ autorisé.
	bus, err := lang.NouveauBus(lang.Config{DB: filepath.Join(dir, "reg.sqlite")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = bus.Fermer() })
	bus.InscrireProcess("coord", []string{"coord@atelier-a"})
	bus.EmettreJeton(secretService, []string{"app@coord"}, time.Time{})

	// Registre d'appels (contrat d'appel et reprise v0.1).
	reg, err := lang.OuvrirRegistreAppels(filepath.Join(dir, "appels.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reg.Fermer() })

	// Connecteur : adaptateur d'appel prioritaire (INFO état + DEMANDE).
	e, err := coord.Enregistrer("coord", "coord@atelier-a", "coord-connect", "")
	if err != nil {
		t.Fatal(err)
	}
	e.AdaptateurAppel = rail.NouveauAdaptateurAppel(bus, reg, func(demandeur string, appel lang.ChargeAppel) (json.RawMessage, string) {
		return json.RawMessage(`{"echo":"` + appel.Operation + `","demandeur":"` + demandeur + `"}`), ""
	}, secretService)
	go func() { _ = rail.ServirConnecteur(e) }()

	// Fichier jeton machine 0600 pour la façade.
	chemin := filepath.Join(dir, "jeton-machine")
	if err := os.WriteFile(chemin, jetonBrut, 0o600); err != nil {
		t.Fatal(err)
	}
	return Config{Host: "127.0.0.1", Machine: "atelier-b", JetonChemin: chemin},
		Carte{Nom: e.Nom, Adresse: e.Adresse, Type: e.Type, Octet: e.Octet, Port: e.Port}
}

// R1 : INFO via la façade, reçu d'admission corrélé.
func TestRaccordInfo(t *testing.T) {
	cfg, c := banc(t)
	r, err := Ouvrir(cfg, c, "app@coord")
	if err != nil {
		t.Fatalf("ouvrir : %v", err)
	}
	defer r.Fermer()
	rec, err := r.Info("coord@atelier-a", "bonjour")
	if err != nil {
		t.Fatalf("info : %v", err)
	}
	if rec.Type != "coord.lang.admission.v1" || rec.PacketID == "" || rec.Statut != rail.StatutAccepté {
		t.Fatalf("reçu inattendu : %+v", rec)
	}
}

// R2 : DEMANDE (coord.lang.call.v1) via la façade, réponse applicative corrélée.
func TestRaccordAppel(t *testing.T) {
	cfg, c := banc(t)
	r, err := Ouvrir(cfg, c, "app@coord")
	if err != nil {
		t.Fatalf("ouvrir : %v", err)
	}
	defer r.Fermer()
	rec, rep, _, err := r.Appel("coord@atelier-a", "demo.echo", json.RawMessage(`{"x":1}`), 5*time.Second)
	if err != nil {
		t.Fatalf("appel : %v", err)
	}
	if rec.Statut != rail.StatutAccepté {
		t.Fatalf("reçu inattendu : %+v", rec)
	}
	var repCharge struct {
		Status string          `json:"status"`
		Result json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(rep.Payload, &repCharge); err != nil {
		t.Fatalf("réponse illisible : %v", err)
	}
	if repCharge.Status != lang.AppelRéussi {
		t.Fatalf("statut inattendu : %s", rep.Payload)
	}
	var corps map[string]any
	if err := json.Unmarshal(repCharge.Result, &corps); err != nil {
		t.Fatalf("résultat illisible : %v", err)
	}
	if corps["echo"] != "demo.echo" || corps["demandeur"] != "app@coord" {
		t.Fatalf("résultat inattendu : %s", repCharge.Result)
	}
}

// R3 : consultation d'état d'un appel via la façade (coord.lang.call.state.v1).
func TestRaccordÉtat(t *testing.T) {
	cfg, c := banc(t)
	r, err := Ouvrir(cfg, c, "app@coord")
	if err != nil {
		t.Fatalf("ouvrir : %v", err)
	}
	defer r.Fermer()
	_, _, requestID, err := r.Appel("coord@atelier-a", "demo.echo", json.RawMessage("{}"), 5*time.Second)
	if err != nil {
		t.Fatalf("appel : %v", err)
	}
	rec, etat, err := r.État("coord@atelier-a", requestID)
	if err != nil {
		t.Fatalf("état : %v", err)
	}
	if rec.Statut != rail.StatutAccepté || etat.RequestID != requestID || etat.Status == "" {
		t.Fatalf("état inattendu : %+v / %+v", rec, etat)
	}
}

// R4 : fail-closed — fichier jeton à permissions larges refusé.
func TestRaccordJetonLarge(t *testing.T) {
	cfg, c := banc(t)
	if err := os.Chmod(cfg.JetonChemin, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Ouvrir(cfg, c, "app@coord"); err == nil {
		t.Fatal("jeton 0644 accepté : fail-closed violé")
	}
}
