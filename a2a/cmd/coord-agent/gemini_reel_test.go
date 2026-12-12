// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// gemini_reel_test.go : harnais de la mission M-COORD-A2A-GEMINI-01.
// Refus fail-closed (T1..T6) et câblage complet du mode REEL contre un
// FACTICE loopback (T7) : aucune clé réelle, aucun réseau fournisseur,
// 0 EUR. La qualification RÉELLE reste un acte du pilote, par écrit.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	coorda2a "github.com/dbouzon/osnias-clearing/coord/a2a"
	"github.com/dbouzon/osnias-clearing/coord/a2a/agents"
)

// ecrireConfig : dépose une configuration locale dans un répertoire temporaire.
func ecrireConfig(t *testing.T, corps string) string {
	t.Helper()
	chemin := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(chemin, []byte(corps), 0o600); err != nil {
		t.Fatal(err)
	}
	return chemin
}

// fournisseurGemini : bloc de déclaration d'un fournisseur (aucun secret).
func fournisseurGemini(id, endpoint, cleEnv, profil string) string {
	return fmt.Sprintf(`{"id":%q,"endpoint":%q,"cle_env":%q,"modele":"gemini-2.0-flash","profil":%q,"raisonnement":"low","timeout_ms":5000,"taille_max_reponse":1048576,"retraits_max":2,"tarif_entree_centimes_par_million":100,"tarif_sortie_centimes_par_million":100,"tarif_requete_centimes":1,"jetons_entree_max_par_tentative":2000,"jetons_sortie_max_par_tentative":2000}`, id, endpoint, cleEnv, profil)
}

// configGemini : configuration locale complète (autorisation factice du
// harnais, plafonds explicites, mode paramétrable pour les tests).
func configGemini(mode string, fournisseurs ...string) string {
	return fmt.Sprintf(`{
  "mode": %q,
  "autorisation_pilote": {
    "pilote": "Denis Bouzon",
    "fournisseurs": ["gemini"],
    "plafond_centimes": 50,
    "plafond_appels_par_fournisseur": 3,
    "plafond_jetons_par_fournisseur": 20000,
    "date": "2026-12-11",
    "objet": "qualification factice loopback M-COORD-A2A-GEMINI-01 (harnais)"
  },
  "fournisseurs": [%s]
}`, mode, strings.Join(fournisseurs, ","))
}

func TestT1CheminVideRefuse(t *testing.T) {
	if _, err := pointGeminiReel("  "); err == nil || !strings.Contains(err.Error(), "-config") {
		t.Fatalf("chemin vide : refus attendu, obtenu %v", err)
	}
}

func TestT5ConfigInexistanteRefusee(t *testing.T) {
	if _, err := pointGeminiReel(filepath.Join(t.TempDir(), "absente.json")); err == nil {
		t.Fatal("config inexistante : erreur attendue (fail closed)")
	}
}

func TestT2ModeSimuleRefuse(t *testing.T) {
	corps := configGemini("SIMULE", fournisseurGemini("gemini", "http://127.0.0.1:1", "X", "gemini"))
	_, err := pointGeminiReel(ecrireConfig(t, corps))
	if err == nil || !strings.Contains(err.Error(), "mode REEL exigé") {
		t.Fatalf("SIMULE : refus explicite attendu, obtenu %v", err)
	}
}

func TestT3AucunGeminiRefuse(t *testing.T) {
	corps := configGemini("REEL", fournisseurGemini("gemini", "http://127.0.0.1:1", "X", ""))
	_, err := pointGeminiReel(ecrireConfig(t, corps))
	if err == nil || !strings.Contains(err.Error(), "aucun fournisseur de profil") {
		t.Fatalf("aucun gemini : refus attendu, obtenu %v", err)
	}
}

func TestT4DoublonGeminiRefuse(t *testing.T) {
	corps := configGemini("REEL",
		fournisseurGemini("gemini", "http://127.0.0.1:1", "X", "gemini"),
		fournisseurGemini("gemini2", "http://127.0.0.1:2", "X2", "gemini"))
	_, err := pointGeminiReel(ecrireConfig(t, corps))
	if err == nil || !strings.Contains(err.Error(), "plusieurs fournisseurs de profil") {
		t.Fatalf("doublon gemini : refus attendu, obtenu %v", err)
	}
}

func TestT6CleEnvAbsenteRefusee(t *testing.T) {
	corps := configGemini("REEL", fournisseurGemini("gemini", "http://127.0.0.1:1", "", "gemini"))
	_, err := pointGeminiReel(ecrireConfig(t, corps))
	if err == nil {
		t.Fatal("cle_env absent : refus attendu (fail closed)")
	}
}

// TestT7CablageReelLoopback : câblage COMPLET du mode REEL contre un
// factice loopback (triple verrou armé par le test, clé factice) :
// pointGeminiReel -> socle A2A -> rail -> délégation -> verdict JSON.
// Réseau loopback seul, 0 EUR, aucun secret réel.
func TestT7CablageReelLoopback(t *testing.T) {
	t.Setenv("COORD_MODE_REEL", "1")
	t.Setenv("COORD_CLE_GEMINI_HARNAIS", "cle-factice-loopback")
	factice := agents.DemarrerFactice(agents.OptionsFactice{Format: agents.FormatOpenAI, Modele: "gemini-2.0-flash"})
	defer factice.Close()
	chemin := ecrireConfig(t, configGemini("REEL", fournisseurGemini("gemini", factice.URL, "COORD_CLE_GEMINI_HARNAIS", "gemini")))
	point, err := pointGeminiReel(chemin)
	if err != nil {
		t.Fatalf("pointGeminiReel : %v", err)
	}
	serv, err := agents.DemarrerServeur(agents.OptionsServeur{
		Nom: "coord-agent-gemini-reel", Jeton: "jeton-harnais",
		Exec: &agents.ExecInférence{Nom: "recepteur", Point: point, Enveloppe: enveloppeGeminiReel},
	})
	if err != nil {
		t.Fatalf("serveur : %v", err)
	}
	defer serv.Fermer()
	ctx := context.Background()
	reg := filepath.Join(t.TempDir(), "registre.json")
	rail, err := coorda2a.NouveauRail(ctx, serv.URL(), "jeton-harnais", reg)
	if err != nil {
		t.Fatalf("rail : %v", err)
	}
	const emp = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	charge := fmt.Sprintf("CRITIQUE DE PLAN SCENARIO:BASE %s", fmt.Sprintf(`{"empreinte_attendue":%q}`, emp))
	env, _, err := rail.Deleguer(ctx, "critiquer", charge, "harnais-gemini-reel-1")
	if err != nil {
		t.Fatalf("délégation : %v", err)
	}
	if env.Etat != coorda2a.EtatAchevee {
		t.Fatalf("état %s : %s", env.Etat, env.Texte)
	}
	var verdict map[string]any
	if err := json.Unmarshal([]byte(env.Texte), &verdict); err != nil {
		t.Fatalf("verdict non JSON : %s", env.Texte)
	}
	if verdict["verdict"] != "PLAN_ACCEPTE" {
		t.Fatalf("verdict inattendu : %s", env.Texte)
	}
	if !strings.HasPrefix(verdict["empreinte_attendue"].(string), "0123456") {
		t.Fatal("ancrage empreinte inattendu")
	}
}
