// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package mission

import (
	"strings"
	"testing"
)

// exempleDefinition est l'exemple de la spec §4 (revue-code).
const exempleDefinition = `{
  "schema_version": "1",
  "id": "revue-code",
  "version": "1.0.0",
  "profile": "chambre",
  "objective": "Examiner une modification de code",
  "input_schema": {"type":"object","properties":{"source":{"type":"string"}},"required":["source"],"additionalProperties":false},
  "output_schema": {"type":"object","properties":{"rapport":{"type":"string"}},"required":["rapport"],"additionalProperties":false},
  "roles": [
    {"id":"directeur","instructions":"Définir les critères.","capabilities":["planifier"],"operations":["soumettre_proposition","echanger"]},
    {"id":"redacteur","instructions":"Rédiger le rapport.","capabilities":["produire"],"operations":["soumettre_livrable","echanger"]},
    {"id":"evaluateur","instructions":"Examiner le rapport.","capabilities":["evaluer"],"operations":["deposer_avis","echanger"]}
  ],
  "required_contracts": {"lang":"profile-local","rail":"1.1.1"},
  "context": {"max_events":50,"order":"chronologique","mark_truncation":true},
  "limits": {"max_calls":20},
  "acceptance": ["rapport complet", "critères vérifiés"]
}`

func TestExempleSpecValide(t *testing.T) {
	d, err := ParseDefinition([]byte(exempleDefinition))
	if err != nil {
		t.Fatalf("l'exemple de la spec doit être valide: %v", err)
	}
	if d.ID != "revue-code" || d.Version != "1.0.0" {
		t.Fatalf("identifiants inattendus: %s@%s", d.ID, d.Version)
	}
}

func TestChampInconnuRefuse(t *testing.T) {
	mute := strings.Replace(exempleDefinition, `"limits": {"max_calls":20}`, `"limits": {"max_calls":20}, "champ_inconnu": 1`, 1)
	if _, err := ParseDefinition([]byte(mute)); err == nil {
		t.Fatal("un champ inconnu doit être refusé en format v1")
	}
}

func TestIdentifiantsVidesRefuses(t *testing.T) {
	mute := strings.Replace(exempleDefinition, `"id": "revue-code"`, `"id": ""`, 1)
	if _, err := ParseDefinition([]byte(mute)); err == nil || !strings.Contains(err.Error(), "IDENTIFIANT_VIDE") {
		t.Fatalf("id vide refusé attendu, obtenu: %v", err)
	}
}

func TestRolesDupliquesRefuses(t *testing.T) {
	mute := strings.Replace(exempleDefinition,
		`{"id":"evaluateur","instructions":"Examiner le rapport.","capabilities":["evaluer"],"operations":["deposer_avis","echanger"]}`,
		`{"id":"redacteur","instructions":"Examiner le rapport.","capabilities":["evaluer"],"operations":["deposer_avis","echanger"]}`, 1)
	if _, err := ParseDefinition([]byte(mute)); err == nil || !strings.Contains(err.Error(), "ROLE_DUPLIQUE") {
		t.Fatalf("rôle dupliqué refusé attendu, obtenu: %v", err)
	}
}

func TestOperationInconnueRefusee(t *testing.T) {
	mute := strings.Replace(exempleDefinition, `"operations":["soumettre_livrable","echanger"]`, `"operations":["soumettre_livrable","teleporter"]`, 1)
	if _, err := ParseDefinition([]byte(mute)); err == nil || !strings.Contains(err.Error(), "OPERATION_INCONNUE") {
		t.Fatalf("opération inconnue refusée attendue, obtenu: %v", err)
	}
}

func TestOperationsAbsentesRefusees(t *testing.T) {
	mute := strings.Replace(exempleDefinition, `"operations":["soumettre_proposition","echanger"]`, `"operations":[]`, 1)
	if _, err := ParseDefinition([]byte(mute)); err == nil || !strings.Contains(err.Error(), "OPERATIONS_ABSENTES") {
		t.Fatalf("operations absentes refusées attendues, obtenu: %v", err)
	}
}

func TestLimiteNegativeRefusee(t *testing.T) {
	mute := strings.Replace(exempleDefinition, `"max_calls":20`, `"max_calls":-1`, 1)
	if _, err := ParseDefinition([]byte(mute)); err == nil || !strings.Contains(err.Error(), "LIMITE_INVALIDE") {
		t.Fatalf("limite négative refusée attendue, obtenu: %v", err)
	}
}

