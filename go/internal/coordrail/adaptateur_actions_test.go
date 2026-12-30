// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Recettes du contrat C d'actions Lang (#290) : deposer_lot / boite_lot /
// ack servis par l'AdaptateurActions Go, sans pont de version.
package coordrail

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"coordengine/internal/coordlang"
)

// bancActions : coordinatrice + bus + connecteur avec AdaptateurActions.
func bancActions(t *testing.T, secret string) (*Coordinatrice, map[string][]byte, *Enregistrement, *coordlang.Bus) {
	t.Helper()
	c, jeton, _ := banc(t, "cli@test")
	bus, err := coordlang.NouveauBus(coordlang.Config{
		DB:       filepath.Join(t.TempDir(), "bus.sqlite"),
		Versions: map[string]string{coordlang.LangVersion08: "draft"}, // atelier explicite 0.8
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = bus.Fermer() })
	bus.InscrireProcess("connecteur", []string{"coord-linear@connecteur"})
	bus.InscrireProcess("coord", []string{"mission-linear@coord"})
	bus.EmettreJeton(secret, []string{"coord-linear@connecteur", "mission-linear@coord"}, time.Time{})
	e, err := c.Enregistrer("mission", "mission-linear@coord", "coord-connect", "")
	if err != nil {
		t.Fatal(err)
	}
	e.AdaptateurActions = NouveauAdaptateurActions(bus, func(machine string) (string, bool) { return secret, true })
	go func() { _ = ServirConnecteur(e) }()
	return c, jeton, e, bus
}

// action : envoie une action contrat C en trame DEMANDE et lit reçu + retour.
func action(t *testing.T, x *Connexion, requestID, nom string, champs map[string]any) (map[string]any, map[string]any) {
	t.Helper()
	req := map[string]any{"request_id": requestID, "action": nom}
	for k, v := range champs {
		req[k] = v
	}
	payload, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	tr, err := x.échangerVerrouillé(payload, OpDemande)
	if err != nil {
		t.Fatalf("action %s : %v", nom, err)
	}
	var recu map[string]any
	if err := json.Unmarshal(tr.Payload, &recu); err != nil || recu["status"] != "ACCEPTED" {
		t.Fatalf("reçu action %s : %s", nom, tr.Payload)
	}
	r2, _, err := LireTrameTCC(x.conn)
	if err != nil {
		t.Fatalf("retour action %s : %v", nom, err)
	}
	x.seqReçu++ // la trame retour consomme aussi une séquence en réception
	if r2.Opcode != OpInfo {
		t.Fatalf("opcode retour action %s : %#x", nom, r2.Opcode)
	}
	var rep map[string]any
	if err := json.Unmarshal(r2.Payload, &rep); err != nil || rep["request_id"] != requestID {
		t.Fatalf("retour action %s : %s", nom, r2.Payload)
	}
	return recu, rep
}

// paquetDemandeAction : paquet Lang 0.8 (contrat Python) pour deposer_lot.
func paquetDemandeAction(t *testing.T, depart, arrivee, id, payload string) map[string]any {
	t.Helper()
	p := coordlang.Paquet{
		ID: id, LangVersion: coordlang.LangVersion08, Tour: 0,
		Depart: depart, Arrivee: arrivee, Intention: coordlang.IntentionDemande,
		Horodatage: time.Now().UTC().Format(time.RFC3339),
		Payload:    payload,
	}
	emp, err := coordlang.EmpreinteJCS(p)
	if err != nil {
		t.Fatal(err)
	}
	p.Empreinte = emp
	raw, _ := json.Marshal(p)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	return m
}

