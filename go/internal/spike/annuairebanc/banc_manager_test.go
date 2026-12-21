// Copyright © 2026 Denis Bouzon — ORCID https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Volets Manager et Mission du banc #218 : interfaces réelles uniquement.
// Manager/annuaire est exercé à travers l'assemblage Démarrer + le fil Rail
// réel (CNET v2 + TCC) sur le registre assemblé, avec persistance et
// redémarrage. Manager/mission n'a PAS de raccord réseau : ParseDefinition /
// ValiderAffectations sont une validation pure, constat consigné dans le
// corps du test et dans le rapport de mission.

package annuairebanc

import (
	"strings"
	"testing"

	"coordengine/internal/annuaire"
	managerannuaire "coordengine/internal/manager/annuaire"
	"coordengine/internal/manager/mission"
)

func droitsConfig() annuaire.Droits {
	return annuaire.Droits{
		Lecture:       true,
		Partage:       true,
		CreationDedie: true,
		Connexion: map[string]map[string]bool{
			adrService: {annuaire.ProfilLang: true, annuaire.ProfilRail: true},
		},
	}
}

// configManager : configuration de confiance du banc (participants et droits
// strictement identiques au témoin des autres volets).
func configManager(chemin string) managerannuaire.Config {
	return managerannuaire.Config{
		Chemin:  chemin,
		Service: adrService,
		Participants: []managerannuaire.ConfigParticipant{
			{Type: "service", Adresse: adrService, Nom: "Annuaire", Profil: "rail"},
			{Type: "application", Adresse: adrLang, Nom: "atelier-01", Profil: "lang"},
			{Type: "ai_connector", Adresse: adrAgent, Nom: "process", Profil: "rail"},
		},
		Droits: map[string]annuaire.Droits{
			adrAgent: droitsConfig(),
			adrLang:  droitsConfig(),
		},
	}
}

// TestBancManagerDécodageStrict : la configuration Manager refuse tout champ
// inconnu (fail-closed), accepte la configuration de confiance.
func TestBancManagerDécodageStrict(t *testing.T) {
	bonne := `{"chemin":"","service":"` + adrService + `","participants":[],"droits":{}}`
	cfg, err := managerannuaire.DecoderConfig([]byte(bonne))
	if err != nil || cfg.Service != adrService {
		t.Fatalf("décodage configuration saine : %v %+v", err, cfg)
	}
	mute := strings.Replace(bonne, `"droits":{}`, `"droits":{},"champ_inconnu":1`, 1)
	if _, err := managerannuaire.DecoderConfig([]byte(mute)); err == nil {
		t.Fatal("champ inconnu accepté dans la configuration Manager")
	}
}

// TestBancManagerAssemblageFilaire : le registre ASSEMBLÉ par Manager
// (auto-inscription de la fiche Annuaire via Participants, droits provisionnés)
// est exercé sur le fil Rail réel : hello, announce (auto-inscription du
// demandeur), connection.request, puis persistance (SauverConfiguration,
// Arrêter, Démarrer) et redémarrage — le fil répond toujours, la fiche
// persiste. Raccord consigné : Manager assemble en bibliothèque, aucun
// endpoint réseau Manager n'existe ; le fil Rail est l'interface réelle.
func TestBancManagerAssemblageFilaire(t *testing.T) {
	dir := t.TempDir()
	chemin := dir + "/reg.db"
	allo := &allocateurBanc{}

	s1, err := managerannuaire.Démarrer(configManager(chemin), allo)
	if err != nil {
		t.Fatalf("Démarrer : %v", err)
	}
	reg := s1.Registre()
	sr := démarrerRail(t, reg)
	c := sr.connecter(t)

	ans, err := c.demander(corpsDirectory("m-1", "hello"))
	if err != nil {
		t.Fatal(err)
	}
	if codeDe(ans) != annuaire.CodeOK || !strings.Contains(ans, adrService) {
		t.Fatalf("hello sur registre Manager : %s", ans)
	}
	ans, err = c.demander(`{"extension":"coord.directory.rail.v1","request_id":"m-2","operation":"announce","participant":{"participant_type":"ai_connector","display_name":"manager-ajout"}}`)
	if err != nil {
		t.Fatal(err)
	}
	if codeDe(ans) != annuaire.CodeOK {
		t.Fatalf("announce sur registre Manager : %s", ans)
	}
	ans, err = c.demander(`{"extension":"coord.directory.rail.v1","request_id":"m-3","operation":"connection.request","target":"` + adrService + `","profile":"rail","usage":"shared","requested_ttl_seconds":90}`)
	if err != nil {
		t.Fatal(err)
	}
	if codeDe(ans) != annuaire.CodeOK || !strings.Contains(ans, "allocation_id") {
		t.Fatalf("connection.request sur registre Manager : %s", ans)
	}

	// Persistance : export de la configuration, arrêt, redémarrage sur le
	// même chemin ; le fil répond et la fiche auto-inscrite a persisté.
	if err := s1.SauverConfiguration(dir + "/config.json"); err != nil {
		t.Fatalf("SauverConfiguration : %v", err)
	}
	if err := s1.Arrêter(); err != nil {
		t.Fatalf("Arrêter : %v", err)
	}
	s2, err := managerannuaire.Démarrer(configManager(chemin), allo)
	if err != nil {
		t.Fatalf("redémarrage Manager : %v", err)
	}
	defer s2.Arrêter()
	sr2 := démarrerRail(t, s2.Registre())
	c2 := sr2.connecter(t)
	ans, err = c2.demander(corpsDirectory("m-4", "hello"))
	if err != nil {
		t.Fatal(err)
	}
	if codeDe(ans) != annuaire.CodeOK || !strings.Contains(ans, adrService) {
		t.Fatalf("hello après redémarrage : %s", ans)
	}
}

