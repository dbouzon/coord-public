// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package budget

import (
	"encoding/json"
	"testing"
)

// M-COORD-TOKENS-01 : la ventilation entrants/sortants accumule PAR
// adaptateur, indépendamment de l'agrégat JetonsConsommes.
func TestConsommerVentileAccumuleEtTotaux(t *testing.T) {
	b := Nouveau(Plafonds{
		Appels: map[string]int{"mistral": 2},
		Jetons: map[string]int{"mistral": 5000},
	})
	b.Etat.JetonsConsommes["mistral"] = 1000
	b.ConsommerVentile("mistral", 600, 400, true)
	b.ConsommerVentile("mistral", 120, 80, true)
	if b.Etat.JetonsEntrantsConsommes["mistral"] != 720 ||
		b.Etat.JetonsSortantsConsommes["mistral"] != 480 {
		t.Fatalf("ventilation attendue 720/480 : %+v", b.Etat)
	}
	e, s, ok := b.JetonsVentiles()
	if !ok || e != 720 || s != 480 {
		t.Fatalf("totaux ventilés attendus 720/480 DISPONIBLE : %d/%d %v", e, s, ok)
	}
}

// Ventiles=false : le fournisseur ne rapporte pas les directions, RIEN
// n'est enregistré (aucun zéro inventé), et les totaux deviennent
// INDISPONIBLES dès qu'un adaptateur a consommé sans ventilation.
func TestConsommerVentileNonVentileNeCompteRien(t *testing.T) {
	b := Nouveau(Plafonds{Jetons: map[string]int{"mistral": 5000}})
	b.ConsommerVentile("mistral", 0, 0, false)
	if len(b.Etat.JetonsEntrantsConsommes) != 0 || len(b.Etat.JetonsSortantsConsommes) != 0 {
		t.Fatalf("rien ne doit être enregistré : %+v", b.Etat)
	}
	if !b.Etat.VentilationIncomplete["mistral"] {
		t.Fatalf("l'indicateur d'historique incomplet doit être armé : %+v", b.Etat)
	}
	b.Etat.JetonsConsommes["mistral"] = 1000
	if _, _, ok := b.JetonsVentiles(); ok {
		t.Fatal("consommation sans ventilation : totaux attendus INDISPONIBLES")
	}
}

// Un seul adaptateur non ventilé suffit à rendre l'agrégat indisponible :
// jamais de zéro inventé pour un fournisseur muet sur les directions.
func TestConsommerVentileMixteIndisponible(t *testing.T) {
	b := Nouveau(Plafonds{Jetons: map[string]int{"mistral": 9999, "openai": 9999}})
	b.Etat.JetonsConsommes["mistral"] = 1000
	b.Etat.JetonsConsommes["openai"] = 500
	b.ConsommerVentile("mistral", 600, 400, true)
	if _, _, ok := b.JetonsVentiles(); ok {
		t.Fatal("agrégat mixte : INDISPONIBLE attendu (openai non ventilé)")
	}
}

// Persistance : l'état ventilé survit à un cycle marshal/unmarshal JSON
// (mission.json), rétrocompatible avec un état antérieur SANS ventilation
// (omitempty : les maps absentes restent absentes, pas de zéro inventé).
func TestConsommerVentilePersistanceJSON(t *testing.T) {
	b := Nouveau(Plafonds{Jetons: map[string]int{"mistral": 5000}})
	b.Etat.JetonsConsommes["mistral"] = 1000
	b.ConsommerVentile("mistral", 600, 400, true)
	raw, err := json.Marshal(b.Etat)
	if err != nil {
		t.Fatalf("marshal état : %v", err)
	}
	var e2 Etat
	if err := json.Unmarshal(raw, &e2); err != nil {
		t.Fatalf("unmarshal état : %v", err)
	}
	b2 := &Budget{Plafonds: b.Plafonds, Etat: e2}
	e, s, ok := b2.JetonsVentiles()
	if !ok || e != 600 || s != 400 {
		t.Fatalf("état rechargé : 600/400 DISPONIBLE attendu : %d/%d %v", e, s, ok)
	}
	// état ANTÉRIEUR à la ventilation (référentiel #225) : lisible, mais
	// les totaux restent INDISPONIBLES sans inventer de zéro.
	rawVieux := []byte(`{"appels_consommes":{"mistral":1},"jetons_consommes":{"mistral":1000}}`)
	var e3 Etat
	if err := json.Unmarshal(rawVieux, &e3); err != nil {
		t.Fatalf("unmarshal état ancien : %v", err)
	}
	b3 := &Budget{Plafonds: b.Plafonds, Etat: e3}
	if _, _, ok := b3.JetonsVentiles(); ok {
		t.Fatal("état antérieur sans ventilation : INDISPONIBLE attendu")
	}
}