// TestActionsDeposerBoiteAck : aller-retour contrat C complet, 0.8 admis en atelier.
func TestActionsDeposerBoiteAck(t *testing.T) {
	secret := "secret-actions-test"
	_, jeton, e, bus := bancActions(t, secret)
	x := client(t, jeton["cli@test"], e)

	id := coordlang.NouvelID()
	demande := `{"identifiant":"` + id + `","espace":"dbouzon","session":"s","issue":"I-1","titre":"t","texte":"x","echeance":"2026-12-30T00:00:00Z"}`
	p := paquetDemandeAction(t, "coord-linear@connecteur", "mission-linear@coord", id, demande)

	_, rep := action(t, x, coordlang.NouvelID(), "deposer_lot", map[string]any{"paquets": []any{p}})
	statuts, _ := rep["statuts"].([]any)
	if len(statuts) != 1 || statuts[0] != "DEPOSE" {
		t.Fatalf("statuts = %v, attendu [DEPOSE]", rep["statuts"])
	}
	// rejeu identique : DOUBLON, aucune mutation
	_, rep = action(t, x, coordlang.NouvelID(), "deposer_lot", map[string]any{"paquets": []any{p}})
	statuts, _ = rep["statuts"].([]any)
	if len(statuts) != 1 || statuts[0] != "DOUBLON" {
		t.Fatalf("rejeu statuts = %v, attendu [DOUBLON]", rep["statuts"])
	}
	// même id, contenu différent : CONFLIT
	p2 := paquetDemandeAction(t, "coord-linear@connecteur", "mission-linear@coord", id, demande+" ")
	_, rep = action(t, x, coordlang.NouvelID(), "deposer_lot", map[string]any{"paquets": []any{p2}})
	statuts, _ = rep["statuts"].([]any)
	if len(statuts) != 1 || statuts[0] != "CONFLIT" {
		t.Fatalf("conflit statuts = %v, attendu [CONFLIT]", rep["statuts"])
	}

	// la mission lit la demande, dépose une réponse, ACK la demande
	l, rj := bus.Boite("mission-linear@coord", secret)
	if rj != nil || l.Paquet.ID != id {
		t.Fatalf("boite mission : %v %+v", rj, l.Paquet.ID)
	}
	repPaquet := coordlang.Paquet{
		ID: coordlang.NouvelID(), LangVersion: coordlang.LangVersion08, Tour: 0,
		Depart: "mission-linear@coord", Arrivee: "coord-linear@connecteur",
		Intention: coordlang.IntentionInfo,
		Horodatage: time.Now().UTC().Format(time.RFC3339),
		Payload:    `{"identifiant":"` + id + `","etat":"ok","texte":"reponse factice"}`,
	}
	emp, _ := coordlang.EmpreinteJCS(repPaquet)
	repPaquet.Empreinte = emp
	if _, rj := bus.Deposer(repPaquet, secret, coordlang.LangVersion08); rj != nil {
		t.Fatalf("depot reponse mission : %v", rj)
	}
	if rj := bus.Ack("mission-linear@coord", id, secret); rj != nil {
		t.Fatalf("ack demande mission : %v", rj)
	}

	// le client lit sa boîte via boite_lot
	_, rep = action(t, x, coordlang.NouvelID(), "boite_lot", map[string]any{"adresse": "coord-linear@connecteur", "n": 8})
	livres, _ := rep["livres"].([]any)
	if len(livres) != 1 {
		t.Fatalf("livres = %v", rep["livres"])
	}
	livre := livres[0].(map[string]any)
	paquetLivre := livre["paquet"].(map[string]any)
	if paquetLivre["id"] != repPaquet.ID {
		t.Fatalf("livre id = %v", paquetLivre["id"])
	}

	// ACK : ACQUITTE + ack_le ; rejeu : même date
	_, rep = action(t, x, coordlang.NouvelID(), "ack", map[string]any{"adresse": "coord-linear@connecteur", "ident": repPaquet.ID})
	date1, _ := rep["ack_le"].(string)
	if rep["statut"] != "ACQUITTE" || date1 == "" {
		t.Fatalf("ack = %v", rep)
	}
	_, rep = action(t, x, coordlang.NouvelID(), "ack", map[string]any{"adresse": "coord-linear@connecteur", "ident": repPaquet.ID})
	date2, _ := rep["ack_le"].(string)
	if rep["statut"] != "ACQUITTE" || date2 != date1 {
		t.Fatalf("rejeu ack = %v, date1=%s", rep, date1)
	}
	// boîte vide après ACK
	_, rep = action(t, x, coordlang.NouvelID(), "boite_lot", map[string]any{"adresse": "coord-linear@connecteur", "n": 8})
	livres, _ = rep["livres"].([]any)
	if len(livres) != 0 {
		t.Fatalf("boite apres ack = %v", rep["livres"])
	}
}

// TestActionsLang08RefuseHorsAtelier : sans config explicite, 0.8 est rejeté.
func TestActionsLang08RefuseHorsAtelier(t *testing.T) {
	secret := "secret-actions-hors-atelier"
	c, jeton, _ := banc(t, "cli@test")
	bus, err := coordlang.NouveauBus(coordlang.Config{DB: filepath.Join(t.TempDir(), "bus.sqlite")}) // pas de Versions : prod
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = bus.Fermer() })
	bus.InscrireProcess("connecteur", []string{"coord-linear@connecteur"})
	bus.InscrireProcess("coord", []string{"mission-linear@coord"})
	bus.EmettreJeton(secret, []string{"coord-linear@connecteur"}, time.Time{})
	e, err := c.Enregistrer("mission", "mission-linear@coord", "coord-connect", "")
	if err != nil {
		t.Fatal(err)
	}
	e.AdaptateurActions = NouveauAdaptateurActions(bus, func(machine string) (string, bool) { return secret, true })
	go func() { _ = ServirConnecteur(e) }()
	x := client(t, jeton["cli@test"], e)

	p := paquetDemandeAction(t, "coord-linear@connecteur", "mission-linear@coord", coordlang.NouvelID(), "{}")
	_, rep := action(t, x, coordlang.NouvelID(), "deposer_lot", map[string]any{"paquets": []any{p}})
	statuts, _ := rep["statuts"].([]any)
	if len(statuts) != 1 || statuts[0] != "REFUS" {
		t.Fatalf("statuts hors atelier = %v, attendu [REFUS]", rep["statuts"])
	}
}