// TestBancMissionValidation : volet Mission via ses interfaces réelles
// (ParseDefinition + ValiderAffectations). RACCORD CONSIGNÉ : le module
// mission n'a AUCUN raccord réseau (validation pure, sans serveur) ; aucun
// changement de production n'a été fait pour combler ce manque. Les secrets
// bruts sont refusés, les rôles inconnus aussi, les champs inconnus aussi.
func TestBancMissionValidation(t *testing.T) {
	definitionJSON := `{
  "schema_version": "1",
  "id": "banc-218",
  "version": "1.0.0",
  "profile": "chambre",
  "objective": "Banc Annuaire",
  "input_schema": {"type":"object","properties":{"source":{"type":"string"}},"required":["source"],"additionalProperties":false},
  "output_schema": {"type":"object","properties":{"rapport":{"type":"string"}},"required":["rapport"],"additionalProperties":false},
  "roles": [
    {"id":"directeur","instructions":"Définir les critères.","capabilities":["planifier"],"operations":["soumettre_proposition","echanger"]},
    {"id":"redacteur","instructions":"Rédiger.","capabilities":["produire"],"operations":["soumettre_livrable","echanger"]}
  ],
  "required_contracts": {"lang":"profile-local","rail":"1.1.1"},
  "context": {"max_events":50,"order":"chronologique","mark_truncation":true},
  "limits": {"max_calls":20},
  "acceptance": ["rapport complet"]
}`
	d, err := mission.ParseDefinition([]byte(definitionJSON))
	if err != nil {
		t.Fatalf("ParseDefinition : %v", err)
	}
	d, err = mission.Sceller(d)
	if err != nil {
		t.Fatalf("Sceller : %v", err)
	}
	revisionValide := mission.RevisionAffectations{
		ID:                "b1",
		DefinitionID:      "banc-218",
		DefinitionVersion: "1.0.0",
		Affectations: []mission.Affectation{
			{Role: "directeur", Connecteur: "simule", Modele: "dir-v1", RefSecret: "vault:mission/banc-218/directeur", Destinations: []string{"https://api.exemple-ia.invalid/v1"}},
			{Role: "redacteur", Connecteur: "simule", Modele: "red-v1", RefSecret: "vault:mission/banc-218/redacteur", Destinations: []string{"https://api.exemple-ia.invalid/v1"}},
		},
	}
	if err := mission.ValiderAffectations(d, revisionValide); err != nil {
		t.Fatalf("affectations valides refusées : %v", err)
	}
	brut := revisionValide
	brut.Affectations[0].RefSecret = "sk-brut-1234567890"
	if err := mission.ValiderAffectations(d, brut); err == nil || !strings.Contains(err.Error(), "SECRET_BRUT") {
		t.Fatalf("secret brut attendu, obtenu : %v", err)
	}
	intrus := revisionValide
	intrus.Affectations[1].Role = "intrus"
	if err := mission.ValiderAffectations(d, intrus); err == nil {
		t.Fatal("rôle inconnu accepté")
	}
	mute := strings.Replace(definitionJSON, `"limits": {"max_calls":20}`, `"limits": {"max_calls":20}, "champ_inconnu": 1`, 1)
	if _, err := mission.ParseDefinition([]byte(mute)); err == nil {
		t.Fatal("champ inconnu accepté dans une définition de mission")
	}
}