// Verdict A_CORRIGER #230 : un usage NON ventilé rend l'historique de
// l'adaptateur INCOMPLET : les totaux restent INDISPONIBLES même après
// de nouveaux appels ventilés (les DEUX ordres), aucun zéro inventé.
func TestVentilationHistoriqueIncompletPersiste(t *testing.T) {
	// ordre 1 : usage non ventilé PUIS usage ventilé.
	b := Nouveau(Plafonds{Jetons: map[string]int{"mistral": 9999}})
	b.Etat.JetonsConsommes["mistral"] = 1000
	b.ConsommerVentile("mistral", 0, 0, false)
	b.ConsommerVentile("mistral", 600, 400, true)
	if _, _, ok := b.JetonsVentiles(); ok {
		t.Fatal("historique incomplet : INDISPONIBLE attendu (non ventilé puis ventilé)")
	}
	// ordre 2 : usage ventilé PUIS usage non ventilé.
	b2 := Nouveau(Plafonds{Jetons: map[string]int{"mistral": 9999}})
	b2.Etat.JetonsConsommes["mistral"] = 1000
	b2.ConsommerVentile("mistral", 600, 400, true)
	if e, s, ok := b2.JetonsVentiles(); !ok || e != 600 || s != 400 {
		t.Fatalf("totaux ventilés attendus 600/400 : %d/%d %v", e, s, ok)
	}
	b2.ConsommerVentile("mistral", 0, 0, false)
	if _, _, ok := b2.JetonsVentiles(); ok {
		t.Fatal("historique incomplet : INDISPONIBLE attendu (ventilé puis non ventilé)")
	}
}

// Tentative réservée en TX1 non résolue : totaux INDISPONIBLES ; résolue
// par le résultat committé en TX2 : totaux DISPONIBLES à nouveau, aucune
// tentative orpheline ne subsiste.
func TestTentativeNonVentileeEnAttente(t *testing.T) {
	b := Nouveau(Plafonds{Jetons: map[string]int{"mistral": 9999}})
	b.Etat.JetonsConsommes["mistral"] = 1000
	b.ReserverTentativeNonVentilee("mistral")
	if _, _, ok := b.JetonsVentiles(); ok {
		t.Fatal("tentative en attente : INDISPONIBLE attendu")
	}
	b.ConsommerVentile("mistral", 600, 400, true)
	e, s, ok := b.JetonsVentiles()
	if !ok || e != 600 || s != 400 {
		t.Fatalf("tentative résolue : 600/400 DISPONIBLE attendu : %d/%d %v", e, s, ok)
	}
	if len(b.Etat.TentativesNonVentilees) != 0 {
		t.Fatalf("aucune tentative ne doit rester en attente : %+v", b.Etat)
	}
}

// Héritage (verdict #230) : un état ANTÉRIEUR à la ventilation (jetons
// consommés, aucune ventilation rapportée, aucune tentative en attente)
// est marqué INCOMPLET à la relecture et le reste APRÈS de nouveaux
// appels ventilés ; un état en vol (tentative TX1 en attente) n'est
// JAMAIS marqué. Le marqueur survit au cycle JSON (mission.json).
func TestAssumerHistoireNonVentilee(t *testing.T) {
	b := Nouveau(Plafonds{Jetons: map[string]int{"mistral": 9999}})
	b.Etat.JetonsConsommes["mistral"] = 1000
	b.AssumerHistoireNonVentilee()
	if !b.Etat.VentilationIncomplete["mistral"] {
		t.Fatalf("l'héritage doit armer l'indicateur : %+v", b.Etat)
	}
	b.ConsommerVentile("mistral", 600, 400, true)
	if _, _, ok := b.JetonsVentiles(); ok {
		t.Fatal("héritage incomplet : INDISPONIBLE attendu même après ventilation")
	}
	// état en vol : tentative TX1 en attente, jamais marquée.
	b2 := Nouveau(Plafonds{Jetons: map[string]int{"mistral": 9999}})
	b2.Etat.JetonsConsommes["mistral"] = 1000
	b2.ReserverTentativeNonVentilee("mistral")
	b2.AssumerHistoireNonVentilee()
	if b2.Etat.VentilationIncomplete["mistral"] {
		t.Fatalf("une tentative TX1 en attente n'est jamais marquée : %+v", b2.Etat)
	}
	// persistance : le marqueur survit au cycle JSON.
	raw, err := json.Marshal(b.Etat)
	if err != nil {
		t.Fatalf("marshal état : %v", err)
	}
	var e2 Etat
	if err := json.Unmarshal(raw, &e2); err != nil {
		t.Fatalf("unmarshal état : %v", err)
	}
	if !e2.VentilationIncomplete["mistral"] {
		t.Fatalf("le marqueur doit survivre à la persistance : %+v", e2)
	}
}