func TestSchemaInvalideRefuse(t *testing.T) {
	mute := strings.Replace(exempleDefinition, `"input_schema": {"type":"object","properties":{"source":{"type":"string"}},"required":["source"],"additionalProperties":false}`,
		`"input_schema": {"type":"string","properties":{"source":{"type":"string"}}}`, 1)
	if _, err := ParseDefinition([]byte(mute)); err == nil || !strings.Contains(err.Error(), "SCHEMA_INVALIDE") {
		t.Fatalf("schéma invalide refusé attendu, obtenu: %v", err)
	}
}

func TestChambreExigeDirecteur(t *testing.T) {
	mute := strings.Replace(exempleDefinition, `"id":"directeur","instructions":"Définir les critères.","capabilities":["planifier"],"operations":["soumettre_proposition","echanger"]}`,
		`"id":"animateur","instructions":"Définir les critères.","capabilities":["planifier"],"operations":["soumettre_proposition","echanger"]}`, 1)
	if _, err := ParseDefinition([]byte(mute)); err == nil || !strings.Contains(err.Error(), "ROLE_ABSENT") {
		t.Fatalf("profil chambre sans directeur refusé attendu, obtenu: %v", err)
	}
}

func TestEmpreinteDeterministeEtHorsChamp(t *testing.T) {
	d, err := ParseDefinition([]byte(exempleDefinition))
	if err != nil {
		t.Fatalf("exemple invalide: %v", err)
	}
	fp1, err := EmpreinteDefinition(d)
	if err != nil {
		t.Fatalf("empreinte: %v", err)
	}
	if len(fp1) != 64 {
		t.Fatalf("empreinte SHA-256 attendue (64 hex), obtenu %d caractères", len(fp1))
	}
	// Sceller puis recalculer : l'empreinte stockée ne doit pas modifier
	// l'empreinte du contenu (hors champ empreinte, spec §4).
	d2, err := Sceller(d)
	if err != nil {
		t.Fatalf("scellement: %v", err)
	}
	fp2, err := EmpreinteDefinition(d2)
	if err != nil {
		t.Fatalf("empreinte scellée: %v", err)
	}
	if fp1 != fp2 {
		t.Fatalf("empreinte modifiée par le scellement: %s puis %s", fp1, fp2)
	}
	if err := Verifier(d2); err != nil {
		t.Fatalf("vérification: %v", err)
	}
	// Toute modification du contenu invalide l'empreinte (spec §14).
	mute := strings.Replace(exempleDefinition, `"Examiner une modification de code"`, `"Examiner une autre modification"`, 1)
	d3, err := ParseDefinition([]byte(mute))
	if err != nil {
		t.Fatalf("exemple muté invalide: %v", err)
	}
	d3.Empreinte = d2.Empreinte
	if err := Verifier(d3); err == nil || !strings.Contains(err.Error(), "EMPREINTE_DIVERGENTE") {
		t.Fatalf("contenu divergent attendu, obtenu: %v", err)
	}
}

func TestReScellementRefuse(t *testing.T) {
	d, err := ParseDefinition([]byte(exempleDefinition))
	if err != nil {
		t.Fatalf("exemple invalide: %v", err)
	}
	d2, err := Sceller(d)
	if err != nil {
		t.Fatalf("scellement: %v", err)
	}
	if _, err := Sceller(d2); err == nil {
		t.Fatal("re-sceller une définition déjà scellée doit être refusé")
	}
}

func TestEntreeSortieValidees(t *testing.T) {
	d, err := ParseDefinition([]byte(exempleDefinition))
	if err != nil {
		t.Fatalf("exemple invalide: %v", err)
	}
	if err := ValiderEntree(d, map[string]any{"source": "extrait"}); err != nil {
		t.Fatalf("entrée valide refusée: %v", err)
	}
	if err := ValiderEntree(d, map[string]any{}); err == nil {
		t.Fatal("entrée sans champ requis doit être refusée")
	}
	if err := ValiderEntree(d, map[string]any{"source": "a", "bonus": 1}); err == nil {
		t.Fatal("champ inconnu en additionalProperties=false doit être refusé")
	}
	if err := ValiderSortie(d, map[string]any{"rapport": "ok"}); err != nil {
		t.Fatalf("sortie valide refusée: %v", err)
	}
	if err := ValiderSortie(d, map[string]any{"source": "a"}); err == nil {
		t.Fatal("sortie ne respectant pas output_schema doit être refusée")
	}
}
