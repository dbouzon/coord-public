// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// M-COORD-LANG-V06-DEMO : recette du bus v0.6 embarque des chambres démo.
// Un message de la chambre discussion et un de la chambre atelier deviennent
// chacun un paquet v0.6 accepté (statut NORMAL, empreinte sha256-jcs).
package main

import (
	"strings"
	"testing"
)

func TestBusV06ChambresTracent(t *testing.T) {
	m := &moteurDemo{projets: map[string]*projetDemo{}}
	p := &projetDemo{ID: "bus06-demo-1"}

	// Chambre discussion : message PILOTE -> DIRECTEUR.
	msg := m.appendChat(p, chatRolePilote, chatRoleDirecteur,
		"Bonjour, voici la consigne du jour.", "RECU")
	if len(p.BusV06) != 1 {
		t.Fatalf("trace v0.6 attendue, trouvees=%d", len(p.BusV06))
	}
	tr := p.BusV06[0]
	if tr.Statut != "NORMAL" {
		t.Fatalf("statut NORMAL attendu : %+v", tr)
	}
	if !strings.HasPrefix(tr.Empreinte, "sha256-jcs:") {
		t.Fatalf("empreinte sha256-jcs attendue : %s", tr.Empreinte)
	}
	if tr.Depart != "pilote@"+busV06Process || tr.Arrivee != "directeur@"+busV06Process {
		t.Fatalf("adresses v0.6 inattendues : %s -> %s", tr.Depart, tr.Arrivee)
	}
	_ = msg

	// Chambre atelier : message de service de la coordinatrice.
	m.appendChat(p, chatRoleSysteme, chatRolePilote,
		"Chambre COORD-C ouverte — objectif : démo v0.6.", "RECU")
	if len(p.BusV06) != 2 {
		t.Fatalf("deux traces v0.6 attendues : %d", len(p.BusV06))
	}
	if p.BusV06[1].Intention != "CONTRIBUTION" {
		t.Fatalf("intention CONTRIBUTION attendue : %+v", p.BusV06[1])
	}

	// Fail-doux : bus indisponible ne casse pas la chambre (payload vide ok).
	m.appendChat(p, chatRoleSysteme, "", "", "RECU")
	if len(p.BusV06) != 3 {
		t.Fatalf("trois traces v0.6 attendues : %d", len(p.BusV06))
	}
}
